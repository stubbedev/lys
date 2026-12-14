package preview

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/htmlview"
)

// messageType is a message file's type, which a view shows as lys-mail
// shows the messages it holds.
const messageType = "message/rfc822"

// newMessageView is the view a message shows in, scrolled, laid out at
// scale, its links opening through openURI (nil leaves them inert).
func newMessageView(scale func() float64, openURI func(string)) (*htmlview.View, *widget.Scroll) {
	if openURI == nil {
		openURI = func(href string) { log.Printf("preview: a message's link %q leads nowhere here", href) }
	}
	view := htmlview.New(htmlview.Config{Scale: scale, OnLink: openURI, Log: log.Default()})
	scroll := widget.NewScroll(view)
	scroll.VerticalOnly, scroll.FillY = true, true
	scroll.AddClass("preview-message-page")
	return view, scroll
}

// loadMessage lays out the message file of a request that names a
// viewport, through src.Fonts; ok is false for any other file, and for
// a host without fonts or a view at no scale, whose message files show
// as other documents do.
func loadMessage(ctx context.Context, src Sources, req Request, info Info) (Content, bool) {
	if !src.MIME.IsA(info.Type, messageType) || src.Fonts == nil || !req.Message.laid() {
		return Content{}, false
	}
	f, err := os.Open(req.Path)
	if err != nil {
		return failed(info, Unreadable, fmt.Errorf("preview: %w", err)), true
	}
	defer func() { _ = f.Close() }()
	doc, err := bodyview.File(ctx, f, bodyview.Layout{Look: req.Message.Look, Fonts: src.Fonts, At: req.Message.At})
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: the message %s: %w", req.Path, err)), true
	}
	return Content{info: info, renderer: Message, message: doc}, true
}

func loadMessageOr(ctx context.Context, src Sources, req Request, info Info) Content {
	if c, ok := loadMessage(ctx, src, req, info); ok {
		return c
	}
	return loadOwnThumbnail(ctx, src, req, info)
}

// MessageLayout is how a view lays a message out: in the desktop's look
// at the viewport of its Text box; the zero MessageLayout lays none out.
type MessageLayout struct {
	Look htmlview.Look
	At   htmlview.Viewport
}

func (m MessageLayout) laid() bool { return m != MessageLayout{} }

func landMessage(v *View, c Content, _ string) bool {
	v.mail.Show(c.message)
	v.mailPage.SetOffset(0, 0)
	v.fit(v.mailPage, v.boxes.text)
	return true
}

func refitMessage(v *View) { v.fit(v.mailPage, v.boxes.text) }

func pageMessage(v *View, delta int) bool {
	if delta == 0 {
		return false
	}
	r := v.mailPage.AxisRange(widget.Column)
	v.mailPage.ScrollBy(0, delta*r.Page)
	return v.mailPage.AxisRange(widget.Column).Offset != r.Offset
}
