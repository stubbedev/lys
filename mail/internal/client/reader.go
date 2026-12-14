package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
)

const (
	rawLimit       = 16 << 20
	nameChars      = 80
	attachmentIcon = "ld-file-symbolic"
	quickLookIcon  = "ld-eye-symbolic"
	replyIcon      = "ld-undo-2-symbolic"
	replyAllIcon   = "ld-corner-down-left-symbolic"
	forwardIcon    = "ld-redo-2-symbolic"
	avatarPx       = 40
	measure        = tokens.Rem(52)
)

type opened struct {
	envelope    mailapi.Envelope
	doc         *htmlview.Document
	remote      []string
	attachments []mailapi.Attachment
}

type showing struct {
	id      int64
	subject string
	gen     int
	at      htmlview.Viewport
	look    htmlview.Look
}

type unshown struct {
	id          int64
	err         error
	envelope    mailapi.Envelope
	envelopeErr error
	snippet     string
}

type pane interface {
	widget.Widget
	SetVisible(bool)
}

type reader struct {
	c        *Client
	root     *widget.Box
	header   *widget.Box
	about    *widget.Box
	files    *widget.Box
	view     *htmlview.View
	page     *widget.Scroll
	empty    *widget.Box
	failure  *widget.Box
	text     *widget.Label
	textPane *widget.Scroll
	panes    []pane
	current  int64
	subject  string
	gen      int
	shown    displays
	stop     func()
}

func newReader(c *Client) *reader {
	r := &reader{c: c, stop: func() {}}
	cfg := c.cfg
	r.view = htmlview.New(htmlview.Config{Scale: func() float64 { return cfg.Scale }, OnLink: c.follow, Log: cfg.Log})
	r.view.AddClass("mail-reader-view")
	r.page = widget.NewScroll(widget.NewClamp(cfg.space(measure), r.view))
	r.page.VerticalOnly, r.page.FillY = true, true
	actions := widget.NewBox(widget.Row, cfg.space(tokens.SpaceXS), 0)
	actions.AddClass("mail-reader-actions")
	for _, a := range []action{replyAction, replyAllAction, forwardAction} {
		b := c.labelledButton(a)
		b.AddClass(css.Flat)
		actions.AppendAligned(b, false, widget.AlignCenter)
	}
	r.about = widget.NewBox(widget.Row, cfg.space(tokens.SpaceMD), 0)
	r.header = widget.NewBox(widget.Row, cfg.space(tokens.SpaceMD), cfg.space(tokens.SpaceMD))
	r.header.AddClass("mail-reader-header")
	r.header.AppendAligned(r.about, true, widget.AlignStart)
	r.header.AppendAligned(actions, false, widget.AlignStart)
	r.files = widget.NewBox(widget.Row, cfg.space(tokens.SpaceSM), cfg.space(tokens.SpaceSM))
	r.files.AddClass("mail-attachments")
	r.files.SetAccessibleName(locale.T().Get("mail-attachments"))
	r.empty = widget.NewBox(widget.Column, 0, 0)
	r.failure = widget.NewBox(widget.Column, 0, 0)
	r.failure.AddClass("mail-unshown")
	r.text = widget.NewLabel(r.face(), "", 0)
	r.text.SetWrap(true)
	r.text.AddClass("mail-reader-text")
	r.textPane = widget.NewScroll(r.text)
	r.textPane.VerticalOnly = true
	r.root = widget.NewBox(widget.Column, 0, 0)
	r.root.AddClass("mail-reader")
	r.root.Append(r.header, false)
	r.root.Append(widget.NewSeparator(widget.Horizontal), false)
	r.root.Append(r.files, false)
	r.panes = []pane{r.page, r.empty, r.failure, clamped{Clamp: widget.NewClamp(cfg.space(measure), r.textPane), inner: r.textPane}}
	for _, p := range r.panes {
		r.root.Append(p, true)
	}
	r.placeholder("mail-no-message")
	return r
}

func (r *reader) face() widget.TextFace {
	return r.c.cfg.face(styling.Body)
}

func (r *reader) button(key string, do func()) *widget.Button {
	b := widget.NewButton(widget.NewLabel(r.face(), locale.T().Get(key), 0), 0, 0)
	b.SetAccessibleName(locale.T().Get(key))
	b.OnClick = do
	return b
}

type clamped struct {
	*widget.Clamp
	inner pane
}

func (c clamped) SetVisible(on bool) {
	c.Clamp.SetVisible(on)
	c.inner.SetVisible(on)
}

func (c clamped) holds(p pane) bool { return c.inner == p }

func (r *reader) reveal(shown pane) {
	for _, p := range r.panes {
		c, ok := p.(clamped)
		p.SetVisible(p == shown || ok && c.holds(shown))
	}
}

func (r *reader) leave() {
	r.view.Show(nil)
	r.header.SetVisible(false)
	r.attach(0, nil)
}

func (r *reader) placeholder(key string) {
	r.leave()
	r.empty.Clear()
	r.empty.Append(widgets.EmptyState(r.face(), "ld-mail-symbolic", locale.T().Get(key), ""), true)
	r.reveal(r.empty)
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
	r.c.cfg.Host.SetTitle(subject(subj))
	at := showing{id: id, subject: subj, gen: r.gen, at: r.viewport(), look: htmlview.LookOf(widget.Current(), r.c.cfg.Scale)}
	if o, ok := r.shown.get(id); ok {
		r.land(at, o)
		return
	}
	snippet := snippetOf(r.c.messages.rows, id)
	off(r.c, func(ctx context.Context) (opened, error) {
		return r.open(ctx, at, r.c.cfg.Mail.Display, snippet)
	}, func(o opened, err error) {
		if err != nil {
			if at.gen == r.gen {
				r.failed(err)
			}
			return
		}
		r.shown.put(id, o)
		if at.gen == r.gen {
			r.land(at, o)
		}
	})
}

func (r *reader) viewport() htmlview.Viewport {
	if w := r.view.Bounds().W; w > 0 {
		return r.view.Viewport(w)
	}
	return r.view.Viewport(r.c.cfg.space(measure))
}

func (r *reader) land(at showing, o opened) {
	r.reveal(r.page)
	r.head(o.envelope)
	r.view.Show(o.doc)
	r.page.SetOffset(0, 0)
	r.attach(at.id, o.attachments)
	r.c.markRead(at.id)
	if len(o.remote) > 0 {
		r.withRemote(at)
	}
}

func (r *reader) withRemote(at showing) {
	off(r.c, func(ctx context.Context) (opened, error) {
		return r.open(ctx, at, r.c.cfg.Mail.DisplayWithRemote, "")
	}, func(o opened, err error) {
		if err != nil {
			r.c.cfg.Log.Printf("mail: message %d: its remote pictures: %v", at.id, err)
			return
		}
		o.remote = nil
		r.shown.put(at.id, o)
		if at.gen == r.gen {
			r.view.Show(o.doc)
		}
	})
}

func (r *reader) open(ctx context.Context, at showing, display func(context.Context, int64) (mailapi.Shown, error), snippet string) (opened, error) {
	mail := r.c.cfg.Mail
	shown, err := display(ctx, at.id)
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, err)
	}
	defer func() { _ = shown.Message.Close() }()
	doc, err := r.prepare(ctx, at, shown.Message)
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, fmt.Errorf("message %d: %w", at.id, err))
	}
	env, err := mail.Envelope(ctx, at.id)
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, fmt.Errorf("message %d: its envelope: %w", at.id, err))
	}
	return opened{envelope: env, doc: doc, remote: shown.Remote, attachments: shown.Attachments}, nil
}

func (r *reader) prepare(ctx context.Context, at showing, message io.Reader) (*htmlview.Document, error) {
	raw, err := io.ReadAll(io.LimitReader(message, body.MaxDisplay+1))
	if err != nil {
		return nil, fmt.Errorf("reading the message to show: %w", err)
	}
	if len(raw) > body.MaxDisplay {
		return nil, fmt.Errorf("the message to show is past %d bytes", body.MaxDisplay)
	}
	shown, err := body.ReadDisplay(raw)
	if err != nil {
		return nil, err
	}
	src, err := bodyview.Source(shown, at.look)
	if err != nil {
		return nil, err
	}
	return htmlview.Prepare(ctx, src, r.c.cfg.Fonts, at.at)
}

func snippetOf(rows []msgRow, id int64) string {
	if at := slices.IndexFunc(rows, func(m msgRow) bool { return m.ID == id }); at >= 0 {
		return rows[at].Snippet
	}
	return ""
}

func (r *reader) unshown(ctx context.Context, mail Mail, id int64, snippet string, err error) error {
	if mailapi.NoSuchMessage(err) {
		return err
	}
	env, eerr := mail.Envelope(ctx, id)
	return &unshown{id: id, err: err, envelope: env, envelopeErr: eerr, snippet: snippet}
}

func (u *unshown) Error() string { return fmt.Sprintf("message %d: %v", u.id, u.err) }

func (u *unshown) Unwrap() error { return u.err }

func (r *reader) failed(err error) {
	if mailapi.NoSuchMessage(err) {
		r.c.cfg.Log.Printf("mail: %v", err)
		r.gone()
		return
	}
	r.c.cfg.Log.Printf("mail: %v", err)
	r.leave()
	r.failure.Clear()
	page := widgets.EmptyState(r.face(), "ld-alert-triangle-symbolic", locale.T().Get("mail-message-failed"), said(err))
	details := widget.NewBox(widget.Column, r.c.cfg.space(tokens.SpaceSM), 0)
	if u, ok := errors.AsType[*unshown](err); ok && u.envelopeErr != nil {
		r.c.cfg.Log.Printf("mail: message %d: its envelope: %v", u.id, u.envelopeErr)
	} else if ok {
		for _, line := range r.envelopeLines(u.envelope, u.snippet) {
			l := widget.NewLabel(r.face(), line, 0)
			l.SetWrap(true)
			l.SetMaxWidthChars(nameChars)
			details.Append(l, false)
		}
	}
	id := r.current
	buttons := widget.NewBox(widget.Row, r.c.cfg.space(tokens.SpaceSM), 0)
	buttons.Append(r.button("mail-try-again", func() { r.show(id, r.subject) }), false)
	buttons.Append(r.button("mail-open-raw", func() { r.openRaw(id) }), false)
	details.AppendAligned(buttons, false, widget.AlignCenter)
	page.SetChild(details)
	r.failure.Append(page, true)
	r.reveal(r.failure)
}

func said(err error) string {
	if de, ok := errors.AsType[dbus.Error](err); ok {
		return de.Error()
	}
	if u, ok := errors.AsType[*unshown](err); ok {
		return said(u.err)
	}
	return err.Error()
}

func names(list []mailapi.Address) string {
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = displayName(a)
	}
	return strings.Join(out, ", ")
}

func (r *reader) accountName(id string) string {
	if at := slices.IndexFunc(r.c.accounts, func(a mailapi.Account) bool { return a.ID == id }); at >= 0 {
		return accountName(r.c.accounts[at])
	}
	return id
}

func (r *reader) head(env mailapi.Envelope) {
	cfg, t := r.c.cfg, locale.T()
	who := displayName(env.From)
	r.about.Clear()
	avatar := widget.NewAvatar(cfg.Font, cfg.px(avatarPx), who)
	r.about.AppendAligned(avatar, false, widget.AlignStart)
	lines := widget.NewBox(widget.Column, cfg.space(tokens.Space2XS), 0)
	subj := widget.NewLabel(cfg.face(styling.Subtitle), subject(env.Subject), 0)
	subj.SetWrap(true)
	subj.AddClass(css.Heading, "mail-reader-subject")
	lines.Append(subj, false)
	from := who
	if env.From.Name != "" && env.From.Addr != "" {
		from = t.Get("mail-header-from", i18n.Str("name", env.From.Name), i18n.Str("addr", env.From.Addr))
	}
	sender := widget.NewLabel(cfg.face(styling.Body), from, 0)
	sender.SetEllipsize(widget.EllipsizeEnd)
	lines.Append(sender, false)
	for _, l := range []string{
		t.Get("mail-envelope-to", i18n.Str("who", names(env.To))),
		t.Get("mail-header-when", i18n.Str("when", sentAt(env, cfg.Zone)), i18n.Str("account", r.accountName(env.Account))),
	} {
		label := widget.NewLabel(cfg.face(styling.Caption), l, 0)
		label.SetEllipsize(widget.EllipsizeEnd)
		label.AddClass(css.Caption, css.DimLabel)
		lines.Append(label, false)
	}
	if len(env.Cc) > 0 {
		cc := widget.NewLabel(cfg.face(styling.Caption), t.Get("mail-header-cc", i18n.Str("who", names(env.Cc))), 0)
		cc.SetEllipsize(widget.EllipsizeEnd)
		cc.AddClass(css.Caption, css.DimLabel)
		lines.Append(cc, false)
	}
	r.about.Append(lines, true)
	r.header.SetAccessibleName(t.Get("mail-header-reading", i18n.Str("who", who), i18n.Str("subject", subject(env.Subject)), i18n.Str("when", sentAt(env, cfg.Zone))))
	r.header.SetVisible(true)
}

func (r *reader) envelopeLines(env mailapi.Envelope, snippet string) []string {
	t := locale.T()
	lines := []string{
		t.Get("mail-envelope-from", i18n.Str("who", displayName(env.From))),
		t.Get("mail-envelope-to", i18n.Str("who", names(env.To))),
		t.Get("mail-envelope-date", i18n.Str("when", sentAt(env, r.c.cfg.Zone))),
		t.Get("mail-envelope-subject", i18n.Str("subject", subject(env.Subject))),
	}
	if snippet != "" {
		lines = append(lines, snippet)
	}
	return lines
}

func (r *reader) openRaw(id int64) {
	gen := r.gen
	off(r.c, func(ctx context.Context) (string, error) {
		f, err := r.c.cfg.Mail.Source(ctx, id)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		b, err := io.ReadAll(io.LimitReader(f, rawLimit))
		if err != nil {
			return "", fmt.Errorf("message %d: reading its source: %w", id, err)
		}
		return strings.ToValidUTF8(string(b), "\uFFFD"), nil
	}, func(source string, err error) {
		if gen != r.gen {
			return
		}
		if err != nil {
			r.c.fail(locale.T().Get("mail-message-failed"), err)
			return
		}
		r.showText(source)
	})
}

func (r *reader) showText(text string) {
	r.text.SetText(text)
	r.textPane.SetOffset(0, 0)
	r.reveal(r.textPane)
}

func (r *reader) attach(id int64, list []mailapi.Attachment) {
	r.files.Clear()
	r.files.SetVisible(len(list) > 0)
	cfg := r.c.cfg
	for _, a := range list {
		name := shelf.FileName(a.Name, a.Part)
		size := i18n.Shell().ByteSize(uint64(max(a.Size, 0)))
		row := widget.NewBox(widget.Row, cfg.space(tokens.SpaceXS), 0)
		label := widget.NewBox(widget.Row, cfg.space(tokens.SpaceXS), 0)
		label.AppendAligned(cfg.icon(attachmentIcon), false, widget.AlignCenter)
		text := widget.NewLabel(cfg.face(styling.Caption), name+" ("+size+")", 0)
		text.SetEllipsize(widget.EllipsizeMiddle)
		text.SetMaxWidthChars(nameChars / 2)
		label.AppendAligned(text, false, widget.AlignCenter)
		open := widget.NewButton(label, 0, 0)
		open.AddClass("mail-attachment", css.Flat)
		open.SetAccessibleName(locale.T().Get("mail-attachment-open", i18n.Str("name", name), i18n.Str("size", size)))
		open.SetTooltip(locale.T().Get("mail-attachment-open", i18n.Str("name", name), i18n.Str("size", size)))
		open.OnClick = func() { r.fetch(id, a, r.c.cfg.Host.OpenFile) }
		look := widget.NewButton(cfg.icon(quickLookIcon), 0, 0)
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
	onShelf := r.c.cfg.Shelf
	off(r.c, func(ctx context.Context) (string, error) {
		f, err := r.c.cfg.Mail.Attachment(ctx, id, a.Part)
		if err != nil {
			return "", err
		}
		defer func() { _ = f.Close() }()
		return onShelf.Attachment(id, a.Part, a.Name, f)
	}, func(path string, err error) {
		if err != nil {
			r.c.fail(locale.T().Get("mail-attachment-failed", i18n.Str("name", shelf.FileName(a.Name, a.Part))), fmt.Errorf("message %d: %w", id, err))
			return
		}
		then(path)
	})
}

func (r *reader) turn(delta int) {
	if r.page.Visible() {
		r.page.ScrollBy(0, delta*r.page.AxisRange(widget.Column).Page)
	}
}

func (r *reader) close() {
	r.stop()
	r.view.Show(nil)
}
