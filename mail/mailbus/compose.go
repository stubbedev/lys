package mailbus

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/mail"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/compose"
	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/submit"
)

const (
	sendTimeout = 10 * time.Minute
	MaxFiles    = 100
	MaxParts    = 100
)

type MessageSender interface {
	Send(ctx context.Context, env submit.Envelope, msg []byte) error
}

type SenderFor func(a account.Account) MessageSender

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

type received []*os.File

func receive(files []mailapi.File) (received, *dbus.Error) {
	out := make(received, 0, len(files))
	var bad []string
	for _, f := range files {
		if f.Data < 0 {
			bad = append(bad, f.Name)
			continue
		}
		out = append(out, os.NewFile(uintptr(f.Data), f.Name))
	}
	if len(bad) > 0 {
		out.close()
		return nil, dbusx.InvalidArgs(fmt.Sprintf("the files %q came without a descriptor", bad))
	}
	return out, nil
}

func (r received) close() {
	for _, f := range r {
		_ = f.Close()
	}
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

type located struct {
	loc   store.Location
	entry entry
}

func (m methods) one(ctx context.Context, id int64) (located, *dbus.Error) {
	locs, derr := m.locate(ctx, []int64{id})
	if derr != nil {
		return located{}, derr
	}
	e, ok := m.s.byStoreID(locs[0].Account)
	if !ok {
		return located{}, failed(fmt.Errorf("message %d: %w: its account is not configured", id, store.ErrNotFound))
	}
	return located{loc: locs[0], entry: e}, nil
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
		header, err := l.entry.engine.Header(ctx, l.loc)
		if err != nil {
			return thread{}, failed(err)
		}
		refs := envelope.References(header)
		if len(refs) == 0 || refs[len(refs)-1] != msg.MessageID {
			refs = append(refs, msg.MessageID)
		}
		return thread{inReplyTo: msg.MessageID, references: trimmed(refs), account: l.loc.Account}, nil
	case d.Replaces != 0:
		l, derr := m.draftOf(ctx, d.Replaces)
		if derr != nil {
			return thread{}, derr
		}
		header, err := l.entry.engine.Header(ctx, l.loc)
		if err != nil {
			return thread{}, failed(err)
		}
		parents := envelope.MessageIDs(envelope.Field(header, "In-Reply-To"))
		if len(parents) == 0 {
			return thread{}, nil
		}
		return thread{inReplyTo: parents[0], references: trimmed(envelope.References(header)), account: l.loc.Account}, nil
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
		out = append(out, compose.Attachment{Name: a.Name, Type: a.Type, Data: data})
	}
	return out, nil
}

func readFiles(files received, meta []mailapi.File, budget int) ([]compose.Attachment, *dbus.Error) {
	out := make([]compose.Attachment, 0, len(files))
	for i, f := range files {
		data, err := io.ReadAll(io.LimitReader(f, int64(budget)+1))
		if err != nil {
			return nil, failed(fmt.Errorf("read the attachment %q: %w", meta[i].Name, err))
		}
		if len(data) > budget {
			return nil, dbusx.InvalidArgs(fmt.Sprintf("the attachments from %q on: %v: past %d bytes in all", meta[i].Name, compose.ErrTooLarge, body.MaxMessage))
		}
		budget -= len(data)
		out = append(out, compose.Attachment{Name: meta[i].Name, Type: meta[i].Type, Data: data})
	}
	return out, nil
}

type built struct {
	entry  entry
	msg    compose.Message
	raw    []byte
	thread thread
}

func (m methods) build(ctx context.Context, d mailapi.Draft, files received, mode compose.Mode) (built, *dbus.Error) {
	e, derr := m.s.find(d.Account)
	if derr != nil {
		return built{}, derr
	}
	identity, ok := e.account.IdentityOf(d.From)
	if !ok {
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("account %s does not send as %q", d.Account, d.From))
	}
	if len(d.Files) > MaxFiles || len(d.Parts) > MaxParts {
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("%d files and %d parts: want at most %d and %d", len(d.Files), len(d.Parts), MaxFiles, MaxParts))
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
	local, derr := readFiles(files, d.Files, max(0, body.MaxMessage-used))
	if derr != nil {
		return built{}, derr
	}
	id, err := compose.NewMessageID(identity.Address, rand.Reader)
	if err != nil {
		return built{}, failed(err)
	}
	msg := compose.Message{
		From: mail.Address{Name: identity.Name, Address: identity.Address},
		To:   addressesOf(d.To), Cc: addressesOf(d.Cc), Bcc: addressesOf(d.Bcc),
		Subject: d.Subject, Text: d.Text, Date: time.Now(), MessageID: id,
		InReplyTo: th.inReplyTo, References: th.references, Attachments: slices.Concat(attached, local),
	}
	raw, err := compose.Build(msg, mode)
	if err != nil {
		return built{}, dbusx.InvalidArgs(fmt.Sprintf("account %s: %v", d.Account, err))
	}
	return built{entry: e, msg: msg, raw: raw, thread: th}, nil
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
	files, derr := receive(d.Files)
	if derr != nil {
		return nil, derr
	}
	defer files.close()
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	b, derr := m.build(ctx, d, files, compose.Submission)
	if derr != nil {
		return nil, derr
	}
	if err := m.s.senderFor(b.entry.account).Send(ctx, submit.Envelope{From: b.msg.From.Address, To: b.msg.Recipients()}, b.raw); err != nil {
		return nil, failed(fmt.Errorf("account %s: %w", d.Account, err))
	}
	problems := []string{}
	if !b.entry.account.ServerSavesSent() {
		if _, err := b.entry.engine.Append(ctx, mailapi.RoleSent, b.raw, store.FlagSeen); err != nil {
			problems = m.s.problem(problems, fmt.Errorf("sent, but not saved: %w", err))
		}
	}
	problems = m.answered(ctx, problems, b.thread)
	return m.discard(ctx, problems, d.Replaces), nil
}

func (m methods) SaveDraft(d mailapi.Draft) (int64, []mailapi.Part, []string, *dbus.Error) {
	files, derr := receive(d.Files)
	if derr != nil {
		return 0, nil, nil, derr
	}
	defer files.close()
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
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
		for i := range b.msg.Attachments {
			parts = append(parts, mailapi.Part{Message: int64(id), Part: compose.AttachmentPart(i)})
		}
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
	f, derr := m.raw(ctx, id)
	if derr != nil {
		return mailapi.Draft{}, nil, derr
	}
	msg, err := m.s.store.Message(ctx, l.loc.ID)
	if err != nil {
		return mailapi.Draft{}, nil, failed(err)
	}
	var lists [3][]store.Address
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
		parts[i] = mailapi.Part{Message: id, Part: a.Part}
	}
	return mailapi.Draft{
		Account: string(l.entry.account.ID), From: msg.From.Addr,
		To: addresses(lists[0]), Cc: addresses(lists[1]), Bcc: addresses(lists[2]),
		Subject: msg.Subject, Text: b.Text, Replaces: id, Parts: parts, Files: []mailapi.File{},
	}, attachments(b.Attachments), nil
}
