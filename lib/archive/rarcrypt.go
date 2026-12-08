package archive

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // RAR 3 and 4 derive their AES keys with SHA-1
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf16"
)

// RAR's encryption: RAR 5's AES-256, its key PBKDF2-HMAC-SHA256 of the
// password over a salt, 2^count rounds, with 16 and 32 rounds more
// giving the key checksums are authenticated with and a password
// check; RAR 3 and 4's AES-128, key and IV SHA-1 of the password in
// UTF-16LE and an 8-byte salt hashed 2^18 times. Both are CBC, the
// data padded to whole blocks.
const (
	rar5MaxKDFCount = 24
	rar5SaltSize    = 16
	rar5CheckSize   = 8
	rar4HashRounds  = 0x40000
	rar4SaltSize    = 8
)

// rarCrypt is how a file's data, or a header, is encrypted: its key and
// IV, and the key its CRC32 is authenticated with, nil for a plain one.
type rarCrypt struct {
	key, iv []byte
	macKey  []byte
}

// rarKeys derives the keys of password, each salt's once.
type rarKeys struct {
	password string
	keys5    map[string]rar5Key
	keys4    map[[rar4SaltSize]byte]rar4Key
	keysOld  map[rarOldCrypt]*rarOldKey
}

type rar5Key struct{ key, macKey, check []byte }

type rar4Key struct{ key, iv []byte }

func newRarKeys(password string) *rarKeys {
	return &rarKeys{password: password, keys5: map[string]rar5Key{}, keys4: map[[rar4SaltSize]byte]rar4Key{}}
}

// rar5 reads RAR 5's encryption fields (a version, flags, the KDF's
// count, the salt, an IV when iv is set, and the password check when
// the flags say) and derives their key; a check the password fails is
// ErrPassword, no password ErrEncrypted.
func (k *rarKeys) rar5(p *rarParser, iv bool) (*rarCrypt, error) {
	version, flags := p.vint(), p.vint()
	count := p.bytes(1)
	salt := p.bytes(rar5SaltSize)
	var ivBytes []byte
	if iv {
		ivBytes = p.bytes(aes.BlockSize)
	}
	var check []byte
	if flags&0x01 != 0 {
		check = p.bytes(rar5CheckSize + 4)
	}
	if p.err != nil {
		return nil, p.err
	}
	switch {
	case version != 0:
		return nil, fmt.Errorf("%w: RAR encryption version %d", ErrUnsupported, version)
	case count[0] > rar5MaxKDFCount:
		return nil, fmt.Errorf("%w: a RAR key hashed 2^%d times", ErrUnsupported, count[0])
	case k.password == "":
		return nil, ErrEncrypted
	}
	id := string(salt) + string(count)
	key, ok := k.keys5[id]
	if !ok {
		key = rar5KDF(k.password, salt, int(count[0]))
		k.keys5[id] = key
	}
	if check != nil {
		sum := sha256.Sum256(check[:rar5CheckSize])
		if subtle.ConstantTimeCompare(sum[:4], check[rar5CheckSize:]) == 1 && subtle.ConstantTimeCompare(check[:rar5CheckSize], key.check) != 1 {
			return nil, ErrPassword
		}
	}
	c := &rarCrypt{key: key.key, iv: ivBytes}
	if flags&0x02 != 0 {
		c.macKey = key.macKey
	}
	return c, nil
}

// rar5KDF is PBKDF2-HMAC-SHA256 of password over salt: the key after
// 2^count rounds, the checksums' key 16 rounds on, and 16 more folded
// into the password check.
func rar5KDF(password string, salt []byte, count int) rar5Key {
	mac := hmac.New(sha256.New, []byte(password))
	_, _ = mac.Write(salt)
	_, _ = mac.Write([]byte{0, 0, 0, 1})
	u := mac.Sum(nil)
	acc := append([]byte(nil), u...)
	rounds := 1 << count
	var marks [3][]byte
	for i, want := 1, 0; want < len(marks); i++ {
		if i == rounds+16*want {
			marks[want] = append([]byte(nil), acc...)
			want++
			if want == len(marks) {
				break
			}
		}
		mac.Reset()
		_, _ = mac.Write(u)
		u = mac.Sum(u[:0])
		for j := range acc {
			acc[j] ^= u[j]
		}
	}
	check := make([]byte, rar5CheckSize)
	for i, b := range marks[2] {
		check[i%rar5CheckSize] ^= b
	}
	return rar5Key{key: marks[0], macKey: marks[1], check: check}
}

// rar4 derives RAR 3 and 4's key and IV for salt; no password is
// ErrEncrypted.
func (k *rarKeys) rar4(salt []byte) (*rarCrypt, error) {
	if k.password == "" {
		return nil, ErrEncrypted
	}
	var id [rar4SaltSize]byte
	copy(id[:], salt)
	key, ok := k.keys4[id]
	if !ok {
		key = rar4KDF(k.password, salt)
		k.keys4[id] = key
	}
	return &rarCrypt{key: key.key, iv: key.iv}, nil
}

// rar4KDF hashes the password in UTF-16LE and the salt, with a 3-byte
// round number, 2^18 times: the IV is the last byte of the hash every
// 2^14 rounds, the key the hash's words in little-endian order.
func rar4KDF(password string, salt []byte) rar4Key {
	raw := make([]byte, 0, 2*len(password)+len(salt))
	for _, u := range utf16.Encode([]rune(password)) {
		raw = binary.LittleEndian.AppendUint16(raw, u)
	}
	raw = append(raw, salt...)
	h := sha1.New() //nolint:gosec // RAR 3 and 4 derive their AES keys with SHA-1
	iv := make([]byte, aes.BlockSize)
	var sum []byte
	for i := range rar4HashRounds {
		_, _ = h.Write(raw)
		_, _ = h.Write([]byte{byte(i), byte(i >> 8), byte(i >> 16)})
		if i%(rar4HashRounds/aes.BlockSize) == 0 {
			sum = h.Sum(sum[:0])
			iv[i/(rar4HashRounds/aes.BlockSize)] = sum[len(sum)-1]
		}
	}
	sum = h.Sum(sum[:0])
	key := make([]byte, 16)
	for i := range 4 {
		for j := range 4 {
			key[i*4+j] = sum[i*4+3-j]
		}
	}
	return rar4Key{key: key, iv: iv}
}

// reader decrypts r, whole blocks of it.
func (c *rarCrypt) reader(r io.Reader) (io.Reader, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return nil, fmt.Errorf("archive: the RAR key: %w", err)
	}
	return &cbcReader{in: r, mode: cipher.NewCBCDecrypter(block, c.iv)}, nil
}

// decrypt decrypts data, whole blocks, in place.
func (c *rarCrypt) decrypt(data []byte) error {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return fmt.Errorf("archive: the RAR key: %w", err)
	}
	cipher.NewCBCDecrypter(block, c.iv).CryptBlocks(data, data)
	return nil
}

// macCRC is crc as an encrypted RAR 5 file keeps it: authenticated with
// HMAC-SHA256 under the checksums' key, folded into 32 bits.
func (c *rarCrypt) macCRC(crc uint32) uint32 {
	mac := hmac.New(sha256.New, c.macKey)
	_, _ = mac.Write(binary.LittleEndian.AppendUint32(nil, crc))
	var out uint32
	for i, b := range mac.Sum(nil) {
		out ^= uint32(b) << (8 * (i & 3))
	}
	return out
}

// macDigest is a hash as an encrypted RAR 5 file keeps it: HMAC-SHA256
// of it under the checksums' key.
func (c *rarCrypt) macDigest(digest []byte) []byte {
	mac := hmac.New(sha256.New, c.macKey)
	_, _ = mac.Write(digest)
	return mac.Sum(nil)
}

// cbcReader decrypts whole blocks of in as it is read.
type cbcReader struct {
	in    io.Reader
	mode  cipher.BlockMode
	buf   [1 << 12]byte
	plain []byte
	err   error
}

func (c *cbcReader) Read(p []byte) (int, error) {
	for len(c.plain) == 0 {
		if c.err != nil {
			return 0, c.err
		}
		n, err := io.ReadFull(c.in, c.buf[:])
		n -= n % aes.BlockSize
		c.mode.CryptBlocks(c.buf[:n], c.buf[:n])
		c.plain = c.buf[:n]
		if err != nil {
			c.err = err
			if err == io.ErrUnexpectedEOF {
				c.err = io.EOF
			}
		}
	}
	n := copy(p, c.plain)
	c.plain = c.plain[n:]
	return n, nil
}
