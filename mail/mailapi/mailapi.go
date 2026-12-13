package mailapi

import (
	"context"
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
	ErrOffline       = Interface + ".Error.Offline"
)

const Inbox = "INBOX"

const (
	StateOffline = "offline"
	StateSyncing = "syncing"
	StateOnline  = "online"
	StateFailed  = "failed"
	StateSignIn  = "sign-in"
)

type Account struct {
	ID      string
	Name    string
	Address string
	State   string
	Error   string
}

type Folder struct {
	Name   string
	Role   string
	Unread uint32
}

type Summary struct {
	ID       int64
	Thread   int64
	Date     int64
	FromName string
	FromAddr string
	Subject  string
	Snippet  string
	Flags    []string
}

type Address struct {
	Name string
	Addr string
}

type Envelope struct {
	ID        int64
	Account   string
	Folder    string
	Thread    int64
	MessageID string
	InReplyTo string
	Date      int64
	Subject   string
	From      Address
	To        []Address
	Cc        []Address
	ReplyTo   []Address
	Size      int64
	Flags     []string
}

type Attachment struct {
	Part string
	Type string
	Name string
	Size int64
}

type Body struct {
	Text        string
	HTML        string
	Attachments []Attachment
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
	State   string `dbus:"state"`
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
