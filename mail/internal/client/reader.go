package client

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	nameChars      = 80
	attachmentIcon = "ld-file-symbolic"
	quickLookIcon  = "ld-eye-symbolic"
)

type opened struct {
	path        string
	remote      []string
	attachments []mailapi.Attachment
}

type reader struct {
	c       *Client
	root    *widget.Box
	banner  *widget.Banner
	actions *widget.Box
	files   *widget.Box
	view    *preview.View
	empty   *widget.Box
	current int64
	subject string
	path    string
	gen     int
	allowed map[int64]bool
	shown   displays
	stop    func()
}

func newReader(c *Client) *reader {
	r := &reader{c: c, allowed: map[int64]bool{}, stop: func() {}}
	th := widget.Current()
	r.view = preview.New(preview.Config{
		Font: c.cfg.Font, Class: "mail-reader-view", NameChars: nameChars, Bare: true, Fill: true, Pages: true,
		MIME: c.cfg.MIME, Invoke: c.cfg.Host.Invoke, Spawn: c.cfg.Host.Spawn, Load: c.cfg.Load, OpenURI: c.cfg.OpenURI,
	})
	r.banner = widget.NewBanner(widget.TextFace{Font: c.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, locale.T().Get("mail-remote-blocked"), locale.T().Get("mail-remote-show"))
	r.banner.AddClass("mail-remote")
	r.banner.OnButton = r.allowRemote
	r.actions = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	r.actions.AddClass("mail-reader-actions", css.Toolbar)
	for _, a := range []struct {
		key string
		do  func()
	}{{"mail-reply", func() { c.answer(Reply) }}, {"mail-reply-all", func() { c.answer(ReplyAll) }}, {"mail-forward", func() { c.answer(Forward) }}} {
		b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: c.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, locale.T().Get(a.key), 0), 0, 0)
		b.AddClass(css.Flat)
		b.SetTooltip(locale.T().Get(a.key + "-tooltip"))
		b.SetAccessibleName(locale.T().Get(a.key))
		b.OnClick = a.do
		r.actions.AppendAligned(b, false, widget.AlignCenter)
	}
	r.actions.SetVisible(false)
	r.files = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	r.files.AddClass("mail-attachments")
	r.files.SetAccessibleName(locale.T().Get("mail-attachments"))
	r.files.SetVisible(false)
	r.empty = widget.NewBox(widget.Column, 0, 0)
	r.root = widget.NewBox(widget.Column, 0, 0)
	r.root.AddClass("mail-reader")
	r.root.Append(r.actions, false)
	r.root.Append(r.banner, false)
	r.root.Append(r.files, false)
	r.root.Append(r.view.Root(), true)
	r.root.Append(r.empty, true)
	r.placeholder("mail-no-message")
	return r
}

func (r *reader) placeholder(key string) {
	r.empty.Clear()
	r.empty.Append(widgets.EmptyState(widget.TextFace{Font: r.c.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, "ld-mail-symbolic", locale.T().Get(key), ""), true)
	r.empty.SetVisible(true)
	r.view.Root().SetVisible(false)
	r.actions.SetVisible(false)
	r.banner.SetRevealed(false)
	r.files.SetVisible(false)
}

func (r *reader) gone() {
	r.stop()
	r.gen++
	r.current, r.subject = 0, ""
	r.c.cfg.Host.SetTitle(locale.T().Get("mail-message-gone"))
	r.placeholder("mail-message-gone")
}

func (r *reader) later(id int64, subject string) {
	if id == r.current {
		return
	}
	r.stop()
	r.stop = r.c.cfg.Host.After(readDelay, func() { r.show(id, subject) })
}

func (r *reader) show(id int64, subj string) {
	r.stop()
	r.gen++
	r.current, r.subject = id, subj
	gen, remote := r.gen, r.allowed[id]
	r.c.cfg.Host.SetTitle(subject(subj))
	shelf, display := r.c.cfg.Shelf, r.c.cfg.Mail.Display
	if remote {
		display = r.c.cfg.Mail.DisplayWithRemote
	}
	work := func(ctx context.Context) (opened, error) {
		shown, err := display(ctx, id)
		if err != nil {
			return opened{}, err
		}
		defer func() { _ = shown.Message.Close() }()
		path, err := shelf.Message(id, subject(subj), shown.Message)
		if err != nil {
			return opened{}, err
		}
		return opened{path: path, remote: shown.Remote, attachments: shown.Attachments}, nil
	}
	land := func(o opened, err error) {
		if err == nil {
			r.keep(id, remote, o)
		}
		if gen != r.gen {
			if o.path != r.path {
				r.discard(o.path)
			}
			return
		}
		if err != nil {
			r.failed(err)
			return
		}
		if old := r.path; old != o.path {
			r.discard(old)
		}
		r.path = o.path
		r.empty.SetVisible(false)
		r.view.Root().SetVisible(true)
		r.actions.SetVisible(true)
		r.view.Show(o.path)
		r.banner.SetRevealed(len(o.remote) > 0 && !remote)
		r.attach(id, o.attachments)
		r.c.markRead(id)
	}
	if o, ok := r.shown.get(id, remote); ok {
		land(o, nil)
		return
	}
	off(r.c, work, land)
}

func (r *reader) failed(err error) {
	if mailapi.NoSuchMessage(err) {
		r.c.cfg.Log.Printf("mail: %v", err)
		r.gone()
		return
	}
	r.c.fail(locale.T().Get("mail-message-failed"), err)
}

func (r *reader) discard(path string) {
	if path == "" || r.shown.holds(path) {
		return
	}
	r.c.cfg.Host.Spawn(func() {
		if err := r.c.cfg.Shelf.Discard(path); err != nil {
			r.c.cfg.Log.Printf("mail: %v", err)
		}
	})
}

func (r *reader) allowRemote() {
	if r.current == 0 {
		return
	}
	r.allowed[r.current] = true
	r.banner.SetRevealed(false)
	r.show(r.current, r.subject)
}

func (r *reader) attach(id int64, list []mailapi.Attachment) {
	r.files.Clear()
	r.files.SetVisible(len(list) > 0)
	font, small := r.c.cfg.Font, widgets.TextPx(styling.Caption, 1)
	th := widget.Current()
	for _, a := range list {
		name := fileName(a.Name, a.Part)
		size := i18n.Shell().ByteSize(uint64(max(a.Size, 0)))
		row := widget.NewBox(widget.Row, th.Spacing/2, 0)
		label := widget.NewBox(widget.Row, th.Spacing/2, 0)
		label.AppendAligned(widget.NewThemeIcon(attachmentIcon, iconPx), false, widget.AlignCenter)
		text := widget.NewLabel(widget.TextFace{Font: font, Px: small}, name+" ("+size+")", 0)
		text.SetEllipsize(widget.EllipsizeMiddle)
		text.SetMaxWidthChars(nameChars / 2)
		label.AppendAligned(text, false, widget.AlignCenter)
		open := widget.NewButton(label, 0, 0)
		open.AddClass("mail-attachment", css.Flat)
		open.SetAccessibleName(locale.T().Get("mail-attachment-open", i18n.Str("name", name), i18n.Str("size", size)))
		open.SetTooltip(locale.T().Get("mail-attachment-open", i18n.Str("name", name), i18n.Str("size", size)))
		open.OnClick = func() { r.fetch(id, a, r.c.cfg.Host.OpenFile) }
		look := widget.NewButton(widget.NewThemeIcon(quickLookIcon, iconPx), 0, 0)
		look.AddClass(css.Ghost, css.Icon, css.Small)
		look.SetAccessibleName(locale.T().Get("mail-attachment-look", i18n.Str("name", name)))
		look.SetTooltip(locale.T().Get("mail-attachment-look", i18n.Str("name", name)))
		look.OnClick = func() { r.fetch(id, a, r.c.cfg.Host.QuickLook) }
		row.AppendAligned(open, false, widget.AlignCenter)
		row.AppendAligned(look, false, widget.AlignCenter)
		r.files.AppendAligned(row, false, widget.AlignCenter)
	}
}

func (r *reader) fetch(id int64, a mailapi.Attachment, then func(path string)) {
	shelf := r.c.cfg.Shelf
	off(r.c, func(ctx context.Context) (string, error) {
		f, err := r.c.cfg.Mail.Attachment(ctx, id, a.Part)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		return shelf.Attachment(id, a.Part, a.Name, f)
	}, func(path string, err error) {
		if err != nil {
			r.c.fail(locale.T().Get("mail-attachment-failed", i18n.Str("name", fileName(a.Name, a.Part))), fmt.Errorf("message %d: %w", id, err))
			return
		}
		then(path)
	})
}

func (r *reader) page(delta int) {
	if r.view.Root().Visible() {
		r.view.Page(delta)
	}
}

func (r *reader) close() {
	r.stop()
	r.view.Close()
}
