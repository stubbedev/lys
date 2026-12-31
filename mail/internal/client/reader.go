package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlwidget"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/bodyview"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	rawLimit       = 16 << 20
	nameChars      = 80
	attachmentIcon = symbolic.File
	quickLookIcon  = symbolic.Eye
	replyIcon      = symbolic.Undo2
	replyAllIcon   = symbolic.CornerDownLeft
	forwardIcon    = symbolic.Redo2
	avatarPx       = 40
	measure        = tokens.Rem(52)
	leastMeasure   = tokens.Rem(36)
)

type opened struct {
	envelope    mailapi.Envelope
	form        bodyview.Form
	doc         *htmlview.Document
	attachments []mailapi.Attachment
}

type showing struct {
	id      int64
	subject string
	gen     int
	layout  bodyview.Layout
}

type unshown struct {
	id          int64
	err         error
	envelope    mailapi.Envelope
	envelopeErr error
	snippet     string
}

// letterhead is what the header of a message says: its envelope with the names that
// the contacts have, and the name of its account.
type letterhead struct {
	envelope mailapi.Envelope
	account  string
}

type pane interface {
	widget.Widget
	SetVisible(bool)
}

type reader struct {
	c      *Client
	mem    memory.Shared
	root   *widget.Box
	header *widget.Box
	title  *widget.Label
	about  *widget.Box
	// of is what the header says.
	of       letterhead
	files    *widget.Box
	view     *htmlwidget.View
	page     *htmlwidget.Page
	empty    *widget.Box
	failure  *widget.Box
	text     *widget.Label
	textPane *widget.Scroll
	panes    []pane
	current  int64
	subject  string
	gen      int
	// tallied is that it says how many messages are picked.
	tallied bool
	shown   displays
	// reading is how the reader chose to read each message.
	reading map[int64]htmlview.Reading
	stop    func()
}

func newReader(c *Client) *reader {
	r := &reader{c: c, stop: func() {}, reading: map[int64]htmlview.Reading{}, shown: displays{budget: keptBytes}}
	cfg := c.cfg
	r.view = htmlwidget.New(htmlwidget.Config{Scale: func() float64 { return cfg.Scale }, OnLink: c.follow, OnReading: func(how htmlview.Reading) { r.reading[r.current] = how }, Invoke: cfg.Host.Invoke, Log: cfg.Log, Font: cfg.Font})
	r.view.AddClass("mail-reader-view")
	r.page = htmlwidget.NewPage(r.view, cfg.Space(measure))
	actions := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	actions.AddClass("mail-reader-actions")
	var answers []*wordedButton
	for _, a := range []action{replyAction, replyAllAction, forwardAction} {
		b := c.wordedButton(a)
		b.AddClass(css.Outline, css.Small)
		actions.AppendAligned(b.Button, false, widget.AlignCenter)
		answers = append(answers, b)
	}
	r.title = widget.NewLabel(cfg.Face(styling.Subtitle), "", 0)
	r.title.SetWrap(true)
	r.title.AddClass(css.Heading, "mail-reader-subject")
	r.about = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceMD), 0)
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceMD), 0)
	line.Append(r.about, true)
	line.AppendAligned(actions, false, widget.AlignStart)
	answered := &byline{Box: line, actions: actions, answers: answers, least: cfg.Px(avatarPx+senderW) + 2*cfg.Space(tokens.SpaceMD)}
	r.header = widget.NewBox(widget.Column, cfg.Space(tokens.SpaceSM), cfg.Space(tokens.SpaceMD))
	r.header.AddClass("mail-reader-header")
	r.header.Append(r.title, false)
	r.header.Append(answered, false)
	r.files = widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	r.files.SetPadding(render.Insets{Top: cfg.Space(tokens.SpaceSM), Right: cfg.Space(tokens.SpaceMD), Bottom: cfg.Space(tokens.SpaceSM), Left: cfg.Space(tokens.SpaceMD)})
	r.files.AddClass("mail-attachments")
	r.files.SetAccessibleName(locale.T().Get("mail-attachments"))
	r.empty = widget.NewBox(widget.Column, 0, 0)
	r.failure = widget.NewBox(widget.Column, 0, 0)
	r.failure.AddClass("mail-unshown")
	r.text = widget.NewLabel(r.face(), "", 0)
	r.text.SetWrap(true)
	r.text.AddClass("mail-reader-text")
	column := widget.NewBox(widget.Column, 0, cfg.Space(tokens.SpaceMD))
	column.AppendAligned(widget.NewClamp(cfg.Space(measure), r.text), false, widget.AlignStart)
	r.textPane = widget.NewScroll(column)
	r.textPane.VerticalOnly, r.textPane.FillX = true, true
	r.root = widget.NewBox(widget.Column, 0, 0)
	r.root.AddClass("mail-reader")
	r.root.Append(r.header, false)
	r.root.Append(widget.NewSeparator(widget.Horizontal), false)
	r.root.Append(r.files, false)
	r.panes = []pane{r.page, r.empty, r.failure, r.textPane}
	for _, p := range r.panes {
		r.root.Append(p, true)
	}
	r.placeholder("mail-no-message")
	return r
}

// look is that of a message on the surface of the window.
func (cfg Config) look() htmlview.Look {
	theme := widget.Current()
	return htmlwidget.LookOf(theme, theme.Surface, cfg.Scale)
}

func (r *reader) face() widget.TextFace {
	return r.c.cfg.Face(styling.Body)
}

func (r *reader) button(icon, key string, do func()) *widget.Button {
	return widgets.WordedButton(r.face(), icon, locale.T().Get(key), do)
}

func (r *reader) reveal(shown pane) {
	for _, p := range r.panes {
		p.SetVisible(p == shown)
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
	r.empty.Append(widgets.EmptyState(r.face(), symbolic.Mail, locale.T().Get(key), ""), true)
	r.reveal(r.empty)
}

// tally says how many messages are picked, in place of one of them.
func (r *reader) tally(words string) {
	r.stop()
	r.gen++
	r.current, r.subject, r.tallied = 0, "", true
	r.c.cfg.Host.SetTitle(r.c.titleOf(r.c.messages.source()))
	r.leave()
	r.empty.Clear()
	r.empty.Append(widget.NewStatusPage(r.face().Font, "", words, ""), true)
	r.reveal(r.empty)
}

func (r *reader) untally() {
	r.tallied = false
	r.placeholder("mail-no-message")
}

func (r *reader) gone() {
	r.stop()
	r.gen++
	r.current, r.subject, r.tallied = 0, "", false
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
	r.current, r.subject, r.tallied = id, subj, false
	r.c.cfg.Host.SetTitle(subject(subj))
	at := showing{id: id, subject: subj, gen: r.gen, layout: bodyview.Layout{
		Look: r.c.cfg.look(), Host: htmlview.Host{Fonts: r.c.cfg.Fonts, Memory: &r.mem}, At: r.page.ViewportIn(r.root.Bounds().W), Zone: r.c.cfg.Zone, Folds: true,
	}}
	o, kept := r.shown.get(id)
	if kept && o.doc != nil {
		r.land(at, o)
		return
	}
	snippet := snippetOf(r.c.messages.rows.All(), id)
	off(r.c, func(ctx context.Context) (opened, error) {
		if kept {
			return r.layOut(ctx, at, o)
		}
		return r.open(ctx, at, snippet)
	}, func(o opened, err error) {
		if err != nil {
			if at.gen == r.gen {
				r.failed(err)
			}
			return
		}
		r.shown.put(id, o, r.current)
		if at.gen == r.gen {
			r.land(at, o)
		}
	})
}

// land shows the message of at, open as o. One that is on show already stays
// where it is.
func (r *reader) land(at showing, o opened) {
	r.head(o.envelope)
	if !r.page.Visible() || r.view.Document() != o.doc {
		r.reveal(r.page)
		r.draw(at.id, o.doc)
		r.page.SetOffset(0, 0)
		r.attach(at.id, o.attachments)
	}
	r.c.markRead(at.id)
	if len(o.form.Remote()) > 0 {
		r.withRemote(at.id, o)
	}
}

// withRemote gives the message id, open as o, its remote pictures. Those that
// cannot be fetched are asked for again when the message is next shown.
func (r *reader) withRemote(id int64, o opened) {
	mail := r.c.cfg.Mail
	off(r.c, func(ctx context.Context) (map[string][]byte, error) {
		return remotePictures(ctx, mail, id, o.form.Remote())
	}, func(pictures map[string][]byte, err error) {
		if err == nil {
			r.shown.complete(id, o.form.With(pictures))
		}
		if err := errors.Join(err, o.doc.Supply(pictures)); err != nil {
			r.c.cfg.Log.Printf("mail: message %d: its remote pictures: %v", id, err)
		}
	})
}

func (r *reader) draw(id int64, doc *htmlview.Document) {
	doc.ReadAs(r.reading[id])
	r.view.Show(doc)
}

func (r *reader) open(ctx context.Context, at showing, snippet string) (opened, error) {
	mail := r.c.cfg.Mail
	shown, err := mail.Display(ctx, at.id)
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, err)
	}
	defer func() { _ = shown.Message.Close() }()
	form, err := bodyview.Read(shown.Message, shown.Remote)
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, &undrawn{err})
	}
	o, err := r.layOut(ctx, at, opened{form: form, attachments: shown.Attachments})
	if err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, err)
	}
	if o.envelope, err = mail.Envelope(ctx, at.id); err != nil {
		return opened{}, r.unshown(ctx, mail, at.id, snippet, fmt.Errorf("message %d: its envelope: %w", at.id, err))
	}
	return o, nil
}

func (r *reader) layOut(ctx context.Context, at showing, o opened) (opened, error) {
	laid, err := o.form.LayOut(ctx, at.layout)
	if err != nil {
		return opened{}, &undrawn{err}
	}
	if laid.LayoutErr != nil {
		r.c.cfg.Log.Printf("mail: message %d shows the beginning of its text: %v", at.id, laid.LayoutErr)
	}
	o.doc = laid.Document
	return o, nil
}

func snippetOf(rows []msgRow, id int64) string {
	if at := slices.IndexFunc(rows, func(m msgRow) bool { return m.ID == id }); at >= 0 {
		return rows[at].Snippet
	}
	return ""
}

func (r *reader) unshown(ctx context.Context, mail Mail, id int64, snippet string, err error) error {
	if errors.Is(err, mailapi.ErrNoSuchMessage) {
		return err
	}
	env, eerr := mail.Envelope(ctx, id)
	return &unshown{id: id, err: err, envelope: env, envelopeErr: eerr, snippet: snippet}
}

func (u *unshown) Error() string { return fmt.Sprintf("message %d: %v", u.id, u.err) }

func (u *unshown) Unwrap() error { return u.err }

func (r *reader) failed(err error) {
	if errors.Is(err, mailapi.ErrNoSuchMessage) {
		r.c.cfg.Log.Printf("mail: %v", err)
		r.gone()
		return
	}
	r.c.cfg.Log.Printf("mail: %v", err)
	r.leave()
	r.failure.Clear()
	page := widgets.EmptyState(r.face(), symbolic.Failed, locale.T().Get("mail-message-failed"), said(err))
	details := widget.NewBox(widget.Column, r.c.cfg.Space(tokens.SpaceSM), 0)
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
	buttons := widget.NewBox(widget.Row, r.c.cfg.Space(tokens.SpaceSM), 0)
	buttons.Append(r.button(syncIcon, "mail-try-again", func() { r.show(id, r.subject) }), false)
	buttons.Append(r.button(symbolic.FileText, "mail-open-raw", func() { r.openRaw(id) }), false)
	details.AppendAligned(buttons, false, widget.AlignCenter)
	page.SetChild(details)
	r.failure.Append(page, true)
	r.reveal(r.failure)
}

// undrawn is why a message that came from lys-mail could not be laid out.
type undrawn struct{ err error }

func (u *undrawn) Error() string { return u.err.Error() }

func (u *undrawn) Unwrap() error { return u.err }

// said is what the reader is told of err: what lys-mail says, or, of a
// message that could not be laid out, what that means; the log has the rest.
func said(err error) string {
	if errors.Is(err, body.ErrTooLarge) {
		return locale.T().Get("mail-message-too-large")
	}
	if _, ok := errors.AsType[*undrawn](err); ok {
		return ""
	}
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
		out[i] = answer.DisplayName(a)
	}
	return strings.Join(out, ", ")
}

func (r *reader) accountName(id string) string {
	if at := slices.IndexFunc(r.c.accounts, func(a mailapi.Account) bool { return a.ID == id }); at >= 0 {
		return accountName(r.c.accounts[at])
	}
	return id
}

// rename has the header name those the message is from and to as the contacts
// now do.
func (r *reader) rename() {
	if o, open := r.shown.get(r.current); open && r.header.Visible() {
		r.head(o.envelope)
	}
}

// named is list with the names the contacts have.
func (r *reader) named(list []mailapi.Address) []mailapi.Address {
	out := make([]mailapi.Address, len(list))
	for i, a := range list {
		out[i] = mailapi.Address{Name: r.c.names.Of(a.Addr, a.Name), Addr: a.Addr}
	}
	return out
}

func (r *reader) head(env mailapi.Envelope) {
	cfg, t := r.c.cfg, locale.T()
	env.From, env.To, env.Cc = r.named([]mailapi.Address{env.From})[0], r.named(env.To), r.named(env.Cc)
	r.header.SetVisible(true)
	of := letterhead{envelope: env, account: r.accountName(env.Account)}
	if reflect.DeepEqual(of, r.of) {
		return
	}
	r.of = of
	who := answer.DisplayName(env.From)
	r.about.Clear()
	avatar := widget.NewAvatar(cfg.Font, cfg.Px(avatarPx), who)
	r.about.AppendAligned(avatar, false, widget.AlignStart)
	r.title.SetText(subject(env.Subject))
	lines := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	from := who
	if env.From.Name != "" && env.From.Addr != "" {
		from = t.Get("mail-header-from", i18n.Str("name", env.From.Name), i18n.Str("addr", env.From.Addr))
	}
	sender := widget.NewLabel(cfg.Face(styling.Body), from, 0)
	sender.SetEllipsize(widget.EllipsizeEnd)
	lines.AppendAligned(r.people(sender, []mailapi.Address{env.From}), false, widget.AlignStart)
	lines.AppendAligned(r.people(r.detail(t.Get("mail-envelope-to", i18n.Str("who", names(env.To)))), env.To), false, widget.AlignStart)
	lines.Append(r.detail(t.Get("mail-header-when", i18n.Str("when", sentAt(env, cfg.Zone)), i18n.Str("account", of.account))), false)
	if len(env.Cc) > 0 {
		lines.AppendAligned(r.people(r.detail(t.Get("mail-header-cc", i18n.Str("who", names(env.Cc)))), env.Cc), false, widget.AlignStart)
	}
	r.about.Append(lines, true)
	r.header.SetAccessibleName(t.Get("mail-header-reading", i18n.Str("who", who), i18n.Str("subject", subject(env.Subject)), i18n.Str("when", sentAt(env, cfg.Zone))))
}

func (r *reader) detail(text string) *widget.Label {
	label := widget.NewLabel(r.c.cfg.Face(styling.Caption), text, 0)
	label.SetEllipsize(widget.EllipsizeEnd)
	label.AddClass(css.Caption, css.DimLabel)
	return label
}

func (r *reader) envelopeLines(env mailapi.Envelope, snippet string) []string {
	t := locale.T()
	lines := []string{
		t.Get("mail-envelope-from", i18n.Str("who", answer.DisplayName(env.From))),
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
		name := shelf.FileName(a.Name, a.Part, a.Type)
		size := shelllocale.Desktop().ByteSize(uint64(max(a.Size, 0)))
		row := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
		label := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
		label.AppendAligned(cfg.Icon(attachmentIcon), false, widget.AlignCenter)
		text := widget.NewLabel(cfg.Face(styling.Caption), name+" ("+size+")", 0)
		text.SetEllipsize(widget.EllipsizeMiddle)
		text.SetMaxWidthChars(nameChars / 2)
		label.AppendAligned(text, false, widget.AlignCenter)
		openLabel := locale.T().Get("mail-attachment-open", i18n.Str("name", name), i18n.Str("size", size))
		lookLabel := locale.T().Get("mail-attachment-look", i18n.Str("name", name))
		opening := widget.NewAction("mail-attachment-open", func() { r.fetch(id, a, cfg.Host.OpenFile) })
		looking := widget.NewAction("mail-attachment-look", func() { r.fetch(id, a, cfg.Host.QuickLook) })
		copying := widget.NewAction("mail-attachment-copy", func() {
			r.fetch(id, a, func(path string) { cfg.copy(transfer.Files(path)) })
		})
		open := widget.NewButton(label, 0, 0)
		open.AddClass("mail-attachment", css.Flat)
		open.SetAccessibleName(openLabel)
		open.SetTooltip(openLabel)
		open.BindAction(opening)
		look := widget.NewButton(cfg.Icon(quickLookIcon), 0, 0)
		look.AddClass(css.Ghost, css.Icon, css.Small)
		look.SetAccessibleName(lookLabel)
		look.SetTooltip(lookLabel)
		look.BindAction(looking)
		row.AppendAligned(open, false, widget.AlignCenter)
		row.AppendAligned(look, false, widget.AlignCenter)
		r.files.AppendAligned(widget.NewContextMenu(cfg.Font, row,
			widget.ActionItem(openLabel, opening),
			widget.ActionItem(lookLabel, looking),
			widget.ActionItem(locale.T().Get("mail-attachment-copy", i18n.Str("name", name)), copying),
		), false, widget.AlignCenter)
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
		return onShelf.Attachment(id, a.Part, shelf.FileName(a.Name, a.Part, a.Type), f)
	}, func(path string, err error) {
		if err != nil {
			r.c.fail(locale.T().Get("mail-attachment-failed", i18n.Str("name", shelf.FileName(a.Name, a.Part, a.Type))), fmt.Errorf("message %d: %w", id, err))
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
