package bar

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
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
		send := func(sel search.Selected, err error) { done <- result{sel: sel, err: err} }
		has := func(m string) bool { return slices.Contains(offer.Mimes(), m) }
		readText := func() {
			mime := transfer.Pick(transfer.TextMimes(), has)
			if mime == "" {
				send(nil, search.ErrNoSelection)
				return
			}
			var buf bytes.Buffer
			if err := offer.ReadTo(mime, primarySelectionMaxBytes, &buf, func(_ int64, err error) {
				if err != nil {
					send(nil, fmt.Errorf("read the primary selection as %s: %w", mime, err))
					return
				}
				sel, err := parsePrimaryText(mime, buf.Bytes())
				send(sel, err)
			}); err != nil {
				send(nil, fmt.Errorf("read the primary selection as %s: %w", mime, err))
			}
		}
		if !has(mediatype.URIList) {
			readText()
			return
		}
		var buf bytes.Buffer
		if err := offer.ReadTo(mediatype.URIList, primarySelectionMaxBytes, &buf, func(_ int64, err error) {
			if err != nil {
				send(nil, fmt.Errorf("read the primary selection as %s: %w", mediatype.URIList, err))
				return
			}
			if sel, ok := parsePrimaryFiles(buf.Bytes()); ok {
				send(sel, nil)
				return
			}
			readText()
		}); err != nil {
			send(nil, fmt.Errorf("read the primary selection as %s: %w", mediatype.URIList, err))
		}
	})
	select {
	case r := <-done:
		return r.sel, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// parsePrimaryFiles reads a uri-list of local files only as those files,
// reporting false when it names none or a non-local URI.
func parsePrimaryFiles(data []byte) (search.Selected, bool) {
	uris := transfer.ParseURIList(data)
	paths := transfer.FilePaths(uris)
	if len(paths) == 0 || len(paths) != len(uris) {
		return nil, false
	}
	for i, p := range paths {
		paths[i] = filepath.Clean(p)
	}
	return search.SelectedFiles(paths), true
}

// parsePrimaryText reads the primary selection's bytes under mime as
// UTF-8 text; blank text is search.ErrNoSelection.
func parsePrimaryText(mime string, data []byte) (search.Selected, error) {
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
