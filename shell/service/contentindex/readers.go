package contentindex

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/ocr"
	"github.com/stubbedev/lys/lib/render"
)

// unreadableDocuments are the helper's failures that say the document
// has no text to give, rather than that reading went wrong.
var unreadableDocuments = []error{dochelper.ErrDamaged, dochelper.ErrEncrypted, dochelper.ErrTooLarge, dochelper.ErrUnsupported, dochelper.ErrTimeout}

// Readers reads documents through lys-docthumb, the confined process
// Quick Look reads them through, and pictures through OCR. It is used
// from one goroutine at a time: its OCR reader keeps its glyphs.
type Readers struct {
	// Open opens a document in a helper of its own (dochelper.Opener).
	Open func(dochelper.Opening) *dochelper.Client
	// Faces are the typefaces OCR recognises text in.
	Faces func() ([]*render.Typeface, error)

	ocr *ocr.Reader
}

// Document implements Reader: each page's lines, a line a line and a
// blank line between pages, until limit bytes are read.
func (r *Readers) Document(ctx context.Context, path string, limit int) (string, error) {
	c := r.Open(dochelper.Opening{Path: path})
	text, err := pagesText(ctx, c, limit)
	err = errors.Join(err, c.Close())
	if slices.ContainsFunc(unreadableDocuments, func(e error) bool { return errors.Is(err, e) }) {
		return "", fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	if err != nil {
		return "", fmt.Errorf("read the text of %s: %w", path, err)
	}
	return text, nil
}

func pagesText(ctx context.Context, c *dochelper.Client, limit int) (string, error) {
	info, err := c.Info()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for page := 0; page < info.Pages() && b.Len() < limit && ctx.Err() == nil; page++ {
		t, err := c.Text(page)
		if err != nil {
			return "", err
		}
		if page > 0 {
			b.WriteByte('\n')
		}
		for _, l := range t.Lines {
			for _, ch := range l.Chars {
				b.WriteRune(ch.Rune)
			}
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

// Picture implements Reader: a picture that does not decode, or shows
// no text, is unreadable.
func (r *Readers) Picture(ctx context.Context, path string) (string, error) {
	img, err := helped.Open(path)
	if err != nil {
		return "", fmt.Errorf("%w: decode %s: %w", ErrUnreadable, path, err)
	}
	if r.ocr == nil {
		faces, err := r.Faces()
		if err != nil {
			return "", fmt.Errorf("load the fonts to read %s in: %w", path, err)
		}
		if r.ocr, err = ocr.New(faces...); err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
	}
	text, err := r.ocr.Read(ctx, rgba(img))
	if errors.Is(err, ocr.ErrNoText) {
		return "", fmt.Errorf("%w: %s: %w", ErrUnreadable, path, err)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return text, nil
}

func rgba(img image.Image) *image.RGBA {
	if out, ok := img.(*image.RGBA); ok {
		return out
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out
}

// FormatsOf reads a file's format from its name as db types it: text
// (Markdown and source among it), a document the helper reads, or a
// picture.
func FormatsOf(db *mime.Database) func(name string) Format {
	documents := slices.DeleteFunc(dochelper.Types(), func(t string) bool { return strings.HasPrefix(t, "image/") })
	return func(name string) Format {
		t := db.TypeByName(name)
		switch {
		case t == mime.Unknown:
			return Unread
		case db.IsA(t, "text/plain"):
			return Text
		case strings.HasPrefix(t, "image/"):
			return Picture
		case slices.ContainsFunc(documents, func(d string) bool { return db.IsA(t, d) }):
			return Document
		}
		return Unread
	}
}
