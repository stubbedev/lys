package screenvideo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"io"

	"github.com/klauspost/compress/flate"

	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
)

// The zlib wrapping (RFC 1950 2.2) of a block that is not primed.
const (
	zlibHeadSize    = 2
	zlibMethodMask  = 0x0f
	zlibDeflate     = 8
	zlibPreset      = 0x20
	zlibHeadModulus = 31
)

// inflater inflates one block after another, allocating for the first alone.
type inflater struct {
	source bytes.Reader
	flate  io.ReadCloser
	// past is where a byte more than a block holds would go.
	past [1]byte
}

// exactly fills dst with what data inflates to, as upTo does, which must be
// as long.
func (f *inflater) exactly(dst, data, primer []byte) error {
	got, err := f.upTo(dst, data, primer)
	if err == nil && len(got) != len(dst) {
		err = fmt.Errorf("%w: inflates to %d bytes, not %d", screenhead.ErrInvalid, len(got), len(dst))
	}
	return err
}

// upTo inflates data into dst, which it must fit. With no primer data is a
// zlib stream. With one it is how a zlib stream of the primer goes on after
// a sync flush: it has no header, and its checksum, which covers the primer
// too, is not read. dst may be the primer.
func (f *inflater) upTo(dst, data, primer []byte) ([]byte, error) {
	primed := len(primer) > 0
	if !primed {
		if !isZlib(data) {
			return nil, fmt.Errorf("%w: %d bytes that are no zlib stream", screenhead.ErrInvalid, len(data))
		}
		data = data[zlibHeadSize:]
	}
	if err := f.reset(data, primer); err != nil {
		return nil, fmt.Errorf("priming with %d bytes: %w", len(primer), err)
	}
	n, err := f.fill(dst)
	if err != nil {
		return nil, fmt.Errorf("%w: inflating %d bytes: %w", screenhead.ErrInvalid, len(data), err)
	}
	if !primed {
		err = f.verify(dst[:n])
	}
	return dst[:n], err
}

func isZlib(b []byte) bool {
	return len(b) >= zlibHeadSize && b[0]&zlibMethodMask == zlibDeflate && b[1]&zlibPreset == 0 &&
		binary.BigEndian.Uint16(b)%zlibHeadModulus == 0
}

func (f *inflater) reset(data, primer []byte) error {
	f.source.Reset(data)
	if f.flate == nil {
		f.flate = flate.NewReaderDict(&f.source, primer)
		return nil
	}
	return f.flate.(flate.Resetter).Reset(&f.source, primer) //nolint:errcheck // every reader of the package is one
}

var errTooLong = errors.New("more than the block holds")

// fill reads the stream to its end, a last block or the end of its bytes: a
// stream cut short shows by its length or its checksum.
func (f *inflater) fill(dst []byte) (int, error) {
	for n := 0; ; {
		into := dst[n:]
		if len(into) == 0 {
			into = f.past[:]
		}
		read, err := f.flate.Read(into)
		if n == len(dst) && read > 0 {
			return 0, errTooLong
		}
		n += read
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return n, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

// verify checks the checksum left after the stream against what it inflated
// to.
func (f *inflater) verify(got []byte) error {
	var sum [adler32.Size]byte
	if n, _ := f.source.Read(sum[:]); n < len(sum) {
		return fmt.Errorf("%w: the zlib stream is cut short after %d bytes", screenhead.ErrInvalid, len(got))
	}
	if want, have := binary.BigEndian.Uint32(sum[:]), adler32.Checksum(got); want != have {
		return fmt.Errorf("%w: %d bytes of checksum %#08x, not %#08x", screenhead.ErrInvalid, len(got), have, want)
	}
	return nil
}
