package archive

import (
	"archive/zip"
	"bytes"
	"compress/bzip2"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/flate"
	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
	"github.com/ulikunitz/xz/lzma"
	"golang.org/x/text/encoding/charmap"
)

// The zip compression methods lys reads past store and deflate.
const (
	zipDeflate64 = 9
	zipBzip2     = 12
	zipLzma      = 14
	zipZstd      = 93
	zipXz        = 95
)

// The zip general purpose flags lys reads.
const (
	zipFlagEncrypted = 0x1
	zipFlagLzmaEOS   = 0x2
	zipFlagUTF8      = 0x800
)

// The extra fields lys reads: Info-ZIP's Unicode path.
const zipUnicodePath = 0x7075

// The hosts a zip's creator names that separate folders with a
// backslash.
const (
	zipHostDOS  = 0
	zipHostUnix = 3
	zipHostNTFS = 11
)

// maxLinkBytes is the longest link target lys reads from an entry's
// contents.
const maxLinkBytes = 4096

func (a *Archive) walkZip(ctx context.Context, visit func(Entry, io.Reader) error) error {
	zr, err := zip.NewReader(a.at, a.info.Size())
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return entryError(a.name, corrupt(err))
	}
	for _, f := range zr.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := zipName(f)
		e := Entry{Name: name, Kind: File, Size: int64(min(f.UncompressedSize64, 1<<63-1)), Mode: zipMode(f), Modified: f.Modified}
		var body io.Reader
		switch {
		case strings.HasSuffix(name, "/"):
			e.Kind, e.Size = Dir, 0
		case f.Mode()&fs.ModeSymlink != 0:
			e.Kind, e.Size = Symlink, 0
			if e.Link, err = zipLink(f, name, a.password); err != nil {
				return err
			}
		default:
			body = &lazy{open: func() (io.ReadCloser, error) { return zipOpen(f, name, a.password) }}
		}
		err := visit(e, body)
		if l, ok := body.(*lazy); ok {
			l.close()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// zipMode is f's permission bits: as a zip written on Unix keeps
// them, else a file's usual ones, read-only when DOS says so.
func zipMode(f *zip.File) fs.FileMode {
	if f.CreatorVersion>>8 == zipHostUnix {
		return f.Mode().Perm()
	}
	if strings.HasSuffix(f.Name, "/") || strings.HasSuffix(f.Name, `\`) {
		return 0o755
	}
	return f.Mode().Perm() & 0o644
}

// zipName is f's name: UTF-8 when its flag says so, else Info-ZIP's
// Unicode path when it is there for this name, else the name as stored
// when it reads as UTF-8, as archivers on Unix write it, else read as
// code page 437. A name written on DOS or Windows separates its
// folders with backslashes.
func zipName(f *zip.File) string {
	name := f.Name
	switch u, ok := unicodePath(f.Extra, f.Name); {
	case f.Flags&zipFlagUTF8 != 0:
	case ok:
		name = u
	case !utf8.ValidString(name):
		decoded, err := charmap.CodePage437.NewDecoder().String(name)
		if err == nil {
			name = decoded
		}
	}
	if host := f.CreatorVersion >> 8; host == zipHostDOS || host == zipHostNTFS {
		name = strings.ReplaceAll(name, `\`, "/")
	}
	return name
}

// unicodePath is the name the Unicode path extra field in extra gives,
// when it is there and was written for raw, the name stored.
func unicodePath(extra []byte, raw string) (string, bool) {
	for len(extra) >= 4 {
		id, size := binary.LittleEndian.Uint16(extra), int(binary.LittleEndian.Uint16(extra[2:]))
		extra = extra[4:]
		if size > len(extra) {
			return "", false
		}
		field := extra[:size]
		extra = extra[size:]
		if id != zipUnicodePath || size < 5 || field[0] != 1 {
			continue
		}
		if binary.LittleEndian.Uint32(field[1:]) != crc32.ChecksumIEEE([]byte(raw)) || !utf8.Valid(field[5:]) {
			return "", false
		}
		return string(field[5:]), true
	}
	return "", false
}

// zipLink is the target of the link f, its contents.
func zipLink(f *zip.File, name, password string) (string, error) {
	rc, err := zipOpen(f, name, password)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	target, err := io.ReadAll(io.LimitReader(rc, maxLinkBytes+1))
	if err != nil {
		return "", err
	}
	if len(target) > maxLinkBytes {
		return "", entryError(name, fmt.Errorf("%w: a link target past %d bytes", ErrUnsupported, maxLinkBytes))
	}
	return string(target), nil
}

// zipOpen reads f's contents: decrypted with password when they are
// encrypted, decompressed by their method, checked against their size
// and checksum. An encrypted entry without a password is ErrEncrypted;
// one whose password does not decrypt it is ErrPassword, which a
// ZipCrypto entry, whose header checks only a byte, also is when its
// contents do not decompress or match their checksum.
func zipOpen(f *zip.File, name, password string) (io.ReadCloser, error) {
	encrypted := f.Flags&zipFlagEncrypted != 0
	if encrypted && password == "" {
		return nil, entryError(name, ErrEncrypted)
	}
	raw, err := f.OpenRaw()
	if err != nil {
		return nil, entryError(name, corrupt(err))
	}
	src := raw
	method, sum, bad := f.Method, true, ErrCorrupt
	if encrypted {
		var crc bool
		if src, method, crc, err = zipDecrypt(f, raw, password); err != nil {
			return nil, entryError(name, err)
		}
		sum = crc
		if f.Method != zipAES {
			bad = ErrPassword
		}
	}
	rc, err := zipDecoder(f, method, src)
	if err != nil {
		if errors.Is(bad, ErrPassword) {
			err = ErrPassword
		}
		return nil, entryError(name, err)
	}
	return &checked{rc: rc, name: name, want: f.CRC32, sum: sum, bad: bad, size: f.UncompressedSize64, crc: crc32.NewIEEE()}, nil
}

// zipDecoder decompresses raw, f's contents, with method.
func zipDecoder(f *zip.File, method uint16, raw io.Reader) (io.ReadCloser, error) {
	switch method {
	case zip.Store:
		return io.NopCloser(raw), nil
	case zip.Deflate:
		return flate.NewReader(raw), nil
	case zipDeflate64:
		return io.NopCloser(newDeflate64Reader(raw)), nil
	case zipBzip2:
		return io.NopCloser(bzip2.NewReader(raw)), nil
	case zipLzma:
		return zipLzmaReader(f, raw)
	case zipZstd:
		zr, err := zstd.NewReader(raw, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxWindow(Window))
		if err != nil {
			return nil, corrupt(err)
		}
		return zr.IOReadCloser(), nil
	case zipXz:
		xr, err := xz.ReaderConfig{DictCap: lzma.MinDictCap}.NewReader(raw)
		if err != nil {
			return nil, corrupt(err)
		}
		return io.NopCloser(xr), nil
	}
	return nil, fmt.Errorf("%w: zip compression method %d", ErrUnsupported, method)
}

// zipLzmaReader reads an LZMA entry: a version, the size of the LZMA
// properties and the properties, then the stream, which ends in a
// marker when its flag says so and else at the entry's size.
func zipLzmaReader(f *zip.File, raw io.Reader) (io.ReadCloser, error) {
	var head [9]byte
	if _, err := io.ReadFull(raw, head[:]); err != nil {
		return nil, corrupt(fmt.Errorf("the LZMA header: %w", err))
	}
	if binary.LittleEndian.Uint16(head[2:]) != 5 {
		return nil, fmt.Errorf("%w: LZMA properties of %d bytes", ErrCorrupt, binary.LittleEndian.Uint16(head[2:]))
	}
	size := f.UncompressedSize64
	if f.Flags&zipFlagLzmaEOS != 0 {
		size = 1<<64 - 1
	}
	classic := binary.LittleEndian.AppendUint64(bytes.Clone(head[4:9]), size)
	lr, err := lzma.ReaderConfig{DictCap: Window}.NewReader(io.MultiReader(bytes.NewReader(classic), raw))
	if err != nil {
		return nil, corrupt(fmt.Errorf("the LZMA header: %w", err))
	}
	return io.NopCloser(lr), nil
}

// checked reads an entry's contents, failing with bad when they are
// longer or shorter than their size, fail their checksum when sum says
// it is kept, or do not decompress.
type checked struct {
	rc   io.ReadCloser
	name string
	want uint32
	sum  bool
	bad  error
	size uint64
	n    uint64
	crc  hash.Hash32
}

func (c *checked) Read(p []byte) (int, error) {
	n, err := c.rc.Read(p)
	c.n += uint64(n) //nolint:gosec // n is non-negative
	_, _ = c.crc.Write(p[:n])
	switch {
	case c.n > c.size:
		return n, entryError(c.name, fmt.Errorf("%w: more than its %d bytes", c.bad, c.size))
	case err == nil && c.n < c.size:
		return n, nil
	case err != nil && !errors.Is(err, io.EOF) && errors.Is(c.bad, ErrPassword):
		return n, entryError(c.name, fmt.Errorf("%w: %w", ErrPassword, err))
	case err != nil && !errors.Is(err, io.EOF):
		return n, entryError(c.name, corrupt(err))
	}
	if c.n < c.size {
		return n, entryError(c.name, fmt.Errorf("%w: %d of its %d bytes", c.bad, c.n, c.size))
	}
	if err == nil {
		if err := c.end(); err != nil {
			return n, err
		}
	}
	if c.sum && c.crc.Sum32() != c.want {
		return n, entryError(c.name, fmt.Errorf("%w: its checksum does not match", c.bad))
	}
	return n, io.EOF
}

// end reads the decoder to its end once the size is read, so what it
// checks at its end, an AES entry's authentication, is checked.
func (c *checked) end() error {
	var b [1]byte
	for range 16 {
		n, err := c.rc.Read(b[:])
		switch {
		case n > 0:
			return entryError(c.name, fmt.Errorf("%w: more than its %d bytes", c.bad, c.size))
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return entryError(c.name, corrupt(err))
		}
	}
	return entryError(c.name, fmt.Errorf("%w: no end after its %d bytes", c.bad, c.size))
}

func (c *checked) Close() error { return c.rc.Close() }

// lazy opens an entry's contents on the first read.
type lazy struct {
	open func() (io.ReadCloser, error)
	rc   io.ReadCloser
	err  error
}

func (l *lazy) Read(p []byte) (int, error) {
	if l.rc == nil && l.err == nil {
		l.rc, l.err = l.open()
	}
	if l.err != nil {
		return 0, l.err
	}
	return l.rc.Read(p)
}

func (l *lazy) close() {
	if l.rc != nil {
		_ = l.rc.Close()
	}
}
