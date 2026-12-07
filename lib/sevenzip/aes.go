package sevenzip

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"unicode/utf16"
)

// 7z's AES-256: CBC with the key SHA-256 makes of the salt and the
// password in UTF-16LE hashed 2^cycles times, each time with a counter;
// its properties are the cycles' power, and the salt's and the IV's
// sizes and bytes.
const (
	aesNoHash        = 0x3f
	aesMaxCyclePower = 24
)

// newAES decrypts src, n bytes padded to the block size, with the key
// props and password give.
func newAES(props []byte, src io.Reader, password string, n uint64) (io.Reader, error) {
	if len(props) < 1 {
		return nil, fmt.Errorf("%w: AES properties of %d bytes", ErrMalformed, len(props))
	}
	power := props[0] & 0x3f
	var salt, iv []byte
	if props[0]&0xc0 != 0 {
		if len(props) < 2 {
			return nil, fmt.Errorf("%w: AES properties of %d bytes", ErrMalformed, len(props))
		}
		saltSize := int(props[0]>>7&1) + int(props[1]>>4)
		ivSize := int(props[0]>>6&1) + int(props[1]&0x0f)
		if len(props) < 2+saltSize+ivSize {
			return nil, fmt.Errorf("%w: AES properties of %d bytes", ErrMalformed, len(props))
		}
		salt, iv = props[2:2+saltSize], props[2+saltSize:2+saltSize+ivSize]
	}
	if power != aesNoHash && power > aesMaxCyclePower {
		return nil, fmt.Errorf("%w: an AES key hashed 2^%d times", ErrUnsupported, power)
	}
	block, err := aes.NewCipher(aesKey(salt, password, power))
	if err != nil {
		return nil, fmt.Errorf("sevenzip: the AES key: %w", err)
	}
	var full [aes.BlockSize]byte
	copy(full[:], iv)
	return &cbcReader{in: src, mode: cipher.NewCBCDecrypter(block, full[:]), left: n}, nil
}

// aesKey is the key of salt and password, hashed 2^power times.
func aesKey(salt []byte, password string, power byte) []byte {
	pw := make([]byte, 0, 2*len(password))
	for _, u := range utf16.Encode([]rune(password)) {
		pw = binary.LittleEndian.AppendUint16(pw, u)
	}
	if power == aesNoHash {
		key := make([]byte, 32)
		copy(key, append(append([]byte(nil), salt...), pw...))
		return key
	}
	h := sha256.New()
	buf := make([]byte, 0, len(salt)+len(pw)+8)
	buf = append(append(buf, salt...), pw...)
	for i := range uint64(1) << power {
		_, _ = h.Write(binary.LittleEndian.AppendUint64(buf, i))
	}
	return h.Sum(nil)
}

// cbcReader decrypts whole blocks of in, at most left bytes of them.
type cbcReader struct {
	in    io.Reader
	mode  cipher.BlockMode
	buf   [1 << 12]byte
	plain []byte
	left  uint64
}

func (c *cbcReader) Read(p []byte) (int, error) {
	if len(c.plain) == 0 {
		if c.left == 0 {
			return 0, io.EOF
		}
		want := min(uint64(len(c.buf)), (c.left+aes.BlockSize-1)/aes.BlockSize*aes.BlockSize)
		n, err := io.ReadFull(c.in, c.buf[:want])
		n -= n % aes.BlockSize
		if n == 0 {
			if err == nil {
				err = io.ErrUnexpectedEOF
			}
			return 0, fmt.Errorf("%w: AES data cut short: %w", ErrMalformed, err)
		}
		c.mode.CryptBlocks(c.buf[:n], c.buf[:n])
		c.plain = c.buf[:min(uint64(n), c.left)] //nolint:gosec // n is non-negative
		c.left -= uint64(len(c.plain))
	}
	n := copy(p, c.plain)
	c.plain = c.plain[n:]
	return n, nil
}
