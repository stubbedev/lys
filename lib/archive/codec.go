package archive

import (
	"compress/bzip2"
	"fmt"
	"io"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"
)

// Window is the largest dictionary or window a stream may ask for:
// what an LZMA, xz or zstd stream allocates is bounded by it.
const Window = 256 << 20

// decoder reads what r decompresses to with c.
func decoder(c Codec, r io.Reader) (io.ReadCloser, error) {
	//exhaustive:enforce
	switch c {
	case NoCodec:
		return io.NopCloser(r), nil
	case Gzip:
		zr, err := gzip.NewReader(r)
		if err != nil {
			return nil, corrupt(fmt.Errorf("the gzip header: %w", err))
		}
		return zr, nil
	case Bzip2:
		return io.NopCloser(bzip2.NewReader(r)), nil
	case Xz:
		xr, err := xz.ReaderConfig{DictCap: lzma.MinDictCap}.NewReader(r)
		if err != nil {
			return nil, corrupt(fmt.Errorf("the xz header: %w", err))
		}
		return io.NopCloser(xr), nil
	case Lzma:
		lr, err := lzma.ReaderConfig{DictCap: Window}.NewReader(r)
		if err != nil {
			return nil, corrupt(fmt.Errorf("the lzma header: %w", err))
		}
		return io.NopCloser(lr), nil
	case Zstd:
		zr, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(Window))
		if err != nil {
			return nil, corrupt(fmt.Errorf("the zstd stream: %w", err))
		}
		return zr.IOReadCloser(), nil
	case Brotli:
		return io.NopCloser(brotli.NewReader(r)), nil
	case Lzip:
		return newLzipReader(r)
	case Lz4:
		return io.NopCloser(newLz4Reader(r)), nil
	case Compress:
		return newCompressReader(r)
	}
	return nil, fmt.Errorf("%w: the %s codec", ErrUnsupported, codecNames[c])
}
