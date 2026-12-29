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

	"github.com/stubbedev/lys/contacts/called"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/answer"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/recipients"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	// autosaveDelay is how long after the last edit a message saves
	// itself as a draft.
	autosaveDelay = 2 * time.Second
	sendIcon      = symbolic.Send
	attachIcon    = symbolic.Paperclip
	composeIcon   = symbolic.Pencil
	// leastText is the least height the message's text keeps, which
	// the panes around it give before they shrink it.
	leastText   = tokens.Rem(8)
	pictureIcon = symbolic.Image
)

type seedKind uint8

const (
	seedNew seedKind = iota
	seedAnswer
	seedDraft
)

type Seed struct {
	kind seedKind
	// how is how a seedAnswer answers message id.
	how   mailapi.Answer
	id    int64
	mail  mailto.Mail
	files []Shelved
}

func NewMessage(m mailto.Mail) Seed { return Seed{kind: seedNew, mail: m} }

func NewMessageWith(m mailto.Mail, files []Shelved) Seed {
	return Seed{kind: seedNew, mail: m, files: files}
}

func Answering(how mailapi.Answer, id int64) Seed { return Seed{kind: seedAnswer, how: how, id: id} }

func Reply(id int64) Seed { return Answering(mailapi.AnswerReply, id) }

func ReplyAll(id int64) Seed { return Answering(mailapi.AnswerReplyAll, id) }

func Forward(id int64) Seed { return Answering(mailapi.AnswerForward, id) }

func Resume(id int64) Seed { return Seed{kind: seedDraft, id: id} }

// attached is a file the message carries: a local one at path, or part
// of a stored message. Where its text shows it, it goes inline under
// cid; where it does not, it goes attached if file, else not at all,
// so a picture taken out of the text comes back with an undo.
type attached struct {
	name  string
	size  int64
	path  string
	media string
	part  mailapi.Part
	cid   string
	file  bool
}

func (a *attached) local() bool { return a.path != "" }

type prepared struct {
	identities []mailapi.Identity
	identity   mailapi.Identity
	to, cc     []mailapi.Address
	bcc        []mailapi.Address
	subject    string
	doc        richtext.Doc
	forward    *forwarded
	reply      int64
	replaces   int64
	attached   []*attached
}

func partsOf(id int64, list []mailapi.Attachment) []*attached {
	out := make([]*attached, len(list))
	for i, a := range list {
		out[i] = &attached{name: shelf.FileName(a.Name, a.Part, a.Type), size: a.Size, media: a.Type, part: mailapi.Part{Message: id, Part: a.Part}, cid: a.ContentID, file: true}
	}
	return out
}

func (s Seed) prepare(ctx context.Context, mail Mail, zone *time.Location) (prepared, error) {
	ids, err := mail.Identities(ctx)
	if err != nil {
		return prepared{}, err
	}
	if len(ids) == 0 {
		return prepared{}, answer.ErrNoIdentity
	}
	p := prepared{identities: ids, identity: ids[0]}
	switch s.kind {
	case seedNew:
		p.to, p.cc, p.bcc, p.subject = s.mail.To, s.mail.Cc, s.mail.Bcc, s.mail.Subject
		p.doc = richtext.FromPlain(s.mail.Body + answer.SignatureBlock(p.identity.Signature))
		p.attached = make([]*attached, len(s.files))
		for i, f := range s.files {
			p.attached[i] = &attached{name: f.Name, size: f.Size, path: f.Path, media: f.Media, file: true}
		}
	case seedAnswer:
		env, err := mail.Envelope(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		b, err := mail.Body(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		original := answer.Original{Envelope: env, Body: b, Identities: ids}
		if p.identity, err = original.Identity(); err != nil {
			return prepared{}, err
		}
		answered := original.Answer(s.how, p.identity, answerWords(zone))
		p.to, p.cc, p.subject, p.reply = answered.To, answered.Cc, answered.Subject, answered.Reply
		if s.how == mailapi.AnswerForward && b.HTML != "" {
			f, err := body.NewForward(b.HTML)
			if err != nil {
				return prepared{}, fmt.Errorf("forward message %d: %w", s.id, err)
			}
			p.forward = &forwarded{Forward: f, id: s.id, subject: env.Subject, whole: true}
			p.doc = richtext.FromPlain(answerRoom + answered.Signature + "\n" + answered.Above)
		} else if p.doc, err = answerText(answered, b); err != nil {
			return prepared{}, fmt.Errorf("answer message %d: %w", s.id, err)
		}
		p.attached = answerParts(slices.Concat(pictureIDs(p.doc), p.forward.pictures()), partsOf(s.id, b.Attachments), partsOf(s.id, answered.Attachments))
		p.doc = heldText(p.doc, p.attached)
	case seedDraft:
		r, err := mail.Draft(ctx, s.id)
		if err != nil {
			return prepared{}, err
		}
		d, f, err := forwardedOf(r.Draft)
		if err != nil {
			return prepared{}, fmt.Errorf("resume draft %d: %w", s.id, err)
		}
		p.forward = f
		at := slices.IndexFunc(ids, func(id mailapi.Identity) bool {
			return id.Account == d.Account && answer.SameAddress(id.Address, d.From)
		})
		if at >= 0 {
			p.identity = ids[at]
		} else {
			if p.identity, err = answer.IdentityFor(ids, d.Account, nil); err != nil {
				return prepared{}, err
			}
		}
		p.to, p.cc, p.bcc, p.subject = d.To, d.Cc, d.Bcc, d.Subject
		if p.doc, err = draftText(d); err != nil {
			return prepared{}, err
		}
		p.reply, p.replaces = d.Reply, d.Replaces
		p.attached = resumedParts(slices.Concat(pictureIDs(p.doc), f.pictures()), partsOf(s.id, r.Attachments), d.Parts)
		p.doc = heldText(p.doc, p.attached)
	}
	return p, nil
}

// answerRoom is the room an answer begins with, for its text.
const answerRoom = "\n\n"

// answerText is what an answer to the message of b begins with: room for its
// text, and below that the message, formatted as it was where it has HTML,
// quoted in a reply.
func answerText(a answer.Message, b mailapi.Body) (richtext.Doc, error) {
	if b.HTML == "" {
		return richtext.FromPlain(answerRoom + a.Below()), nil
	}
	original, err := richtext.ParseHTML(b.HTML)
	if err != nil {
		return richtext.Doc{}, err
	}
	original = original.Trimmed()
	if a.Reply != 0 {
		original = original.Quoted()
	}
	return richtext.Join(richtext.FromPlain(answerRoom+a.Above), original, richtext.FromPlain(a.Signature)), nil
}

// answerParts are the parts of the message answered that go along: those of
// all that the answer shows as a picture, by the Content-IDs named, and those of
// along, attached.
func answerParts(named []string, all, along []*attached) []*attached {
	shown := shownOf(named, all)
	out := slices.DeleteFunc(all, func(a *attached) bool { return !shown[a.cid] })
	for _, a := range out {
		a.file = false
	}
	for _, a := range along {
		if !shown[a.cid] {
			out = append(out, a)
		}
	}
	return out
}

// resumedParts are the parts of a draft resumed: each as the draft names it,
// under the Content-ID it goes by, attached where the draft does not show it as
// a picture, by the Content-IDs named.
func resumedParts(named []string, list []*attached, parts []mailapi.Part) []*attached {
	for _, a := range list {
		if at := slices.IndexFunc(parts, func(pt mailapi.Part) bool { return pt.Part == a.part.Part }); at >= 0 {
			a.part = mailapi.Part{Message: parts[at].Message, Part: parts[at].Part}
			a.cid = parts[at].ContentID
		}
	}
	shown := shownOf(named, list)
	for _, a := range list {
		a.file = !shown[a.cid]
	}
	return list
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
	names      *called.Names
	ctx        context.Context
	cancel     context.CancelFunc
	after      func(text string)
	site       composeSite
	root       *composePane
	heading    *widget.Label
	first      widget.Widget
	from       *widget.Dropdown
	to         *recipients.Field
	cc, bcc    optional
	subject    *widget.Entry
	text       *widget.BlockEditor
	textPane   *textDrop
	format     *formatting
	files      *widget.Box
	identities []mailapi.Identity
	identity   int
	attached   []*attached
	// shown are the Content-IDs of the pictures the text shows.
	shown []string
	// forward is the message forwarded below the text, nil for none, and
	// forwardPane where it shows, nil for a message that never had one.
	forward     *forwarded
	forwardPane *forwardPane
	reply       int64
	replaces    int64
	status      *widget.Label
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
	fileDrop
}

func (*composePane) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	return a == widget.KeyEnter && mods&widget.ModCtrl != 0
}

// fileDrop takes files dropped on the widget it marks while they are
// over it.
type fileDrop struct {
	mark    interface{ SetClass(name string, on bool) }
	dropped func(paths []string, at widget.Point)
}

// DragEnter implements widget.DragEnterer: files are taken, and shown
// taken while they are over it.
func (d fileDrop) DragEnter(mimes []string, _ widget.Point) string {
	if !slices.Contains(mimes, mediatype.URIList) {
		return ""
	}
	d.mark.SetClass(composeDropping, true)
	return mediatype.URIList
}

// DragLeave implements widget.DragLeaver.
func (d fileDrop) DragLeave() { d.mark.SetClass(composeDropping, false) }

// Drop implements widget.Dropper: the files dropped go to dropped.
func (d fileDrop) Drop(_ string, data []byte, at widget.Point) {
	d.DragLeave()
	if paths := transfer.FilePaths(transfer.ParseURIList(data)); len(paths) > 0 {
		d.dropped(paths, at)
	}
}

// composeDropping marks what files are dragged over.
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
	m.names = called.New(called.Config{Book: cfg.Contacts, Life: ctx, Loop: cfg.Host, Log: cfg.Log})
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
				if errors.Is(err, answer.ErrNoIdentity) {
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
	field  *recipients.Field
	button *widget.Button
}

func (o optional) show(shown bool) {
	o.row.SetVisible(shown)
	o.button.SetVisible(!shown)
}

// want shows the row and puts the keyboard in it.
func (m *composer) want(o optional) {
	o.show(true)
	m.focus(o.field.Input)
}

// tookEscape reports an Esc a recipient field spent closing its
// suggestions, or the link row closing.
func (m *composer) tookEscape() bool {
	took := m.format.linkRow.tookEscape()
	for _, f := range m.recipients() {
		took = f.TookEscape() || took
	}
	return took
}

// revealButton is the small button beside To that shows a hidden row.
func (m *composer) revealButton(label string, a composerAction) *widget.Button {
	b := widget.NewButton(widget.NewLabel(m.cfg.Face(styling.Body), label, 0), 0, 0)
	b.AddClass(css.Flat, "mail-compose-reveal")
	b.SetTooltip(a.tooltip())
	b.SetAccessibleName(a.tooltip())
	b.OnClick = func() { a.do(m) }
	return b
}

func identityLabel(id mailapi.Identity) string {
	return mailto.Format([]mailapi.Address{{Name: id.Name, Addr: id.Address}})
}

func (m *composer) recipientField(name string, seed []mailapi.Address) *recipients.Field {
	t := locale.T()
	label := t.Get(name)
	return recipients.New(recipients.Config{
		Metrics: m.cfg.Metrics,
		Words: recipients.Words{
			Name: label, Suggestions: t.Get("mail-compose-suggestions", i18n.Str("field", label)),
			Remove: func(who string) string { return t.Get("mail-compose-remove", i18n.Str("name", who)) },
		},
		Life: m.life(), Loop: m.host(), Log: m.cfg.Log, People: m.cfg.Contacts, Names: m.names, Popover: m.cfg.Host.Popover,
		Menu:    func(a mailapi.Address) []widget.MenuItem { return []widget.MenuItem{m.cfg.copyAddressItem(a)} },
		Label:   answer.DisplayName,
		Changed: m.mark,
	}, seed)
}

func (m *composer) open(p prepared) {
	t := locale.T()
	body := m.cfg.Face(styling.Body)
	m.identities, m.attached, m.forward, m.reply, m.replaces = p.identities, p.attached, p.forward, p.reply, p.replaces
	m.identity = max(0, slices.Index(p.identities, p.identity))
	labels := make([]string, len(p.identities))
	for i, id := range p.identities {
		labels[i] = identityLabel(id)
	}
	m.from = widget.NewDropdown(body, labels, m.identity)
	m.from.SetAccessibleName(t.Get("mail-field-from"))
	m.from.OnSelect = m.chooseIdentity
	m.to = m.recipientField("mail-field-to", p.to)
	m.cc = optional{field: m.recipientField("mail-field-cc", p.cc)}
	m.bcc = optional{field: m.recipientField("mail-field-bcc", p.bcc)}
	m.subject = widget.NewEntry(body, 0)
	m.subject.SetAccessibleName(t.Get("mail-field-subject"))
	m.subject.SetText(p.subject)
	m.heading = widget.NewLabel(m.cfg.Face(styling.Body), "", 0)
	m.heading.AddClass("mail-compose-heading")
	m.heading.SetEllipsize(widget.EllipsizeEnd)
	m.subject.OnChanged = func(s string) {
		m.mark()
		m.heading.SetText(m.title())
	}
	m.text = widget.NewBlockEditor(body, 0)
	m.text.SetVariants(m.variants())
	m.text.SetAccessibleName(t.Get("mail-compose-text"))
	m.text.SetDocument(p.doc)
	m.shown = pictureIDs(p.doc)
	m.text.OnChanged = m.edited
	m.format = m.formatBar()
	m.text.OnSelectionChanged = m.syncFormat
	m.heading.SetText(m.title())
	m.cc.button = m.revealButton(t.Get("mail-field-cc"), ccKeys)
	m.bcc.button = m.revealButton(t.Get("mail-field-bcc"), bccKeys)
	box := widget.NewBox(widget.Column, 0, 0)
	m.root = &composePane{Box: box, mark: box, dropped: func(paths []string, _ widget.Point) { m.attachPaths(paths) }}
	m.root.AddClass("mail-compose")
	m.root.Append(m.header(), false)
	labelChars := 0
	for _, key := range fieldKeys {
		labelChars = max(labelChars, utf8.RuneCountInString(t.Get(key)))
	}
	row := func(key string, control widget.Widget, after ...widget.Widget) *widget.Box {
		r := widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceSM), 0)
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
	row(fieldKeys[1], m.to.Root, m.cc.button, m.bcc.button)
	m.cc.row = row(fieldKeys[2], m.cc.field.Root)
	m.bcc.row = row(fieldKeys[3], m.bcc.field.Root)
	row(fieldKeys[4], m.subject)
	m.cc.show(len(p.cc) > 0)
	m.bcc.show(len(p.bcc) > 0)
	m.files = widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceSM), m.cfg.Space(tokens.SpaceXS))
	m.files.AddClass("mail-compose-attachments")
	m.files.SetAccessibleName(t.Get("mail-attachments"))
	m.root.Append(m.files, false)
	m.root.Append(m.format.bar, false)
	m.root.Append(m.format.linkRow, false)
	m.text.AddClass("mail-compose-body")
	m.textPane = m.newTextDrop()
	m.root.Append(m.textPane, true)
	if m.forward != nil {
		m.forwardPane = m.newForwardPane()
		m.root.Append(m.forwardPane.root, true)
		m.showForwarded()
	}
	m.root.Append(m.footer(), false)
	m.relistFiles()
	for _, p := range m.text.Document().Pictures() {
		if a := m.holding(p.ID()); a != nil {
			m.showPixels(a, p)
		}
	}
	m.syncFormat()
	m.unschedule()
	m.saved = m.edits
	m.first = m.text
	if len(p.to) == 0 {
		m.first = m.to.Input
	}
	if m.site.hold(m) {
		m.focusFirst()
	}
}

// rowPadding is the padding of a row of the message's fields.
func (m *composer) rowPadding() render.Insets {
	return render.Insets{Left: m.cfg.Space(tokens.SpaceSM), Right: m.cfg.Space(tokens.SpaceSM), Top: m.cfg.Space(tokens.SpaceXS), Bottom: m.cfg.Space(tokens.SpaceXS)}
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
	h := widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceSM), m.cfg.Space(tokens.SpaceSM))
	h.AddClass("mail-compose-header")
	h.AppendAligned(m.heading, true, widget.AlignCenter)
	m.status = widget.NewLabel(m.cfg.Face(styling.Caption), "", 0)
	m.status.AddClass("mail-compose-status", css.DimLabel)
	h.AppendAligned(m.status, false, widget.AlignCenter)
	h.AppendAligned(m.iconButton(symbolic.Close, locale.T().Get("mail-close"), closeKeys.tooltip(), m.close), false, widget.AlignCenter)
	return h
}

// footer sends the message, attaches files to it, and throws it away.
func (m *composer) footer() *widget.Box {
	f := widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceSM), m.cfg.Space(tokens.SpaceSM))
	f.AddClass("mail-compose-footer")
	send := widget.NewButton(widget.NewButtonContent(m.cfg.Face(styling.Body), sendIcon, locale.T().Get("mail-compose-send")), 0, 0)
	send.AddClass(css.SuggestedAction, css.Pill)
	send.SetTooltip(sendKeys.tooltip())
	send.SetAccessibleName(locale.T().Get("mail-compose-send"))
	send.OnClick = m.send
	f.AppendAligned(send, false, widget.AlignCenter)
	t := locale.T()
	f.AppendAligned(m.iconButton(attachIcon, t.Get("mail-compose-attach"), attachKeys.tooltip(), m.attach), false, widget.AlignCenter)
	f.Append(widget.NewSpacer(0, 0), true)
	f.AppendAligned(m.iconButton(symbolic.Delete, t.Get("mail-compose-discard"), t.Get("mail-compose-discard-tooltip"), m.askDiscard), false, widget.AlignCenter)
	return f
}

func (m *composer) iconButton(icon, name, tip string, do func()) *widget.Button {
	b := widget.NewButton(m.cfg.Icon(icon), 0, 0)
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
	if m.forwardPane != nil {
		if err := m.forwardPane.close(); err != nil {
			m.cfg.Log.Printf("mail: close the message forwarded: %v", err)
		}
	}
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

// listed are the files attached, not shown in the text.
func (m *composer) listed() []*attached {
	return slices.DeleteFunc(slices.Clone(m.attached), func(a *attached) bool {
		return !a.file || slices.Contains(m.shown, a.cid) || slices.Contains(m.forward.pictures(), a.cid)
	})
}

func (m *composer) relistFiles() {
	m.files.Clear()
	listed := m.listed()
	m.files.SetVisible(len(listed) > 0)
	t := locale.T()
	small := m.cfg.Face(styling.Caption)
	for _, a := range listed {
		size := shelllocale.Desktop().ByteSize(uint64(max(a.size, 0)))
		row := widget.NewBox(widget.Row, m.cfg.Space(tokens.SpaceXS), 0)
		row.AppendAligned(m.cfg.Icon(attachmentIcon), false, widget.AlignCenter)
		label := widget.NewLabel(small, a.name+" ("+size+")", 0)
		label.SetEllipsize(widget.EllipsizeMiddle)
		label.SetMaxWidthChars(nameChars / 2)
		row.AppendAligned(label, false, widget.AlignCenter)
		if body.IsPicture(a.media) {
			show := widget.NewButton(m.cfg.Icon(pictureIcon), 0, 0)
			show.AddClass(css.Ghost, css.Icon, css.Small)
			show.SetTooltip(t.Get("mail-compose-show-inline", i18n.Str("name", a.name)))
			show.SetAccessibleName(t.Get("mail-compose-show-inline", i18n.Str("name", a.name)))
			show.OnClick = func() { m.showInText(a) }
			row.AppendAligned(show, false, widget.AlignCenter)
		}
		remove := widget.NewButton(m.cfg.Icon(symbolic.Close), 0, 0)
		remove.AddClass(css.Ghost, css.Icon, css.Small)
		remove.SetTooltip(t.Get("mail-compose-remove", i18n.Str("name", a.name)))
		remove.SetAccessibleName(t.Get("mail-compose-remove", i18n.Str("name", a.name)))
		remove.OnClick = func() { m.remove(a) }
		row.AppendAligned(remove, false, widget.AlignCenter)
		m.files.AppendAligned(row, false, widget.AlignCenter)
	}
}

func (m *composer) remove(a *attached) {
	m.attached = slices.DeleteFunc(m.attached, func(b *attached) bool { return b == a })
	m.mark()
	m.relistFiles()
}

func (m *composer) attach() {
	m.cfg.Host.ChooseFiles(locale.T().Get("mail-compose-attach"), m.attachPaths)
}

// attachedSize is how many bytes the attachments hold.
func attachedSize(list []*attached) int64 {
	var n int64
	for _, a := range list {
		n += max(a.size, 0)
	}
	return n
}

// attachPaths attaches the files at paths.
func (m *composer) attachPaths(paths []string) {
	m.take(paths, func(*attached) bool { return false }, func() {})
}

// take takes in the files at paths: those inline reports go in the text
// at the caret, the rest attached; none of them where one cannot be
// read or they would make the message carry more than one carries. then runs
// once they are in.
func (m *composer) take(paths []string, inline func(a *attached) bool, then func()) {
	off(m, func(context.Context) ([]*attached, error) {
		out := make([]*attached, 0, len(paths))
		for _, p := range paths {
			f, err := m.cfg.Files.Inspect(p)
			if err != nil {
				return nil, err
			}
			out = append(out, &attached{name: filepath.Base(p), size: f.Size, path: p, media: f.Media, file: true})
		}
		return out, nil
	}, func(more []*attached, err error) {
		if err != nil {
			m.fail("mail-compose-attach-failed", err)
			return
		}
		if size := attachedSize(carry(m.text.Document(), m.forward.pictures(), m.attached).carried) + attachedSize(more); size > compose.MaxAttached {
			m.fail("mail-compose-attach-failed", fmt.Errorf("attach %q: %d bytes of attachments: %w", paths, size, errTooLarge))
			return
		}
		pictures, err := m.inline(more, inline)
		if err != nil {
			m.fail("mail-compose-attach-failed", err)
			return
		}
		m.attached = append(m.attached, more...)
		if len(pictures) > 0 {
			m.text.InsertDocument(richtext.New(pictures...))
		}
		m.mark()
		then()
		m.relistFiles()
	})
}

// fail logs err and says in a toast what failed: key, or that the
// message is too large where that is why.
func (m *composer) fail(key string, err error) {
	m.cfg.Log.Printf("mail: %v", err)
	if errors.Is(err, errTooLarge) || errors.Is(err, mailapi.ErrTooLarge) {
		m.toast(locale.T().Get("mail-compose-too-large", i18n.Str("size", shelllocale.Desktop().ByteSize(compose.MaxAttached))))
		return
	}
	m.toast(locale.T().Get(key))
}

type fieldError struct {
	field *recipients.Field
	err   error
}

func (m *composer) recipients() [3]*recipients.Field {
	return [...]*recipients.Field{m.to, m.cc.field, m.bcc.field}
}

// outgoing is the message as it would go out now: the draft, the
// local files it carries, and what it carries in the order the draft
// names it, parts first.
type outgoing struct {
	draft   mailapi.Draft
	forward *forwarded
	local   []localFile
	carried []*attached
}

// localFile is a local file a message carries, under the Content-ID it
// shows by, "" for one attached.
type localFile struct {
	name, media, path, cid string
}

// pending is the message as it would go out now, or the field whose
// addresses do not read.
func (m *composer) pending() (outgoing, *fieldError) {
	var lists [3][]mailapi.Address
	for i, f := range m.recipients() {
		list, err := f.Addresses()
		if err != nil {
			return outgoing{}, &fieldError{field: f, err: err}
		}
		lists[i] = list
	}
	id := m.identities[m.identity]
	c := carry(m.text.Document(), m.forward.pictures(), m.attached)
	d := mailapi.Draft{
		Account: id.Account, From: id.Address, To: lists[0], Cc: lists[1], Bcc: lists[2],
		Subject: m.subject.Text(), Text: c.doc.Plain(), Reply: m.reply, Replaces: m.replaces,
		Parts: c.parts, Files: []mailapi.DraftFile{},
	}
	if c.doc.Formatted() || m.forward != nil {
		d.HTML = c.doc.HTML()
	}
	return outgoing{draft: d, forward: m.forward, local: c.local, carried: c.carried}, nil
}

func (m *composer) invalid(fe *fieldError) {
	m.cfg.Log.Printf("mail: compose: %v", fe.err)
	m.toast(locale.T().Get("mail-compose-bad-address", i18n.Str("field", fe.field.Name())))
	m.focus(fe.field.Input)
}

func deliver[T any](ctx context.Context, files LocalFiles, out outgoing, call func(ctx context.Context, d mailapi.Draft) (T, error)) (T, error) {
	var zero T
	opened := make([]*os.File, 0, len(out.local))
	defer func() {
		for _, f := range opened {
			_ = f.Close()
		}
	}()
	d, err := out.forward.under(out.draft)
	if err != nil {
		return zero, err
	}
	for _, a := range out.local {
		f, err := files.Open(a.path)
		if err != nil {
			return zero, err
		}
		opened = append(opened, f)
		d.Files = append(d.Files, mailapi.DraftFile{Name: a.name, Type: a.media, Data: dbus.UnixFD(intconv.Must[int32](f.Fd())), ContentID: a.cid})
	}
	return call(ctx, d)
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
		m.focus(m.to.Input)
		return
	}
	m.busy = true
	offFor(m, mailapi.SendTimeout, func(ctx context.Context) ([]string, error) {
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
	left := m.leftBy(out)
	type replaced struct {
		mailapi.Saved
		kept map[*attached]string
	}
	offFor(m, mailapi.SendTimeout, func(ctx context.Context) (replaced, error) {
		kept := m.cfg.keep(ctx, left)
		saved, err := deliver(ctx, m.cfg.Files, out, m.cfg.Mail.SaveDraft)
		return replaced{saved, kept}, err
	}, func(saved replaced, err error) {
		m.busy = false
		for a, path := range saved.kept {
			a.part, a.path = mailapi.Part{}, path
		}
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
			if len(saved.Parts) == len(out.carried) {
				for i, a := range out.carried {
					a.part, a.path = mailapi.Part{Message: saved.Parts[i].Message, Part: saved.Parts[i].Part}, ""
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

// leftBy are the parts of the draft out replaces that out does not carry, such
// as a picture deleted from the text, by the files they are of.
func (m *composer) leftBy(out outgoing) map[*attached]attached {
	left := map[*attached]attached{}
	for _, a := range m.attached {
		if out.draft.Replaces != 0 && a.part.Message == out.draft.Replaces && !slices.Contains(out.carried, a) {
			left[a] = *a
		}
	}
	return left
}

// keep shelves the parts left before their draft is deleted, for an undo to
// bring back. The draft is saved without one that cannot be read.
func (cfg Config) keep(ctx context.Context, left map[*attached]attached) map[*attached]string {
	kept := map[*attached]string{}
	for of, a := range left {
		path, err := cfg.shelve(ctx, a)
		if err != nil {
			cfg.Log.Printf("mail: keep %s of the draft %d: %v", a.name, a.part.Message, err)
			continue
		}
		kept[of] = path
	}
	return kept
}

func (cfg Config) shelve(ctx context.Context, a attached) (string, error) {
	f, err := cfg.Mail.Attachment(ctx, a.part.Message, a.part.Part)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return cfg.Shelf.Attachment(a.part.Message, a.part.Part, a.name, f)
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
	m.cfg.Host.Confirm(apphost.Confirmation{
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
			ctx, cancel := context.WithTimeout(context.Background(), mailapi.CallTimeout)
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
	keys []keymap.Chord
	do   func(m *composer)
}

func (a composerAction) tooltip() string { return keymap.Tip(locale.T().Get(a.tip), a.keys) }

var (
	sendKeys   = composerAction{"mail-compose-send-tooltip", []keymap.Chord{keymap.Ctrl(xkb.KeyReturn), keymap.Ctrl(xkb.KeyKPEnter)}, (*composer).send}
	saveKeys   = composerAction{"", []keymap.Chord{keymap.Ctrl('s')}, (*composer).save}
	attachKeys = composerAction{"mail-compose-attach-tooltip", []keymap.Chord{keymap.CtrlShift('a')}, (*composer).attach}
	ccKeys     = composerAction{"mail-compose-cc-tooltip", []keymap.Chord{keymap.CtrlShift('c')}, func(m *composer) { m.want(m.cc) }}
	bccKeys    = composerAction{"mail-compose-bcc-tooltip", []keymap.Chord{keymap.CtrlShift('b')}, func(m *composer) { m.want(m.bcc) }}
	escapeKeys = composerAction{"", []keymap.Chord{keymap.Plain(xkb.KeyEscape)}, func(m *composer) {
		if !m.tookEscape() {
			m.close()
		}
	}}
	closeKeys = composerAction{"mail-compose-close-tooltip", []keymap.Chord{keymap.Ctrl('w')}, (*composer).close}
)

var composerActions = []composerAction{sendKeys, saveKeys, attachKeys, ccKeys, bccKeys, escapeKeys, closeKeys, boldKeys, italicKeys, underlineKeys, linkKeys}

// key acts on a key pressed while the keyboard is in the message.
func (m *composer) key(sym xkb.Keysym, mods app.Mods) {
	for _, a := range composerActions {
		if keymap.Matching(a.keys, sym, mods) {
			a.do(m)
			return
		}
	}
}
