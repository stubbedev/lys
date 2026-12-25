package preview

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlwidget"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/widget"
)

// messageView shows a message: laid out in doc, scrolled in page, the
// attachments it carries listed in files under it, and notice saying
// one that would not open, until the next message shows.
type messageView struct {
	doc    *htmlwidget.View
	page   *htmlwidget.Page
	files  *widget.Box
	notice *widget.Label
	root   *widget.Overlay
}

// newMessageView is the view a message shows in, laid out at scale in
// font, its links opening through openURI (nil leaves them inert) and its
// pictures coming back to the loop through invoke.
func newMessageView(font render.Font, scale func() float64, openURI func(string), invoke func(fn func())) *messageView {
	if openURI == nil {
		openURI = func(href string) { log.Printf("preview: a message's link %q leads nowhere here", href) }
	}
	m := &messageView{doc: htmlwidget.New(htmlwidget.Config{Scale: scale, OnLink: openURI, Invoke: invoke, Log: log.Default(), Font: font})}
	m.page = htmlwidget.NewPage(m.doc, 0)
	m.page.AddClass("preview-message-page")
	m.files = NewAttachmentRow()
	column := widget.NewBox(widget.Column, 0, 0)
	column.Append(m.page, true)
	column.Append(m.files, false)
	m.notice = newNotice(font)
	m.root = widget.NewOverlay()
	m.root.Append(column)
	m.root.AppendAligned(m.notice, widget.AlignCenter, widget.AlignStart)
	return m
}

func (m *messageView) say(text string) {
	m.notice.SetText(text)
	m.notice.SetVisible(true)
}

// clear shows no message.
func (m *messageView) clear() {
	m.doc.Show(nil)
	m.files.Clear()
	m.files.SetVisible(false)
	m.notice.SetVisible(false)
}

// loadMessage lays out the message file of a request that names a
// viewport, through src.Fonts, as lys-mail shows the messages it holds;
// ok is false in a host without fonts and in a view at no scale.
func loadMessage(ctx context.Context, src Sources, req Request, info Info) (Content, bool) {
	if src.Fonts == nil || !req.Message.laid() {
		return Content{}, false
	}
	f, err := os.Open(req.Path)
	if err != nil {
		return failed(info, Unreadable, fmt.Errorf("preview: %w", err)), true
	}
	defer func() { _ = f.Close() }()
	msg, err := bodyview.File(ctx, f, bodyview.Layout{Look: req.Message.Look, Host: htmlview.Host{Fonts: src.Fonts, Memory: &src.Pictures.mem}, At: req.Message.At, Zone: dochelper.Zone(), Folds: true})
	if err != nil {
		return failed(info, Undecodable, fmt.Errorf("preview: the message %s: %w", req.Path, err)), true
	}
	return Content{info: info, renderer: Message, message: msg}, true
}

// loadMessageOr is the message file laid out, else, in a host without
// fonts or a view at no scale, its thumbnail, which lys-docthumb draws
// as lys-mail shows it too, else its icon. A message never shows as
// pages (dochelper.ServesFile).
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
	v.mail.clear()
	v.mail.doc.Show(c.message.Document)
	v.mail.page.SetOffset(0, 0)
	from := v.path
	for _, a := range c.message.Attachments {
		name, part := shelf.FileName(a.Name, a.Part, a.Type), a.Part
		v.mail.files.AppendAligned(AttachmentButton(v.cfg.Font, name, a.Size, func() {
			v.openAttachment(name, func() ([]byte, error) { return messageAttachment(from, part) }, v.mail.say)
		}), false, widget.AlignCenter)
	}
	v.mail.files.SetVisible(len(c.message.Attachments) > 0)
	v.fit(v.mail.root, v.boxes.text)
	return true
}

// messageAttachment is the attachment at part of the message file at
// path, decoded.
func messageAttachment(path, part string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // the message file the view shows
	if err != nil {
		return nil, fmt.Errorf("reading the message: %w", err)
	}
	defer func() { _ = f.Close() }()
	return bodyview.Attachment(context.Background(), f, part)
}

func refitMessage(v *View) { v.fit(v.mail.root, v.boxes.text) }

func pageMessage(v *View, delta int) bool {
	if delta == 0 {
		return false
	}
	r := v.mail.page.AxisRange(widget.Column)
	v.mail.page.ScrollBy(0, delta*r.Page)
	return v.mail.page.AxisRange(widget.Column).Offset != r.Offset
}
