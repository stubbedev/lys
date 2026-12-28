package mailbus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"slices"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/header"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/submit"
)

type MessageSender interface {
	Send(ctx context.Context, env submit.Envelope, msg []byte) error
}

type SenderFor func(a accountsapi.Account) MessageSender

func (m methods) Identities() ([]mailapi.Identity, *dbus.Error) {
	running := m.s.entries()
	out := make([]mailapi.Identity, 0, len(running))
	for _, e := range running {
		for _, id := range e.account.Identities() {
			out = append(out, mailapi.Identity{Account: string(e.account.ID), Name: id.Name, Address: id.Address, Signature: id.Signature})
		}
	}
	return out, nil
}

func receive(files []mailapi.File) (mailapi.Received, *dbus.Error) {
	out, err := mailapi.Receive(files)
	if err != nil {
		return nil, dbusx.InvalidArgs(err.Error())
	}
	return out, nil
}

type thread struct {
	inReplyTo  string
	references []string
	account    store.AccountID
}

func trimmed(refs []string) []string {
	if len(refs) <= compose.MaxReferences {
		return refs
	}
	return append(refs[:1:1], refs[len(refs)-compose.MaxReferences+1:]...)
}

func (m methods) draftOf(ctx context.Context, id int64) (located, *dbus.Error) {
	l, derr := m.one(ctx, id)
	if derr != nil {
		return located{}, derr
	}
	if l.loc.Flags&store.FlagDraft == 0 {
		return located{}, dbusx.InvalidArgs(fmt.Sprintf("message %d is no draft", id))
	}
	return l, nil
}

func (m methods) threading(ctx context.Context, d mailapi.Draft) (thread, *dbus.Error) {
	switch {
	case d.Reply != 0:
		l, derr := m.one(ctx, d.Reply)
		if derr != nil {
			return thread{}, derr
		}
		msg, err := m.s.store.Message(ctx, l.loc.ID)
		if err != nil {
			return thread{}, failed(err)
		}
		if msg.MessageID == "" {
			return thread{}, nil
		}
		head, err := l.entry.engine.Header(ctx, l.loc)
		if err != nil {
			return thread{}, failed(err)
		}
		refs := header.References(head)
		if len(refs) == 0 || refs[len(refs)-1] != msg.MessageID {
			refs = append(refs, msg.MessageID)
		}
		return thread{inReplyTo: msg.MessageID, references: trimmed(refs), account: l.loc.Account}, nil
	case d.Replaces != 0:
		l, derr := m.draftOf(ctx, d.Replaces)
		if derr != nil {
			return thread{}, derr
		}
		head, err := l.entry.engine.Header(ctx, l.loc)
		if err != nil {
			return thread{}, failed(err)
		}
		parents := header.MessageIDs(header.Field(head, "In-Reply-To"))
		if len(parents) == 0 {
			return thread{}, nil
		}
		return thread{inReplyTo: parents[0], references: trimmed(header.References(head)), account: l.loc.Account}, nil
	default:
		return thread{}, nil
	}
}

func addressesOf(list []mailapi.Address) []mail.Address {
	out := make([]mail.Address, len(list))
	for i, a := range list {
		out[i] = mail.Address{Name: a.Name, Address: a.Addr}
	}
	return out
}

type source struct {
	raw  []byte
	body body.Body
	what string
}

// parts are the parts of stored messages that a draft carries. One whose
// sender gave it a type that cannot be written is carried without it.
func (m methods) parts(ctx context.Context, parts []mailapi.Part) ([]compose.Attachment, *dbus.Error) {
	sources := map[int64]source{}
	out := make([]compose.Attachment, 0, len(parts))
	for _, p := range parts {
		if p.Part == "" || !body.ValidPart(p.Part) {
			return nil, dbusx.InvalidArgs(fmt.Sprintf("message %d: part %q is no attachment's", p.Message, p.Part))
		}
		src, ok := sources[p.Message]
		if !ok {
			f, derr := m.raw(ctx, p.Message)
			if derr != nil {
				return nil, derr
			}
			b, err := m.s.parser.Body(ctx, f.raw)
			if err != nil {
				return nil, f.failed(err)
			}
			src = source{raw: f.raw, body: b, what: f.what}
			sources[p.Message] = src
		}
		at := slices.IndexFunc(src.body.Attachments, func(a body.Attachment) bool { return a.Part == p.Part })
		if at < 0 {
			return nil, dbusx.InvalidArgs(fmt.Sprintf("%s: part %q is no attachment", src.what, p.Part))
		}
		data, err := m.s.parser.Part(ctx, src.raw, p.Part)
		if err != nil {
			return nil, failed(fmt.Errorf("%s: part %s: %w", src.what, p.Part, err))
		}
		a := src.body.Attachments[at]
		media, err := compose.ParseMediaType(a.Type)
		if err != nil {
			m.s.log.Printf("lys-mail: %s: part %s is carried as %s: %v", src.what, p.Part, media, err)
		}
		out = append(out, compose.Attachment{Name: a.Name, Type: media, Data: data})
	}
	return out, nil
}

func readFiles(files mailapi.Received, meta []mailapi.File, budget int) ([]compose.Attachment, *dbus.Error) {
	out := make([]compose.Attachment, 0, len(files))
	for i, f := range files {
		media, err := compose.ParseMediaType(meta[i].Type)
		if err != nil {
			return nil, dbusx.InvalidArgs(fmt.Sprintf("the attachment %q: %v", meta[i].Name, err))
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(budget)+1))
		if err != nil {
			return nil, failed(fmt.Errorf("read the attachment %q: %w", meta[i].Name, err))
		}
		if len(data) > budget {
			return nil, tooLarge(fmt.Errorf("the attachments from %q on: %w: past %d bytes in all", meta[i].Name, compose.ErrTooLarge, compose.MaxAttached))
		}
		budget -= len(data)
		out = append(out, compose.Attachment{Name: meta[i].Name, Type: media, Data: data})
	}
	return out, nil
}

func tooLarge(err error) *dbus.Error {
	return dbusx.Refuse(fmt.Errorf("%w: %w", mailapi.ErrTooLarge, err))
}

type built struct {
	entry  entry
	msg    compose.Message
	raw    []byte
	thread thread
	// carried are the Content-IDs of the parts and files the draft
	// carries, in the order it names them: "" for one attached.
	carried []string
}

// carriedIDs are the Content-IDs of the parts and then the files d
// carries.
func carriedIDs(d mailapi.Draft) []string {
	out := make([]string, 0, len(d.Parts)+len(d.Files))
	for _, p := range d.Parts {
		out = append(out, p.ContentID)
	}
	for _, f := range d.Files {
		out = append(out, f.ContentID)
	}
	return out
}

// placed are the attachments and the pictures of what a draft carries,
// each with the Content-ID ids gives it in its order: one without is
// attached.
func placed(carried []compose.Attachment, ids []string) ([]compose.Attachment, []compose.Picture) {
	var attachments []compose.Attachment
	var pictures []compose.Picture
	for i, a := range carried {
		if ids[i] == "" {
			attachments = append(attachments, a)
			continue
		}
		pictures = append(pictures, compose.Picture{ContentID: ids[i], Attachment: a})
	}
	return attachments, pictures
}

// savedParts are the parts of the draft saved as message id holding
// what b carried, in the order the draft named it.
func savedParts(b built, id int64) []mailapi.Part {
	parts := make([]mailapi.Part, 0, len(b.carried))
	attachment, picture := 0, 0
	for _, cid := range b.carried {
		if cid == "" {
			parts = append(parts, mailapi.Part{Message: id, Part: compose.AttachmentPart(attachment)})
			attachment++
			continue
		}
		parts = append(parts, mailapi.Part{Message: id, Part: compose.PicturePart(b.msg, picture), ContentID: cid})
		picture++
	}
	return parts
}

func (m methods) build(ctx context.Context, d mailapi.Draft, files mailapi.Received, mode compose.Mode) (built, *dbus.Error) {
	e, derr := m.s.find(d.Account)
	if derr != nil {
		return built{}, derr
	}
	identity, ok := e.account.IdentityOf(d.From)
	if !ok {
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("account %s does not send as %q", d.Account, d.From))
	}
	if len(d.Files) > mailapi.MaxFiles || len(d.Parts) > mailapi.MaxParts {
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("%d files and %d parts: want at most %d and %d", len(d.Files), len(d.Parts), mailapi.MaxFiles, mailapi.MaxParts))
	}
	th, derr := m.threading(ctx, d)
	if derr != nil {
		return built{}, derr
	}
	attached, derr := m.parts(ctx, d.Parts)
	if derr != nil {
		return built{}, derr
	}
	used := 0
	for _, a := range attached {
		used += len(a.Data)
	}
	if used > compose.MaxAttached {
		return built{}, tooLarge(fmt.Errorf("%d bytes of attachments from messages: %w: past %d", used, compose.ErrTooLarge, compose.MaxAttached))
	}
	local, derr := readFiles(files, d.Handed(), compose.MaxAttached-used)
	if derr != nil {
		return built{}, derr
	}
	id, err := compose.NewMessageID(identity.Address, m.s.random)
	if err != nil {
		return built{}, failed(err)
	}
	carried := carriedIDs(d)
	attachments, pictures := placed(slices.Concat(attached, local), carried)
	msg := compose.Message{
		From: mail.Address{Name: identity.Name, Address: identity.Address},
		To:   addressesOf(d.To), Cc: addressesOf(d.Cc), Bcc: addressesOf(d.Bcc),
		Subject: d.Subject, Text: d.Text, HTML: d.HTML, Date: m.s.now(), MessageID: id,
		InReplyTo: th.inReplyTo, References: th.references, Attachments: attachments, Pictures: pictures,
	}
	raw, err := compose.Build(msg, mode)
	switch {
	case errors.Is(err, compose.ErrTooLarge):
		return built{}, tooLarge(fmt.Errorf("account %s: %w", d.Account, err))
	case err != nil:
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("account %s: %v", d.Account, err))
	}
	return built{entry: e, msg: msg, raw: raw, thread: th, carried: carried}, nil
}

func (s *Service) problem(problems []string, err error) []string {
	s.log.Printf("lys-mail: %v", err)
	return append(problems, err.Error())
}

func (m methods) discard(ctx context.Context, problems []string, replaces int64) []string {
	if replaces == 0 {
		return problems
	}
	l, derr := m.draftOf(ctx, replaces)
	if derr != nil {
		return m.s.problem(problems, fmt.Errorf("delete the draft %d it replaces: %s", replaces, derr.Error()))
	}
	if err := l.entry.engine.Expunge(ctx, []store.Location{l.loc}); err != nil {
		return m.s.problem(problems, fmt.Errorf("delete the draft %d it replaces: %w", replaces, err))
	}
	return problems
}

func (m methods) answered(ctx context.Context, problems []string, th thread) []string {
	if th.inReplyTo == "" {
		return problems
	}
	e, ok := m.s.byStoreID(th.account)
	if !ok {
		return problems
	}
	copies, err := m.s.store.Copies(ctx, th.account, th.inReplyTo)
	if err != nil {
		return m.s.problem(problems, fmt.Errorf("mark <%s> answered: %w", th.inReplyTo, err))
	}
	copies = slices.DeleteFunc(copies, func(l store.Location) bool { return l.Flags&store.FlagAnswered != 0 })
	if len(copies) == 0 {
		return problems
	}
	if err := e.engine.SetAnswered(ctx, copies); err != nil {
		return m.s.problem(problems, fmt.Errorf("mark <%s> answered: %w", th.inReplyTo, err))
	}
	return problems
}

func (m methods) Send(d mailapi.Draft) ([]string, *dbus.Error) {
	files, derr := receive(d.Handed())
	if derr != nil {
		return nil, derr
	}
	defer files.Close()
	ctx, cancel := context.WithTimeout(context.Background(), mailapi.SendTimeout)
	defer cancel()
	b, derr := m.build(ctx, d, files, compose.Submission)
	if derr != nil {
		return nil, derr
	}
	if err := m.s.senderFor(b.entry.account).Send(ctx, submit.Envelope{From: b.msg.From.Address, To: b.msg.Recipients()}, b.raw); err != nil {
		return nil, failed(fmt.Errorf("account %s: %w", d.Account, err))
	}
	problems := []string{}
	if !provider.Known.SavesSent(b.entry.account.Mail.SMTP.Host) {
		if _, err := b.entry.engine.Append(ctx, mailapi.RoleSent, b.raw, store.FlagSeen); err != nil {
			problems = m.s.problem(problems, fmt.Errorf("sent, but not saved: %w", err))
		}
	}
	problems = m.answered(ctx, problems, b.thread)
	return m.discard(ctx, problems, d.Replaces), nil
}

func (m methods) SaveDraft(d mailapi.Draft) (int64, []mailapi.Part, []string, *dbus.Error) {
	files, derr := receive(d.Handed())
	if derr != nil {
		return 0, nil, nil, derr
	}
	defer files.Close()
	ctx, cancel := context.WithTimeout(context.Background(), mailapi.SendTimeout)
	defer cancel()
	b, derr := m.build(ctx, d, files, compose.Draft)
	if derr != nil {
		return 0, nil, nil, derr
	}
	id, err := b.entry.engine.Append(ctx, mailapi.RoleDrafts, b.raw, store.FlagDraft|store.FlagSeen)
	if err != nil {
		return 0, nil, nil, failed(err)
	}
	parts := []mailapi.Part{}
	if id != 0 {
		parts = savedParts(b, int64(id))
	}
	return int64(id), parts, m.discard(ctx, []string{}, d.Replaces), nil
}

func (m methods) Draft(id int64) (mailapi.Draft, []mailapi.Attachment, *dbus.Error) {
	ctx, cancel := callContext()
	defer cancel()
	l, derr := m.draftOf(ctx, id)
	if derr != nil {
		return mailapi.Draft{}, nil, derr
	}
	f, derr := l.fetch(ctx)
	if derr != nil {
		return mailapi.Draft{}, nil, derr
	}
	msg, err := m.s.store.Message(ctx, l.loc.ID)
	if err != nil {
		return mailapi.Draft{}, nil, failed(err)
	}
	var lists [3][]envelope.Address
	for i, field := range [...]string{"To", "Cc", "Bcc"} {
		if lists[i], err = envelope.AddressList(f.raw, field); err != nil {
			return mailapi.Draft{}, nil, f.failed(err)
		}
	}
	b, err := m.s.parser.Body(ctx, f.raw)
	if err != nil {
		return mailapi.Draft{}, nil, f.failed(err)
	}
	parts := make([]mailapi.Part, len(b.Attachments))
	for i, a := range b.Attachments {
		parts[i] = mailapi.Part{Message: id, Part: a.Part, ContentID: a.ContentID}
	}
	return mailapi.Draft{
		Account: string(l.entry.account.ID), From: msg.From.Addr,
		To: addresses(lists[0]), Cc: addresses(lists[1]), Bcc: addresses(lists[2]),
		Subject: msg.Subject, Text: b.Text, HTML: b.HTML, Replaces: id, Parts: parts, Files: []mailapi.DraftFile{},
	}, attachments(b.Attachments), nil
}
