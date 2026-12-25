// Package bodyview lays a message out as a document htmlview shows, for
// every surface that shows a message: the mail client's reader, and the
// shared preview over a message file. The message's MIME, sanitising
// and layout run in the caller's process, so each is bounded: by the
// message size limits, by Deadline, and by a recover that turns a panic
// in any of them into the error of that one message.
package bodyview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"time"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mail/body"
)

// Deadline is the longest a message takes to lay out before it is
// given up on, and the beginning of its text shown instead.
const Deadline = 5 * time.Second

// beginningBytes is the most text of a message shown in place of its layout.
const beginningBytes = 32 << 10

// ErrPanicked is a message whose showing panicked.
var ErrPanicked = errors.New("bodyview: showing the message panicked")

// Layout is what a message is laid out with: the desktop's look, what
// its host lends it, the viewport it is shown at, and the time zone its reader
// is in. Folds has the messages quoted at its end folded, for a host that opens
// them.
type Layout struct {
	Look  htmlview.Look
	Host  htmlview.Host
	At    htmlview.Viewport
	Zone  *time.Location
	Folds bool
}

// Message is a message laid out: the document it shows as and, of a message
// file, the attachments it carries, as lys-mail lists those of the messages
// it holds. LayoutErr is why the document is the beginning of the message's
// text and not its own layout, nil for its own.
type Message struct {
	Document    *htmlview.Document
	Attachments []body.Attachment
	LayoutErr   error
}

// File lays out a message file: a whole RFC 5322 message, made safe to
// show as lys-mail makes the messages it holds, its remote pictures
// left out. At most body.MaxMessage bytes are read from r.
func File(ctx context.Context, r io.Reader, l Layout) (Message, error) {
	raw, err := readCapped(r, body.MaxMessage)
	if err != nil {
		return Message{}, err
	}
	d, err := guarded(ctx, func(context.Context) (body.Display, error) { return body.Show(raw) })
	if err != nil {
		return Message{}, fmt.Errorf("bodyview: %w", err)
	}
	f, err := formOf(d.Message, nil)
	if err != nil {
		return Message{}, err
	}
	m, err := f.LayOut(ctx, l)
	m.Attachments = d.Attachments
	return m, err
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

// Form is a message in the display form lys-mail shows its messages in
// (body.Show), read and not laid out.
type Form struct {
	shown  body.Shown
	remote []string
	size   int
}

// Read reads the display form of a message, at most body.MaxDisplay bytes of
// it from r, whose remote pictures are at the addresses remote.
func Read(r io.Reader, remote []string) (Form, error) {
	raw, err := readCapped(r, body.MaxDisplay)
	if err != nil {
		return Form{}, err
	}
	return formOf(raw, remote)
}

func formOf(raw []byte, remote []string) (Form, error) {
	shown, err := body.ReadDisplay(raw)
	if err != nil {
		return Form{}, fmt.Errorf("bodyview: %w", err)
	}
	return Form{shown: shown, remote: remote, size: len(raw)}, nil
}

// Forwarded is the display form of a message a forward carries, pictures those
// it shows by their Content-IDs.
func Forwarded(f body.Forward, pictures map[string][]byte) (Form, error) {
	shown, remote, err := f.Display(pictures)
	if err != nil {
		return Form{}, fmt.Errorf("bodyview: the message to forward: %w", err)
	}
	size := len(shown.HTML)
	for _, data := range shown.Pictures {
		size += len(data)
	}
	return Form{shown: shown, remote: remote, size: size}, nil
}

// Remote are the addresses of the remote pictures that are still to come.
func (f Form) Remote() []string { return f.remote }

// Size is how many bytes the form holds.
func (f Form) Size() int { return f.size }

// With is the form with its remote pictures as Pictures reads them: one that
// is not in pictures shows as its alternative text.
func (f Form) With(pictures map[string][]byte) Form {
	f.remote = nil
	s, ok := f.shown.(body.Markup)
	if !ok {
		return f
	}
	all := make(map[string][]byte, len(s.Pictures)+len(pictures))
	maps.Copy(all, s.Pictures)
	for url, data := range pictures {
		all[url] = data
		f.size += len(data)
	}
	s.Pictures = all
	f.shown = s
	return f
}

// Pictures are the remote pictures lys-mail fetched of a message in the
// display form (body.RemotePictures), by the URLs the message names them by.
func Pictures(ctx context.Context, r io.Reader) (map[string][]byte, error) {
	raw, err := readCapped(r, body.MaxDisplay)
	if err != nil {
		return nil, err
	}
	return guarded(ctx, func(context.Context) (map[string][]byte, error) {
		pictures, err := body.ReadPictures(raw)
		if err != nil {
			return nil, fmt.Errorf("bodyview: the remote pictures: %w", err)
		}
		return pictures, nil
	})
}

func readCapped(r io.Reader, limit int) ([]byte, error) {
	var buf bytes.Buffer
	if f, ok := r.(fs.File); ok {
		st, err := f.Stat()
		if err != nil {
			return nil, fmt.Errorf("bodyview: reading the message: %w", err)
		}
		buf = *bytes.NewBuffer(make([]byte, 0, int(min(st.Size(), int64(limit)))+bytes.MinRead))
	}
	if _, err := buf.ReadFrom(io.LimitReader(r, int64(limit)+1)); err != nil {
		return nil, fmt.Errorf("bodyview: reading the message: %w", err)
	}
	if buf.Len() > limit {
		return nil, fmt.Errorf("bodyview: %w: past %d bytes", body.ErrTooLarge, limit)
	}
	return buf.Bytes(), nil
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

// LayOut lays the message out. The document leaves room for the remote
// pictures that are to come, until its Supply is given them.
func (f Form) LayOut(ctx context.Context, l Layout) (Message, error) {
	return laidOut(ctx, f.shown, func(ctx context.Context, shown body.Shown) (*htmlview.Document, error) {
		src, err := Source(shown, l.Look, l.Zone)
		if err != nil {
			return nil, err
		}
		src.Folds = l.Folds
		for i := range f.remote {
			src.ToCome = append(src.ToCome, body.RemotePicture(i))
		}
		return htmlview.Prepare(ctx, src, l.Host, l.At)
	})
}

// laidOut is shown as lay lays it out, or, where that takes longer than
// Deadline or panics, the beginning of its text.
func laidOut(ctx context.Context, shown body.Shown, lay func(context.Context, body.Shown) (*htmlview.Document, error)) (Message, error) {
	whole := func(ctx context.Context) (*htmlview.Document, error) { return lay(ctx, shown) }
	doc, err := guarded(ctx, whole)
	late := errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil
	if !late && !errors.Is(err, ErrPanicked) {
		return Message{Document: doc}, err
	}
	beginning, textErr := guarded(ctx, func(ctx context.Context) (*htmlview.Document, error) {
		text, err := body.Beginning(shown, beginningBytes)
		if err != nil {
			return nil, err
		}
		return lay(ctx, text)
	})
	if textErr != nil {
		return Message{}, errors.Join(err, textErr)
	}
	return Message{Document: beginning, LayoutErr: err}, nil
}

// noticeMessages are the messages saying each notice.
var noticeMessages = map[body.Notice]string{
	body.NoticeEncrypted: "message-notice-encrypted",
	body.NoticeSigned:    "message-notice-signed",
	body.NoticeCut:       "message-notice-cut",
	body.NoticeEmpty:     "message-notice-empty",
	body.NoticeTextOnly:  "message-notice-text-only",
}

func notesOf(notices []body.Notice) []string {
	out := make([]string, len(notices))
	for i, n := range notices {
		out[i] = shelllocale.T(noticeMessages[n])
	}
	return out
}

// Source is shown as a document drawn in look. A plain text message is
// a page that colours nothing, so it takes the look's colours; an HTML
// message takes them only where it colours nothing either. The times of an
// invitation are in zone.
func Source(shown body.Shown, look htmlview.Look, zone *time.Location) (htmlview.Source, error) {
	switch s := shown.(type) {
	case body.Markup:
		cards, err := invitationCards(s.Invitation, zone, summaryCard)
		if err != nil {
			return htmlview.Source{}, err
		}
		page, err := body.Under(s.HTML, notesOf(s.Notices), cards)
		if err != nil {
			return htmlview.Source{}, fmt.Errorf("bodyview: the notices over a message: %w", err)
		}
		return htmlview.Source{HTML: page, Resources: s.Pictures, Look: look}, nil
	case body.Text:
		card := summaryCard
		if len(bytes.TrimSpace(s.Text)) == 0 {
			card = describedCard
		}
		cards, err := invitationCards(s.Invitation, zone, card)
		if err != nil {
			return htmlview.Source{}, err
		}
		page, err := body.TextPage(s.Text)
		if err == nil {
			page, err = body.Under(page, notesOf(s.Notices), cards)
		}
		if err != nil {
			return htmlview.Source{}, fmt.Errorf("bodyview: the page of a plain text message: %w", err)
		}
		return htmlview.Source{HTML: page, Look: look}, nil
	default:
		return htmlview.Source{}, fmt.Errorf("bodyview: a message to show of %T", shown)
	}
}
