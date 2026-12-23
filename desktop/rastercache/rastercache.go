// Package rastercache keeps finished rasters on disk, keyed by the file
// they were made from and how, so a later process reads one back instead
// of decoding and resampling the file again.
package rastercache

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	magic       = "LYSRAST1"
	headerBytes = len(magic) + 4 + 4 + 8 + 8
	budget      = 256 << 20
)

// Source identifies the file a raster was made from; a raster made from
// another size or modification time of it is stale.
type Source struct {
	size    int64
	modTime int64
}

// StatSource is the identity of the regular file at path; false when
// there is none to key a raster by.
func StatSource(path string) (Source, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return Source{}, false
	}
	return Source{size: info.Size(), modTime: info.ModTime().UnixNano()}, true
}

// Key is what a raster is made for: the file at Path, made in the way
// Variant names.
type Key struct {
	Path    string
	Variant []string
}

// Cache is a directory of rasters, the least recently written pruned
// past its budget.
type Cache struct {
	dir string
}

// New is the cache in dir, which must exist.
func New(dir string) *Cache { return &Cache{dir: dir} }

// Open is the cache named name in app's XDG cache directory, created
// when missing.
func Open(app, name string) (*Cache, error) {
	base, ok := xdg.OS.CacheDir(app)
	if !ok {
		return nil, errors.New("no cache directory: neither XDG_CACHE_HOME nor HOME is an absolute path")
	}
	dir := filepath.Join(base, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating the cache %s: %w", dir, err)
	}
	return New(dir), nil
}

func (c *Cache) file(key Key) string {
	h := sha256.New()
	for _, part := range append([]string{key.Path}, key.Variant...) {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return filepath.Join(c.dir, hex.EncodeToString(h.Sum(nil)))
}

func encodeHeader(w, h int, source Source) []byte {
	header := make([]byte, 0, headerBytes)
	header = append(header, magic...)
	header = binary.LittleEndian.AppendUint32(header, uint32(w))            //nolint:gosec // a raster's width
	header = binary.LittleEndian.AppendUint32(header, uint32(h))            //nolint:gosec // a raster's height
	header = binary.LittleEndian.AppendUint64(header, uint64(source.size))  //nolint:gosec // bits round trip
	return binary.LittleEndian.AppendUint64(header, uint64(source.modTime)) //nolint:gosec // bits round trip
}

// Reader is a raster kept outside memory: Read makes its pixels in mem as
// often as they are wanted, until Close.
type Reader interface {
	Read(mem *memory.Shared) (*image.RGBA, memory.Slice[byte], error)
	Close() error
}

// Stored is a raster the cache holds, its file open: it stays readable
// after the file is replaced or pruned. Its pixels are read, never mapped,
// so that a file cut short or a disk that fails is an error and not a
// SIGBUS in whatever draws them.
type Stored struct {
	f    *os.File
	size image.Point
}

// Find opens key's raster without reading its pixels. No raster, or one made
// from another version of the file, is a miss: nil and no error.
func (c *Cache) Find(key Key) (*Stored, error) {
	source, ok := StatSource(key.Path)
	if !ok {
		return nil, nil
	}
	f, err := os.Open(c.file(key))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("opening its cached raster: %w", err)
	}
	size, from, err := readHeader(f)
	if err != nil || from != source {
		return nil, errors.Join(err, f.Close())
	}
	return &Stored{f: f, size: size}, nil
}

func readHeader(f *os.File) (image.Point, Source, error) {
	var header [headerBytes]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return image.Point{}, Source{}, fmt.Errorf("reading the header of %s: %w", f.Name(), err)
	}
	if string(header[:len(magic)]) != magic {
		return image.Point{}, Source{}, fmt.Errorf("%s is no cached raster", f.Name())
	}
	fields := header[len(magic):]
	w, h := int(binary.LittleEndian.Uint32(fields)), int(binary.LittleEndian.Uint32(fields[4:]))
	source := Source{size: int64(binary.LittleEndian.Uint64(fields[8:])), modTime: int64(binary.LittleEndian.Uint64(fields[16:]))} //nolint:gosec // bits round trip
	if w <= 0 || h <= 0 {
		return image.Point{}, Source{}, fmt.Errorf("%s holds a %dx%d raster", f.Name(), w, h)
	}
	info, err := f.Stat()
	if err != nil {
		return image.Point{}, Source{}, fmt.Errorf("reading the size of %s: %w", f.Name(), err)
	}
	if want := int64(headerBytes) + 4*int64(w)*int64(h); info.Size() != want {
		return image.Point{}, Source{}, fmt.Errorf("%s is %d bytes, want %d", f.Name(), info.Size(), want)
	}
	return image.Pt(w, h), source, nil
}

// Size is the raster's pixel size.
func (s *Stored) Size() image.Point { return s.size }

// Read reads the raster into mem.
func (s *Stored) Read(mem *memory.Shared) (*image.RGBA, memory.Slice[byte], error) {
	dst, pix, err := offheap.NewRGBA(mem, s.size.X, s.size.Y)
	if err != nil {
		return nil, memory.Slice[byte]{}, err
	}
	if _, err := s.f.ReadAt(dst.Pix, int64(headerBytes)); err != nil {
		return nil, memory.Slice[byte]{}, errors.Join(fmt.Errorf("reading the pixels of %s: %w", s.f.Name(), err), offheap.Free(mem, pix))
	}
	return dst, pix, nil
}

// Close lets go of the raster's file; rasters read from it stay.
func (s *Stored) Close() error { return s.f.Close() }

// Load reads key's raster into mem; a miss, as Find has it, is a nil image
// and no error.
func (c *Cache) Load(mem *memory.Shared, key Key) (*image.RGBA, memory.Slice[byte], error) {
	stored, err := c.Find(key)
	if stored == nil || err != nil {
		return nil, memory.Slice[byte]{}, err
	}
	img, pix, err := stored.Read(mem)
	if closeErr := stored.Close(); closeErr != nil && err == nil {
		return nil, memory.Slice[byte]{}, errors.Join(closeErr, offheap.Free(mem, pix))
	}
	return img, pix, err
}

// Store writes img as key's raster, made from the file source
// identifies, then prunes the cache past its budget, never img.
func (c *Cache) Store(key Key, source Source, img *image.RGBA) error {
	file := c.file(key)
	size := img.Rect.Size()
	if img.Stride != 4*size.X || len(img.Pix) != 4*size.X*size.Y {
		return fmt.Errorf("storing %s: a %v raster of stride %d is not packed", file, size, img.Stride)
	}
	err := atomicfile.Write(file, 0o600, func(w io.Writer) error {
		if _, err := w.Write(encodeHeader(size.X, size.Y, source)); err != nil {
			return err
		}
		_, err := w.Write(img.Pix)
		return err
	})
	if err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}
	return c.prune(file)
}

func (c *Cache) prune(keep string) error {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return fmt.Errorf("listing %s: %w", c.dir, err)
	}
	type cached struct {
		path    string
		size    int64
		modTime int64
	}
	files := make([]cached, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, cached{filepath.Join(c.dir, entry.Name()), info.Size(), info.ModTime().UnixNano()})
	}
	slices.SortFunc(files, func(a, b cached) int {
		return cmp.Or(cmp.Compare(b.modTime, a.modTime), cmp.Compare(a.path, b.path))
	})
	var used int64
	var failures []error
	for _, f := range files {
		used += f.size
		if used <= budget || f.path == keep {
			continue
		}
		if err := os.Remove(f.path); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
