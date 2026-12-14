package quicklook

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/shell/service/mail"
)

// mailTimeout bounds each call Quick Look makes to lys-mail or its
// client.
const mailTimeout = 30 * time.Second

// The attachments' Open and Save buttons, and the permissions of a
// saved attachment.
const (
	attachmentOpenIcon = "ld-external-link-symbolic"
	attachmentSaveIcon = "ld-download-symbolic"
	attachmentIconPx   = 16
	attachmentPerm     = 0o600
)

// Mail is lys-mail and lys-mail-client as Quick Look shows and acts on
// a message (mail.Bus with a mail.Shelver): the message as lys-mail
// makes it safe to show, kept as a file lys-docthumb draws, its
// attachments, the actions on it, and files sent by mail.
type Mail interface {
	// Reachable reports lys-mail on the bus: without it no action is
	// offered.
	Reachable() bool
	Show(ctx context.Context, id int64, subject string, p mail.Pictures) (mail.Shown, error)
	Attachment(ctx context.Context, id int64, a mailapi.Attachment) (string, error)
	Discard(path string) error
	Answer(ctx context.Context, how mailapi.Answer, id int64, token string) error
	Open(ctx context.Context, id int64, token string) error
	SetRead(ctx context.Context, ids []int64, read bool) error
	MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error)
	Restore(ctx context.Context, moved []mailapi.Moved) error
	Compose(ctx context.Context, to, paths []string, token string) error
	ByMessageID(ctx context.Context, messageID string) (int64, error)
}

// emlExt names a message file Quick Look looks up in lys-mail.
const emlExt = ".eml"

// errNoMessageID is a message file whose header names no Message-ID.
var errNoMessageID = errors.New("its header names no Message-ID")

// Message is a message lys-mail holds, as Quick Look shows it: its id,
// its subject for the title, and whether it was read.
type Message struct {
	ID      int64
	Subject string
	Read    bool
}

// mailPanel is what Quick Look shows over a message or a file when it
// has Mail: the actions, the Show Pictures banner, the attachments, and
// what it says in place of a message that is gone.
type mailPanel struct {
	q        *QuickLook
	root     *widget.Box
	bar      *widget.Box
	banner   *widget.Banner
	files    *widget.Box
	gone     *widget.Box
	message  *Message
	shown    mail.Shown
	pictures mail.Pictures
	gen      int
	// attachment is the attachment showing in place of the message, ""
	// while the message shows.
	attachment string
	file       string
}

func newMailPanel(q *QuickLook) *mailPanel {
	th := widget.Current()
	m := &mailPanel{q: q}
	face := widget.TextFace{Font: q.d.Font, Px: widgets.TextPx(styling.Body, 1)}
	m.bar = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	m.bar.AddClass("quick-look-mail-actions", css.Toolbar)
	m.bar.SetVisible(false)
	m.banner = widget.NewBanner(face, i18n.T("quick-look-mail-remote-blocked"), i18n.T("quick-look-mail-show-pictures"))
	m.banner.AddClass("quick-look-mail-remote")
	m.banner.OnButton = m.showPictures
	m.files = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	m.files.AddClass("quick-look-mail-attachments")
	m.files.SetAccessibleName(i18n.T("quick-look-mail-attachments"))
	m.files.SetVisible(false)
	m.gone = widget.NewBox(widget.Column, 0, 0)
	m.gone.Append(widgets.EmptyState(face, "ld-mail-symbolic", i18n.T("dropdown-mail-message-gone"), ""), true)
	m.gone.SetVisible(false)
	m.root = widget.NewBox(widget.Column, 0, 0)
	m.root.Append(m.bar, false)
	m.root.Append(m.banner, false)
	m.root.Append(m.files, false)
	m.root.Append(q.view.Root(), true)
	m.root.Append(m.gone, true)
	return m
}

// rows is the size the panel's rows over the view take at width wide:
// the heights of those showing stacked, and the widest's own width.
func (m *mailPanel) rows(width int) image.Point {
	var size image.Point
	for _, r := range []*widget.Box{m.bar, m.files} {
		if !r.Visible() {
			continue
		}
		size.Y += widget.MeasureAsChild(r, widget.Column, width).Nat
		size.X = max(size.X, widget.MeasureAsChild(r, widget.Row, widget.Unknown).Nat)
	}
	return size
}

// button is an action of the bar.
func (m *mailPanel) button(key string, do func()) *widget.Button {
	b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: m.q.d.Font, Px: widgets.TextPx(styling.Body, 1)}, i18n.T(key), 0), 0, 0)
	b.AddClass(css.Flat, "quick-look-mail-action")
	b.SetAccessibleName(i18n.T(key))
	b.OnClick = do
	return b
}

// reset forgets the message shown, discarding its shelved copies.
func (m *mailPanel) reset() {
	m.gen++
	m.discard(m.shown.Path)
	m.discard(m.attachment)
	m.message, m.shown, m.attachment, m.file = nil, mail.Shown{}, "", ""
	m.pictures = mail.PicturesBlocked
	m.bar.Clear()
	m.bar.SetVisible(false)
	m.banner.SetRevealed(false)
	m.files.Clear()
	m.files.SetVisible(false)
	m.gone.SetVisible(false)
	m.q.view.Root().SetVisible(true)
}

func (m *mailPanel) discard(path string) {
	if path == "" {
		return
	}
	box := m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		if err := box.Discard(path); err != nil {
			log.Printf("quick look: %v", err)
		}
	})
}

// showFile offers Send by Mail over the file at path, and Reply and
// Forward over a message file whose message lys-mail holds.
func (m *mailPanel) showFile(path string) {
	m.reset()
	m.file = path
	if !m.q.d.Mail.Box.Reachable() {
		return
	}
	m.bar.AppendAligned(m.button("quick-look-mail-send", func() { m.sendFile(path) }), false, widget.AlignCenter)
	m.bar.SetVisible(true)
	if strings.EqualFold(filepath.Ext(path), emlExt) {
		m.findHeld(path)
	}
}

// findHeld looks the message file at path up in lys-mail by its
// Message-ID and, while the file still shows, offers to answer the
// message it holds. A message it does not hold leaves the file as it
// is.
func (m *mailPanel) findHeld(path string) {
	gen, box := m.gen, m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		id, err := heldMessage(box, path)
		if err != nil {
			if !errors.Is(err, mail.ErrMessageGone) && !errors.Is(err, errNoMessageID) {
				log.Printf("quick look: %v", err)
			}
			return
		}
		m.q.d.Invoke(func() {
			if gen != m.gen {
				return
			}
			for _, a := range []struct {
				key string
				how mailapi.Answer
			}{{"quick-look-mail-reply", mailapi.AnswerReply}, {"quick-look-mail-forward", mailapi.AnswerForward}} {
				m.bar.AppendAligned(m.button(a.key, func() { m.answerTo(a.how, id) }), false, widget.AlignCenter)
			}
		})
	})
}

// heldMessage is the id of the message lys-mail holds of the message
// file at path, by the Message-ID its header names.
func heldMessage(box Mail, path string) (int64, error) {
	f, err := os.Open(path) //nolint:gosec // the file Quick Look shows
	if err != nil {
		return 0, fmt.Errorf("look %s up in lys-mail: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, header.MaxHeader)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return 0, fmt.Errorf("look %s up in lys-mail: %w", path, err)
	}
	ids := header.MessageIDs(header.Field(head[:n], "Message-ID"))
	if len(ids) == 0 {
		return 0, fmt.Errorf("look %s up in lys-mail: %w", path, errNoMessageID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
	defer cancel()
	return box.ByMessageID(ctx, ids[0])
}

// showMessage loads msg as lys-mail shows it, then shows it.
func (m *mailPanel) showMessage(msg Message) {
	m.reset()
	m.message = &msg
	m.load()
}

func (m *mailPanel) load() {
	msg := *m.message
	m.gen++
	gen, pictures, mailbox := m.gen, m.pictures, m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		shown, err := mailbox.Show(ctx, msg.ID, msg.Subject, pictures)
		m.q.d.Invoke(func() { m.landed(gen, shown, err) })
	})
}

func (m *mailPanel) landed(gen int, shown mail.Shown, err error) {
	if gen != m.gen {
		m.discard(shown.Path)
		return
	}
	if err != nil {
		log.Printf("quick look: %v", err)
		m.q.view.Root().SetVisible(false)
		m.gone.SetVisible(true)
		m.q.landed()
		return
	}
	m.discard(m.shown.Path)
	m.shown = shown
	m.q.view.Show(shown.Path)
	m.banner.SetRevealed(len(shown.Remote) > 0 && m.pictures == mail.PicturesBlocked)
	m.listAttachments()
	m.offerActions()
	m.q.landed()
	if m.q.d.Mail.MarksRead != nil && m.q.d.Mail.MarksRead() && !m.message.Read && m.q.d.Mail.Box.Reachable() {
		m.setRead(true)
	}
}

func (m *mailPanel) showPictures() {
	if m.message == nil {
		return
	}
	m.pictures = mail.PicturesShown
	m.banner.SetRevealed(false)
	m.load()
}

func (m *mailPanel) listAttachments() {
	m.files.Clear()
	m.files.SetVisible(len(m.shown.Attachments) > 0)
	small := widgets.TextPx(styling.Caption, 1)
	for _, a := range m.shown.Attachments {
		label := a.Name + " (" + i18n.Shell().ByteSize(uint64(max(a.Size, 0))) + ")"
		b := widget.NewButton(widget.NewLabel(widget.TextFace{Font: m.q.d.Font, Px: small}, label, 0), 0, 0)
		b.AddClass(css.Flat, "quick-look-mail-attachment")
		b.SetAccessibleName(i18n.T("quick-look-mail-attachment-show", i18n.Str("name", label)))
		b.OnClick = func() { m.fetch(a, m.showAttachment) }
		m.files.AppendAligned(b, false, widget.AlignCenter)
		if open := m.q.d.OpenFile; open != nil {
			m.files.AppendAligned(attachmentButton(attachmentOpenIcon, i18n.T("quick-look-mail-attachment-open", i18n.Str("name", a.Name)), func() { m.fetch(a, open) }), false, widget.AlignCenter)
		}
		if m.q.d.Mail.SaveAs != nil {
			save := i18n.T("quick-look-mail-attachment-save", i18n.Str("name", a.Name))
			m.files.AppendAligned(attachmentButton(attachmentSaveIcon, save, func() { m.save(a, save) }), false, widget.AlignCenter)
		}
	}
}

// attachmentButton is an attachment's icon button named name.
func attachmentButton(icon, name string, do func()) *widget.Button {
	b := widget.NewButton(widget.NewThemeIcon(icon, attachmentIconPx), 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetAccessibleName(name)
	b.SetTooltip(name)
	b.OnClick = do
	return b
}

// save asks the host, in a dialog titled title, where to save
// attachment a, then writes it there and says so.
func (m *mailPanel) save(a mailapi.Attachment, title string) {
	m.q.d.Mail.SaveAs(title, a.Name, func(dest string) {
		m.fetch(a, func(shelved string) {
			m.q.d.Spawn(func() {
				err := copyFile(shelved, dest)
				m.q.d.Invoke(func() {
					m.discard(shelved)
					if err != nil {
						m.failed("quick-look-mail-attachment-not-saved", err)
						return
					}
					m.q.toast(i18n.T("quick-look-mail-attachment-saved", i18n.Str("name", filepath.Base(dest))), nil)
				})
			})
		})
	})
}

// copyFile replaces dst with a copy of src, a file Mail.Attachment
// shelved.
func copyFile(src, dst string) error {
	f, err := os.Open(src) //nolint:gosec // a path Mail.Attachment shelved on the shell's own shelf
	if err != nil {
		return fmt.Errorf("save the attachment to %s: %w", dst, err)
	}
	defer func() { _ = f.Close() }()
	if err := atomicfile.Write(dst, attachmentPerm, func(w io.Writer) error {
		_, err := io.Copy(w, f)
		return err
	}); err != nil {
		return fmt.Errorf("save the attachment to %s: %w", dst, err)
	}
	return nil
}

// fetch shelves attachment a of the message shown and hands then its
// path.
func (m *mailPanel) fetch(a mailapi.Attachment, then func(path string)) {
	if m.message == nil {
		return
	}
	id, gen, mailbox := m.message.ID, m.gen, m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		path, err := mailbox.Attachment(ctx, id, a)
		m.q.d.Invoke(func() {
			switch {
			case err != nil:
				m.failed("quick-look-mail-attachment-failed", err)
			case gen != m.gen:
				m.discard(path)
			default:
				then(path)
			}
		})
	})
}

// showAttachment shows the shelved attachment at path in place of the
// message, which Escape goes back to.
func (m *mailPanel) showAttachment(path string) {
	if m.attachment != "" && m.attachment != path {
		m.discard(m.attachment)
	}
	m.attachment = path
	m.q.view.Show(path)
	m.q.landed()
}

// back shows the message again over an attachment shown in its place,
// and reports whether one was.
func (m *mailPanel) back() bool {
	if m.attachment == "" || m.shown.Path == "" {
		return false
	}
	m.discard(m.attachment)
	m.attachment = ""
	m.q.view.Show(m.shown.Path)
	m.q.landed()
	return true
}

func (m *mailPanel) offerActions() {
	m.bar.Clear()
	if !m.q.d.Mail.Box.Reachable() {
		m.bar.SetVisible(false)
		return
	}
	readKey := "quick-look-mail-mark-read"
	if m.message.Read {
		readKey = "quick-look-mail-mark-unread"
	}
	for _, a := range []struct {
		key string
		do  func()
	}{
		{"quick-look-mail-reply", func() { m.answer(mailapi.AnswerReply) }},
		{"quick-look-mail-reply-all", func() { m.answer(mailapi.AnswerReplyAll) }},
		{"quick-look-mail-forward", func() { m.answer(mailapi.AnswerForward) }},
		{"mail-archive", func() { m.move(mailapi.RoleArchive, "quick-look-mail-archived") }},
		{"quick-look-mail-trash", func() { m.move(mailapi.RoleTrash, "quick-look-mail-trashed") }},
		{readKey, func() { m.setRead(!m.message.Read) }},
		{"quick-look-mail-open", m.openInMail},
	} {
		m.bar.AppendAligned(m.button(a.key, a.do), false, widget.AlignCenter)
	}
	m.bar.SetVisible(true)
}

// withToken runs call off the loop with a token for the press, saying
// in a toast why it failed.
func (m *mailPanel) withToken(call func(ctx context.Context, token string) error) {
	token := m.q.d.Mail.Token
	if token == nil {
		token = func(then func(string)) { then("") }
	}
	token(func(t string) {
		m.q.d.Spawn(func() {
			ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
			defer cancel()
			if err := call(ctx, t); err != nil {
				m.q.d.Invoke(func() { m.failed(failureKey(err), err) })
			}
		})
	})
}

// failureKey is what Quick Look says of err.
func failureKey(err error) string {
	switch {
	case errors.Is(err, mail.ErrMessageGone):
		return "dropdown-mail-message-gone"
	case errors.Is(err, mail.ErrNoClient):
		return "dropdown-mail-client-missing"
	case errors.Is(err, mail.ErrNoMail):
		return "quick-look-mail-not-running"
	}
	return "quick-look-mail-failed"
}

func (m *mailPanel) failed(key string, err error) {
	log.Printf("quick look: %v", err)
	m.q.toast(i18n.T(key), nil)
}

func (m *mailPanel) answer(how mailapi.Answer) { m.answerTo(how, m.message.ID) }

func (m *mailPanel) answerTo(how mailapi.Answer, id int64) {
	m.withToken(func(ctx context.Context, token string) error { return m.q.d.Mail.Box.Answer(ctx, how, id, token) })
}

func (m *mailPanel) openInMail() {
	id := m.message.ID
	m.withToken(func(ctx context.Context, token string) error { return m.q.d.Mail.Box.Open(ctx, id, token) })
}

func (m *mailPanel) sendFile(path string) {
	m.withToken(func(ctx context.Context, token string) error {
		return m.q.d.Mail.Box.Compose(ctx, nil, []string{path}, token)
	})
}

func (m *mailPanel) setRead(read bool) {
	msg := m.message
	mailbox := m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		err := mailbox.SetRead(ctx, []int64{msg.ID}, read)
		m.q.d.Invoke(func() {
			if err != nil {
				m.failed(failureKey(err), err)
				return
			}
			msg.Read = read
			if m.message == msg {
				m.offerActions()
			}
		})
	})
}

// move moves the message to its account's folder of role, toasts said
// with Undo, and steps to the next of the host's items.
func (m *mailPanel) move(role mailapi.Role, said string) {
	id, mailbox := m.message.ID, m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		moved, err := mailbox.MoveTo(ctx, []int64{id}, role)
		m.q.d.Invoke(func() {
			if err != nil {
				m.failed(failureKey(err), err)
				return
			}
			m.q.toast(i18n.T(said), func() { m.restore(moved) })
			m.q.step()
		})
	})
}

func (m *mailPanel) restore(moved []mailapi.Moved) {
	mailbox := m.q.d.Mail.Box
	m.q.d.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), mailTimeout)
		defer cancel()
		if err := mailbox.Restore(ctx, moved); err != nil {
			m.q.d.Invoke(func() { m.failed(failureKey(err), err) })
		}
	})
}

// MessageOf is the message s sums up.
func MessageOf(s mailapi.Summary) Message {
	return Message{ID: s.ID, Subject: s.Subject, Read: slices.Contains(s.Flags, mailapi.FlagSeen)}
}

// LookMessages shows list in a window of its own at its message at,
// the arrows stepping through it in its order; nothing without Mail or
// with at outside list.
func (q *QuickLook) LookMessages(list []Message, at int) {
	if q.mail == nil || at < 0 || at >= len(list) {
		return
	}
	list = slices.Clone(list)
	q.Close()
	q.Open(Item{Message: &list[at]}, Look{Arrow: func(sym xkb.Keysym) {
		next := at + 1
		if sym == xkb.KeyUp || sym == xkb.KeyLeft {
			next = at - 1
		}
		if next < 0 || next >= len(list) {
			return
		}
		at = next
		q.Show(Item{Message: &list[at]})
	}})
}
