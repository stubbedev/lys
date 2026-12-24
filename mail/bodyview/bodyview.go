// Package bodyview lays a message out as a document htmlview shows, for
// every surface that shows a message: the mail client's reader, and the
// shared preview over a message file. The message's MIME, sanitising
// and layout run in the caller's process, so each is bounded: by the
// message size limits, by Deadline, and by a recover that turns a panic
// in any of them into the error of that one message.
package bodyview

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/mail/body"
)

// Deadline is the longest a message takes to lay out before it is
// given up on.
const Deadline = 5 * time.Second

// ErrPanicked is a message whose showing panicked.
var ErrPanicked = errors.New("bodyview: showing the message panicked")

// Layout is what a message is laid out with: the desktop's look, what
// its host lends it, and the viewport it is shown at.
type Layout struct {
	Look htmlview.Look
	Host htmlview.Host
	At   htmlview.Viewport
}

// Message is a message file laid out: the document it shows as and
// the attachments it carries, as lys-mail lists those of the messages
// it holds.
type Message struct {
	Document    *htmlview.Document
	Attachments []body.Attachment
}

// File lays out a message file: a whole RFC 5322 message, made safe to
// show as lys-mail makes the messages it holds, its remote pictures
// left out. At most body.MaxMessage bytes are read from r.
func File(ctx context.Context, r io.Reader, l Layout) (Message, error) {
	raw, err := readCapped(r, body.MaxMessage)
	if err != nil {
		return Message{}, err
	}
	return guarded(ctx, func(ctx context.Context) (Message, error) {
		d, err := body.Show(raw, nil)
		if err != nil {
			return Message{}, fmt.Errorf("bodyview: %w", err)
		}
		doc, err := display(ctx, d.Message, l)
		if err != nil {
			return Message{}, err
		}
		return Message{Document: doc, Attachments: d.Attachments}, nil
	})
}

// Attachment is the attachment of the message file r holds at part, as
// File lists it, decoded. At most body.MaxMessage bytes are read from
// r, and finding it is guarded as laying the message out is.
func Attachment(ctx context.Context, r io.Reader, part string) ([]byte, error) {
	raw, err := readCapped(r, body.MaxMessage)
	if err != nil {
		return nil, err
	}
	return guarded(ctx, func(context.Context) ([]byte, error) {
		data, err := body.Part(raw, part)
		if err != nil {
			return nil, fmt.Errorf("bodyview: the attachment at part %q: %w", part, err)
		}
		return data, nil
	})
}

// Display lays out a message in the display form lys-mail shows its
// messages in (body.Show), reading at most body.MaxDisplay bytes of it
// from r.
func Display(ctx context.Context, r io.Reader, l Layout) (*htmlview.Document, error) {
	raw, err := readCapped(r, body.MaxDisplay)
	if err != nil {
		return nil, err
	}
	return guarded(ctx, func(ctx context.Context) (*htmlview.Document, error) { return display(ctx, raw, l) })
}

func readCapped(r io.Reader, limit int) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("bodyview: reading the message: %w", err)
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("bodyview: %w: past %d bytes", body.ErrTooLarge, limit)
	}
	return raw, nil
}

func guarded[T any](ctx context.Context, show func(context.Context) (T, error)) (out T, err error) {
	ctx, cancel := context.WithTimeout(ctx, Deadline)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			var none T
			out, err = none, fmt.Errorf("%w: %v", ErrPanicked, p)
		}
	}()
	return show(ctx)
}

func display(ctx context.Context, raw []byte, l Layout) (*htmlview.Document, error) {
	shown, err := body.ReadDisplay(raw)
	if err != nil {
		return nil, fmt.Errorf("bodyview: %w", err)
	}
	src, err := Source(shown, l.Look)
	if err != nil {
		return nil, err
	}
	return htmlview.Prepare(ctx, src, l.Host, l.At)
}

// Source is shown as a document drawn in look. A plain text message is
// a page that colours nothing, so it takes the look's colours; an HTML
// message takes them only where it colours nothing either.
func Source(shown body.Shown, look htmlview.Look) (htmlview.Source, error) {
	switch s := shown.(type) {
	case body.Markup:
		return htmlview.Source{HTML: s.HTML, Resources: s.Pictures, Look: look}, nil
	case body.Text:
		return htmlview.Source{HTML: textPage(string(s.Text)), Look: look}, nil
	default:
		return htmlview.Source{}, fmt.Errorf("bodyview: a message to show of %T", shown)
	}
}

// textPage is the page of a plain text message, less the control
// characters, which the page would show as boxes; a form feed breaks the
// line.
func textPage(text string) []byte {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n' || r == '\r':
			return r
		case r == '\f':
			return '\n'
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
	return []byte(`<!DOCTYPE html><html><body style="margin:0;padding:1em"><pre style="margin:0;font:inherit;white-space:pre-wrap;overflow-wrap:anywhere">` +
		html.EscapeString(text) + `</pre></body></html>`)
}
