package archive

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// A RAR 5 archive: a signature, then blocks, each a CRC32, the size of
// its header and the header, a type, flags, an optional extra area and
// an optional data area after the header. A file block's data is its
// packed contents, split across volumes ("name.partN.rar") when it
// spans them. RAR 4 archives, read in rar4.go, are put together the
// same way, their volumes also named in the old "name.rNN" way.
const (
	rar5Signature = "Rar!\x1a\x07\x01\x00"
	rar4Signature = "Rar!\x1a\x07\x00"
	rarMaxHeader  = 2 << 20

	rarHeadMain       = 1
	rarHeadFile       = 2
	rarHeadService    = 3
	rarHeadEncryption = 4
	rarHeadEnd        = 5

	rarFlagExtra      = 0x01
	rarFlagData       = 0x02
	rarFlagSplitAfter = 0x10

	rarMainVolume = 0x01

	rarFileDir     = 0x01
	rarFileTime    = 0x02
	rarFileCRC     = 0x04
	rarFileUnknown = 0x08

	rarExtraCrypt    = 1
	rarExtraHash     = 2
	rarHashBlake2sp  = 0
	rarExtraTime     = 3
	rarExtraRedirect = 5

	rarRedirUnixLink = 1
	rarRedirHardLink = 4

	rarHostUnix = 1
	rarEndMore  = 0x01

	rarMaxVolumes = 10000
)

// rarFile is a file block: what the entry is, and how its contents are
// packed.
type rarFile struct {
	entry   Entry
	solid   bool
	method  int
	version int
	rar4    bool
	// crypt decrypts the file's data, nil for plain data; locked
	// says it is encrypted and no password was given.
	crypt    *rarCrypt
	oldCrypt *rarOldKey
	locked   bool
	// blake2 is the BLAKE2sp hash RAR 5 checks the file with in place
	// of CRC32, nil for none.
	blake2   []byte
	dict     uint64
	crc      uint32
	hasCRC   bool
	size     uint64
	unknown  bool
	sections []rarSection
}

// rarSection is a run of a file's packed data in one volume.
type rarSection struct {
	vol    int
	off, n int64
}

// rarVolumes are an archive's volumes, opened as they are needed:
// own is the one the archive was opened as.
type rarVolumes struct {
	paths []string
	own   *Archive
	files map[int]*os.File
}

func (v *rarVolumes) open(i int) (io.ReaderAt, error) {
	if v.paths[i] == v.own.path {
		return v.own.at, nil
	}
	f, ok := v.files[i]
	if !ok {
		var err error
		if f, err = os.Open(v.paths[i]); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, fmt.Errorf("%w: %s", ErrMissingVolume, filepath.Base(v.paths[i]))
			}
			return nil, fmt.Errorf("archive: opening the volume %s: %w", v.paths[i], err)
		}
		v.files[i] = f
	}
	return counted{r: f, n: v.own.at.n}, nil
}

func (v *rarVolumes) close() {
	for _, f := range v.files {
		_ = f.Close()
	}
}

// partName splits a volume's name, "name.part07.rar", into the stem up
// to its number ("name.part") and the digits of the number; false for a
// name that numbers no part.
func partName(base string) (stem, digits string, ok bool) {
	rest, ok := strings.CutSuffix(base, ".rar")
	if !ok {
		return "", "", false
	}
	i := len(rest)
	for i > 0 && rest[i-1] >= '0' && rest[i-1] <= '9' {
		i--
	}
	if i == len(rest) || !strings.HasSuffix(rest[:i], ".part") {
		return "", "", false
	}
	return rest[:i], rest[i:], true
}

// volumePaths are the paths of the volumes of the archive at path, the
// first first, as far as rarMaxVolumes: its own alone when its name
// numbers no part.
func volumePaths(path string) []string {
	stem, digits, ok := partName(filepath.Base(path))
	if !ok {
		return oldVolumePaths(path)
	}
	paths := make([]string, rarMaxVolumes)
	for i := range paths {
		paths[i] = filepath.Join(filepath.Dir(path), fmt.Sprintf("%s%0*d.rar", stem, len(digits), i+1))
	}
	return paths
}

// oldName is the stem of a volume's name in RAR's old numbering:
// name.rar, then name.r00 to name.r99, then name.s00 on; false for a
// name in none.
func oldName(base string) (string, bool) {
	stem, ext, found := strings.CutLast(base, ".")
	if found && (ext == "rar" || len(ext) == 3 && ext[0] >= 'r' && ext[0] <= 'z' && allDigits(ext[1:])) {
		return stem, true
	}
	return "", false
}

// oldVolumePaths are the volumes of path in the old numbering, path
// alone when it is named in none.
func oldVolumePaths(path string) []string {
	name, ok := oldName(filepath.Base(path))
	if !ok {
		return []string{path}
	}
	stem := filepath.Join(filepath.Dir(path), name)
	paths := []string{stem + ".rar"}
	for c := 'r'; c <= 'z'; c++ {
		for i := range 100 {
			paths = append(paths, fmt.Sprintf("%s.%c%02d", stem, c, i))
		}
	}
	return paths
}

func (a *Archive) walkRar(ctx context.Context, visit func(Entry, io.Reader) error) error {
	vols := &rarVolumes{paths: volumePaths(a.path), own: a, files: map[int]*os.File{}}
	defer vols.close()
	files, err := rarFiles(ctx, vols, newRarKeys(a.password))
	if err != nil {
		return entryError(a.name, err)
	}
	var dec rarStream
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		var body io.Reader
		linkData := f.rar4 && f.entry.Kind == Symlink
		if f.entry.Kind == File || linkData {
			packed, err := f.packed(vols)
			if err != nil {
				return entryError(f.entry.Name, err)
			}
			r, d, err := f.contents(packed, dec)
			if err != nil {
				return entryError(f.entry.Name, err)
			}
			dec = d
			body = r
		}
		if linkData {
			target, err := io.ReadAll(io.LimitReader(body, maxLinkBytes+1))
			if err != nil {
				return err
			}
			if len(target) > maxLinkBytes {
				return entryError(f.entry.Name, fmt.Errorf("%w: a link target past %d bytes", ErrUnsupported, maxLinkBytes))
			}
			f.entry.Link = string(target)
			body = nil
		}
		if err := visit(f.entry, body); err != nil {
			return err
		}
		if c, ok := body.(*rarContents); ok && c.solid {
			if _, err := io.Copy(io.Discard, c); err != nil {
				return err
			}
		}
	}
	return nil
}

// packed reads the file's packed data across its volumes.
func (f *rarFile) packed(vols *rarVolumes) (io.Reader, error) {
	readers := make([]io.Reader, len(f.sections))
	for i, s := range f.sections {
		at, err := vols.open(s.vol)
		if err != nil {
			return nil, err
		}
		readers[i] = io.NewSectionReader(at, s.off, s.n)
	}
	return bufio.NewReaderSize(io.MultiReader(readers...), 1<<16), nil
}

// contents reads the file's contents from packed: stored, or decoded
// by dec when the file continues a solid stream, else by a decoder of
// its own, which it returns for the files after it.
func (f *rarFile) contents(packed io.Reader, dec rarStream) (*rarContents, rarStream, error) {
	c := &rarContents{f: f, crc: crc32.NewIEEE()}
	if f.blake2 != nil {
		c.blake2 = newBlake2sp()
	}
	if f.locked {
		return nil, dec, ErrEncrypted
	}
	if f.crypt != nil {
		var err error
		if packed, err = f.crypt.reader(packed); err != nil {
			return nil, dec, err
		}
	}
	if f.oldCrypt != nil {
		packed = f.oldCrypt.reader(packed)
	}
	if f.rar4 && !rar4Coded(f.version) || !f.rar4 && f.version > 1 {
		return nil, dec, fmt.Errorf("%w: RAR compression version %d", ErrUnsupported, f.version)
	}
	if f.method == 0 {
		c.r = io.LimitReader(packed, int64(min(f.size, 1<<62)))
		return c, dec, nil
	}
	if f.dict > Window {
		return nil, dec, fmt.Errorf("%w: a RAR dictionary of %d bytes, past the %d allowed", ErrUnsupported, f.dict, Window)
	}
	switch {
	case f.solid && dec == nil:
		return nil, dec, fmt.Errorf("%w: a solid file with nothing before it", ErrCorrupt)
	case f.solid:
		dec.next(packed, f.size, f.version)
	case f.rar4 && f.version < rar4Version29:
		dec = newRarOldDecoder(packed, f.dict, f.size, f.version)
	case f.rar4:
		dec = newRar29Decoder(packed, f.dict, f.size)
	default:
		dec = newRar5Decoder(packed, f.dict, f.size, f.version)
	}
	c.r, c.solid = dec, true
	return c, dec, nil
}

// rarStream decodes one file after another of a solid stream.
type rarStream interface {
	io.Reader
	next(packed io.Reader, size uint64, version int)
}

// rarContents reads a file's contents, checked against its size and
// CRC32.
type rarContents struct {
	f   *rarFile
	r   io.Reader
	crc interface {
		Write([]byte) (int, error)
		Sum32() uint32
	}
	blake2 *blake2sp
	n      uint64
	solid  bool
	done   bool
}

func (c *rarContents) Read(p []byte) (int, error) {
	if c.done {
		return 0, io.EOF
	}
	if c.n == c.f.size && !c.f.unknown {
		return 0, c.finish()
	}
	n, err := c.r.Read(p)
	c.n += uint64(n) //nolint:gosec // n is non-negative
	_, _ = c.crc.Write(p[:n])
	if c.blake2 != nil {
		_, _ = c.blake2.Write(p[:n])
	}
	switch {
	case err == nil:
		return n, nil
	case errors.Is(err, io.EOF):
		if c.n < c.f.size && !c.f.unknown {
			return n, c.fail(fmt.Errorf("%w: %d of its %d bytes", ErrCorrupt, c.n, c.f.size))
		}
		return n, c.finish()
	}
	return n, c.fail(corrupt(err))
}

// fail is err about the file, ErrPassword for a decrypted one, whose
// wrong password reads as garbage.
func (c *rarContents) fail(err error) error {
	if (c.f.crypt != nil || c.f.oldCrypt != nil) && (errors.Is(err, ErrCorrupt) || errors.Is(err, ErrUnsupported)) {
		err = fmt.Errorf("%w: %w", ErrPassword, err)
	}
	return entryError(c.f.entry.Name, err)
}

// finish checks the contents read whole.
func (c *rarContents) finish() error {
	c.done = true
	sum := c.crc.Sum32()
	if c.f.crypt != nil && c.f.crypt.macKey != nil {
		sum = c.f.crypt.macCRC(sum)
	}
	if c.f.hasCRC && sum != c.f.crc {
		return c.fail(fmt.Errorf("%w: its checksum does not match", ErrCorrupt))
	}
	if c.blake2 != nil {
		digest := c.blake2.Sum()
		got := digest[:]
		if c.f.crypt != nil && c.f.crypt.macKey != nil {
			got = c.f.crypt.macDigest(got)
		}
		if !bytes.Equal(got, c.f.blake2) {
			return c.fail(fmt.Errorf("%w: its BLAKE2sp hash does not match", ErrCorrupt))
		}
	}
	return io.EOF
}

// rarFiles reads the file blocks of every volume, a file split across
// them joined into one.
func rarFiles(ctx context.Context, vols *rarVolumes, keys *rarKeys) ([]*rarFile, error) {
	var c rarCollector
	for vol := 0; ; vol++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if vol >= len(vols.paths) {
			return nil, fmt.Errorf("%w: more volumes than %d", ErrUnsupported, len(vols.paths))
		}
		at, err := vols.open(vol)
		if err != nil {
			return nil, err
		}
		more, err := rarVolume(at, vol, &c, keys)
		if err != nil {
			return nil, err
		}
		if !more {
			if c.open != nil {
				return nil, fmt.Errorf("%w: %s continues past the last volume", ErrCorrupt, c.open.entry.Name)
			}
			return c.files, nil
		}
	}
}

// rarVolume reads the blocks of the volume vol, adding its files, the
// one split into the next volume left open; true when another volume
// follows.
func rarVolume(at io.ReaderAt, vol int, c *rarCollector, keys *rarKeys) (bool, error) {
	var sig [len(rar5Signature)]byte
	if _, err := at.ReadAt(sig[:], 0); err != nil {
		return false, corrupt(fmt.Errorf("a RAR signature: %w", unexpectedEOF(err)))
	}
	switch {
	case string(sig[:len(rar4Signature)]) == rar4Signature:
		return rar4Volume(at, vol, c, keys)
	case string(sig[:]) != rar5Signature:
		return false, fmt.Errorf("%w: no RAR 5 signature", ErrCorrupt)
	}
	off := int64(len(rar5Signature))
	volume := false
	var headers *rarCrypt
	for {
		b, err := readRar5Block(at, off, headers, keys)
		if err != nil {
			return false, err
		}
		dataOff := off + b.headerLen
		off = dataOff + int64(b.dataSize) //nolint:gosec // bounded by readRarBlock
		switch b.typ {
		case rarHeadMain:
			volume = b.mainFlags&rarMainVolume != 0
		case rarHeadEncryption:
			if headers = b.crypt; headers == nil {
				return false, fmt.Errorf("%w: the RAR headers are encrypted", ErrEncrypted)
			}
		case rarHeadEnd:
			return volume && b.endFlags&rarEndMore != 0, nil
		case rarHeadFile:
			section := rarSection{vol: vol, off: dataOff, n: int64(b.dataSize)} //nolint:gosec // bounded by readRarBlock
			if err := c.add(b.file, section, b.flags&rarFlagSplitAfter != 0); err != nil {
				return false, err
			}
		}
	}
}

// rarBlock is a block's header as read.
type rarBlock struct {
	typ, flags          uint64
	headerLen           int64
	dataSize            uint64
	mainFlags, endFlags uint64
	file                rarFile
	crypt               *rarCrypt
}

// readRar5Block reads the block at off, decrypting it with headers
// when the headers are encrypted: an IV, then the header padded to
// whole blocks. A header that does not decrypt is ErrPassword.
func readRar5Block(at io.ReaderAt, off int64, headers *rarCrypt, keys *rarKeys) (rarBlock, error) {
	if headers == nil {
		return readRarBlock(at, off, keys)
	}
	iv := make([]byte, aes.BlockSize)
	first := make([]byte, aes.BlockSize)
	if _, err := at.ReadAt(iv, off); err != nil {
		return rarBlock{}, corrupt(fmt.Errorf("an encrypted RAR header: %w", unexpectedEOF(err)))
	}
	if _, err := at.ReadAt(first, off+aes.BlockSize); err != nil {
		return rarBlock{}, corrupt(fmt.Errorf("an encrypted RAR header: %w", unexpectedEOF(err)))
	}
	c := &rarCrypt{key: headers.key, iv: iv}
	if err := c.decrypt(first); err != nil {
		return rarBlock{}, err
	}
	p := rarParser{b: first[4:]}
	size := p.vint()
	if p.err != nil || size > rarMaxHeader {
		return rarBlock{}, fmt.Errorf("%w: a RAR header that does not decrypt", ErrPassword)
	}
	total := 4 + (len(first) - 4 - len(p.b)) + int(size)
	padded := (total + aes.BlockSize - 1) / aes.BlockSize * aes.BlockSize
	plain := make([]byte, padded)
	if _, err := at.ReadAt(plain, off+aes.BlockSize); err != nil {
		return rarBlock{}, corrupt(fmt.Errorf("an encrypted RAR header: %w", unexpectedEOF(err)))
	}
	if err := c.decrypt(plain); err != nil {
		return rarBlock{}, err
	}
	b, err := readRarBlock(bytes.NewReader(plain[:total]), 0, keys)
	if errors.Is(err, ErrCorrupt) {
		return rarBlock{}, fmt.Errorf("%w: %w", ErrPassword, err)
	}
	b.headerLen = int64(aes.BlockSize + padded)
	return b, err
}

// readRarBlock reads the block at off.
func readRarBlock(at io.ReaderAt, off int64, keys *rarKeys) (rarBlock, error) {
	var head [4 + 3]byte
	n, err := at.ReadAt(head[:], off)
	if n < 5 {
		return rarBlock{}, corrupt(fmt.Errorf("a RAR block: %w", unexpectedEOF(err)))
	}
	p := rarParser{b: head[4:n]}
	size := p.vint()
	sizeLen := n - 4 - len(p.b)
	if p.err != nil || size == 0 || size > rarMaxHeader {
		return rarBlock{}, fmt.Errorf("%w: a RAR header of %d bytes", ErrCorrupt, size)
	}
	buf := make([]byte, sizeLen+int(size))
	if _, err := at.ReadAt(buf, off+4); err != nil {
		return rarBlock{}, corrupt(fmt.Errorf("a RAR header: %w", unexpectedEOF(err)))
	}
	if crc32.ChecksumIEEE(buf) != binary.LittleEndian.Uint32(head[:]) {
		return rarBlock{}, fmt.Errorf("%w: a RAR header's checksum does not match", ErrCorrupt)
	}
	p = rarParser{b: buf[sizeLen:]}
	b := rarBlock{headerLen: int64(4 + len(buf))}
	b.typ, b.flags = p.vint(), p.vint()
	var extraSize uint64
	if b.flags&rarFlagExtra != 0 {
		extraSize = p.vint()
	}
	if b.flags&rarFlagData != 0 {
		b.dataSize = p.vint()
	}
	if p.err != nil || extraSize > uint64(len(p.b)) || b.dataSize > 1<<62 {
		return rarBlock{}, fmt.Errorf("%w: a RAR header's sizes", ErrCorrupt)
	}
	extra := p.b[uint64(len(p.b))-extraSize:]
	switch b.typ {
	case rarHeadMain:
		b.mainFlags = p.vint()
	case rarHeadEnd:
		b.endFlags = p.vint()
	case rarHeadFile:
		b.file, err = parseRarFile(&p, extra, keys)
		if err != nil {
			return rarBlock{}, err
		}
	case rarHeadEncryption:
		b.crypt, err = keys.rar5(&p, false)
		if err != nil && !errors.Is(err, ErrEncrypted) {
			return rarBlock{}, err
		}
	}
	if p.err != nil {
		return rarBlock{}, p.err
	}
	return b, nil
}

// parseRarFile reads a file header's fields and its extra records.
func parseRarFile(p *rarParser, extra []byte, keys *rarKeys) (rarFile, error) {
	flags, size, attr := p.vint(), p.vint(), p.vint()
	f := rarFile{size: size, unknown: flags&rarFileUnknown != 0}
	var mtime uint32
	if flags&rarFileTime != 0 {
		mtime = p.uint32()
	}
	if flags&rarFileCRC != 0 {
		f.crc, f.hasCRC = p.uint32(), true
	}
	comp, host, nameLen := p.vint(), p.vint(), p.vint()
	name := p.bytes(nameLen)
	if p.err != nil {
		return rarFile{}, p.err
	}
	f.version, f.solid, f.method = int(comp&0x3f), comp&0x40 != 0, int(comp>>7&7)
	f.dict = 0x20000 << (comp >> 10 & 0x1f)
	if f.version == 1 {
		f.dict += f.dict / 32 * (comp >> 15 & 0x1f)
	}
	e := Entry{Name: string(name), Kind: File, Size: int64(min(size, 1<<62)), Modified: time.Unix(int64(mtime), 0).UTC()}
	if mtime == 0 {
		e.Modified = time.Time{}
	}
	switch {
	case host == rarHostUnix:
		e.Mode = fs.FileMode(attr) & fs.ModePerm //nolint:gosec // permission bits alone are kept
	case flags&rarFileDir != 0:
		e.Mode = 0o755
	default:
		e.Mode = 0o644
	}
	if flags&rarFileDir != 0 {
		e.Kind, e.Size = Dir, 0
	}
	f.entry = e
	if err := f.extra(extra, keys); err != nil {
		return rarFile{}, err
	}
	return f, nil
}

// extra reads a file's extra records: its encryption, its times, and a
// link it is.
func (f *rarFile) extra(extra []byte, keys *rarKeys) error {
	for len(extra) > 0 {
		p := rarParser{b: extra}
		size := p.vint()
		if p.err != nil || size > uint64(len(p.b)) {
			return fmt.Errorf("%w: a RAR extra record", ErrCorrupt)
		}
		rec := rarParser{b: p.b[:size]}
		extra = p.b[size:]
		switch rec.vint() {
		case rarExtraCrypt:
			c, err := keys.rar5(&rec, true)
			switch {
			case errors.Is(err, ErrEncrypted):
				f.locked = true
			case err != nil:
				return entryError(f.entry.Name, err)
			}
			f.crypt = c
		case rarExtraHash:
			if typ := rec.vint(); typ != rarHashBlake2sp {
				return entryError(f.entry.Name, fmt.Errorf("%w: RAR hash type %d", ErrUnsupported, typ))
			}
			f.blake2 = rec.bytes(blake2sSize)
		case rarExtraTime:
			flags := rec.vint()
			if flags&0x2 == 0 {
				continue
			}
			if flags&0x1 != 0 {
				f.entry.Modified = time.Unix(int64(rec.uint32()), 0).UTC()
			} else {
				ft := rec.uint64()
				f.entry.Modified = time.Unix(int64(ft/1e7)-filetimeEpoch, int64(ft%1e7)*100).UTC() //nolint:gosec // ft/1e7 fits an int64
			}
		case rarExtraRedirect:
			typ := rec.vint()
			rec.skipVint()
			target := string(rec.bytes(rec.vint()))
			switch typ {
			case rarRedirUnixLink:
				f.entry.Kind, f.entry.Link, f.entry.Size = Symlink, target, 0
			case rarRedirHardLink:
				f.entry.Kind, f.entry.Link, f.entry.Size = Hardlink, target, 0
			default:
				return fmt.Errorf("%w: a RAR link of type %d", ErrUnsupported, typ)
			}
		}
		if rec.err != nil {
			return rec.err
		}
	}
	return nil
}

// filetimeEpoch is how many seconds the Windows FILETIME epoch, 1601,
// lies before Unix's.
const filetimeEpoch = 11644473600

// rarParser reads a RAR 5 header, holding the first error it meets.
type rarParser struct {
	b   []byte
	err error
}

func (p *rarParser) fail(what string) {
	if p.err == nil {
		p.err = fmt.Errorf("%w: a RAR header cut short at %s", ErrCorrupt, what)
	}
}

// skipVint passes over a variable-length integer.
func (p *rarParser) skipVint() { p.vint() }

// vint reads a variable-length integer: seven bits a byte, low first,
// the high bit saying another follows.
func (p *rarParser) vint() uint64 {
	var v uint64
	for i := range 10 {
		if len(p.b) == 0 {
			p.fail("a number")
			return 0
		}
		c := p.b[0]
		p.b = p.b[1:]
		v |= uint64(c&0x7f) << (7 * i)
		if c&0x80 == 0 {
			return v
		}
	}
	p.fail("a number")
	return 0
}

func (p *rarParser) bytes(n uint64) []byte {
	if n > uint64(len(p.b)) {
		p.fail(strconv.FormatUint(n, 10) + " bytes")
		return nil
	}
	out := p.b[:n]
	p.b = p.b[n:]
	return out
}

func (p *rarParser) uint32() uint32 {
	b := p.bytes(4)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(b)
}

func (p *rarParser) uint64() uint64 {
	b := p.bytes(8)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint64(b)
}

// rarCollector gathers the files of an archive's volumes in order, open
// the one the volume read last left to continue in the next.
type rarCollector struct {
	files []*rarFile
	open  *rarFile
}

// started reports a collector that has seen a file.
func (c *rarCollector) started() bool { return len(c.files) > 0 || c.open != nil }

// add adds f's packed data at section: to the file left open by the
// volume before, which it continues, or as a file of its own; the file
// stays open when splitAfter says it continues in the next volume.
func (c *rarCollector) add(f rarFile, section rarSection, splitAfter bool) error {
	if c.open != nil {
		if f.entry.Name != c.open.entry.Name {
			return fmt.Errorf("%w: %s continued as %s", ErrCorrupt, c.open.entry.Name, f.entry.Name)
		}
		c.open.sections = append(c.open.sections, section)
		c.open.crc, c.open.hasCRC = f.crc, f.hasCRC
	} else {
		f.sections = []rarSection{section}
		c.files = append(c.files, &f)
		c.open = &f
	}
	if !splitAfter {
		c.open = nil
	}
	return nil
}
