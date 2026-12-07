package archive

import (
	"archive/tar"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
)

// Archive is an archive opened for reading. Its methods are not safe
// for concurrent use, but Read may be called from any goroutine.
type Archive struct {
	kind     Kind
	password string
	path     string
	name     string
	info     fs.FileInfo
	file     *os.File
	at       counted
}

// counted is a file whose bytes read are counted.
type counted struct {
	r io.ReaderAt
	n *atomic.Int64
}

func (c counted) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(p, off)
	c.n.Add(int64(n))
	return n, err
}

// Open opens the archive at path and tells what it is by its content.
// An archive lys does not read is ErrUnsupported, naming its format
// where lys knows it. Its encrypted entries fail with ErrEncrypted.
func Open(path string) (*Archive, error) { return OpenWithPassword(path, "") }

// OpenWithPassword is Open, the archive's encrypted entries decrypted
// with password; one it does not decrypt fails with ErrPassword.
func OpenWithPassword(path, password string) (_ *Archive, err error) {
	f, err := os.Open(path) //nolint:gosec // the archive the user opened
	if err != nil {
		return nil, fmt.Errorf("archive: opening %s: %w", path, err)
	}
	defer func() {
		if err != nil {
			_ = f.Close()
		}
	}()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("archive: reading %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is no regular file", ErrUnsupported, path)
	}
	a := &Archive{password: password, path: path, name: filepath.Base(path), info: info, file: f, at: counted{r: f, n: new(atomic.Int64)}}
	head := make([]byte, min(info.Size(), int64(headBytes)))
	if _, err := f.ReadAt(head, 0); err != nil {
		return nil, fmt.Errorf("archive: reading %s: %w", path, err)
	}
	if a.kind, err = detect(head, a.name, func(c Codec) (io.ReadCloser, error) { return decoder(c, a.section()) }); err != nil {
		return nil, fmt.Errorf("archive: %s: %w", path, err)
	}
	return a, nil
}

// Kind is what the archive is.
func (a *Archive) Kind() Kind { return a.kind }

// Size is how long the archive is, in bytes.
func (a *Archive) Size() int64 { return a.info.Size() }

// Read is how many of the archive's bytes were read so far.
func (a *Archive) Read() int64 { return a.at.n.Load() }

// Close closes the archive's file.
func (a *Archive) Close() error { return a.file.Close() }

// section reads the archive from its start, buffered.
func (a *Archive) section() io.Reader {
	return bufio.NewReaderSize(io.NewSectionReader(a.at, 0, a.info.Size()), 1<<16)
}

// Walk calls visit with each entry in the order the archive holds
// them, and a reader of a file's contents, which visit may leave
// unread; nil for another entry. Reading the contents fails with an
// [*EntryError] when they do not decompress or fail their checksum.
// visit returning [fs.SkipAll] stops the walk without an error; any
// other error stops it with that error. Walk stops once ctx is done.
func (a *Archive) Walk(ctx context.Context, visit func(Entry, io.Reader) error) error {
	var err error
	switch a.kind.Format {
	case Zip:
		err = a.walkZip(ctx, visit)
	case Tar:
		err = a.walkStreamed(ctx, visit, a.walkTar)
	case Stream:
		err = a.walkStreamed(ctx, visit, a.walkStream)
	case SevenZip:
		err = a.walkSevenZip(ctx, visit)
	case Cpio:
		err = a.walkStreamed(ctx, visit, a.walkCpio)
	case Ar:
		err = a.walkStreamed(ctx, visit, a.walkAr)
	case Rpm:
		err = a.walkRpm(ctx, visit)
	case ISO:
		err = a.walkISO(ctx, visit)
	case Rar:
		err = a.walkRar(ctx, visit)
	default:
		err = fmt.Errorf("%w: reading a %s archive", ErrUnsupported, a.kind)
	}
	if errors.Is(err, fs.SkipAll) {
		return nil
	}
	return err
}

// walkStreamed walks a format read in order through the archive's
// codec with walk, then reads what is left of the stream, so its
// codec checks it whole.
func (a *Archive) walkStreamed(ctx context.Context, visit func(Entry, io.Reader) error, walk func(context.Context, io.Reader, func(Entry, io.Reader) error) error) error {
	r, err := decoder(a.kind.Codec, a.section())
	if err != nil {
		return entryError(a.name, err)
	}
	defer func() { _ = r.Close() }()
	return drained(r, a.name, walk(ctx, r, visit))
}

// drained is err, or, when the walk of r ended well, the failure of
// reading the rest of r, as named's.
func drained(r io.Reader, name string, err error) error {
	if err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return entryError(name, corrupt(err))
	}
	return nil
}

// walkStream walks a compressed stream as the one file it holds, named
// as the stream is without the codec's extension, with the stream's
// permissions and modification time.
func (a *Archive) walkStream(ctx context.Context, r io.Reader, visit func(Entry, io.Reader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := streamName(a.name, a.kind.Codec)
	e := Entry{Name: name, Kind: File, Size: -1, Mode: a.info.Mode().Perm(), Modified: a.info.ModTime()}
	return visit(e, contents{r: r, name: name})
}

// walkTar walks the tar r holds. Devices, FIFOs and the headers that
// only describe others are left out.
func (a *Archive) walkTar(ctx context.Context, r io.Reader, visit func(Entry, io.Reader) error) error {
	tr := tar.NewReader(r)
	last := a.name
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return entryError(last, corrupt(err))
		}
		last = h.Name
		e := Entry{Name: h.Name, Size: h.Size, Mode: fs.FileMode(h.Mode).Perm(), Modified: h.ModTime, Link: h.Linkname} //nolint:gosec // permission bits alone are kept
		var body io.Reader
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeGNUSparse, tar.TypeCont:
			e.Kind, body = File, contents{r: tr, name: h.Name}
		case tar.TypeDir:
			e.Kind, e.Size = Dir, 0
		case tar.TypeSymlink:
			e.Kind, e.Size = Symlink, 0
		case tar.TypeLink:
			e.Kind, e.Size = Hardlink, 0
		default:
			continue
		}
		if err := visit(e, body); err != nil {
			return err
		}
	}
}

// contents reads an entry's contents, an error naming the entry.
type contents struct {
	r    io.Reader
	name string
}

func (c contents) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = entryError(c.name, corrupt(err))
	}
	return n, err
}
