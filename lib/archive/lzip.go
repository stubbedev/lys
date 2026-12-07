package archive

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"

	"github.com/ulikunitz/xz/lzma"
)

// An lzip member: "LZIP", version 1, the coded dictionary size, an
// LZMA stream of fixed properties ending in its marker, and a trailer
// of the data's CRC32, its size and the member's size.
const (
	lzipMagic   = "LZIP"
	lzipHeader  = 6
	lzipTrailer = 20
	lzipProps   = 0x5d
)

// lzipReader reads the members of an lzip file one after another.
type lzipReader struct {
	in     *bufio.Reader
	member io.Reader
	crc    hash.Hash32
	read   uint64
	err    error
}

func newLzipReader(r io.Reader) (io.ReadCloser, error) {
	z := &lzipReader{in: bufio.NewReader(r), crc: crc32.NewIEEE()}
	if err := z.next(); err != nil {
		return nil, err
	}
	return z, nil
}

// next starts the member the input is at.
func (z *lzipReader) next() error {
	var h [lzipHeader]byte
	if _, err := io.ReadFull(z.in, h[:]); err != nil {
		return corrupt(fmt.Errorf("an lzip header: %w", err))
	}
	if string(h[:4]) != lzipMagic || h[4] != 1 {
		return fmt.Errorf("%w: an lzip member of version %d", ErrCorrupt, h[4])
	}
	base := uint32(1) << (h[5] & 0x1f)
	dict := base - base/16*uint32(h[5]>>5)
	if base < 1<<12 || dict > Window {
		return fmt.Errorf("%w: an lzip dictionary of %d bytes", ErrUnsupported, dict)
	}
	classic := binary.LittleEndian.AppendUint64(binary.LittleEndian.AppendUint32([]byte{lzipProps}, dict), 1<<64-1)
	lr, err := lzma.ReaderConfig{DictCap: Window}.NewReader(io.MultiReader(bytes.NewReader(classic), z.in))
	if err != nil {
		return corrupt(fmt.Errorf("an lzip member: %w", err))
	}
	z.member, z.read = lr, 0
	z.crc.Reset()
	return nil
}

func (z *lzipReader) Read(p []byte) (int, error) {
	if z.err != nil {
		return 0, z.err
	}
	n, err := z.read1(p)
	z.err = err
	return n, err
}

// read1 reads from the member, going on to the next once it ends.
func (z *lzipReader) read1(p []byte) (int, error) {
	for {
		n, err := z.member.Read(p)
		z.read += uint64(n) //nolint:gosec // n is non-negative
		_, _ = z.crc.Write(p[:n])
		if n > 0 || err == nil {
			return n, nil
		}
		if !errors.Is(err, io.EOF) {
			return 0, corrupt(err)
		}
		if err := z.trailer(); err != nil {
			return 0, err
		}
		if _, err := z.in.Peek(1); errors.Is(err, io.EOF) {
			return 0, io.EOF
		}
		if err := z.next(); err != nil {
			return 0, err
		}
	}
}

// trailer checks the member's data against its trailer.
func (z *lzipReader) trailer() error {
	var t [lzipTrailer]byte
	if _, err := io.ReadFull(z.in, t[:]); err != nil {
		return corrupt(fmt.Errorf("an lzip trailer: %w", err))
	}
	if binary.LittleEndian.Uint32(t[:]) != z.crc.Sum32() || binary.LittleEndian.Uint64(t[4:]) != z.read {
		return fmt.Errorf("%w: an lzip member's checksum or size does not match", ErrCorrupt)
	}
	return nil
}

func (z *lzipReader) Close() error { return nil }
