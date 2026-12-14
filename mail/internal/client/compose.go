package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"

	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/shelf"
)

const (
	sendTimeout = 10 * time.Minute
	// autosaveDelay is how long after the last edit a message saves
	// itself as a draft.
	autosaveDelay = 2 * time.Second
	sendIcon      = "ld-send-symbolic"
	attachIcon    = "ld-paperclip-symbolic"
	removeIcon    = "ld-x-symbolic"
	composeIcon   = "ld-pencil-symbolic"
)

type seedKind uint8

const (
	seedNew seedKind = iota
	seedReply
	seedReplyAll
	seedForward
	seedDraft
)

type Seed struct {
	kind  seedKind
	id    int64
	mail  mailto.Mail
	files []Shelved
}

func NewMessage(m mailto.Mail) Seed { return Seed{kind: seedNew, mail: m} }

func NewMessageWith(m mailto.Mail, files []Shelved) Seed {
	return Seed{kind: seedNew, mail: m, files: files}
}

var answerSeeds = [len(mailapi.Answers)]seedKind{
	mailapi.AnswerReply: seedReply, mailapi.AnswerReplyAll: seedReplyAll, mailapi.AnswerForward: seedForward,
}

func Answering(how mailapi.Answer, id int64) Seed { return Seed{kind: answerSeeds[how], id: id} }

func Reply(id int64) Seed { return Answering(mailapi.AnswerReply, id) }

func ReplyAll(id int64) Seed { return Answering(mailapi.AnswerReplyAll, id) }

func Forward(id int64) Seed { return Answering(mailapi.AnswerForward, id) }

func Resume(id int64) Seed { return Seed{kind: seedDraft, id: id} }

type attached struct {
	name  string
	size  int64
	path  string
	media string
	part  mailapi.Part
}

func (a attached) local() bool { return a.path != "" }

type prepared struct {
	identities []mailapi.Identity
	identity   mailapi.Identity
	to, cc     []mailapi.Address
	bcc        []mailapi.Address
	subject    string
	doc        richtext.Doc
	reply      int64
	replaces   int64
	attached   []attached
}

var errNoIdentity = errors.New("no account to send from")

func partsOf(id int64, list []mailapi.Attachment) []attached {
	out := make([]attached, len(list))
	for i, a := range list {
		out[i] = attached{name: shelf.FileName(a.Name, a.Part), size: a.Size, part: mailapi.Part{Message: id, Part: a.Part}}
	}
	return out
}

func (s Seed) prepare(ctx context.Context, mail Mail, zone *time.Location) (prepared, error) {
	ids, err := mail.Identities(ctx)
	if err != nil {
		return prepared{}, err
	}
	if len(ids) == 0 {
		return prepared{}, errNoIdentity
	}
	p := prepared{identities: ids, identity: ids[0]}
	mine := func(addr string) bool {
		return slices.ContainsFunc(ids, func(id mailapi.Identity) bool { return sameAddress(id.Address, addr) })
	}
	switch s.kind {
	case seedNew:
		p.to, p.cc, p.bcc, p.subject = s.mail.To, s.mail.Cc, s.mail.Bcc, s.mail.Subject
		p.doc = richtext.FromPlain(s.mail.Body + signatureBlock(p.identity.Signature))
		p.attached = make([]attached, len(s.files))
		for i, f := range s.files {
			p.attached[i] = attached{name: f.Name, size: f.Size, path: f.Path, media: f.Media}
		}
	case seedReply, seedReplyAll, seedForward:
		env, err := mail.Envelope(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		b, err := mail.Body(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		p.identity, _ = identityFor(ids, env.Account, slices.Concat(env.To, env.Cc))
		sig := signatureBlock(p.identity.Signature)
		if s.kind == seedForward {
			p.subject = forwardSubject(env.Subject)
			p.doc = richtext.FromPlain("\n\n" + forwardHeader(env, zone) + "\n" + strings.TrimRight(mailto.PlainLines(b.Text), "\n") + "\n" + sig)
			p.attached = partsOf(s.id, b.Attachments)
			break
		}
		p.to = replyTo(env, mine)
		if s.kind == seedReplyAll {
			p.cc = replyCc(env, mine, p.to)
		}
		p.subject, p.reply = replySubject(env.Subject), s.id
		p.doc = richtext.FromPlain("\n\n" + attribution(env, zone) + "\n" + quoted(b.Text) + sig)
	case seedDraft:
		r, err := mail.Draft(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		d := r.Draft
		at := slices.IndexFunc(ids, func(id mailapi.Identity) bool { return id.Account == d.Account && sameAddress(id.Address, d.From) })
		if at >= 0 {
			p.identity = ids[at]
		} else {
			p.identity, _ = identityFor(ids, d.Account, nil)
		}
		p.to, p.cc, p.bcc, p.subject = d.To, d.Cc, d.Bcc, d.Subject
		if p.doc, err = draftText(d); err != nil {
			return prepared{}, err
		}
		p.reply, p.replaces = d.Reply, d.Replaces
		p.attached = partsOf(s.id, r.Attachments)
		for i := range p.attached {
			if at := slices.IndexFunc(d.Parts, func(pt mailapi.Part) bool { return pt.Part == p.attached[i].part.Part }); at >= 0 {
				p.attached[i].part = d.Parts[at]
			}
		}
	}
	return p, nil
}

// draftText is a draft's text as it was written: its HTML where it has
// one, else its plain text.
func draftText(d mailapi.Draft) (richtext.Doc, error) {
	if d.HTML == "" {
		return richtext.FromPlain(mailto.PlainLines(d.Text)), nil
	}
	doc, err := richtext.ParseHTML(d.HTML)
	if err != nil {
		return richtext.Doc{}, fmt.Errorf("the draft's HTML: %w", err)
	}
	return doc, nil
}

// composeSite is where a message is written: hold shows its pane, in
// place of the message written before, and reports it shown; release
// takes it away.
type composeSite interface {
	hold(m *composer) bool
	release(m *composer)
}

type composer struct {
	cfg        Config
	ctx        context.Context
	cancel     context.CancelFunc
	after      func(text string)
	site       composeSite
	root       *composePane
	heading    *widget.Label
	first      widget.Widget
	from       *widget.Dropdown
	to         *recipientField
	cc, bcc    optional
	subject    *widget.Entry
	text       *widget.RichEditor
	format     *formatting
	files      *widget.Box
	identities []mailapi.Identity
	identity   int
	attached   []attached
	reply      int64
	replaces   int64
	status     *widget.Label
	// edits counts the edits made; saved is the count the last draft
	// held. A message differing from its draft has edits past saved.
	edits, saved uint64
	stopSave     func()
	closeAfter   bool
	busy         bool
}

// composePane is the pane a message is written in. Ctrl+Enter sends
// it, so the field the keyboard is in never sees it as a new line, and
// files dropped on it are attached.
type composePane struct {
	*widget.Box
	dropped func(paths []string)
}

func (*composePane) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	return a == widget.KeyEnter && mods&widget.ModCtrl != 0
}

// DragEnter implements widget.DragEnterer: the pane takes files, and
// shows it while they are over it.
func (p *composePane) DragEnter(mimes []string, _ widget.Point) string {
	if !slices.Contains(mimes, transfer.MimeURIList) {
		return ""
	}
	p.SetClass(composeDropping, true)
	return transfer.MimeURIList
}

// DragLeave implements widget.DragLeaver.
func (p *composePane) DragLeave() { p.SetClass(composeDropping, false) }

// Drop implements widget.Dropper: the files dropped are attached.
func (p *composePane) Drop(_ string, data []byte, _ widget.Point) {
	p.DragLeave()
	if paths := transfer.FilePaths(transfer.ParseURIList(data)); len(paths) > 0 {
		p.dropped(paths)
	}
}

// composeDropping marks the pane while files are dragged over it.
const composeDropping = "mail-compose-dropping"

// dirty reports edits no draft holds yet.
func (m *composer) dirty() bool { return m.edits != m.saved }

// mark notes an edit and saves the message autosaveDelay after the last.
func (m *composer) mark() {
	m.edits++
	m.unschedule()
	m.stopSave = m.cfg.Host.After(autosaveDelay, m.autosave)
}

func (m *composer) unschedule() {
	if m.stopSave != nil {
		m.stopSave()
		m.stopSave = nil
	}
}

func (m *composer) life() context.Context { return m.ctx }

func (m *composer) host() Host { return m.cfg.Host }

// openComposer writes the message s seeds at site, after told what
// became of it.
func openComposer(cfg Config, s Seed, site composeSite, after func(text string)) {
	m := &composer{cfg: cfg, after: after, site: site}
	ctx, cancel := context.WithCancel(context.Background())
	m.ctx = ctx
	m.cancel = func() {
		m.unschedule()
		cancel()
		discardShelved(cfg, s.files)
	}
	off(m, func(ctx context.Context) (prepared, error) { return s.prepare(ctx, cfg.Mail, cfg.Zone) },
		func(p prepared, err error) {
			if err != nil {
				m.cancel()
				key := "mail-compose-failed"
				if errors.Is(err, errNoIdentity) {
					key = "mail-compose-no-account"
				}
				cfg.Log.Printf("mail: compose: %v", err)
				cfg.Host.Toast(locale.T().Get(key), nil)
				return
			}
			m.open(p)
		})
}

// optional is a recipient row shown only once it is wanted: it holds
// an address, or its button or key asked for it.
type optional struct {
	row    *widget.Box
	field  *recipientField
	button *widget.Button
}

func (o optional) show(shown bool) {
	o.row.SetVisible(shown)
	o.button.SetVisible(!shown)
}

// want shows the row and puts the keyboard in it.
func (m *composer) want(o optional) {
	o.show(true)
	m.focus(o.field.input)
}

// tookEscape reports an Esc a recipient field spent closing its
// suggestions, or the link row closing.
func (m *composer) tookEscape() bool {
	took := m.format.linkRow.tookEscape()
	for _, f := range m.recipients() {
		took = f.tookEscape() || took
	}
	return took
}

// revealButton is the small button beside To that shows a hidden row.
func (m *composer) revealButton(label string, a composerAction) *widget.Button {
	b := widget.NewButton(widget.NewLabel(m.cfg.face(styling.Body), label, 0), 0, 0)
	b.AddClass(css.Flat, "mail-compose-reveal")
	b.SetTooltip(a.tooltip())
	b.SetAccessibleName(a.tooltip())
	b.OnClick = func() { a.do(m) }
	return b
}

func identityLabel(id mailapi.Identity) string {
	return mailto.Format([]mailapi.Address{{Name: id.Name, Addr: id.Address}})
}

func (m *composer) open(p prepared) {
	t := locale.T()
	body := m.cfg.face(styling.Body)
	m.identities, m.attached, m.reply, m.replaces = p.identities, p.attached, p.reply, p.replaces
	m.identity = max(0, slices.Index(p.identities, p.identity))
	labels := make([]string, len(p.identities))
	for i, id := range p.identities {
		labels[i] = identityLabel(id)
	}
	m.from = widget.NewDropdown(body, labels, m.identity)
	m.from.SetAccessibleName(t.Get("mail-field-from"))
	m.from.OnSelect = m.chooseIdentity
	m.to = newRecipientField(m.cfg, m, t.Get("mail-field-to"), p.to, m.mark)
	m.cc = optional{field: newRecipientField(m.cfg, m, t.Get("mail-field-cc"), p.cc, m.mark)}
	m.bcc = optional{field: newRecipientField(m.cfg, m, t.Get("mail-field-bcc"), p.bcc, m.mark)}
	m.subject = widget.NewEntry(body, 0)
	m.subject.SetAccessibleName(t.Get("mail-field-subject"))
	m.subject.SetText(p.subject)
	m.heading = widget.NewLabel(m.cfg.face(styling.Body), "", 0)
	m.heading.AddClass("mail-compose-heading")
	m.heading.SetEllipsize(widget.EllipsizeEnd)
	m.subject.OnChanged = func(s string) {
		m.mark()
		m.heading.SetText(m.title())
	}
	m.text = widget.NewRichEditor(body, 0)
	m.text.SetVariants(m.variants())
	m.text.SetAccessibleName(t.Get("mail-compose-text"))
	m.text.SetDocument(p.doc)
	m.text.OnChanged = m.mark
	m.format = m.formatBar()
	m.text.OnSelectionChanged = m.syncFormat
	m.heading.SetText(m.title())
	m.cc.button = m.revealButton(t.Get("mail-field-cc"), ccKeys)
	m.bcc.button = m.revealButton(t.Get("mail-field-bcc"), bccKeys)
	m.root = &composePane{Box: widget.NewBox(widget.Column, 0, 0), dropped: m.attachPaths}
	m.root.AddClass("mail-compose")
	m.root.Append(m.header(), false)
	labelChars := 0
	for _, key := range fieldKeys {
		labelChars = max(labelChars, utf8.RuneCountInString(t.Get(key)))
	}
	row := func(key string, control widget.Widget, after ...widget.Widget) *widget.Box {
		r := widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceSM), 0)
		r.SetPadding(m.rowPadding())
		r.AddClass("mail-compose-row")
		label := widget.NewLabel(body, t.Get(key), 0)
		label.AddClass(css.DimLabel)
		label.SetWidthChars(labelChars)
		r.AppendAligned(label, false, widget.AlignCenter)
		r.AppendAligned(control, true, widget.AlignCenter)
		for _, w := range after {
			r.AppendAligned(w, false, widget.AlignCenter)
		}
		m.root.Append(r, false)
		return r
	}
	m.from.AddClass("mail-compose-field")
	m.subject.AddClass("mail-compose-field")
	row(fieldKeys[0], m.from)
	row(fieldKeys[1], m.to.root, m.cc.button, m.bcc.button)
	m.cc.row = row(fieldKeys[2], m.cc.field.root)
	m.bcc.row = row(fieldKeys[3], m.bcc.field.root)
	row(fieldKeys[4], m.subject)
	m.cc.show(len(p.cc) > 0)
	m.bcc.show(len(p.bcc) > 0)
	m.files = widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceSM), m.cfg.space(tokens.SpaceXS))
	m.files.AddClass("mail-compose-attachments")
	m.files.SetAccessibleName(t.Get("mail-attachments"))
	m.root.Append(m.files, false)
	m.root.Append(m.format.bar, false)
	m.root.Append(m.format.linkRow, false)
	m.text.AddClass("mail-compose-body")
	scroll := widget.NewScroll(m.text)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY = true, true, true
	m.root.Append(scroll, true)
	m.root.Append(m.footer(), false)
	m.relistFiles()
	m.syncFormat()
	m.unschedule()
	m.saved = m.edits
	m.first = m.text
	if len(p.to) == 0 {
		m.first = m.to.input
	}
	if m.site.hold(m) {
		m.focusFirst()
	}
}

// rowPadding is the padding of a row of the message's fields.
func (m *composer) rowPadding() render.Insets {
	return render.Insets{Left: m.cfg.space(tokens.SpaceSM), Right: m.cfg.space(tokens.SpaceSM), Top: m.cfg.space(tokens.SpaceXS), Bottom: m.cfg.space(tokens.SpaceXS)}
}

// variants are the faces bold and italic text sets in.
func (m *composer) variants() widget.VariantFunc { return app.FontVariantsOf(m.cfg.Font) }

// focusFirst puts the keyboard where writing the message starts: its
// To field until it has a recipient, then its text.
func (m *composer) focusFirst() { m.focus(m.first) }

// fieldKeys name the message's fields in the order they show.
var fieldKeys = [...]string{"mail-field-from", "mail-field-to", "mail-field-cc", "mail-field-bcc", "mail-field-subject"}

// header names the message, says whether its draft is saved, and
// closes it.
func (m *composer) header() *widget.Box {
	h := widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceSM), m.cfg.space(tokens.SpaceSM))
	h.AddClass("mail-compose-header")
	h.AppendAligned(m.heading, true, widget.AlignCenter)
	m.status = widget.NewLabel(m.cfg.face(styling.Caption), "", 0)
	m.status.AddClass("mail-compose-status", css.DimLabel)
	h.AppendAligned(m.status, false, widget.AlignCenter)
	h.AppendAligned(m.iconButton(removeIcon, locale.T().Get("mail-close"), closeKeys.tooltip(), m.close), false, widget.AlignCenter)
	return h
}

// footer sends the message, attaches files to it, and throws it away.
func (m *composer) footer() *widget.Box {
	f := widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceSM), m.cfg.space(tokens.SpaceSM))
	f.AddClass("mail-compose-footer")
	send := widget.NewButton(widget.NewButtonContent(m.cfg.face(styling.Body), sendIcon, locale.T().Get("mail-compose-send")), 0, 0)
	send.AddClass(css.SuggestedAction, css.Pill)
	send.SetTooltip(sendKeys.tooltip())
	send.SetAccessibleName(locale.T().Get("mail-compose-send"))
	send.OnClick = m.send
	f.AppendAligned(send, false, widget.AlignCenter)
	t := locale.T()
	f.AppendAligned(m.iconButton(attachIcon, t.Get("mail-compose-attach"), attachKeys.tooltip(), m.attach), false, widget.AlignCenter)
	f.Append(widget.NewSpacer(0, 0), true)
	f.AppendAligned(m.iconButton(trashIcon, t.Get("mail-compose-discard"), t.Get("mail-compose-discard-tooltip"), m.askDiscard), false, widget.AlignCenter)
	return f
}

func (m *composer) iconButton(icon, name, tip string, do func()) *widget.Button {
	b := widget.NewButton(m.cfg.icon(icon), 0, 0)
	b.AddClass(css.Flat, css.Icon)
	b.SetTooltip(tip)
	b.SetAccessibleName(name)
	b.OnClick = do
	return b
}

func (m *composer) focus(w widget.Widget) {
	if err := m.cfg.Host.Focus(w); err != nil {
		m.cfg.Log.Printf("mail: focus the message being written: %v", err)
	}
}

func (m *composer) toast(text string) { m.cfg.Host.Toast(text, nil) }

// closed is the message's pane gone: nothing it started goes on.
func (m *composer) closed() {
	m.cancel()
	m.site.release(m)
}

func (m *composer) title() string {
	if s := strings.TrimSpace(m.subject.Text()); s != "" {
		return s
	}
	return locale.T().Get("mail-compose-title")
}

func (m *composer) chooseIdentity(i int) {
	if i < 0 || i >= len(m.identities) || i == m.identity {
		return
	}
	old := m.identities[m.identity]
	m.identity = i
	m.text.SetDocument(withSignature(m.text.Document(), old.Signature, m.identities[i].Signature))
	m.mark()
}

func (m *composer) relistFiles() {
	m.files.Clear()
	m.files.SetVisible(len(m.attached) > 0)
	t := locale.T()
	small := m.cfg.face(styling.Caption)
	for i, a := range m.attached {
		size := i18n.Shell().ByteSize(uint64(max(a.size, 0)))
		row := widget.NewBox(widget.Row, m.cfg.space(tokens.SpaceXS), 0)
		row.AppendAligned(m.cfg.icon(attachmentIcon), false, widget.AlignCenter)
		label := widget.NewLabel(small, a.name+" ("+size+")", 0)
		label.SetEllipsize(widget.EllipsizeMiddle)
		label.SetMaxWidthChars(nameChars / 2)
		row.AppendAligned(label, false, widget.AlignCenter)
		remove := widget.NewButton(m.cfg.icon(removeIcon), 0, 0)
		remove.AddClass(css.Ghost, css.Icon, css.Small)
		remove.SetTooltip(t.Get("mail-compose-remove", i18n.Str("name", a.name)))
		remove.SetAccessibleName(t.Get("mail-compose-remove", i18n.Str("name", a.name)))
		remove.OnClick = func() { m.remove(i) }
		row.AppendAligned(remove, false, widget.AlignCenter)
		m.files.AppendAligned(row, false, widget.AlignCenter)
	}
}

func (m *composer) remove(i int) {
	if i < 0 || i >= len(m.attached) {
		return
	}
	m.attached = slices.Delete(m.attached, i, i+1)
	m.mark()
	m.relistFiles()
}

func (m *composer) attach() {
	m.cfg.Host.ChooseFiles(locale.T().Get("mail-compose-attach"), m.attachPaths)
}

// attachedSize is how many bytes the attachments hold.
func attachedSize(list []attached) int64 {
	var n int64
	for _, a := range list {
		n += max(a.size, 0)
	}
	return n
}

// attachPaths attaches the files at paths, none of them where one cannot
// be read or they would make the message carry more than one carries.
func (m *composer) attachPaths(paths []string) {
	off(m, func(context.Context) ([]attached, error) {
		out := make([]attached, 0, len(paths))
		for _, p := range paths {
			f, err := m.cfg.Files.Inspect(p)
			if err != nil {
				return nil, err
			}
			out = append(out, attached{name: filepath.Base(p), size: f.Size, path: p, media: f.Media})
		}
		return out, nil
	}, func(more []attached, err error) {
		if err != nil {
			m.fail("mail-compose-attach-failed", err)
			return
		}
		if size := attachedSize(m.attached) + attachedSize(more); size > compose.MaxAttached {
			m.fail("mail-compose-attach-failed", fmt.Errorf("attach %q: %d bytes of attachments: %w", paths, size, errTooLarge))
			return
		}
		m.attached = append(m.attached, more...)
		m.mark()
		m.relistFiles()
	})
}

// fail logs err and says in a toast what failed: key, or that the
// message is too large where that is why.
func (m *composer) fail(key string, err error) {
	m.cfg.Log.Printf("mail: %v", err)
	if errors.Is(err, errTooLarge) || mailapi.TooLarge(err) {
		m.toast(locale.T().Get("mail-compose-too-large", i18n.Str("size", i18n.Shell().ByteSize(compose.MaxAttached))))
		return
	}
	m.toast(locale.T().Get(key))
}

type fieldError struct {
	field *recipientField
	err   error
}

func (m *composer) recipients() [3]*recipientField {
	return [...]*recipientField{m.to, m.cc.field, m.bcc.field}
}

func (m *composer) draft() (mailapi.Draft, *fieldError) {
	var lists [3][]mailapi.Address
	for i, f := range m.recipients() {
		list, err := f.addresses()
		if err != nil {
			return mailapi.Draft{}, &fieldError{field: f, err: err}
		}
		lists[i] = list
	}
	id := m.identities[m.identity]
	doc := m.text.Document()
	d := mailapi.Draft{
		Account: id.Account, From: id.Address, To: lists[0], Cc: lists[1], Bcc: lists[2],
		Subject: m.subject.Text(), Text: doc.Plain(), Reply: m.reply, Replaces: m.replaces,
		Parts: []mailapi.Part{}, Files: []mailapi.File{},
	}
	if doc.Formatted() {
		d.HTML = doc.HTML()
	}
	for _, a := range m.attached {
		if !a.local() {
			d.Parts = append(d.Parts, a.part)
		}
	}
	return d, nil
}

func (m *composer) invalid(fe *fieldError) {
	m.cfg.Log.Printf("mail: compose: %v", fe.err)
	m.toast(locale.T().Get("mail-compose-bad-address", i18n.Str("field", fe.field.name)))
	m.focus(fe.field.input)
}

type outgoing struct {
	draft mailapi.Draft
	local []attached
}

func deliver[T any](ctx context.Context, files LocalFiles, out outgoing, call func(ctx context.Context, d mailapi.Draft) (T, error)) (T, error) {
	var zero T
	opened := make([]*os.File, 0, len(out.local))
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()
	d := out.draft
	for _, a := range out.local {
		f, err := files.Open(a.path)
		if err != nil {
			return zero, err
		}
		opened = append(opened, f)
		d.Files = append(d.Files, mailapi.File{Name: a.name, Type: a.media, Data: dbus.UnixFD(intconv.Must[int32](f.Fd()))})
	}
	return call(ctx, d)
}

// pending is the message as it would go out now, or the field whose
// addresses do not read.
func (m *composer) pending() (outgoing, *fieldError) {
	d, fe := m.draft()
	if fe != nil {
		return outgoing{}, fe
	}
	local := slices.DeleteFunc(slices.Clone(m.attached), func(a attached) bool { return !a.local() })
	return outgoing{draft: d, local: local}, nil
}

func (m *composer) ready() (outgoing, bool) {
	if m.busy {
		return outgoing{}, false
	}
	out, fe := m.pending()
	if fe != nil {
		m.invalid(fe)
		return outgoing{}, false
	}
	return out, true
}

func (m *composer) send() {
	out, ok := m.ready()
	if !ok {
		return
	}
	if d := out.draft; len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		m.toast(locale.T().Get("mail-compose-no-recipient"))
		m.focus(m.to.input)
		return
	}
	m.busy = true
	offFor(m, sendTimeout, func(ctx context.Context) ([]string, error) {
		return deliver(ctx, m.cfg.Files, out, m.cfg.Mail.Send)
	}, func(problems []string, err error) {
		m.busy = false
		if err != nil {
			m.fail("mail-compose-send-failed", err)
			return
		}
		key := "mail-compose-sent"
		if len(problems) > 0 {
			key = "mail-compose-sent-incomplete"
			m.cfg.Log.Printf("mail: sent, but: %s", strings.Join(problems, "; "))
		}
		m.finish(locale.T().Get(key))
	})
}

// save saves the message as a draft when asked to, and says so.
func (m *composer) save() {
	out, ok := m.ready()
	if !ok {
		return
	}
	m.persist(out, func() { m.toast(locale.T().Get("mail-compose-saved")) })
}

// autosave saves the edits no draft holds yet, unless a send or save
// is under way, after which it tries again, or an address does not
// read yet, which the next edit saves.
func (m *composer) autosave() {
	m.stopSave = nil
	if !m.dirty() {
		return
	}
	if m.busy {
		m.stopSave = m.cfg.Host.After(autosaveDelay, m.autosave)
		return
	}
	out, fe := m.pending()
	if fe != nil {
		return
	}
	m.persist(out, func() {})
}

// persist saves out as the message's draft, replacing the one before,
// then runs then; a close asked for meanwhile closes once the draft
// holds every edit.
func (m *composer) persist(out outgoing, then func()) {
	m.unschedule()
	m.busy = true
	held := m.edits
	m.status.SetText(locale.T().Get("mail-compose-saving"))
	offFor(m, sendTimeout, func(ctx context.Context) (mailapi.Saved, error) {
		return deliver(ctx, m.cfg.Files, out, m.cfg.Mail.SaveDraft)
	}, func(saved mailapi.Saved, err error) {
		m.busy = false
		if err != nil {
			m.status.SetText("")
			m.closeAfter = false
			m.fail("mail-compose-save-failed", err)
			return
		}
		if len(saved.Problems) > 0 {
			m.cfg.Log.Printf("mail: draft saved, but: %s", strings.Join(saved.Problems, "; "))
		}
		if saved.ID != 0 {
			m.replaces = saved.ID
			if len(saved.Parts) == len(m.attached) {
				for i := range m.attached {
					m.attached[i].part, m.attached[i].path, m.attached[i].media = saved.Parts[i], "", ""
				}
			}
		}
		m.saved = held
		m.status.SetText(locale.T().Get("mail-compose-saved"))
		m.after("")
		then()
		if m.closeAfter {
			m.closeAfter = false
			m.close()
		}
	})
}

func (m *composer) finish(text string) {
	m.saved = m.edits
	m.closed()
	m.after(text)
}

// closing lets the message close once a draft holds every edit: it
// saves them first, and asks to discard a message whose addresses do
// not read, which no draft can hold.
func (m *composer) closing() bool {
	if !m.dirty() {
		return true
	}
	if m.busy {
		m.closeAfter = true
		return false
	}
	out, fe := m.pending()
	if fe != nil {
		m.askDiscard()
		return false
	}
	m.persist(out, m.close)
	return false
}

// askDiscard deletes the message and its draft once the user agrees.
func (m *composer) askDiscard() {
	t := locale.T()
	m.cfg.Host.Confirm(Confirmation{
		Title: t.Get("mail-compose-discard-title"), Body: t.Get("mail-compose-discard-body"), Verb: t.Get("mail-compose-discard"),
		Yes: m.discard,
	})
}

func (m *composer) discard() {
	m.unschedule()
	m.saved, m.closeAfter = m.edits, false
	if draft := m.replaces; draft != 0 {
		cfg := m.cfg
		cfg.Host.Spawn(func() {
			ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
			defer cancel()
			if err := cfg.Mail.Delete(ctx, []int64{draft}); err != nil {
				cfg.Log.Printf("mail: delete the draft %d: %v", draft, err)
			}
		})
	}
	m.closed()
}

// close closes the message once closing lets it.
func (m *composer) close() {
	if m.closing() {
		m.closed()
	}
}

type composerAction struct {
	tip  string
	keys []chord
	do   func(m *composer)
}

func (a composerAction) tooltip() string { return shortcutTip(locale.T().Get(a.tip), a.keys) }

var (
	sendKeys   = composerAction{"mail-compose-send-tooltip", []chord{ctrl(xkb.KeyReturn), ctrl(xkb.KeyKPEnter)}, (*composer).send}
	saveKeys   = composerAction{"", []chord{ctrl('s')}, (*composer).save}
	attachKeys = composerAction{"mail-compose-attach-tooltip", []chord{ctrlShift('a')}, (*composer).attach}
	ccKeys     = composerAction{"mail-compose-cc-tooltip", []chord{ctrlShift('c')}, func(m *composer) { m.want(m.cc) }}
	bccKeys    = composerAction{"mail-compose-bcc-tooltip", []chord{ctrlShift('b')}, func(m *composer) { m.want(m.bcc) }}
	escapeKeys = composerAction{"", []chord{plain(xkb.KeyEscape)}, func(m *composer) {
		if !m.tookEscape() {
			m.close()
		}
	}}
	closeKeys = composerAction{"mail-compose-close-tooltip", []chord{ctrl('w')}, (*composer).close}
)

var composerActions = []composerAction{sendKeys, saveKeys, attachKeys, ccKeys, bccKeys, escapeKeys, closeKeys, boldKeys, italicKeys, underlineKeys, linkKeys}

// key acts on a key pressed while the keyboard is in the message.
func (m *composer) key(sym xkb.Keysym, mods app.Mods) {
	for _, a := range composerActions {
		if matching(a.keys, sym, mods) {
			a.do(m)
			return
		}
	}
}
