package bodyview

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/ui/fontfiles"

	"github.com/stubbedev/lys/mail/body"
)

var look = htmlview.Look{Paper: htmlview.RGB{R: 1}, TextPx: 14}

func TestAnHTMLMessageIsItsMarkupAndPictures(t *testing.T) {
	pics := map[string][]byte{"cid:a": {1}}
	src, err := Source(body.Markup{HTML: []byte("<p>hi</p>"), Pictures: pics}, look)
	if err != nil || string(src.HTML) != "<p>hi</p>" || len(src.Resources) != 1 || src.Look != look {
		t.Errorf("the markup became %+v, %v", src, err)
	}
}

func TestAPlainMessageIsItsEscapedTextAndColoursNothing(t *testing.T) {
	src, err := Source(body.Text{Text: []byte("a <b> & c")}, look)
	if err != nil {
		t.Fatal(err)
	}
	page := string(src.HTML)
	if !strings.Contains(page, "a &lt;b&gt; &amp; c") || strings.Contains(page, "<b>") {
		t.Errorf("the text is not escaped in %q", page)
	}
	if strings.Contains(page, "color") || strings.Contains(page, "background") {
		t.Errorf("the page colours itself: %q", page)
	}
	if src.Look != look {
		t.Errorf("the look %+v, want %+v", src.Look, look)
	}
}

func TestAnythingElseIsRefused(t *testing.T) {
	if _, err := Source(nil, look); err == nil {
		t.Error("no message was shown")
	}
}

func layout() Layout {
	fonts := htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(config.DefaultsGeneral()) }, log.New(io.Discard, "", 0))
	return Layout{Look: look, Fonts: fonts, At: htmlview.Viewport{Width: 400, DPR: 1}}
}

const htmlMessage = "From: a@example.com\r\nSubject: Hi\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p style=\"height:120px\">Hello</p>"

func TestAMessageFileIsMadeSafeAndLaidOut(t *testing.T) {
	doc, err := File(context.Background(), strings.NewReader(htmlMessage), layout())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Height() < 120 {
		t.Errorf("the message is %v tall, want its 120 px paragraph", doc.Height())
	}
}

func TestADisplayMessageIsLaidOutAndAnythingElseIsRefused(t *testing.T) {
	d, err := body.Show([]byte(htmlMessage), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Display(context.Background(), bytes.NewReader(d.Message), layout()); err != nil {
		t.Errorf("the display form: %v", err)
	}
	if _, err := Display(context.Background(), strings.NewReader(htmlMessage), layout()); !errors.Is(err, body.ErrNoDisplay) {
		t.Errorf("a message not in display form: %v, want ErrNoDisplay", err)
	}
}

func TestAMessagePastItsLimitIsRefusedUnparsed(t *testing.T) {
	zeros := io.LimitReader(zeroReader{}, body.MaxMessage+1)
	if _, err := File(context.Background(), zeros, layout()); !errors.Is(err, body.ErrTooLarge) {
		t.Errorf("a message past the limit: %v, want ErrTooLarge", err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestShowingIsBoundedByTheDeadlineAndAPanicIsTheMessagesError(t *testing.T) {
	var deadline time.Time
	_, err := guarded(context.Background(), func(ctx context.Context) (*htmlview.Document, error) {
		deadline, _ = ctx.Deadline()
		panic("bad table")
	})
	if !errors.Is(err, ErrPanicked) || !strings.Contains(err.Error(), "bad table") {
		t.Errorf("a panic became %v", err)
	}
	if deadline.IsZero() || time.Until(deadline) > Deadline {
		t.Errorf("the showing's deadline is %v, want within %v", deadline, Deadline)
	}
	if doc, err := guarded(context.Background(), func(context.Context) (*htmlview.Document, error) { return &htmlview.Document{}, nil }); err != nil || doc == nil {
		t.Errorf("a showing that does not panic gave %v, %v", doc, err)
	}
}
