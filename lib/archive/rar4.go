package archive

import (
	"crypto/aes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// A RAR archive of RAR 1.5 to 4: blocks, each a CRC16 (the low half of
// the header's CRC32), a type, flags and the header's size, and, when
// the flags say so or for a file, the size of the data after it.
const (
	rar4HeadMarker  = 0x72
	rar4HeadMain    = 0x73
	rar4HeadFile    = 0x74
	rar4HeadService = 0x7a
	rar4HeadEnd     = 0x7b

	rar4LongBlock = 0x8000

	rar4MainEncrypted = 0x0080
	rar4MainSolid     = 0x0008

	rar4SplitAfter = 0x02
	rar4Encrypted  = 0x04
	rar4Solid      = 0x10
	rar4DirMask    = 0xe0
	rar4Large      = 0x100
	rar4Unicode    = 0x200
	rar4Salt       = 0x400
	rar4ExtTime    = 0x1000

	rar4EndMore = 0x0001

	rar4Store     = 0x30
	rar4Version15 = 15
	rar4Version20 = 20
	rar4Version26 = 26
	rar4Version29 = 29

	rar4HostUnix = 3

	rar4BaseHeader = 7
)

// rar4Coded is whether lys decodes the files of the unpack version:
// RAR 1.5's and 2.0's own coders, of which 26 is the last, and RAR 3.0's,
// which 3.x and 4.x kept.
func rar4Coded(version int) bool {
	switch version {
	case rar4Version15, rar4Version20, rar4Version26, rar4Version29:
		return true
	}
	return false
}

// rar4Volume reads the blocks of the RAR 4 volume vol, adding its files
// as rarVolume does; true when another volume follows.
func rar4Volume(at io.ReaderAt, vol int, files *[]*rarFile, open **rarFile, keys *rarKeys) (bool, error) {
	off := int64(len(rar4Signature))
	encrypted, solid := false, false
	for {
		head, headLen, err := readRar4Header(at, off, encrypted, keys)
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		typ, flags, size := head[2], binary.LittleEndian.Uint16(head[3:]), int64(len(head))
		var data int64
		if flags&rar4LongBlock != 0 || typ == rar4HeadFile || typ == rar4HeadService {
			if size < rar4BaseHeader+4 {
				return false, fmt.Errorf("%w: a RAR header of %d bytes", ErrCorrupt, size)
			}
			data = int64(binary.LittleEndian.Uint32(head[7:]))
		}
		dataOff := off + headLen
		switch typ {
		case rar4HeadMain:
			if flags&rar4MainEncrypted != 0 {
				var err error
				if encrypted, err = rar4EncryptedHeaders(at, dataOff, keys); err != nil {
					return false, err
				}
			}
			solid = flags&rar4MainSolid != 0
		case rar4HeadEnd:
			return flags&rar4EndMore != 0, nil
		case rar4HeadFile:
			f, err := parseRar4File(head, flags, keys)
			if err != nil {
				return false, err
			}
			if f.file.version < rar4Version20 {
				f.file.solid = (len(*files) > 0 || *open != nil) && solid
			}
			data = int64(f.packed) //nolint:gosec // 64 bits from two halves of 32
			if err := addRarFile(files, open, f.file, rarSection{vol: vol, off: dataOff, n: data}, flags&rar4SplitAfter != 0); err != nil {
				return false, err
			}
		}
		off = dataOff + data
	}
}

// rar4EncryptedHeaders is whether the blocks after the passworded main
// header whose body ends at off are encrypted: RAR 3.0's flag encrypts
// them with AES, and RAR 1.5's and 2.0's, which encrypt no header,
// write them in the clear. A block that does not read in the clear is
// RAR 3.0's, whose encrypted headers no password reads as ErrEncrypted.
func rar4EncryptedHeaders(at io.ReaderAt, off int64, keys *rarKeys) (bool, error) {
	if _, _, err := readRar4Header(at, off, false, keys); err == nil || errors.Is(err, io.EOF) {
		return false, nil
	}
	if keys.password == "" {
		return false, fmt.Errorf("%w: the RAR headers are encrypted", ErrEncrypted)
	}
	return true, nil
}

// readRar4Header reads the header at off and how many bytes it takes:
// with encrypted headers, a salt, then the header encrypted in whole
// blocks, which a wrong password fails the CRC of with ErrPassword.
// io.EOF at the archive's end.
func readRar4Header(at io.ReaderAt, off int64, encrypted bool, keys *rarKeys) ([]byte, int64, error) {
	var crypt *rarCrypt
	start := off
	if encrypted {
		salt := make([]byte, rar4SaltSize)
		n, err := at.ReadAt(salt, off)
		if n == 0 && err == io.EOF { //nolint:errorlint // ReadAt returns io.EOF itself at the end
			return nil, 0, io.EOF
		}
		if n < rar4SaltSize {
			return nil, 0, corrupt(fmt.Errorf("a RAR header's salt: %w", unexpectedEOF(err)))
		}
		if crypt, err = keys.rar4(salt); err != nil {
			return nil, 0, err
		}
		off += rar4SaltSize
	}
	read := func(n int64) ([]byte, error) {
		if crypt == nil {
			b := make([]byte, n)
			got, err := at.ReadAt(b, off)
			return b[:got], err
		}
		padded := (n + aes.BlockSize - 1) / aes.BlockSize * aes.BlockSize
		b := make([]byte, padded)
		got, err := at.ReadAt(b, off)
		if int64(got) < padded {
			return b[:0], err
		}
		if err := crypt.decrypt(b); err != nil {
			return nil, err
		}
		return b[:n], nil
	}
	h, err := read(rar4BaseHeader)
	if len(h) == 0 && errors.Is(err, io.EOF) {
		return nil, 0, io.EOF
	}
	if len(h) < rar4BaseHeader {
		return nil, 0, corrupt(fmt.Errorf("a RAR block: %w", unexpectedEOF(err)))
	}
	size := int64(binary.LittleEndian.Uint16(h[5:]))
	if size < rar4BaseHeader {
		return nil, 0, passwordIf(crypt != nil, fmt.Errorf("%w: a RAR header of %d bytes", ErrCorrupt, size))
	}
	head, err := read(size)
	if int64(len(head)) < size {
		return nil, 0, passwordIf(crypt != nil, corrupt(fmt.Errorf("a RAR header: %w", unexpectedEOF(err))))
	}
	if uint16(crc32.ChecksumIEEE(head[2:])) != binary.LittleEndian.Uint16(head) { //nolint:gosec // the CRC's low half
		return nil, 0, passwordIf(crypt != nil, fmt.Errorf("%w: a RAR header's checksum does not match", ErrCorrupt))
	}
	length := size
	if crypt != nil {
		length = (size + aes.BlockSize - 1) / aes.BlockSize * aes.BlockSize
	}
	return head, off - start + length, nil
}

// passwordIf is err, as ErrPassword when what failed was decrypted.
func passwordIf(decrypted bool, err error) error {
	if decrypted {
		return fmt.Errorf("%w: %w", ErrPassword, err)
	}
	return err
}

// rar4File is a file header as read: the file, and its packed size.
type rar4File struct {
	file   rarFile
	packed uint64
}

// parseRar4File reads a file header.
func parseRar4File(head []byte, flags uint16, keys *rarKeys) (rar4File, error) {
	p := rarParser{b: head[rar4BaseHeader:]}
	packed, size := uint64(p.uint32()), uint64(p.uint32())
	host := p.bytes(1)
	crc, ftime := p.uint32(), p.uint32()
	ver := p.bytes(2)
	nameLen := p.bytes(2)
	attr := p.uint32()
	if p.err != nil {
		return rar4File{}, p.err
	}
	if flags&rar4Large != 0 {
		packed |= uint64(p.uint32()) << 32
		size |= uint64(p.uint32()) << 32
	}
	raw := p.bytes(uint64(binary.LittleEndian.Uint16(nameLen)))
	var salt []byte
	if flags&rar4Salt != 0 {
		salt = p.bytes(rar4SaltSize)
	}
	if p.err != nil {
		return rar4File{}, p.err
	}
	f := rarFile{
		rar4: true, version: int(ver[0]), method: int(ver[1]), crc: crc, hasCRC: true, size: size,
		solid: flags&rar4Solid != 0, dict: 0x10000 << (flags & rar4DirMask >> 5),
	}
	if f.method == rar4Store {
		f.method = 0
	}
	name := strings.ReplaceAll(rar4Name(raw, flags&rar4Unicode != 0), `\`, "/")
	e := Entry{Name: name, Kind: File, Size: int64(min(size, 1<<62)), Modified: dosTime(ftime)}
	if flags&rar4ExtTime != 0 {
		e.Modified = extTime(&p, e.Modified)
	}
	dir := flags&rar4DirMask == rar4DirMask
	switch {
	case host[0] == rar4HostUnix:
		e.Mode = fs.FileMode(attr) & fs.ModePerm
		if attr&unixTypeMask == unixSymlink {
			e.Kind = Symlink
		}
	case dir:
		e.Mode = 0o755
	default:
		e.Mode = 0o644
		if attr&0x01 != 0 {
			e.Mode = 0o444
		}
	}
	if dir {
		e.Kind, e.Size = Dir, 0
	}
	f.entry = e
	if flags&rar4Encrypted != 0 && e.Kind != Dir {
		var err error
		switch method, old := rarOldCryptMethod(f.version); {
		case old:
			f.oldCrypt, err = keys.rarOld(method)
		case f.version >= rar4Version29 && salt != nil:
			f.crypt, err = keys.rar4(salt)
		case f.version >= rar4Version29:
			return rar4File{}, entryError(name, fmt.Errorf("%w: a RAR %d file encrypted without a salt", ErrUnsupported, f.version))
		default:
			return rar4File{}, entryError(name, fmt.Errorf("%w: RAR compression version %d", ErrUnsupported, f.version))
		}
		switch {
		case errors.Is(err, ErrEncrypted):
			f.locked = true
		case err != nil:
			return rar4File{}, err
		}
	}
	return rar4File{file: f, packed: packed}, nil
}

// rar4Name is a file's name: UTF-8 bytes, code page 437 when they are
// no UTF-8, or, with unicode, the name RAR encodes after a zero byte
// against the bytes before it.
func rar4Name(raw []byte, unicode bool) string {
	if i := indexByte(raw, 0); unicode && i >= 0 {
		return decodeRarName(raw[:i], raw[i+1:])
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	name, err := charmap.CodePage437.NewDecoder().Bytes(raw)
	if err != nil {
		return string(raw)
	}
	return string(name)
}

func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// decodeRarName decodes RAR's compressed UTF-16 name: a high byte,
// then two bits a character saying whether it is a low byte alone, a
// low byte under the high byte, a whole character, or a run of the
// plain name's bytes, corrected.
func decodeRarName(plain, enc []byte) string {
	var out []uint16
	if len(enc) == 0 {
		return string(plain)
	}
	high := uint16(enc[0])
	enc = enc[1:]
	var flags byte
	bits := 0
	for len(enc) > 0 {
		if bits == 0 {
			flags, enc, bits = enc[0], enc[1:], 8
			if len(enc) == 0 {
				break
			}
		}
		switch flags >> 6 {
		case 0:
			out, enc = append(out, uint16(enc[0])), enc[1:]
		case 1:
			out, enc = append(out, uint16(enc[0])|high<<8), enc[1:]
		case 2:
			if len(enc) < 2 {
				return string(utf16.Decode(out))
			}
			out, enc = append(out, binary.LittleEndian.Uint16(enc)), enc[2:]
		case 3:
			n := int(enc[0])
			enc = enc[1:]
			if n&0x80 != 0 {
				if len(enc) == 0 {
					return string(utf16.Decode(out))
				}
				correction := enc[0]
				enc = enc[1:]
				for n = n&0x7f + 2; n > 0 && len(out) < len(plain); n-- {
					out = append(out, uint16(plain[len(out)]+correction)|high<<8)
				}
			} else {
				for n += 2; n > 0 && len(out) < len(plain); n-- {
					out = append(out, uint16(plain[len(out)]))
				}
			}
		}
		flags <<= 2
		bits -= 2
	}
	return string(utf16.Decode(out))
}

// dosTime is an MS-DOS date and time, read as UTC as archive/zip
// reads them.
func dosTime(t uint32) time.Time {
	if t == 0 {
		return time.Time{}
	}
	return time.Date(int(t>>25)+1980, time.Month(t>>21&0xf), int(t>>16&0x1f), int(t>>11&0x1f), int(t>>5&0x3f), int(t&0x1f)*2, 0, time.UTC)
}

// extTime reads the extended times of a file header, the modification
// time first: mtime with the fraction of a second it adds.
func extTime(p *rarParser, mtime time.Time) time.Time {
	b := p.bytes(2)
	if b == nil {
		return mtime
	}
	flags := binary.LittleEndian.Uint16(b)
	mode := flags >> 12
	if mode&8 == 0 {
		return mtime
	}
	var frac uint32
	for i := range uint(mode & 3) {
		c := p.bytes(1)
		if c == nil {
			return mtime
		}
		frac |= uint32(c[0]) << (8 * (i + 3 - uint(mode&3)))
	}
	if mode&4 != 0 {
		mtime = mtime.Add(time.Second)
	}
	return mtime.Add(time.Duration(frac) * 100)
}
