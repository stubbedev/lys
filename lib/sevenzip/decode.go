package sevenzip

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"slices"

	"github.com/ulikunitz/xz/lzma"
)

// The coders lys decodes, and AES, which marks encrypted contents.
const (
	methodCopy  = "\x00"
	methodDelta = "\x03"
	methodLZMA  = "\x03\x01\x01"
	methodBCJ   = "\x03\x03\x01\x03"
	methodBCJ2  = "\x03\x03\x01\x1b"
	methodPPC   = "\x03\x03\x02\x05"
	methodIA64  = "\x03\x03\x04\x01"
	methodARM   = "\x03\x03\x05\x01"
	methodARMT  = "\x03\x03\x07\x01"
	methodSPARC = "\x03\x03\x08\x05"
	methodARM64 = "\x0a"
	methodRISCV = "\x0b"
	methodLZMA2 = "\x21"
	methodPPMd  = "\x03\x04\x01"
	methodAES   = "\x06\xf1\x07\x01"
)

// readBuffer is how much of a packed stream is read at once.
const readBuffer = 1 << 16

// Walk calls visit with each entry in the order the header lists them,
// and a reader of a file's contents, which visit may leave unread; nil
// for an entry without contents. A file's contents fail to read with
// ErrMalformed when they do not decompress or fail their checksum, and
// with ErrEncrypted or ErrUnsupported when their folder is encrypted or
// compressed with a method lys does not decode. A folder no file of
// which is read is never decompressed. Walk stops at the first error
// visit returns, and returns it.
func (a *Archive) Walk(visit func(Entry, io.Reader) error) error {
	var cur *cursor
	substream := 0
	var folderOf, offsetOf []uint64
	for fi, f := range a.main.folders {
		var off uint64
		for range f.streams {
			folderOf = append(folderOf, uint64(fi))
			offsetOf = append(offsetOf, off)
			if substream < len(a.main.sizes) {
				off += a.main.sizes[substream]
			}
			substream++
		}
	}
	for i, e := range a.entries {
		s := a.stream[i]
		if s < 0 {
			if err := visit(e, nil); err != nil {
				return err
			}
			continue
		}
		if s >= len(folderOf) {
			return fmt.Errorf("%w: %s in stream %d of %d", ErrMalformed, e.Name, s, len(folderOf))
		}
		fi := int(folderOf[s]) //nolint:gosec // an index of a.main.folders
		if cur == nil || cur.folder != fi {
			cur = &cursor{a: a, folder: fi}
		}
		var d digest
		if s < len(a.main.digests) {
			d = a.main.digests[s]
		}
		body := &contents{cur: cur, name: e.Name, start: offsetOf[s], size: a.main.sizes[s], want: d, crc: crc32.NewIEEE()}
		if err := visit(e, body); err != nil {
			return err
		}
	}
	return nil
}

// cursor is how far a folder was decompressed, which its files are read
// from in order.
type cursor struct {
	a      *Archive
	folder int
	rd     io.Reader
	pos    uint64
	err    error
}

// seek moves the cursor to off in its folder, decompressing it from its
// start the first time.
func (c *cursor) seek(off uint64) error {
	if c.err != nil {
		return c.err
	}
	if c.rd == nil {
		rd, err := folderReader(c.a.r, c.a.size, c.a.main, c.folder, c.a.password)
		if err != nil {
			return c.fail(err)
		}
		c.rd = rd
	}
	if off < c.pos {
		return c.fail(fmt.Errorf("%w: a file at %d of a folder read to %d", ErrMalformed, off, c.pos))
	}
	if n, err := io.CopyN(io.Discard, c.rd, int64(off-c.pos)); err != nil { //nolint:gosec // within the folder's size
		c.pos += uint64(n) //nolint:gosec // n is non-negative
		return c.fail(malformed(err))
	}
	c.pos = off
	return nil
}

// fail keeps err as the cursor's error, as ErrPassword when the
// folder was decrypted.
func (c *cursor) fail(err error) error {
	c.err = passwordError(err, c.a.password != "" && c.a.main.folders[c.folder].encrypted())
	return c.err
}

// contents reads one file of a folder, checked against its checksum.
type contents struct {
	cur         *cursor
	name        string
	start, size uint64
	read        uint64
	started     bool
	want        digest
	crc         hash.Hash32
}

func (c *contents) Read(p []byte) (int, error) {
	if !c.started {
		if err := c.cur.seek(c.start); err != nil {
			return 0, err
		}
		c.started = true
	}
	if c.read == c.size {
		return 0, io.EOF
	}
	if c.cur.pos != c.start+c.read {
		return 0, fmt.Errorf("%w: %s read out of order", ErrMalformed, c.name)
	}
	n, err := c.cur.rd.Read(p[:min(uint64(len(p)), c.size-c.read)])
	c.read += uint64(n)    //nolint:gosec // n is non-negative
	c.cur.pos += uint64(n) //nolint:gosec // n is non-negative
	_, _ = c.crc.Write(p[:n])
	switch {
	case c.read == c.size && c.want.defined && c.crc.Sum32() != c.want.crc:
		return n, c.cur.fail(fmt.Errorf("%w: the checksum of %s does not match", ErrMalformed, c.name))
	case c.read == c.size:
		return n, io.EOF
	case errors.Is(err, io.EOF):
		return n, c.cur.fail(fmt.Errorf("%w: %s ends after %d of its %d bytes", ErrMalformed, c.name, c.read, c.size))
	case err != nil:
		return n, c.cur.fail(malformed(err))
	}
	return n, nil
}

// malformed is err from decompressing, as ErrMalformed unless it is
// one of this package's errors.
func malformed(err error) error {
	if errors.Is(err, ErrMalformed) || errors.Is(err, ErrEncrypted) || errors.Is(err, ErrPassword) || errors.Is(err, ErrUnsupported) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrMalformed, err)
}

// folderReader decompresses folder fi of s, whose packed streams lie in
// r, size bytes long: the main output of its graph of coders.
func folderReader(r io.ReaderAt, size int64, s streams, fi int, password string) (io.Reader, error) {
	f := s.folders[fi]
	first := 0
	for _, prev := range s.folders[:fi] {
		first += len(prev.packed)
	}
	if first+len(f.packed) > len(s.packSizes) {
		return nil, fmt.Errorf("%w: folder %d past the %d packed streams", ErrMalformed, fi, len(s.packSizes))
	}
	offsets := make([]uint64, len(f.packed))
	off := s.packPos
	for i := range first {
		off += s.packSizes[i]
	}
	for i := range offsets {
		offsets[i] = off
		off += s.packSizes[first+i]
	}
	g := graph{r: r, size: size, f: f, offsets: offsets, sizes: s.packSizes[first : first+len(f.packed)], password: password}
	return g.output(f.main, 0)
}

// graph is a folder's coders being wired up.
type graph struct {
	password string
	r        io.ReaderAt
	size     int64
	f        folder
	offsets  []uint64
	sizes    []uint64
}

// output is a reader of the folder's output o, depth coders deep.
func (g graph) output(o, depth int) (io.Reader, error) {
	if depth > len(g.f.coders) {
		return nil, fmt.Errorf("%w: a folder whose coders feed each other", ErrMalformed)
	}
	firstIn, firstOut := 0, 0
	for _, c := range g.f.coders {
		if o < firstOut+c.out {
			if c.out != 1 {
				return nil, fmt.Errorf("%w: a coder of %d outputs", ErrUnsupported, c.out)
			}
			inputs := make([]io.Reader, c.in)
			for j := range inputs {
				in, err := g.input(firstIn+j, depth)
				if err != nil {
					return nil, err
				}
				inputs[j] = in
			}
			return decoder(c, inputs, g.f.outSizes[o], g.password)
		}
		firstIn, firstOut = firstIn+c.in, firstOut+c.out
	}
	return nil, fmt.Errorf("%w: output %d past the folder's coders", ErrMalformed, o)
}

// input is a reader of the folder's input in: a packed stream, or the
// output bound to it.
func (g graph) input(in, depth int) (io.Reader, error) {
	if k := slices.Index(g.f.packed, in); k >= 0 {
		section, err := sectionOf(g.size, g.offsets[k], g.sizes[k])
		if err != nil {
			return nil, err
		}
		return bufio.NewReaderSize(io.NewSectionReader(g.r, section, int64(g.sizes[k])), readBuffer), nil //nolint:gosec // bounded by the archive's size
	}
	for _, b := range g.f.binds {
		if b.in == in {
			return g.output(b.out, depth+1)
		}
	}
	return nil, fmt.Errorf("%w: input %d of the folder fed by nothing", ErrMalformed, in)
}

// sectionOf is where the n packed bytes at off past the start header
// lie in an archive size bytes long.
func sectionOf(size int64, off, n uint64) (int64, error) {
	if size < startHeaderSize || off > uint64(size-startHeaderSize) || n > uint64(size-startHeaderSize)-off {
		return 0, fmt.Errorf("%w: %d packed bytes at %d past the archive's %d", ErrMalformed, n, off, size)
	}
	return startHeaderSize + int64(off), nil //nolint:gosec // bounded by size above
}

// decoder reads the n bytes c decodes from its inputs.
func decoder(c coder, inputs []io.Reader, n uint64, password string) (io.Reader, error) {
	if string(c.method) == methodBCJ2 {
		if len(inputs) != 4 {
			return nil, fmt.Errorf("%w: BCJ2 of %d inputs", ErrMalformed, len(inputs))
		}
		return newBCJ2(inputs, n), nil
	}
	if len(inputs) != 1 {
		return nil, fmt.Errorf("%w: method %x of %d inputs", ErrMalformed, c.method, len(inputs))
	}
	src := inputs[0]
	switch string(c.method) {
	case methodCopy:
		return io.LimitReader(src, int64(min(n, 1<<63-1))), nil
	case methodLZMA:
		if len(c.props) != 5 {
			return nil, fmt.Errorf("%w: LZMA properties of %d bytes", ErrMalformed, len(c.props))
		}
		head := binary.LittleEndian.AppendUint64(bytes.Clone(c.props), n)
		lr, err := lzma.NewReader(io.MultiReader(bytes.NewReader(head), src))
		if err != nil {
			return nil, fmt.Errorf("%w: an LZMA stream: %w", ErrMalformed, err)
		}
		return lr, nil
	case methodLZMA2:
		if len(c.props) != 1 {
			return nil, fmt.Errorf("%w: LZMA2 properties of %d bytes", ErrMalformed, len(c.props))
		}
		dict, err := lzma.DecodeDictCap(c.props[0])
		if err != nil {
			return nil, fmt.Errorf("%w: an LZMA2 dictionary: %w", ErrMalformed, err)
		}
		lr, err := lzma.Reader2Config{DictCap: int(max(min(dict, int64(min(n, 1<<62))), lzma.MinDictCap))}.NewReader2(src)
		if err != nil {
			return nil, fmt.Errorf("%w: an LZMA2 stream: %w", ErrMalformed, err)
		}
		return lr, nil
	case methodBCJ:
		return newBCJ(src), nil
	case methodPPC, methodIA64, methodARM, methodARMT, methodSPARC, methodARM64, methodRISCV:
		var start uint32
		switch len(c.props) {
		case 0:
		case 4:
			start = binary.LittleEndian.Uint32(c.props)
		default:
			return nil, fmt.Errorf("%w: branch filter properties of %d bytes", ErrMalformed, len(c.props))
		}
		return newBranch(src, start, branchCodes[string(c.method)]), nil
	case methodDelta:
		if len(c.props) != 1 {
			return nil, fmt.Errorf("%w: Delta properties of %d bytes", ErrMalformed, len(c.props))
		}
		return newDelta(src, int(c.props[0])+1), nil
	case methodPPMd:
		return newPPMd(c.props, src, n)
	case methodAES:
		if password == "" {
			return nil, ErrEncrypted
		}
		return newAES(c.props, src, password, n)
	}
	return nil, fmt.Errorf("%w: method %x", ErrUnsupported, c.method)
}

// branchCodes are the branch filters by method.
var branchCodes = map[string]func([]byte, uint32) int{
	methodPPC: ppc, methodIA64: ia64, methodARM: arm, methodARMT: armThumb, methodSPARC: sparc, methodARM64: arm64, methodRISCV: riscv,
}
