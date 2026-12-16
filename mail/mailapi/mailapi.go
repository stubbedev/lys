package mailapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	Unit      = "lys-mail.service"
	BusName   = "dev.stubbe.lys.Mail1"
	Path      = dbus.ObjectPath("/dev/stubbe/lys/Mail1")
	Interface = "dev.stubbe.lys.Mail1"
)

const (
	ErrNoSuchAccount = Interface + ".Error.NoSuchAccount"
	ErrNoSuchMessage = Interface + ".Error.NoSuchMessage"
	ErrNoFolder      = Interface + ".Error.NoFolder"
	ErrNotSynced     = Interface + ".Error.NotSynced"
	ErrOffline       = Interface + ".Error.Offline"
	ErrTooLarge      = Interface + ".Error.TooLarge"
)

func named(err error, name string) bool {
	de, ok := errors.AsType[dbus.Error](err)
	return ok && de.Name == name
}

func NoSuchMessage(err error) bool { return named(err, ErrNoSuchMessage) }

func NotSynced(err error) bool { return named(err, ErrNotSynced) }

// TooLarge reports a message refused for holding more than one message
// carries.
func TooLarge(err error) bool { return named(err, ErrTooLarge) }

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

type Client struct{ obj dbus.BusObject }

func NewClient(conn *dbus.Conn) Client {
	return Client{obj: conn.Object(BusName, Path)}
}

func (c Client) Accounts(ctx context.Context) ([]Account, error) {
	var out []Account
	if err := c.obj.CallWithContext(ctx, Interface+".Accounts", 0).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: list the accounts: %w", BusName, err)
	}
	return out, nil
}

func (c Client) Folders(ctx context.Context, account string) ([]Folder, error) {
	var out []Folder
	if err := c.obj.CallWithContext(ctx, Interface+".Folders", 0, account).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: list the folders of account %s: %w", BusName, account, err)
	}
	return out, nil
}

func (c Client) SignIn(ctx context.Context, account string) (string, error) {
	var url string
	if err := c.obj.CallWithContext(ctx, Interface+".SignIn", 0, account).Store(&url); err != nil {
		return "", fmt.Errorf("%s: sign in account %s: %w", BusName, account, err)
	}
	return url, nil
}

func (c Client) Sync(ctx context.Context, account string) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Sync", 0, account).Err; err != nil {
		return fmt.Errorf("%s: sync account %s: %w", BusName, account, err)
	}
	return nil
}

func (c Client) NewestUnread(ctx context.Context, account, folder string, limit uint32) ([]Summary, error) {
	var out []Summary
	if err := c.obj.CallWithContext(ctx, Interface+".NewestUnread", 0, account, folder, limit).Store(&out); err != nil {
		return nil, fmt.Errorf("%s: read the newest %d unread of account %s folder %q: %w", BusName, limit, account, folder, err)
	}
	return out, nil
}

func (c Client) MarkRead(ctx context.Context, ids []int64, read bool) error {
	if err := c.obj.CallWithContext(ctx, Interface+".MarkRead", 0, ids, read).Err; err != nil {
		return fmt.Errorf("%s: mark messages %v read=%t: %w", BusName, ids, read, err)
	}
	return nil
}

func (c Client) Archive(ctx context.Context, ids []int64) error {
	if err := c.obj.CallWithContext(ctx, Interface+".Archive", 0, ids).Err; err != nil {
		return fmt.Errorf("%s: archive messages %v: %w", BusName, ids, err)
	}
	return nil
}
