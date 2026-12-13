package mailbus

import (
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/store"
)

const (
	BusName   = "dev.stubbe.lys.Mail1"
	Path      = dbus.ObjectPath("/dev/stubbe/lys/Mail1")
	Interface = "dev.stubbe.lys.Mail1"
)

const (
	ErrNoSuchAccount = Interface + ".Error.NoSuchAccount"
	ErrNoSuchMessage = Interface + ".Error.NoSuchMessage"
	ErrOffline       = Interface + ".Error.Offline"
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

var (
	CountsChanged  = dbusx.NewSignal[CountsEvent](Interface, "CountsChanged")
	NewMail        = dbusx.NewSignal[NewMailEvent](Interface, "NewMail")
	AccountChanged = dbusx.NewSignal[AccountEvent](Interface, "AccountChanged")
)

var flagNames = []struct {
	flag store.Flags
	name string
}{
	{store.FlagSeen, "seen"},
	{store.FlagAnswered, "answered"},
	{store.FlagFlagged, "flagged"},
	{store.FlagDraft, "draft"},
	{store.FlagDeleted, "deleted"},
}

func flags(f store.Flags) []string {
	out := make([]string, 0, len(flagNames))
	for _, n := range flagNames {
		if f&n.flag != 0 {
			out = append(out, n.name)
		}
	}
	return out
}

func summary(m store.Summary) Summary {
	return Summary{
		ID: int64(m.ID), Thread: int64(m.Thread), Date: m.Date.Unix(),
		FromName: m.From.Name, FromAddr: m.From.Addr, Subject: m.Subject, Snippet: m.Snippet, Flags: flags(m.Flags),
	}
}

func summaries(list []store.Summary) []Summary {
	out := make([]Summary, len(list))
	for i, m := range list {
		out[i] = summary(m)
	}
	return out
}

func addresses(list []store.Address) []Address {
	out := make([]Address, len(list))
	for i, a := range list {
		out[i] = Address(a)
	}
	return out
}

func wireBody(b body.Body) Body {
	out := Body{Text: b.Text, HTML: b.HTML, Attachments: make([]Attachment, len(b.Attachments))}
	for i, a := range b.Attachments {
		out.Attachments[i] = Attachment(a)
	}
	return out
}
