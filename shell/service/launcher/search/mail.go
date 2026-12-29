package search

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/mail"
)

// MailSettle is how long a query stands still before lys-mail is
// asked: typing a word asks once, not once per letter.
const MailSettle = 150 * time.Millisecond

const (
	// mailRows is how many messages a search or the unread list asks
	// lys-mail for.
	mailRows = 30
	// recipientRows is how many recipients the letters of one ask
	// lys-contacts for, and peopleRows how many people.
	recipientRows = 8
	peopleRows    = 20
	// mailCallTimeout bounds each call to lys-mail.
	mailCallTimeout = 10 * time.Second
)

var (
	iconMail        launcher.Icon = launcher.IconName(symbolic.Mail)
	iconMailRead    launcher.Icon = launcher.IconName(symbolic.MailOpen)
	iconCompose     launcher.Icon = launcher.IconName(symbolic.SquarePen)
	iconAttachment  launcher.Icon = launcher.IconName(symbolic.Paperclip)
	iconPerson      launcher.Icon = launcher.IconName(symbolic.User)
	iconGroup       launcher.Icon = launcher.IconName(symbolic.Users)
	mailActionIcons               = [len(mailapi.Answers)]string{
		mailapi.AnswerReply: symbolic.Reply, mailapi.AnswerReplyAll: symbolic.ReplyAll, mailapi.AnswerForward: symbolic.Forward,
	}
	mailAnswerKeys = [len(mailapi.Answers)]string{
		mailapi.AnswerReply: "launcher-action-reply", mailapi.AnswerReplyAll: "launcher-action-reply-all", mailapi.AnswerForward: "launcher-action-forward",
	}
)

// MailStore is lys-mail as the launcher reads and changes it.
type MailStore interface {
	Accounts(ctx context.Context) ([]mailapi.Account, error)
	Search(ctx context.Context, terms string, limit uint32) ([]mailapi.Summary, error)
	From(ctx context.Context, addr string, limit uint32) ([]mailapi.Summary, error)
	Unread(ctx context.Context, limit uint32) ([]mailapi.Summary, error)
	Envelope(ctx context.Context, id int64) (mailapi.Envelope, error)
	Attachments(ctx context.Context, id int64) ([]mailapi.Attachment, error)
	SetRead(ctx context.Context, ids []int64, read bool) error
	Flag(ctx context.Context, ids []int64, flagged bool) error
	MoveTo(ctx context.Context, ids []int64, role mailapi.Role) ([]mailapi.Moved, error)
	Restore(ctx context.Context, moved []mailapi.Moved) error
}

// MailClient is lys-mail-client: each call raises its window with the
// activation token.
type MailClient interface {
	Open(ctx context.Context, id int64, token string) error
	Answer(ctx context.Context, how mailapi.Answer, id int64, token string) error
	Compose(ctx context.Context, m mail.NewMessage, token string) error
}

// MailShelf keeps what lys-mail shows as files the preview shows
// (mail.Shelver).
type MailShelf interface {
	Show(ctx context.Context, id int64, subject string, p mail.Pictures) (mail.Shown, error)
	Attachment(ctx context.Context, id int64, a mailapi.Attachment) (string, error)
	Discard(path string) error
}

// Mail is what the mail rows draw on.
type Mail struct {
	Store  MailStore
	Client MailClient
	Shelf  MailShelf
	// People is whom a message is written to.
	People ContactBook
	// Raise runs call with an activation token once the panel has left
	// the screen, off the UI loop, and says in a toast what failed.
	Raise func(call func(ctx context.Context, token string) error)
	// Toast says text, offering undo as its action when it is not nil.
	Toast func(text string, undo func())
	// Zone reads the messages' dates.
	Zone *time.Location
	// Settle is how long a query stands still before lys-mail is asked.
	Settle time.Duration
	// After waits d or until ctx ends, reporting whether d passed.
	After func(ctx context.Context, d time.Duration) bool
}

// Wait waits d or until ctx ends, reporting whether d passed.
func Wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// mailFailed is the footer's words for a failure of lys-mail's.
func mailFailed(what string, err error) Outcome {
	if errors.Is(err, mail.ErrMessageGone) {
		return Failed{Summary: shelllocale.T("launcher-mail-gone"), Err: err}
	}
	return failed(what, err)
}

// MailFailure is a toast's words for a failure of lys-mail-client's.
func MailFailure(err error) string {
	switch {
	case errors.Is(err, mail.ErrMessageGone):
		return shelllocale.T("launcher-mail-gone")
	case errors.Is(err, mail.ErrNoClient):
		return shelllocale.T("launcher-mail-client-missing")
	}
	return shelllocale.T("launcher-mail-client-failed")
}

// logMail logs a failure of lys-mail's: not lys-mail being away, nor
// a call the session overtook.
func logMail(ctx context.Context, err error) {
	if !errors.Is(err, mail.ErrNoMail) && ctx.Err() == nil {
		log.Printf("launcher: mail: %v", err)
	}
}

// call is a bounded call to lys-mail.
func call[T any](ctx context.Context, do func(ctx context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, mailCallTimeout)
	defer cancel()
	return do(ctx)
}

// messages are message rows and their actions; Enter opens a message
// in lys-mail-client.
type messages struct {
	m   Mail
	env Env
}

// MailSearch is the root's Mail section: lys-mail's search for the
// query, from three letters.
type MailSearch struct{ *messages }

// NewMailSearch searches m; env opens attachments.
func NewMailSearch(m Mail, env Env) MailSearch { return MailSearch{&messages{m: m, env: env}} }

// Spec implements Provider.
func (MailSearch) Spec() Spec { return Spec{Section: SectionMail, MinQuery: 3, Weight: -8} }

// Query implements Querier: once the query stands still, lys-mail's
// search for it. lys-mail not running, or holding no account, lists
// nothing and says nothing.
func (p MailSearch) Query(ctx context.Context, query string, publish func([]Entry)) {
	if !p.m.After(ctx, p.m.Settle) {
		return
	}
	found, err := call(ctx, func(ctx context.Context) ([]mailapi.Summary, error) {
		return p.m.Store.Search(ctx, strings.TrimSpace(query), mailRows)
	})
	p.publish(ctx, found, err, publish)
}

// unreadMail is every account's newest unread messages, newest first.
type unreadMail struct{ *messages }

func (unreadMail) Spec() Spec { return Spec{Section: SectionNone} }

func (p unreadMail) Load(ctx context.Context, publish func([]Entry)) {
	found, err := call(ctx, func(ctx context.Context) ([]mailapi.Summary, error) { return p.m.Store.Unread(ctx, mailRows) })
	p.publish(ctx, found, err, publish)
}

func (p *messages) publish(ctx context.Context, found []mailapi.Summary, err error, publish func([]Entry)) {
	if err != nil {
		logMail(ctx, err)
		return
	}
	entries := make([]Entry, len(found))
	for i, s := range found {
		entries[i] = p.entry(s)
	}
	publish(entries)
}

// mailMessage is a message row's data.
type mailMessage struct {
	summary mailapi.Summary
}

func (d mailMessage) has(f mailapi.Flag) bool { return slices.Contains(d.summary.Flags, f) }

func (d mailMessage) subject() string {
	return cmp.Or(d.summary.Subject, shelllocale.T("dropdown-mail-no-subject"))
}

// entry is message s's row: its subject over its sender, date and
// account, an unread mark, and the message as lys-mail shows it in the
// pane.
func (p *messages) entry(s mailapi.Summary) Entry {
	d := mailMessage{summary: s}
	sender := cmp.Or(s.FromName, s.FromAddr)
	at := shelllocale.Desktop().Date(time.Unix(s.Date, 0).In(p.m.Zone))
	e := Entry{
		ID: "mail:" + strconv.FormatInt(s.ID, 10), Title: d.subject(), Subtitle: i18n.Detail(sender, at, s.Account),
		Keywords: s.FromAddr, Icon: iconMailRead, Data: d,
		Preview: launcher.Preview{
			File: p.previewFile(d), Message: &launcher.PreviewMessage{ID: s.ID, Subject: d.subject(), Read: d.has(mailapi.FlagSeen)}, Facts: []launcher.PreviewFact{
				{Label: shelllocale.T("launcher-mail-from"), Value: mailto.Format([]mailapi.Address{{Name: s.FromName, Addr: s.FromAddr}})},
				{Label: shelllocale.T("launcher-mail-date"), Value: shelllocale.Desktop().DateTime(time.Unix(s.Date, 0).In(p.m.Zone))},
				{Label: shelllocale.T("launcher-mail-account"), Value: s.Account},
			},
		},
	}
	if !d.has(mailapi.FlagSeen) {
		e.Icon, e.Hint = iconMail, shelllocale.T("launcher-mail-unread")
	}
	return e
}

// previewFile shelves the message as lys-mail shows it, its remote
// pictures blocked, for the pane; peeking marks nothing read.
func (p *messages) previewFile(d mailMessage) func(context.Context) (string, func(), error) {
	return func(ctx context.Context) (string, func(), error) {
		shown, err := call(ctx, func(ctx context.Context) (mail.Shown, error) {
			return p.m.Shelf.Show(ctx, d.summary.ID, d.subject(), mail.PicturesBlocked)
		})
		if err != nil {
			return "", nil, err
		}
		return shown.Path, func() { p.discard(shown.Path) }, nil
	}
}

func (p *messages) discard(path string) {
	if err := p.m.Shelf.Discard(path); err != nil {
		log.Printf("launcher: mail: %v", err)
	}
}

// Actions implements Provider: open, answer, archive, trash, mark,
// flag, and the attachments.
func (p *messages) Actions(e Entry) []Action {
	d, ok := e.Data.(mailMessage)
	if !ok {
		return nil
	}
	id := d.summary.ID
	actions := make([]Action, 0, 10)
	actions = append(actions, p.raised(shelllocale.T("mail-open"), symbolic.Open, id, func(ctx context.Context, token string) error {
		return p.m.Client.Open(ctx, id, token)
	}))
	for _, how := range mailapi.Answers {
		actions = append(actions, p.raised(shelllocale.T(mailAnswerKeys[how]), mailActionIcons[how], id, func(ctx context.Context, token string) error {
			return p.m.Client.Answer(ctx, how, id, token)
		}))
	}
	actions = append(actions,
		p.move(shelllocale.T("launcher-action-archive"), symbolic.Archive, "launcher-mail-archived", id, mailapi.RoleArchive),
		p.move(shelllocale.T("launcher-action-trash"), symbolic.Delete, "launcher-mail-trashed", id, mailapi.RoleTrash),
		p.toggle(d, mailToggles[mailToggleRead]),
		p.toggle(d, mailToggles[mailToggleFlag]),
		Action{Title: shelllocale.T("launcher-action-attachments"), Icon: symbolic.Paperclip, Run: func(context.Context) Outcome {
			return Push{Level: &Level{
				Title: shelllocale.T("launcher-mail-attachments-title", i18n.Str("subject", d.subject())), Placeholder: shelllocale.T("launcher-placeholder-filter"),
				Providers: []Provider{&mailAttachments{m: p.m, env: p.env, message: d}},
			}}
		}},
	)
	return actions
}

// raised is an action that checks message id is still there, then
// closes the panel and does it in lys-mail-client, raised with the
// panel's token. A message gone says so and leaves the panel open.
func (p *messages) raised(title, icon string, id int64, do func(ctx context.Context, token string) error) Action {
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		if _, err := call(ctx, func(ctx context.Context) (mailapi.Envelope, error) { return p.m.Store.Envelope(ctx, id) }); err != nil {
			return mailFailed(title, err)
		}
		return CloseThen{Run: func() { p.m.Raise(do) }}
	}}
}

// move moves message id to its account's folder of role and offers to
// move it back.
func (p *messages) move(title, icon, done string, id int64, role mailapi.Role) Action {
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		moved, err := call(ctx, func(ctx context.Context) ([]mailapi.Moved, error) { return p.m.Store.MoveTo(ctx, []int64{id}, role) })
		if err != nil {
			return mailFailed(title, err)
		}
		p.m.Toast(shelllocale.T(done), p.undo(title, func(ctx context.Context) error { return p.m.Store.Restore(ctx, moved) }))
		return Reload{}
	}}
}

// undo is a toast's Undo: undo, bounded, with what failed toasted.
func (p *messages) undo(title string, undo func(ctx context.Context) error) func() {
	return func() {
		go func() {
			if _, err := call(context.Background(), func(ctx context.Context) (struct{}, error) { return struct{}{}, undo(ctx) }); err != nil {
				log.Printf("launcher: mail: undo %s: %v", title, err)
				p.m.Toast(shelllocale.T("launcher-failed", i18n.Str("what", title)), nil)
			}
		}()
	}
}

// mailToggle is a flag a message has or not that an action flips.
type mailToggle struct {
	flag            mailapi.Flag
	set, unset      string
	setIcon, unIcon string
	setDone, unDone string
	change          func(s MailStore) func(ctx context.Context, ids []int64, on bool) error
}

const (
	mailToggleRead = iota
	mailToggleFlag
)

var mailToggles = [...]mailToggle{
	mailToggleRead: {
		flag: mailapi.FlagSeen, set: "launcher-action-mark-read", unset: "launcher-action-mark-unread",
		setIcon: symbolic.MailOpen, unIcon: symbolic.Mail, setDone: "launcher-mail-marked-read", unDone: "launcher-mail-marked-unread",
		change: func(s MailStore) func(context.Context, []int64, bool) error { return s.SetRead },
	},
	mailToggleFlag: {
		flag: mailapi.FlagFlagged, set: "launcher-action-flag", unset: "launcher-action-unflag",
		setIcon: symbolic.Flag, unIcon: symbolic.FlagOff, setDone: "launcher-mail-flagged", unDone: "launcher-mail-unflagged",
		change: func(s MailStore) func(context.Context, []int64, bool) error { return s.Flag },
	},
}

// toggle flips t on d's message and offers to flip it back.
func (p *messages) toggle(d mailMessage, t mailToggle) Action {
	on := !d.has(t.flag)
	title, icon, done := shelllocale.T(t.set), t.setIcon, shelllocale.T(t.setDone)
	if !on {
		title, icon, done = shelllocale.T(t.unset), t.unIcon, shelllocale.T(t.unDone)
	}
	change, ids := t.change(p.m.Store), []int64{d.summary.ID}
	return Action{Title: title, Icon: icon, Run: func(ctx context.Context) Outcome {
		if _, err := call(ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, change(ctx, ids, on) }); err != nil {
			return mailFailed(title, err)
		}
		p.m.Toast(done, p.undo(title, func(ctx context.Context) error { return change(ctx, ids, !on) }))
		return Reload{}
	}}
}

// mailAttachments lists a message's attachments, each shelved so the
// pane and Quick Look show it and Enter opens it in its default app.
type mailAttachments struct {
	m       Mail
	message mailMessage
	env     Env
}

func (*mailAttachments) Spec() Spec { return Spec{Section: SectionNone} }

func (a *mailAttachments) Load(ctx context.Context, publish func([]Entry)) {
	id := a.message.summary.ID
	list, err := call(ctx, func(ctx context.Context) ([]mailapi.Attachment, error) { return a.m.Store.Attachments(ctx, id) })
	if err != nil {
		log.Printf("launcher: mail: the attachments of message %d: %v", id, err)
		return
	}
	entries := make([]Entry, 0, len(list))
	for _, at := range list {
		path, err := call(ctx, func(ctx context.Context) (string, error) { return a.m.Shelf.Attachment(ctx, id, at) })
		if err != nil {
			log.Printf("launcher: mail: %v", err)
			continue
		}
		size := shelllocale.Desktop().ByteSize(uint64(max(at.Size, 0)))
		entries = append(entries, Entry{
			ID: "attachment:" + at.Part, Title: cmp.Or(at.Name, at.Part), Subtitle: size, Icon: iconAttachment,
			Preview: launcher.Preview{Path: path}, Data: path,
		})
	}
	publish(entries)
}

func (a *mailAttachments) Actions(e Entry) []Action {
	path, ok := e.Data.(string)
	if !ok {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Open, Run: func(context.Context) Outcome {
		return a.env.open(shelllocale.T("launcher-action-open"), path)
	}}}
}

// MailCommands are the rows that reach lys-mail as a whole: Unread Mail,
// Compose Mail, and, for a typed address or mailto: link, writing to it.
// None shows while lys-mail is not running or holds no account.
type MailCommands struct {
	m     Mail
	env   Env
	ready atomic.Bool
}

// NewMailCommands builds the rows; env opens attachments.
func NewMailCommands(m Mail, env Env) *MailCommands { return &MailCommands{m: m, env: env} }

// Spec implements Provider.
func (*MailCommands) Spec() Spec { return Spec{Section: SectionMail, MinQuery: 2} }

// Load implements Loader: the rows, once lys-mail holds an account.
func (c *MailCommands) Load(ctx context.Context, publish func([]Entry)) {
	accounts, err := call(ctx, c.m.Store.Accounts)
	if err != nil || len(accounts) == 0 {
		c.ready.Store(false)
		if err != nil {
			logMail(ctx, err)
		}
		return
	}
	c.ready.Store(true)
	publish([]Entry{
		{ID: "mail:unread", Learn: "mail:unread", Title: shelllocale.T("launcher-picker-unread-mail"), Keywords: "mail inbox new messages email", Icon: iconMail, Data: mailCommandUnread},
		{ID: "mail:compose", Learn: "mail:compose", Title: shelllocale.T("launcher-mail-compose"), Keywords: "mail email write new message send", Icon: iconCompose, Data: mailCommandCompose},
	})
}

type mailCommand uint8

const (
	mailCommandUnread mailCommand = iota
	mailCommandCompose
)

// mailWrite is a row writing to the addresses of a typed address or
// mailto: link.
type mailWrite struct{ to []string }

// Answer implements Answerer: a typed address or mailto: link, while
// lys-mail is there, offers to write to it.
func (c *MailCommands) Answer(query string) []Entry {
	if !c.ready.Load() {
		return nil
	}
	return writeTo(query)
}

// writeTo is the row writing to a typed address or mailto: link. A
// query without an @ costs a prefix test and a byte scan, and allocates
// nothing.
func writeTo(query string) []Entry {
	q := strings.TrimSpace(query)
	if !mailto.IsURI(q) && strings.IndexByte(q, '@') <= 0 {
		return nil
	}
	to, ok := addressesOf(q)
	if !ok {
		return nil
	}
	return []Entry{{
		ID: "mail:write", Title: shelllocale.T("launcher-mail-write-to", i18n.Str("address", strings.Join(to, ", "))),
		Icon: iconCompose, Data: mailWrite{to: to},
	}}
}

// addressesOf reads q as one address or a mailto: link, each address as
// lys-mail-client takes it.
func addressesOf(q string) ([]string, bool) {
	var list []mailapi.Address
	if mailto.IsURI(q) {
		m, err := mailto.Parse(q)
		if err != nil {
			return nil, false
		}
		list = m.To
	} else {
		parsed, err := mailto.Addresses(q)
		if err != nil || len(parsed) != 1 {
			return nil, false
		}
		list = parsed
	}
	out := make([]string, len(list))
	for i, a := range list {
		out[i] = mailto.Format([]mailapi.Address{a})
	}
	return out, len(out) > 0
}

// Actions implements Provider.
func (c *MailCommands) Actions(e Entry) []Action {
	switch d := e.Data.(type) {
	case mailCommand:
		if d == mailCommandUnread {
			return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.Mail, Run: func(context.Context) Outcome {
				return Push{Level: &Level{
					Title: shelllocale.T("launcher-picker-unread-mail"), Placeholder: shelllocale.T("launcher-placeholder-filter"),
					Providers: []Provider{unreadMail{&messages{m: c.m, env: c.env}}},
				}}
			}}}
		}
		return []Action{c.recipients()}
	case mailWrite:
		return []Action{c.compose(d.to)}
	}
	return nil
}

// recipients is Compose Mail's level: a new message to no one, the
// typed address, and the store's addresses the query begins, those
// written to most first. Enter on the typed text writes to it.
func (c *MailCommands) recipients() Action {
	title := shelllocale.T("launcher-mail-compose")
	return Action{Title: title, Icon: symbolic.Send, Run: func(context.Context) Outcome {
		return Push{Level: &Level{
			Title: title, Placeholder: shelllocale.T("launcher-placeholder-recipient"),
			Providers:   []Provider{newMessage{c: c}, &recipientSearch{c: c}},
			SubmitTitle: title,
			Submit: func(ctx context.Context, text string) Outcome {
				to, _ := addressesOf(strings.TrimSpace(text))
				return c.compose(to).Run(ctx)
			},
		}}
	}}
}

// newMessage is Compose Mail's row writing to no one.
type newMessage struct{ c *MailCommands }

func (newMessage) Spec() Spec { return Spec{Section: SectionNone} }

func (newMessage) Immediate() {}

func (newMessage) Whole() {}

func (newMessage) Load(_ context.Context, publish func([]Entry)) {
	publish([]Entry{{ID: "mail:new", Title: shelllocale.T("launcher-mail-new-message"), Icon: iconCompose, Data: mailWrite{}}})
}

func (p newMessage) Actions(e Entry) []Action { return p.c.Actions(e) }

// recipientSearch completes a recipient: the typed address, and once
// the query stands still the people and groups it finds.
type recipientSearch struct{ c *MailCommands }

func (*recipientSearch) Spec() Spec { return Spec{Section: SectionNone, MinQuery: 1} }

func (*recipientSearch) Answer(query string) []Entry { return writeTo(query) }

func (p *recipientSearch) Query(ctx context.Context, query string, publish func([]Entry)) {
	m := p.c.m
	if !m.After(ctx, m.Settle) {
		return
	}
	found, err := call(ctx, func(ctx context.Context) ([]contactsapi.Recipient, error) {
		return m.People.Recipients(ctx, strings.TrimSpace(query), recipientRows)
	})
	if err != nil {
		logContacts(ctx, err)
		return
	}
	entries := make([]Entry, len(found))
	for i, r := range found {
		entries[i] = recipientEntry(r)
	}
	publish(entries)
}

// recipientEntry is a row writing to r, to everybody in it for a group.
func recipientEntry(r contactsapi.Recipient) Entry {
	to, names := make([]string, len(r.To)), make([]string, len(r.To))
	for i, m := range r.To {
		to[i] = mailto.Format([]mailapi.Address{{Name: m.Name, Addr: m.Address}})
		names[i] = cmp.Or(m.Name, m.Address)
	}
	e := Entry{Icon: iconPerson, Data: mailWrite{to: to}}
	if r.Group != "" {
		e.ID, e.Title, e.Subtitle, e.Icon = "mail:group:"+string(r.Group), r.Name, strings.Join(names, ", "), iconGroup
		return e
	}
	e.ID, e.Title = "mail:to:"+r.To[0].Address, cmp.Or(r.Name, r.To[0].Address)
	if e.Title != r.To[0].Address {
		e.Subtitle = r.To[0].Address
	}
	return e
}

func (p *recipientSearch) Actions(e Entry) []Action { return p.c.Actions(e) }

// compose closes the panel and opens a new message in lys-mail-client to
// the addresses.
func (c *MailCommands) compose(to []string) Action {
	return composeAction(c.m, shelllocale.T("launcher-mail-compose"), mail.NewMessage{To: to})
}

// composeAction closes the panel and opens msg in lys-mail-client.
func composeAction(m Mail, title string, msg mail.NewMessage) Action {
	return Action{Title: title, Icon: symbolic.Send, Run: func(context.Context) Outcome {
		return CloseThen{Run: func() {
			m.Raise(func(ctx context.Context, token string) error { return m.Client.Compose(ctx, msg, token) })
		}}
	}}
}

// SendByMail is the action sending the files at paths in a new message
// of lys-mail-client's; nil without mail.
type SendByMail func(paths []string) Action

// NewSendByMail is m's Send by Mail.
func NewSendByMail(m Mail) SendByMail {
	return func(paths []string) Action {
		return composeAction(m, shelllocale.T("launcher-action-send-by-mail"), mail.NewMessage{Paths: paths})
	}
}
