package archive

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
)

// An RPM package: a 96-byte lead, a signature header padded to eight
// bytes and the main header, each a magic, a count of index entries
// and a size of data, then the payload: a cpio archive, compressed with
// the codec its magic says.
const (
	rpmLead         = 96
	rpmHeaderMagic  = "\x8e\xad\xe8\x01"
	rpmHeaderIntro  = 16
	rpmIndexEntry   = 16
	rpmMaxHeader    = 256 << 20
	rpmPayloadMagic = 6
)

func (a *Archive) walkRpm(ctx context.Context, visit func(Entry, io.Reader) error) error {
	br := bufio.NewReader(a.section())
	if _, err := br.Discard(rpmLead); err != nil {
		return entryError(a.name, corrupt(fmt.Errorf("the RPM lead: %w", unexpectedEOF(err))))
	}
	if _, err := readRpmHeader(br, true); err != nil {
		return entryError(a.name, err)
	}
	main, err := readRpmHeader(br, false)
	if err != nil {
		return entryError(a.name, err)
	}
	files, err := rpmFilesOf(main)
	if err != nil {
		return entryError(a.name, err)
	}
	head, err := br.Peek(rpmPayloadMagic)
	if err != nil {
		return entryError(a.name, corrupt(fmt.Errorf("the RPM payload: %w", unexpectedEOF(err))))
	}
	codec := NoCodec
	if k, ok := signature(head, ""); ok && k.Format == Stream {
		codec = k.Codec
	}
	r, err := decoder(codec, br)
	if err != nil {
		return entryError(a.name, err)
	}
	defer func() { _ = r.Close() }()
	return drained(r, a.name, a.walkCpioOf(ctx, r, files, visit))
}

// readRpmHeader reads a header: its index entries and the data they
// point into, padded to eight bytes when it is the signature's.
func readRpmHeader(br *bufio.Reader, padded bool) (rpmHeader, error) {
	var h [rpmHeaderIntro]byte
	if _, err := io.ReadFull(br, h[:]); err != nil {
		return rpmHeader{}, corrupt(fmt.Errorf("an RPM header: %w", unexpectedEOF(err)))
	}
	if !bytes.Equal(h[:4], []byte(rpmHeaderMagic)) {
		return rpmHeader{}, fmt.Errorf("%w: an RPM header of magic %x", ErrCorrupt, h[:4])
	}
	count, size := uint64(binary.BigEndian.Uint32(h[8:])), uint64(binary.BigEndian.Uint32(h[12:]))
	n := count*rpmIndexEntry + size
	if n > rpmMaxHeader {
		return rpmHeader{}, fmt.Errorf("%w: an RPM header of %d bytes", ErrUnsupported, n)
	}
	if padded {
		n += (8 - n%8) % 8
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(br, buf); err != nil {
		return rpmHeader{}, corrupt(fmt.Errorf("an RPM header: %w", unexpectedEOF(err)))
	}
	return rpmHeader{index: buf[:count*rpmIndexEntry], data: buf[count*rpmIndexEntry : count*rpmIndexEntry+size]}, nil
}

// rpmHeader is a header's index entries, each a tag, a type, an
// offset into data and a count, and its data.
type rpmHeader struct {
	index, data []byte
}

// The header tags and types the file list is read from.
const (
	rpmTagFileSizes     = 1028
	rpmTagFileModes     = 1030
	rpmTagFileMtimes    = 1034
	rpmTagDirIndexes    = 1116
	rpmTagBaseNames     = 1117
	rpmTagDirNames      = 1118
	rpmTagLongFileSizes = 5008
	rpmTypeInt16        = 3
	rpmTypeInt32        = 4
	rpmTypeInt64        = 5
	rpmTypeStringArray  = 8
)

// entry is the data of tag, of type typ: count values, false when the
// header has none.
func (h rpmHeader) entry(tag, typ uint32) ([]byte, int, bool, error) {
	for i := 0; i+rpmIndexEntry <= len(h.index); i += rpmIndexEntry {
		e := h.index[i:]
		if binary.BigEndian.Uint32(e) != tag {
			continue
		}
		if binary.BigEndian.Uint32(e[4:]) != typ {
			return nil, 0, false, fmt.Errorf("%w: RPM tag %d of type %d", ErrCorrupt, tag, binary.BigEndian.Uint32(e[4:]))
		}
		off, count := binary.BigEndian.Uint32(e[8:]), binary.BigEndian.Uint32(e[12:])
		if uint64(off) > uint64(len(h.data)) || uint64(count) > uint64(len(h.data)) {
			return nil, 0, false, fmt.Errorf("%w: RPM tag %d past its header", ErrCorrupt, tag)
		}
		return h.data[off:], int(count), true, nil
	}
	return nil, 0, false, nil
}

// ints reads tag's integers of width bytes.
func (h rpmHeader) ints(tag, typ uint32, width int) ([]uint64, error) {
	data, n, ok, err := h.entry(tag, typ)
	if err != nil || !ok {
		return nil, err
	}
	if n*width > len(data) {
		return nil, fmt.Errorf("%w: RPM tag %d past its header", ErrCorrupt, tag)
	}
	out := make([]uint64, n)
	for i := range out {
		switch width {
		case 2:
			out[i] = uint64(binary.BigEndian.Uint16(data[2*i:]))
		case 4:
			out[i] = uint64(binary.BigEndian.Uint32(data[4*i:]))
		default:
			out[i] = binary.BigEndian.Uint64(data[8*i:])
		}
	}
	return out, nil
}

// strings reads tag's string array.
func (h rpmHeader) strings(tag uint32) ([]string, error) {
	data, n, ok, err := h.entry(tag, rpmTypeStringArray)
	if err != nil || !ok {
		return nil, err
	}
	out := make([]string, n)
	for i := range out {
		end := bytes.IndexByte(data, 0)
		if end < 0 {
			return nil, fmt.Errorf("%w: RPM tag %d past its header", ErrCorrupt, tag)
		}
		out[i], data = string(data[:end]), data[end+1:]
	}
	return out, nil
}

// rpmFiles is the package's file list: each file's name, below ".",
// mode, modification time and size.
type rpmFiles struct {
	names  []string
	modes  []uint64
	mtimes []uint64
	sizes  []uint64
}

// rpmFilesOf reads the file list of the main header h.
func rpmFilesOf(h rpmHeader) (*rpmFiles, error) {
	base, err := h.strings(rpmTagBaseNames)
	if err != nil {
		return nil, err
	}
	dirs, err := h.strings(rpmTagDirNames)
	if err != nil {
		return nil, err
	}
	index, err := h.ints(rpmTagDirIndexes, rpmTypeInt32, 4)
	if err != nil {
		return nil, err
	}
	f := &rpmFiles{names: make([]string, len(base))}
	if f.modes, err = h.ints(rpmTagFileModes, rpmTypeInt16, 2); err != nil {
		return nil, err
	}
	if f.mtimes, err = h.ints(rpmTagFileMtimes, rpmTypeInt32, 4); err != nil {
		return nil, err
	}
	if f.sizes, err = h.ints(rpmTagLongFileSizes, rpmTypeInt64, 8); err != nil {
		return nil, err
	}
	if f.sizes == nil {
		if f.sizes, err = h.ints(rpmTagFileSizes, rpmTypeInt32, 4); err != nil {
			return nil, err
		}
	}
	if len(index) != len(base) || len(f.modes) != len(base) || len(f.mtimes) != len(base) || len(f.sizes) != len(base) {
		return nil, fmt.Errorf("%w: an RPM file list of %d names, %d folders, %d modes, %d times and %d sizes", ErrCorrupt, len(base), len(index), len(f.modes), len(f.mtimes), len(f.sizes))
	}
	for i, b := range base {
		if index[i] >= uint64(len(dirs)) {
			return nil, fmt.Errorf("%w: an RPM file in folder %d of %d", ErrCorrupt, index[i], len(dirs))
		}
		f.names[i] = "." + dirs[index[i]] + b
	}
	return f, nil
}
