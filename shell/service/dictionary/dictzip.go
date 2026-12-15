package dictionary

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// The gzip header's fields (RFC 1952 §2.3) dictzip extends.
const (
	gzipID1      = 0x1f
	gzipID2      = 0x8b
	gzipDeflate  = 8
	gzipFixedLen = 10
	gzipTrailer  = 8
	flagHCRC     = 0x02
	flagExtra    = 0x04
	flagName     = 0x08
	flagComment  = 0x10
)

// The dictzip random access subfield: SI1 'R', SI2 'A', version 1.
const (
	raSI1     = 'R'
	raSI2     = 'A'
	raVersion = 1
)

// maxGzipString bounds a gzip header's file name or comment.
const maxGzipString = 64 << 10

// dictzip is a dictzip file's random access table: each chunk inflates
// on its own from its offset to chunkLen bytes, the last to what is
// left of total.
type dictzip struct {
	chunkLen uint64
	offsets  []int64
	sizes    []uint16
	total    uint64
}

// readDictzip reads the gzip header and random access table of f, size
// bytes long. A gzip file without the table is not dictzip.
func readDictzip(f io.ReaderAt, size int64) (*dictzip, error) {
	r := &headerReader{r: io.NewSectionReader(f, 0, size)}
	fixed := r.next(gzipFixedLen)
	if r.err != nil {
		return nil, fmt.Errorf("a gzip header: %w", r.err)
	}
	if fixed[0] != gzipID1 || fixed[1] != gzipID2 || fixed[2] != gzipDeflate {
		return nil, errors.New("not dictzip: not a deflated gzip file")
	}
	flags := fixed[3]
	if flags&flagExtra == 0 {
		return nil, errors.New("not dictzip: the gzip header has no extra field")
	}
	z, err := readRA(r)
	if err != nil {
		return nil, err
	}
	for _, flag := range []byte{flagName, flagComment} {
		if flags&flag != 0 {
			r.skipString()
		}
	}
	if flags&flagHCRC != 0 {
		r.next(2)
	}
	if r.err != nil {
		return nil, fmt.Errorf("the gzip header: %w", r.err)
	}
	offset := r.at
	z.offsets = make([]int64, len(z.sizes))
	for i, n := range z.sizes {
		z.offsets[i] = offset
		offset += int64(n)
	}
	if offset > size-gzipTrailer {
		return nil, fmt.Errorf("the chunks end at %d, past the %d bytes before the trailer", offset, size-gzipTrailer)
	}
	var trailer [gzipTrailer]byte
	if _, err := f.ReadAt(trailer[:], size-gzipTrailer); err != nil {
		return nil, fmt.Errorf("the gzip trailer: %w", err)
	}
	if z.total, err = z.totalFrom(binary.LittleEndian.Uint32(trailer[4:])); err != nil {
		return nil, err
	}
	return z, nil
}

// readRA reads the extra field, finding the RA subfield among the
// others.
func readRA(r *headerReader) (*dictzip, error) {
	xlen := r.le16()
	extra := r.next(int(xlen))
	if r.err != nil {
		return nil, fmt.Errorf("the gzip extra field: %w", r.err)
	}
	for len(extra) >= 4 {
		si1, si2, n := extra[0], extra[1], int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if n > len(extra) {
			return nil, fmt.Errorf("a gzip extra subfield of %d bytes overruns the field", n)
		}
		if si1 == raSI1 && si2 == raSI2 {
			return parseRA(extra[:n])
		}
		extra = extra[n:]
	}
	return nil, errors.New("not dictzip: the gzip header has no RA subfield")
}

func parseRA(b []byte) (*dictzip, error) {
	if len(b) < 6 {
		return nil, fmt.Errorf("a dictzip RA subfield of %d bytes, want at least 6", len(b))
	}
	if v := binary.LittleEndian.Uint16(b); v != raVersion {
		return nil, fmt.Errorf("dictzip version %d, want %d", v, raVersion)
	}
	chunkLen, count := binary.LittleEndian.Uint16(b[2:]), int(binary.LittleEndian.Uint16(b[4:]))
	if chunkLen == 0 || count == 0 {
		return nil, fmt.Errorf("dictzip chunks of %d bytes, %d of them", chunkLen, count)
	}
	if len(b) != 6+2*count {
		return nil, fmt.Errorf("a dictzip RA subfield of %d bytes for %d chunks, want %d", len(b), count, 6+2*count)
	}
	z := &dictzip{chunkLen: uint64(chunkLen), sizes: make([]uint16, count)}
	for i := range z.sizes {
		z.sizes[i] = binary.LittleEndian.Uint16(b[6+2*i:])
	}
	return z, nil
}

// totalFrom is the uncompressed length isize, the trailer's length
// modulo 2³², stands for given the chunks: past all but the last, at
// most all of them.
func (z *dictzip) totalFrom(isize uint32) (uint64, error) {
	n := uint64(len(z.sizes))
	lo, hi := (n-1)*z.chunkLen+1, n*z.chunkLen
	total := lo + uint64(isize-uint32(lo)) //nolint:gosec // modulo 2³² is what the trailer holds
	if total > hi {
		return 0, fmt.Errorf("the gzip trailer's length %d does not fit %d chunks of %d bytes", isize, n, z.chunkLen)
	}
	return total, nil
}

// read is size bytes from offset of the uncompressed data, inflating
// only the chunks they lie in.
func (z *dictzip) read(f io.ReaderAt, offset uint64, size uint32) ([]byte, error) {
	out := make([]byte, 0, size)
	end := offset + uint64(size)
	for at := offset; at < end; {
		chunk := at / z.chunkLen
		start := chunk * z.chunkLen
		need := min(end, start+z.chunkLen) - start
		plain, err := z.inflate(f, chunk, need)
		if err != nil {
			return nil, err
		}
		from := at - start
		out = append(out, plain[from:need]...)
		at = start + need
	}
	return out, nil
}

// inflate is the first need bytes of chunk i.
func (z *dictzip) inflate(f io.ReaderAt, i, need uint64) ([]byte, error) {
	if i >= uint64(len(z.sizes)) {
		return nil, fmt.Errorf("dictzip chunk %d of %d", i, len(z.sizes))
	}
	packed := make([]byte, z.sizes[i])
	if _, err := f.ReadAt(packed, z.offsets[i]); err != nil {
		return nil, fmt.Errorf("read dictzip chunk %d: %w", i, err)
	}
	r := flate.NewReader(bytes.NewReader(packed))
	defer func() { _ = r.Close() }()
	plain := make([]byte, need)
	if _, err := io.ReadFull(r, plain); err != nil {
		return nil, fmt.Errorf("inflate dictzip chunk %d: %w", i, err)
	}
	return plain, nil
}

// headerReader reads a gzip header field by field, its first error
// kept.
type headerReader struct {
	r   *io.SectionReader
	at  int64
	err error
}

func (h *headerReader) next(n int) []byte {
	if h.err != nil {
		return nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(h.r, b); err != nil {
		h.err = err
		return nil
	}
	h.at += int64(n)
	return b
}

func (h *headerReader) le16() uint16 {
	b := h.next(2)
	if b == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(b)
}

// skipString skips a zero-terminated header string.
func (h *headerReader) skipString() {
	for n := 0; h.err == nil; n++ {
		if n == maxGzipString {
			h.err = fmt.Errorf("a gzip header string longer than %d bytes", maxGzipString)
			return
		}
		if b := h.next(1); b != nil && b[0] == 0 {
			return
		}
	}
}
