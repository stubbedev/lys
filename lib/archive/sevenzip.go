package archive

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/stubbedev/lys/lib/sevenzip"
)

func (a *Archive) walkSevenZip(ctx context.Context, visit func(Entry, io.Reader) error) error {
	sz, err := sevenzip.Open(a.at, a.info.Size(), a.password)
	if err != nil {
		return entryError(a.name, sevenZipError(err))
	}
	return sz.Walk(func(se sevenzip.Entry, body io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := Entry{Name: se.Name, Kind: File, Size: se.Size, Mode: se.Mode.Perm(), Modified: se.Modified}
		switch {
		case se.Dir:
			e.Kind, e.Size = Dir, 0
			if se.Mode == 0 {
				e.Mode = 0o755
			}
			body = nil
		case se.Mode&fs.ModeSymlink != 0:
			e.Kind, e.Size = Symlink, 0
			if e.Link, err = readLink(body, se.Name); err != nil {
				return err
			}
			body = nil
		case se.Mode == 0:
			e.Mode = 0o644
		}
		if body == nil && e.Kind == File {
			body = eofReader{}
		}
		if body != nil {
			body = sevenZipContents{r: body, name: se.Name}
		}
		return visit(e, body)
	})
}

// readLink reads the target of the link name, its contents.
func readLink(body io.Reader, name string) (string, error) {
	if body == nil {
		return "", entryError(name, fmt.Errorf("%w: a link without a target", ErrCorrupt))
	}
	target, err := io.ReadAll(io.LimitReader(sevenZipContents{r: body, name: name}, maxLinkBytes+1))
	if err != nil {
		return "", err
	}
	if len(target) > maxLinkBytes {
		return "", entryError(name, fmt.Errorf("%w: a link target past %d bytes", ErrUnsupported, maxLinkBytes))
	}
	return string(target), nil
}

// sevenZipContents reads an entry's contents, an error naming it as
// this package's.
type sevenZipContents struct {
	r    io.Reader
	name string
}

func (c sevenZipContents) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = entryError(c.name, sevenZipError(err))
	}
	return n, err
}

// eofReader is the contents of an empty file.
type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

// sevenZipError is err from lib/sevenzip as this package's error.
func sevenZipError(err error) error {
	switch {
	case errors.Is(err, sevenzip.ErrPassword):
		return fmt.Errorf("%w: %w", ErrPassword, err)
	case errors.Is(err, sevenzip.ErrEncrypted):
		return fmt.Errorf("%w: %w", ErrEncrypted, err)
	case errors.Is(err, sevenzip.ErrUnsupported):
		return fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	return fmt.Errorf("%w: %w", ErrCorrupt, err)
}
