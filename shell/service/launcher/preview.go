package launcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"unicode/utf8"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

// ErrNoPreview is a row with nothing to load: facts alone, text that is
// not text.
var ErrNoPreview = errors.New("launcher: nothing to preview")

// Preview is what a row shows in the side pane. The zero Preview is
// none.
type Preview struct {
	// Title heads the pane, "" for what its row already names well enough.
	Title string
	// Note is what a person wrote of it: its first lines show under Title.
	Note string
	// Path is a file, which the pane shows through package preview as
	// Quick Look does; LoadPreview loads the rest.
	Path string
	// Text is text to show as it is.
	Text string
	// Load produces an encoded image, or text with LoadsText, off the UI loop
	// and only when the row is selected.
	Load      func() ([]byte, error)
	LoadsText bool
	// Image produces a decoded image off the UI loop, only when the row is
	// selected: a window's contents, captured from the compositor.
	Image func(context.Context) (image.Image, error)
	// File makes a file off the UI loop, only when the row is selected,
	// which the pane then shows as it shows Path: a message as its store
	// makes it safe to show. Release lets go of it once the pane shows
	// something else.
	File func(context.Context) (path string, release func(), err error)
	// Message is a lys-mail message Quick Look shows by its id, as it
	// shows one from a notification or the mail dropdown.
	Message *PreviewMessage
	// Person is somebody whose card Quick Look's key opens beside the row, and
	// the pointer that rests on it.
	Person *PreviewPerson
	// Facts describe the row beside whatever loads: a window's title, app
	// and workspace, a clipboard entry's type and size.
	Facts []PreviewFact
	// Level is a level the pane shows as a slider the pointer drags: an
	// output's volume, a backlight's brightness. Nil shows none.
	Level *PreviewLevel
	// Lines loads the lines of a document that hold what was searched
	// for, off the UI loop and only when the row is selected; the pane
	// shows them with what matched marked.
	Lines func(ctx context.Context) ([]PreviewLine, error)
	// Stream produces text in growing pieces off the UI loop and only
	// when the row is selected; each call replaces what the pane shows.
	Stream func(ctx context.Context, show func(PreviewContent)) error
	// Chat makes a conversation off the UI loop, only when the row is
	// selected.
	Chat func() conversation.Conversation
}

// PreviewLine is one line of a document that matched: its number from
// one, its text, and the byte ranges of Text that matched, in order and
// apart.
type PreviewLine struct {
	Number int
	Text   string
	Marks  []PreviewMark
}

// PreviewMark is the bytes From up to To of a line's text.
type PreviewMark struct{ From, To int }

// PreviewLevel is a percentage the pane's slider shows and sets.
type PreviewLevel struct {
	// Percent is the level when the row was listed, 0 to 100.
	Percent float64
	// Set applies a level the slider was dragged to, off the UI loop,
	// one call at a time.
	Set func(ctx context.Context, percent float64) error
}

// PreviewMessage names a lys-mail message: its id, its subject, and
// whether it was read.
type PreviewMessage struct {
	ID      int64
	Subject string
	Read    bool
}

// PreviewPerson is who a row is of: Contact in the contacts, "" for somebody who
// has no card there and is known by Mailbox alone.
type PreviewPerson struct {
	Contact contactsapi.CardID
	Mailbox contactsapi.Mailbox
}

// PreviewFact is one labelled line of a preview.
type PreviewFact struct {
	Label, Value string
	// Color is that of the thing Value names, 0 for none.
	Color render.Color
	// Alert has Value in the color of an error.
	Alert bool
}

// Any reports whether there is anything to preview.
func (p Preview) Any() bool {
	return p.Note != "" || p.Path != "" || p.Text != "" || p.Load != nil || p.Image != nil || p.File != nil || len(p.Facts) > 0 || p.Level != nil || p.Lines != nil || p.Stream != nil || p.Chat != nil
}

// PreviewContent is a loaded preview: an image, text, or the lines of
// a document that matched.
type PreviewContent struct {
	Image image.Image
	Text  string
	Lines []PreviewLine
}

// LoadPreview loads a preview that is not a file's, off the UI loop.
// Facts alone have nothing to load: ErrNoPreview.
func LoadPreview(ctx context.Context, p Preview) (PreviewContent, error) {
	switch {
	case p.Stream != nil:
		var last PreviewContent
		err := p.Stream(ctx, func(c PreviewContent) { last = c })
		if err != nil {
			return PreviewContent{}, err
		}
		return last, nil
	case p.Image != nil:
		img, err := p.Image(ctx)
		if err != nil {
			return PreviewContent{}, err
		}
		return PreviewContent{Image: img}, nil
	case p.Load != nil:
		data, err := p.Load()
		if err != nil {
			return PreviewContent{}, err
		}
		if p.LoadsText {
			text, ok := textOf(data)
			if !ok {
				return PreviewContent{}, ErrNoPreview
			}
			return PreviewContent{Text: text}, nil
		}
		img, err := helped.Decode(data)
		if err != nil {
			return PreviewContent{}, fmt.Errorf("preview: decode: %w", err)
		}
		return PreviewContent{Image: img}, nil
	case p.Lines != nil:
		lines, err := p.Lines(ctx)
		if err != nil {
			return PreviewContent{}, err
		}
		if len(lines) == 0 {
			return PreviewContent{}, ErrNoPreview
		}
		return PreviewContent{Lines: lines}, nil
	case p.Text != "":
		return PreviewContent{Text: p.Text}, nil
	}
	return PreviewContent{}, ErrNoPreview
}

// textOf is data as text when it reads as text: no NUL, valid UTF-8.
func textOf(data []byte) (string, bool) {
	if len(data) == 0 || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", false
	}
	return string(data), true
}
