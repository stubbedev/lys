package archive

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha1" //nolint:gosec // WinZip AES derives its keys and authenticates with SHA-1
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
)

// Zip encryption: PKWARE's traditional ZipCrypto, a 12-byte header
// whose last byte checks the password; and WinZip AES, method 99 with
// the real method in its extra field, the data led by a salt and a
// two-byte password verifier and followed by ten bytes of HMAC-SHA1.
const (
	zipAES          = 99
	zipAESExtra     = 0x9901
	zipCryptoHeader = 12
	zipFlagDescr    = 0x8
	aesIterations   = 1000
	aesVerifier     = 2
	aesMAC          = 10
	aeVersion2      = 2
)

// zipDecrypt reads raw, the encrypted data of f, decrypted with
// password, and the method it was compressed with; a password that
// does not match its verifier is ErrPassword.
func zipDecrypt(f *zip.File, raw io.Reader, password string) (io.Reader, uint16, bool, error) {
	if f.Method != zipAES {
		r, err := zipCryptoReader(f, raw, password)
		return r, f.Method, true, err
	}
	strength, method, version, err := aesExtra(f.Extra)
	if err != nil {
		return nil, 0, false, err
	}
	r, err := aesReader(f, raw, password, strength)
	return r, method, version != aeVersion2, err
}

// aesExtra reads the AES extra field: the key's strength, the method
// and the version.
func aesExtra(extra []byte) (int, uint16, uint16, error) {
	for len(extra) >= 4 {
		id, size := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		if size > len(extra)-4 {
			break
		}
		field := extra[4 : 4+size]
		extra = extra[4+size:]
		if id != zipAESExtra {
			continue
		}
		if size < 7 || string(field[2:4]) != "AE" || field[4] < 1 || field[4] > 3 {
			return 0, 0, 0, fmt.Errorf("%w: an AES extra field", ErrCorrupt)
		}
		return int(field[4]), binary.LittleEndian.Uint16(field[5:]), binary.LittleEndian.Uint16(field), nil
	}
	return 0, 0, 0, fmt.Errorf("%w: an AES entry without its extra field", ErrCorrupt)
}

// aesReader decrypts WinZip AES of strength 1, 2 or 3 (128, 192 or
// 256-bit keys), checking the data's HMAC once it is read whole.
func aesReader(f *zip.File, raw io.Reader, password string, strength int) (io.Reader, error) {
	keyLen := 8 + 8*strength
	salt := make([]byte, keyLen/2)
	var verifier [aesVerifier]byte
	if _, err := io.ReadFull(raw, salt); err != nil {
		return nil, corrupt(fmt.Errorf("an AES salt: %w", unexpectedEOF(err)))
	}
	if _, err := io.ReadFull(raw, verifier[:]); err != nil {
		return nil, corrupt(fmt.Errorf("an AES password verifier: %w", unexpectedEOF(err)))
	}
	keys, err := pbkdf2.Key(sha1.New, password, salt, aesIterations, 2*keyLen+aesVerifier)
	if err != nil {
		return nil, fmt.Errorf("archive: deriving the AES key: %w", err)
	}
	if subtle.ConstantTimeCompare(keys[2*keyLen:], verifier[:]) != 1 {
		return nil, ErrPassword
	}
	overhead := uint64(len(salt) + aesVerifier + aesMAC)
	if f.CompressedSize64 < overhead {
		return nil, fmt.Errorf("%w: an AES entry of %d bytes", ErrCorrupt, f.CompressedSize64)
	}
	block, err := aes.NewCipher(keys[:keyLen])
	if err != nil {
		return nil, fmt.Errorf("archive: the AES key: %w", err)
	}
	return &aesCTR{
		in: &io.LimitedReader{R: raw, N: int64(f.CompressedSize64 - overhead)}, raw: raw, //nolint:gosec // bounded by the entry's size
		block: block, mac: hmac.New(sha1.New, keys[keyLen:2*keyLen]),
	}, nil
}

// aesCTR is WinZip's AES in counter mode: a little-endian counter from
// one, the ciphertext authenticated as it is read.
type aesCTR struct {
	in      *io.LimitedReader
	raw     io.Reader
	block   cipher.Block
	mac     hash.Hash
	counter [aes.BlockSize]byte
	stream  [aes.BlockSize]byte
	used    int
	checked bool
}

func (c *aesCTR) Read(p []byte) (int, error) {
	n, err := c.in.Read(p)
	_, _ = c.mac.Write(p[:n])
	for i := range p[:n] {
		if c.used == 0 || c.used == aes.BlockSize {
			for j := range c.counter {
				c.counter[j]++
				if c.counter[j] != 0 {
					break
				}
			}
			c.block.Encrypt(c.stream[:], c.counter[:])
			c.used = 0
		}
		p[i] ^= c.stream[c.used]
		c.used++
	}
	if errors.Is(err, io.EOF) && !c.checked {
		c.checked = true
		if c.in.N > 0 {
			return n, fmt.Errorf("%w: AES data cut short", ErrCorrupt)
		}
		var want [aesMAC]byte
		if _, err := io.ReadFull(c.raw, want[:]); err != nil {
			return n, corrupt(fmt.Errorf("an AES authentication code: %w", unexpectedEOF(err)))
		}
		if !hmac.Equal(c.mac.Sum(nil)[:aesMAC], want[:]) {
			return n, fmt.Errorf("%w: the AES authentication code does not match", ErrCorrupt)
		}
	}
	return n, err
}

// zipCryptoReader decrypts ZipCrypto: three keys the password, then
// every byte, updates; the header's last byte is the high byte of the
// checksum, or of the time when a data descriptor follows the data.
func zipCryptoReader(f *zip.File, raw io.Reader, password string) (io.Reader, error) {
	z := &zipCrypto{in: raw, keys: [3]uint32{0x12345678, 0x23456789, 0x34567890}}
	for i := range len(password) {
		z.update(password[i])
	}
	var h [zipCryptoHeader]byte
	if _, err := io.ReadFull(z, h[:]); err != nil {
		return nil, corrupt(fmt.Errorf("a ZipCrypto header: %w", unexpectedEOF(err)))
	}
	check := byte(f.CRC32 >> 24)
	if f.Flags&zipFlagDescr != 0 {
		check = byte(f.ModifiedTime >> 8)
	}
	if h[zipCryptoHeader-1] != check {
		return nil, ErrPassword
	}
	return z, nil
}

// zipCrypto is ZipCrypto's keys over the data being decrypted.
type zipCrypto struct {
	in   io.Reader
	keys [3]uint32
}

func (z *zipCrypto) update(c byte) {
	z.keys[0] = crc32.IEEETable[(z.keys[0]^uint32(c))&0xff] ^ z.keys[0]>>8
	z.keys[1] = (z.keys[1]+z.keys[0]&0xff)*134775813 + 1
	z.keys[2] = crc32.IEEETable[(z.keys[2]^z.keys[1]>>24)&0xff] ^ z.keys[2]>>8
}

func (z *zipCrypto) Read(p []byte) (int, error) {
	n, err := z.in.Read(p)
	for i := range p[:n] {
		t := uint16(z.keys[2]) | 2 //nolint:gosec // the key's low half
		p[i] ^= byte(t * (t ^ 1) >> 8)
		z.update(p[i])
	}
	return n, err
}
