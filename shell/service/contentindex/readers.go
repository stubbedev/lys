package contentindex

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/mediatype"
)

// unreadableDocuments are the helper's failures that say the document
// has no text to give, rather than that reading went wrong.
var unreadableDocuments = []error{dochelper.ErrDamaged, dochelper.ErrEncrypted, dochelper.ErrTooLarge, dochelper.ErrUnsupported, dochelper.ErrTimeout}

// Readers reads documents and pictures through lys-docthumb, the
// confined process Quick Look reads documents through.
type Readers struct {
	Open func(dochelper.Opening) *dochelper.Client
	Text func(context.Context, string) (string, error)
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
	if r.Text == nil {
		return "", fmt.Errorf("read %s: no OCR helper", path)
	}
	text, err := r.Text(ctx, path)
	if errors.Is(err, dochelper.ErrNoText) || errors.Is(err, dochelper.ErrDamaged) || errors.Is(err, dochelper.ErrUnsupported) || errors.Is(err, dochelper.ErrTooLarge) {
		return "", fmt.Errorf("%w: %s: %w", ErrUnreadable, path, err)
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	return text, nil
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
		case db.IsA(t, mediatype.Text):
			return Text
		case strings.HasPrefix(t, "image/"):
			return Picture
		case slices.ContainsFunc(documents, func(d string) bool { return db.IsA(t, d) }):
			return Document
		}
		return Unread
	}
}
