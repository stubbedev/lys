package mailapi

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	Program       = "lys-mail"
	ClientProgram = "lys-mail-client"

	Unit      = "lys-mail.service"
	Interface = "dev.stubbe.lys.Mail1"
)

var ServiceAddress = dbusx.Address{Name: Interface, Path: "/dev/stubbe/lys/Mail", Interface: Interface, Activatable: true}

const errorPrefix = Interface + ".Error."

var (
	ErrNoSuchAccount = dbusx.NewNamedError(errorPrefix+"NoSuchAccount", "no such account")
	ErrNoSuchMessage = dbusx.NewNamedError(errorPrefix+"NoSuchMessage", "no such message")
	ErrNoFolder      = dbusx.NewNamedError(errorPrefix+"NoFolder", "no such folder")
	ErrNotSynced     = dbusx.NewNamedError(errorPrefix+"NotSynced", "not synced yet")
	ErrOffline       = dbusx.NewNamedError(errorPrefix+"Offline", "offline")
	ErrTooLarge      = dbusx.NewNamedError(errorPrefix+"TooLarge", "too large")
)

const Inbox = "INBOX"

type State string

const (
	StateOffline State = "offline"
	StateSyncing State = "syncing"
	StateOnline  State = "online"
	StateFailed  State = "failed"
	StateSignIn  State = "sign-in"
)

type Role string

const (
	RoleNone    Role = ""
	RoleInbox   Role = "inbox"
	RoleArchive Role = "archive"
	RoleTrash   Role = "trash"
	RoleSent    Role = "sent"
	RoleDrafts  Role = "drafts"
	RoleJunk    Role = "junk"
)

func ParseRole(s string) (Role, error) {
	switch r := Role(s); r {
	case RoleNone, RoleInbox, RoleArchive, RoleTrash, RoleSent, RoleDrafts, RoleJunk:
		return r, nil
	default:
		return "", fmt.Errorf("folder role %q: want one of inbox, archive, trash, sent, drafts, junk or none", s)
	}
}

type Flag string

const (
	FlagSeen     Flag = "seen"
	FlagAnswered Flag = "answered"
	FlagFlagged  Flag = "flagged"
	FlagDraft    Flag = "draft"
	FlagDeleted  Flag = "deleted"
)

type Account struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	State   State  `json:"state"`
	Error   string `json:"error"`
}

type Folder struct {
	Name   string `json:"name"`
	Role   Role   `json:"role"`
	Delim  string `json:"delim"`
	Unread uint32 `json:"unread"`
}

type Summary struct {
	ID          int64  `json:"id"`
	Thread      int64  `json:"thread"`
	Date        int64  `json:"date"`
	Account     string `json:"account"`
	Folder      string `json:"folder"`
	FromName    string `json:"from_name"`
	FromAddr    string `json:"from_addr"`
	Subject     string `json:"subject"`
	Snippet     string `json:"snippet"`
	Flags       []Flag `json:"flags"`
	Attachments bool   `json:"attachments"`
}

type Address struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

type Envelope struct {
	ID        int64     `json:"id"`
	Account   string    `json:"account"`
	Folder    string    `json:"folder"`
	Thread    int64     `json:"thread"`
	MessageID string    `json:"message_id"`
	InReplyTo string    `json:"in_reply_to"`
	Date      int64     `json:"date"`
	Subject   string    `json:"subject"`
	From      Address   `json:"from"`
	To        []Address `json:"to"`
	Cc        []Address `json:"cc"`
	ReplyTo   []Address `json:"reply_to"`
	Size      int64     `json:"size"`
	Flags     []Flag    `json:"flags"`
}

type Attachment struct {
	Part string `json:"part"`
	Type string `json:"type"`
	Name string `json:"name"`
	Size int64  `json:"size"`
	// ContentID is what the message's HTML names the part by, "" for none.
	ContentID string `json:"content_id"`
}

type Body struct {
	Text        string       `json:"text"`
	HTML        string       `json:"html"`
	Attachments []Attachment `json:"attachments"`
}

type CountsEvent struct {
	Account string `dbus:"account"`
	Folder  string `dbus:"folder"`
	Unread  uint32 `dbus:"unread"`
}

type NewMailEvent struct {
	Account  string    `dbus:"account"`
	Folder   string    `dbus:"folder"`
	Messages []Summary `dbus:"messages"`
}

type AccountEvent struct {
	Account string `dbus:"account"`
	State   State  `dbus:"state"`
	Error   string `dbus:"error"`
}

type AccountsEvent struct {
	Accounts []Account `dbus:"accounts"`
}

var (
	CountsChanged   = dbusx.NewSignal[CountsEvent](Interface, "CountsChanged")
	NewMail         = dbusx.NewSignal[NewMailEvent](Interface, "NewMail")
	AccountChanged  = dbusx.NewSignal[AccountEvent](Interface, "AccountChanged")
	AccountsChanged = dbusx.NewSignal[AccountsEvent](Interface, "AccountsChanged")
)

type Client struct{ remote dbusx.Remote }

func NewClient(conn *dbus.Conn) Client {
	return Client{remote: dbusx.NewRemote(conn, ServiceAddress)}
}

func ask[T any](ctx context.Context, c Client, what, method string, args ...any) (T, error) {
	out, err := dbusx.Ask[T](ctx, c.remote, method, args...)
	if err != nil {
		return out, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

func (c Client) tell(ctx context.Context, what, method string, args ...any) error {
	if err := c.remote.Call(ctx, method, nil, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func (c Client) Accounts(ctx context.Context) ([]Account, error) {
	return ask[[]Account](ctx, c, "list the accounts", "Accounts")
}

func (c Client) Folders(ctx context.Context, account string) ([]Folder, error) {
	return ask[[]Folder](ctx, c, "list the folders of account "+account, "Folders", account)
}

func (c Client) SignIn(ctx context.Context, account string) (string, error) {
	return ask[string](ctx, c, "sign in account "+account, "SignIn", account)
}

func (c Client) Sync(ctx context.Context, account string) error {
	return c.tell(ctx, "sync account "+account, "Sync", account)
}

func (c Client) NewestUnread(ctx context.Context, account, folder string, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("read the newest %d unread of account %s folder %q", limit, account, folder), "NewestUnread", account, folder, limit)
}

func (c Client) MarkRead(ctx context.Context, ids []int64, read bool) error {
	return c.tell(ctx, fmt.Sprintf("mark messages %v read=%t", ids, read), "MarkRead", ids, read)
}

func (c Client) Archive(ctx context.Context, ids []int64) error {
	return c.tell(ctx, fmt.Sprintf("archive messages %v", ids), "Archive", ids)
}
