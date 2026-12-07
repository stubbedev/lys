package archive

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"time"
)

// The cpio formats: SVR4's newc and crc in hex, the portable odc in
// octal, and the old binary in either byte order; each entry a header,
// its name and its data, newc's and crc's padded to four bytes and the
// binary's to two, until the entry named TRAILER!!!.
const (
	cpioTrailer      = "TRAILER!!!"
	cpioNewcSize     = 110
	cpioOdcSize      = 76
	cpioBinSize      = 26
	cpioStripped     = "07070X"
	cpioStrippedSize = 14
	cpioMaxName      = 4096
	unixTypeMask     = 0o170000
	unixRegular      = 0o100000
	unixDirectory    = 0o040000
	unixSymlink      = 0o120000
)

// cpioHeader is what a cpio entry's header says, whatever its format.
type cpioHeader struct {
	ino, mode, nlink uint64
	mtime            int64
	size, namesize   uint64
	check            uint32
	// pad is what the header and name, and the data, are padded to.
	pad int
	crc bool
}

func (a *Archive) walkCpio(ctx context.Context, r io.Reader, visit func(Entry, io.Reader) error) error {
	return a.walkCpioOf(ctx, r, nil, visit)
}

// walkCpioOf walks a cpio archive, whose stripped entries, as RPM
// writes them, files describes.
func (a *Archive) walkCpioOf(ctx context.Context, r io.Reader, files *rpmFiles, visit func(Entry, io.Reader) error) error {
	br := bufio.NewReader(r)
	last := a.name
	links := map[uint64][]Entry{}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, name, err := readCpioHeader(br, files)
		if err != nil {
			return entryError(last, err)
		}
		if name == cpioTrailer {
			return emptyLinks(links, visit)
		}
		last = name
		e := Entry{Name: name, Size: int64(h.size), Mode: fs.FileMode(h.mode) & fs.ModePerm, Modified: time.Unix(h.mtime, 0).UTC()}          //nolint:gosec // bounded by the header's field widths
		data := &cpioData{r: io.LimitReader(br, int64(h.size)), name: name, crc: h.crc && h.mode&unixTypeMask == unixRegular, want: h.check} //nolint:gosec // bounded by the header's field widths
		var body io.Reader
		linked := h.pad == 4 && h.nlink > 1
		switch h.mode & unixTypeMask {
		case unixRegular:
			e.Kind, body = File, data
		case unixDirectory:
			e.Kind, e.Size = Dir, 0
		case unixSymlink:
			target, err := io.ReadAll(io.LimitReader(data, maxLinkBytes+1))
			if err != nil {
				return err
			}
			if len(target) > maxLinkBytes {
				return entryError(name, fmt.Errorf("%w: a link target past %d bytes", ErrUnsupported, maxLinkBytes))
			}
			e.Kind, e.Size, e.Link = Symlink, 0, string(target)
		}
		switch {
		case e.Kind == File && linked && h.size == 0:
			links[h.ino] = append(links[h.ino], e)
		case e.Kind != 0:
			if err := visit(e, body); err != nil {
				return err
			}
		}
		if e.Kind == File && linked && h.size > 0 {
			if err := visitLinks(links[h.ino], name, visit); err != nil {
				return err
			}
			delete(links, h.ino)
		}
		if _, err := io.Copy(io.Discard, data); err != nil {
			return err
		}
		if err := data.check(); err != nil {
			return err
		}
		if err := skipPad(br, h.size, h.pad); err != nil {
			return entryError(name, err)
		}
	}
}

// visitLinks visits each of links as a hard link to target.
func visitLinks(links []Entry, target string, visit func(Entry, io.Reader) error) error {
	for _, l := range links {
		l.Kind, l.Link, l.Size = Hardlink, target, 0
		if err := visit(l, nil); err != nil {
			return err
		}
	}
	return nil
}

// emptyLinks visits the names of the empty files no entry with data
// ended: each group's first as the file, the others linked to it.
func emptyLinks(links map[uint64][]Entry, visit func(Entry, io.Reader) error) error {
	inos := make([]uint64, 0, len(links))
	for ino := range links {
		inos = append(inos, ino)
	}
	slices.Sort(inos)
	for _, ino := range inos {
		group := links[ino]
		if err := visit(group[0], eofReader{}); err != nil {
			return err
		}
		if err := visitLinks(group[1:], group[0].Name, visit); err != nil {
			return err
		}
	}
	return nil
}

// readCpioHeader reads an entry's header and name in whichever format
// its magic says; a stripped one's are what files says of the file it
// numbers.
func readCpioHeader(br *bufio.Reader, files *rpmFiles) (cpioHeader, string, error) {
	magic, err := br.Peek(6)
	if err != nil {
		return cpioHeader{}, "", corrupt(fmt.Errorf("a cpio header: %w", unexpectedEOF(err)))
	}
	var h cpioHeader
	switch {
	case string(magic) == cpioStripped && files != nil:
		return readStripped(br, files)
	case string(magic) == "070701", string(magic) == "070702":
		h, err = readNewc(br)
	case string(magic) == "070707":
		h, err = readOdc(br)
	case binary.LittleEndian.Uint16(magic) == 0o70707 || binary.BigEndian.Uint16(magic) == 0o70707:
		h, err = readBinCpio(br)
	default:
		return cpioHeader{}, "", fmt.Errorf("%w: a cpio header of magic %q", ErrCorrupt, magic)
	}
	if err != nil {
		return cpioHeader{}, "", err
	}
	name, err := readCpioName(br, h)
	return h, name, err
}

// readStripped reads a stripped entry's header: its magic and the
// number of the file it holds in the package's header, padded to four
// bytes.
func readStripped(br *bufio.Reader, files *rpmFiles) (cpioHeader, string, error) {
	var b [cpioStrippedSize + 2]byte
	if _, err := io.ReadFull(br, b[:]); err != nil {
		return cpioHeader{}, "", corrupt(fmt.Errorf("a cpio header: %w", unexpectedEOF(err)))
	}
	i, err := strconv.ParseUint(string(b[6:cpioStrippedSize]), 16, 32)
	if err != nil || i >= uint64(len(files.names)) {
		return cpioHeader{}, "", fmt.Errorf("%w: a stripped cpio entry of file %q", ErrCorrupt, b[6:cpioStrippedSize])
	}
	return cpioHeader{mode: files.modes[i], nlink: 1, mtime: int64(files.mtimes[i]), size: files.sizes[i], pad: 4}, files.names[i], nil //nolint:gosec // a 32-bit time
}

func readNewc(br *bufio.Reader) (cpioHeader, error) {
	var b [cpioNewcSize]byte
	if _, err := io.ReadFull(br, b[:]); err != nil {
		return cpioHeader{}, corrupt(fmt.Errorf("a cpio header: %w", unexpectedEOF(err)))
	}
	var f [13]uint64
	for i := range f {
		v, err := strconv.ParseUint(string(b[6+8*i:14+8*i]), 16, 32)
		if err != nil {
			return cpioHeader{}, fmt.Errorf("%w: a cpio header field %q", ErrCorrupt, b[6+8*i:14+8*i])
		}
		f[i] = v
	}
	return cpioHeader{ino: f[0], mode: f[1], nlink: f[4], mtime: int64(f[5]), size: f[6], namesize: f[11], check: uint32(f[12]), pad: 4, crc: string(b[:6]) == "070702"}, nil //nolint:gosec // 32-bit fields
}

func readOdc(br *bufio.Reader) (cpioHeader, error) {
	var b [cpioOdcSize]byte
	if _, err := io.ReadFull(br, b[:]); err != nil {
		return cpioHeader{}, corrupt(fmt.Errorf("a cpio header: %w", unexpectedEOF(err)))
	}
	field := func(at, n int) (uint64, error) {
		v, err := strconv.ParseUint(string(b[at:at+n]), 8, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: a cpio header field %q", ErrCorrupt, b[at:at+n])
		}
		return v, nil
	}
	var h cpioHeader
	var err error
	var mtime uint64
	for _, f := range []struct {
		at, n int
		v     *uint64
	}{{12, 6, &h.ino}, {18, 6, &h.mode}, {36, 6, &h.nlink}, {48, 11, &mtime}, {59, 6, &h.namesize}, {65, 11, &h.size}} {
		if *f.v, err = field(f.at, f.n); err != nil {
			return cpioHeader{}, err
		}
	}
	h.mtime, h.pad = int64(mtime), 1
	return h, nil
}

func readBinCpio(br *bufio.Reader) (cpioHeader, error) {
	var b [cpioBinSize]byte
	if _, err := io.ReadFull(br, b[:]); err != nil {
		return cpioHeader{}, corrupt(fmt.Errorf("a cpio header: %w", unexpectedEOF(err)))
	}
	var order binary.ByteOrder = binary.LittleEndian
	if binary.LittleEndian.Uint16(b[:]) != 0o70707 {
		order = binary.BigEndian
	}
	word := func(at int) uint64 { return uint64(order.Uint16(b[at:])) }
	long := func(at int) uint64 { return word(at)<<16 | word(at+2) }
	return cpioHeader{ino: word(4), mode: word(6), nlink: word(12), mtime: int64(long(16)), namesize: word(20), size: long(22), pad: 2}, nil //nolint:gosec // 32 bits
}

// readCpioName reads the entry's name and the padding after it.
func readCpioName(br *bufio.Reader, h cpioHeader) (string, error) {
	if h.namesize == 0 || h.namesize > cpioMaxName {
		return "", fmt.Errorf("%w: a cpio name of %d bytes", ErrCorrupt, h.namesize)
	}
	name := make([]byte, h.namesize)
	if _, err := io.ReadFull(br, name); err != nil {
		return "", corrupt(fmt.Errorf("a cpio name: %w", unexpectedEOF(err)))
	}
	headerSize := map[int]uint64{4: cpioNewcSize, 1: cpioOdcSize, 2: cpioBinSize}[h.pad]
	if err := skipPad(br, headerSize+h.namesize, h.pad); err != nil {
		return "", err
	}
	if name[len(name)-1] != 0 {
		return "", fmt.Errorf("%w: a cpio name without its end", ErrCorrupt)
	}
	return string(name[:len(name)-1]), nil
}

// skipPad skips what pads n bytes to a multiple of pad.
func skipPad(br *bufio.Reader, n uint64, pad int) error {
	if pad <= 1 {
		return nil
	}
	if extra := int(n % uint64(pad)); extra != 0 { //nolint:gosec // pad is small
		if _, err := br.Discard(pad - extra); err != nil {
			return corrupt(fmt.Errorf("cpio padding: %w", unexpectedEOF(err)))
		}
	}
	return nil
}

// cpioData reads an entry's data, failing when it is cut short or, in
// the crc format, when its bytes do not sum to its checksum.
type cpioData struct {
	r    io.Reader
	name string
	crc  bool
	want uint32
	sum  uint32
	n    int64
}

func (d *cpioData) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	d.n += int64(n)
	if d.crc {
		for _, b := range p[:n] {
			d.sum += uint32(b)
		}
	}
	if errors.Is(err, io.EOF) {
		if lr, ok := d.r.(*io.LimitedReader); ok && lr.N > 0 {
			return n, entryError(d.name, fmt.Errorf("%w: cut short", ErrCorrupt))
		}
		if cerr := d.check(); cerr != nil {
			return n, cerr
		}
	}
	return n, err
}

// check is the checksum's failure once the data is read, nil before.
func (d *cpioData) check() error {
	if lr, ok := d.r.(*io.LimitedReader); ok && lr.N > 0 {
		return entryError(d.name, fmt.Errorf("%w: cut short", ErrCorrupt))
	}
	if d.crc && d.sum != d.want {
		return entryError(d.name, fmt.Errorf("%w: its checksum does not match", ErrCorrupt))
	}
	return nil
}
