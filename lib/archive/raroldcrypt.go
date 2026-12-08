package archive

import (
	"crypto/aes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math/bits"
)

// RAR's encryption before 3.0, which RAR 1.5 and 2.x wrote and 3.0
// replaced with AES: RAR 1.5's, four words the CRC32 of the password
// seeds and every byte moves on, XORed with the data one byte at a
// time, and RAR 2.0's, a table of substitutions the password shuffles
// and 32 rounds over 16 bytes whose key the block before moves on.
// Neither keeps a password check, so a wrong one fails the file's
// checksum with ErrPassword.
type rarOldCrypt uint8

const (
	rarCrypt15 rarOldCrypt = iota + 1
	rarCrypt20

	rar20Rounds = 32
)

// rar20Subst is the table RAR 2.0's cipher substitutes bytes through,
// as a new password starts it.
var rar20Subst = [256]byte{
	215, 19, 149, 35, 73, 197, 192, 205, 249, 28, 16, 119, 48, 221, 2, 42,
	232, 1, 177, 233, 14, 88, 219, 25, 223, 195, 244, 90, 87, 239, 153, 137,
	255, 199, 147, 70, 92, 66, 246, 13, 216, 40, 62, 29, 217, 230, 86, 6,
	71, 24, 171, 196, 101, 113, 218, 123, 93, 91, 163, 178, 202, 67, 44, 235,
	107, 250, 75, 234, 49, 167, 125, 211, 83, 114, 157, 144, 32, 193, 143, 36,
	158, 124, 247, 187, 89, 214, 141, 47, 121, 228, 61, 130, 213, 194, 174, 251,
	97, 110, 54, 229, 115, 57, 152, 94, 105, 243, 212, 55, 209, 245, 63, 11,
	164, 200, 31, 156, 81, 176, 227, 21, 76, 99, 139, 188, 127, 17, 248, 51,
	207, 120, 189, 210, 8, 226, 41, 72, 183, 203, 135, 165, 166, 60, 98, 7,
	122, 38, 155, 170, 69, 172, 252, 238, 39, 134, 59, 128, 236, 27, 240, 80,
	131, 3, 85, 206, 145, 79, 154, 142, 159, 220, 201, 133, 74, 64, 20, 129,
	224, 185, 138, 103, 173, 182, 43, 34, 254, 82, 198, 151, 231, 180, 58, 10,
	118, 26, 102, 12, 50, 132, 22, 191, 136, 111, 162, 179, 45, 4, 148, 108,
	161, 56, 78, 126, 242, 222, 15, 175, 146, 23, 33, 241, 181, 190, 77, 225,
	0, 46, 169, 186, 68, 95, 237, 65, 53, 208, 253, 168, 9, 18, 100, 52,
	116, 184, 160, 96, 109, 37, 30, 106, 140, 104, 150, 5, 204, 117, 112, 84,
}

// rarOldKey is the state one file of a stream decrypts from, which its
// bytes move on.
type rarOldKey struct {
	method rarOldCrypt
	key15  [4]uint16
	key20  [4]uint32
	subst  [256]byte
}

// newRarOldKey derives the key password decrypts method with.
func newRarOldKey(method rarOldCrypt, password string) *rarOldKey {
	c := &rarOldKey{method: method}
	if method == rarCrypt15 {
		c.setKey15(password)
	} else {
		c.setKey20(password)
	}
	return c
}

// setKey15 seeds RAR 1.5's four words from the CRC32 of the password,
// each of its bytes turning them over.
func (c *rarOldKey) setKey15(password string) {
	pass := []byte(password)
	sum := ^crc32.Update(0, crc32.IEEETable, pass)
	c.key15[0], c.key15[1] = uint16(sum), uint16(sum>>16) //nolint:gosec // the two halves of the CRC
	for _, p := range pass {
		c.key15[2] ^= uint16(uint32(p) ^ crc32.IEEETable[p])     //nolint:gosec // the low half of the table
		c.key15[3] += uint16(uint32(p) + crc32.IEEETable[p]>>16) //nolint:gosec // the high half of the table
	}
}

// setKey20 seeds RAR 2.0's table and key: each byte of the password
// shuffles the table between the places two CRCs of it name, over every
// round of 256, and 32 rounds over the password itself move the key on
// as the first block of its data does.
func (c *rarOldKey) setKey20(password string) {
	c.subst = rar20Subst
	c.key20 = [4]uint32{0xD3A3B879, 0x3F6D12F7, 0x7515A235, 0xA4E7F123}
	pass := append([]byte(password), 0)
	for j := range 256 {
		for i := 0; i < len(password); i += 2 {
			n1 := uint32(byte(crc32.IEEETable[(pass[i]-byte(j))&0xff]))   //nolint:gosec // the table's byte
			n2 := uint32(byte(crc32.IEEETable[(pass[i+1]+byte(j))&0xff])) //nolint:gosec // the table's byte
			for k := 1; n1 != n2; n1, k = (n1+1)&0xff, k+1 {
				a, b := &c.subst[n1], &c.subst[(n1+uint32(i)+uint32(k))&0xff]
				*a, *b = *b, *a
			}
		}
	}
	block := make([]byte, (len(password)+aes.BlockSize-1)/aes.BlockSize*aes.BlockSize)
	copy(block, password)
	for len(block) > 0 {
		c.encryptBlock20(block)
		block = block[aes.BlockSize:]
	}
}

// decrypt decrypts data, as many whole blocks of it as it takes: RAR
// 1.5 keeps no block, RAR 2.0 sixteen bytes.
func (c *rarOldKey) decrypt(data []byte) {
	if c.method == rarCrypt15 {
		for i := range data {
			data[i] = c.crypt15(data[i])
		}
		return
	}
	for block := 0; block+aes.BlockSize <= len(data); block += aes.BlockSize {
		c.decryptBlock20(data[block:])
	}
}

// crypt15 is b as RAR 1.5's stream cipher leaves it, its four words
// moved on a byte.
func (c *rarOldKey) crypt15(b byte) byte {
	c.key15[0] += 0x1234
	t := crc32.IEEETable[(c.key15[0]&0x1fe)>>1]
	c.key15[1] ^= uint16(t) //nolint:gosec // the table's low half
	c.key15[2] -= uint16(t >> 16)
	c.key15[0] ^= c.key15[2]
	c.key15[3] = bits.RotateLeft16(c.key15[3], -1)
	c.key15[3] ^= c.key15[1]
	c.key15[3] = bits.RotateLeft16(c.key15[3], -1)
	c.key15[0] ^= c.key15[3]
	return b ^ byte(c.key15[0]>>8)
}

// subst20 is the four bytes of v RAR 2.0's cipher substitutes.
func (c *rarOldKey) subst20(v uint32) uint32 {
	return uint32(c.subst[byte(v)]) | uint32(c.subst[byte(v>>8)])<<8 | //nolint:gosec // a byte of the word
		uint32(c.subst[byte(v>>16)])<<16 | uint32(c.subst[byte(v>>24)])<<24 //nolint:gosec // a byte of the word
}

// upKey20 moves RAR 2.0's key on with the block it just wrote or read.
func (c *rarOldKey) upKey20(block []byte) {
	for i := 0; i < aes.BlockSize; i += 4 {
		for k, b := range block[i : i+4] {
			c.key20[k] ^= crc32.IEEETable[b]
		}
	}
}

// encryptBlock20 encrypts one block of RAR 2.0's data, which the
// password's own key is seeded with.
func (c *rarOldKey) encryptBlock20(block []byte) {
	a := binary.LittleEndian.Uint32(block) ^ c.key20[0]
	b := binary.LittleEndian.Uint32(block[4:]) ^ c.key20[1]
	cc := binary.LittleEndian.Uint32(block[8:]) ^ c.key20[2]
	d := binary.LittleEndian.Uint32(block[12:]) ^ c.key20[3]
	for i := range rar20Rounds {
		ta := a ^ c.subst20(cc+bits.RotateLeft32(d, 11)^c.key20[i&3])
		tb := b ^ c.subst20(d^bits.RotateLeft32(cc, 17)+c.key20[i&3])
		a, b, cc, d = cc, d, ta, tb
	}
	binary.LittleEndian.PutUint32(block, cc^c.key20[0])
	binary.LittleEndian.PutUint32(block[4:], d^c.key20[1])
	binary.LittleEndian.PutUint32(block[8:], a^c.key20[2])
	binary.LittleEndian.PutUint32(block[12:], b^c.key20[3])
	c.upKey20(block)
}

// decryptBlock20 decrypts one block of RAR 2.0's data, moving its key
// on with the block as it was encrypted.
func (c *rarOldKey) decryptBlock20(block []byte) {
	a := binary.LittleEndian.Uint32(block) ^ c.key20[0]
	b := binary.LittleEndian.Uint32(block[4:]) ^ c.key20[1]
	cc := binary.LittleEndian.Uint32(block[8:]) ^ c.key20[2]
	d := binary.LittleEndian.Uint32(block[12:]) ^ c.key20[3]
	var was [aes.BlockSize]byte
	copy(was[:], block)
	for i := rar20Rounds - 1; i >= 0; i-- {
		ta := a ^ c.subst20(cc+bits.RotateLeft32(d, 11)^c.key20[i&3])
		tb := b ^ c.subst20(d^bits.RotateLeft32(cc, 17)+c.key20[i&3])
		a, b, cc, d = cc, d, ta, tb
	}
	binary.LittleEndian.PutUint32(block, cc^c.key20[0])
	binary.LittleEndian.PutUint32(block[4:], d^c.key20[1])
	binary.LittleEndian.PutUint32(block[8:], a^c.key20[2])
	binary.LittleEndian.PutUint32(block[12:], b^c.key20[3])
	c.upKey20(was[:])
}

// rarOldKey.reader decrypts r as it is read: a byte at a time for RAR
// 1.5, sixteen for RAR 2.0, whose data is padded to whole blocks.
func (c *rarOldKey) reader(r io.Reader) io.Reader {
	block := 1
	if c.method == rarCrypt20 {
		block = aes.BlockSize
	}
	return &rarOldCryptReader{in: r, key: c, block: block}
}

// rarOldCryptReader decrypts whole blocks of in as it is read.
type rarOldCryptReader struct {
	in    io.Reader
	key   *rarOldKey
	block int
	buf   [1 << 12]byte
	plain []byte
	err   error
}

// ReadByte is the next decrypted byte.
func (c *rarOldCryptReader) ReadByte() (byte, error) {
	var one [1]byte
	if _, err := c.Read(one[:]); err != nil {
		return 0, err
	}
	return one[0], nil
}

func (c *rarOldCryptReader) Read(p []byte) (int, error) {
	for len(c.plain) == 0 {
		if c.err != nil {
			return 0, c.err
		}
		n, err := io.ReadFull(c.in, c.buf[:])
		n -= n % c.block
		c.key.decrypt(c.buf[:n])
		c.plain = c.buf[:n]
		switch {
		case errors.Is(err, io.ErrUnexpectedEOF):
			c.err = corrupt(fmt.Errorf("RAR data cut inside an encrypted block: %w", err))
		case err != nil:
			c.err = err
		}
	}
	n := copy(p, c.plain)
	c.plain = c.plain[n:]
	return n, nil
}

// rarOldCryptMethod is how a file of the unpack version encrypts its
// data, as arcread.cpp chooses it: RAR 1.5's cipher, or RAR 2.0's,
// which 2.x wrote until RAR 3.0's AES replaced it, version 26 coded
// with 20's. False for a version of neither, whose files lys reads no
// cipher of.
func rarOldCryptMethod(version int) (rarOldCrypt, bool) {
	switch version {
	case rar4Version15:
		return rarCrypt15, true
	case rar4Version20, rar4Version26:
		return rarCrypt20, true
	}
	return 0, false
}

// rarOld derives RAR 1.5's or RAR 2.0's key for password, whose bytes
// each file of the archive starts its decryption from; no password is
// ErrEncrypted.
func (k *rarKeys) rarOld(method rarOldCrypt) (*rarOldKey, error) {
	if k.password == "" {
		return nil, ErrEncrypted
	}
	if k.keysOld == nil {
		k.keysOld = map[rarOldCrypt]*rarOldKey{}
	}
	key, ok := k.keysOld[method]
	if !ok {
		key = newRarOldKey(method, k.password)
		k.keysOld[method] = key
	}
	one := *key
	return &one, nil
}
