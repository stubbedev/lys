package bar

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"

	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// primarySelectionMaxBytes bounds the primary selection read: a
// selection acted on is a phrase, a link or a list of files.
const primarySelectionMaxBytes = 256 << 10

// selectionOffer is the primary selection as offered: its mime types
// and how its bytes under one are read (*app.SelectionOffer).
type selectionOffer interface {
	Mimes() []string
	ReadTo(mime string, limit int64, w io.Writer, done func(int64, error)) error
}

// primarySelection reads the seat's primary selection through
// data-control on the loop goroutine: the files of a text/uri-list
// naming local files only, else its UTF-8 text.
type primarySelection struct {
	invoke func(func())
	offer  func() (selectionOffer, error)
}

// read implements search.PrimarySelection.
func (p primarySelection) read(ctx context.Context) (search.Selected, error) {
	type result struct {
		sel search.Selected
		err error
	}
	done := make(chan result, 1)
	p.invoke(func() {
		offer, err := p.offer()
		if err != nil {
			done <- result{err: err}
			return
		}
		mime := transfer.Pick(append([]string{transfer.MimeURIList}, transfer.TextMimes()...), func(m string) bool {
			return slices.Contains(offer.Mimes(), m)
		})
		if mime == "" {
			done <- result{err: search.ErrNoSelection}
			return
		}
		var buf bytes.Buffer
		if err := offer.ReadTo(mime, primarySelectionMaxBytes, &buf, func(_ int64, err error) {
			if err != nil {
				done <- result{err: fmt.Errorf("read the primary selection as %s: %w", mime, err)}
				return
			}
			sel, err := parsePrimary(mime, buf.Bytes())
			done <- result{sel: sel, err: err}
		}); err != nil {
			done <- result{err: fmt.Errorf("read the primary selection as %s: %w", mime, err)}
		}
	})
	select {
	case r := <-done:
		return r.sel, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// parsePrimary reads the primary selection's bytes under mime: a
// uri-list of local files only is those files, anything else UTF-8 text;
// a selection of neither is search.ErrNoSelection.
func parsePrimary(mime string, data []byte) (search.Selected, error) {
	if mime == transfer.MimeURIList {
		uris := transfer.ParseURIList(data)
		paths := transfer.FilePaths(uris)
		if len(paths) == 0 || len(paths) != len(uris) {
			return nil, search.ErrNoSelection
		}
		for i, p := range paths {
			paths[i] = filepath.Clean(p)
		}
		return search.SelectedFiles(paths), nil
	}
	text := bytes.TrimSpace(data)
	if len(text) == 0 {
		return nil, search.ErrNoSelection
	}
	if !utf8.Valid(text) {
		return nil, fmt.Errorf("the primary selection's %s is not UTF-8", mime)
	}
	return search.SelectedText(text), nil
}

// dataControlPrimary is the seat's primary selection offer, through a's
// data-control device; none is search.ErrNoSelection.
func dataControlPrimary(a *app.Application) func() (selectionOffer, error) {
	return func() (selectionOffer, error) {
		dc, err := a.DataControl()
		if err != nil {
			return nil, fmt.Errorf("read the primary selection: %w", err)
		}
		offer := dc.Offer(app.SelectionPrimary)
		if offer == nil {
			return nil, search.ErrNoSelection
		}
		return offer, nil
	}
}
