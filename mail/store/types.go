package store

import (
	"time"

	"github.com/stubbedev/lys/mail/mailapi"
)

type (
	AccountID int64
	FolderID  int64
	MessageID int64
	ThreadID  int64
	UID       uint32
)

type UIDSpan struct {
	Low, High UID
}

func (u UIDSpan) Holds(uid UID) bool { return uid >= u.Low && uid <= u.High }

type Flags uint8

const (
	FlagSeen Flags = 1 << iota
	FlagAnswered
	FlagFlagged
	FlagDraft
	FlagDeleted
)

const flagsMask = FlagSeen | FlagAnswered | FlagFlagged | FlagDraft | FlagDeleted

func (f Flags) Seen() bool { return f&FlagSeen != 0 }

func (f Flags) With(flag Flags, set bool) Flags {
	if set {
		return f | flag
	}
	return f &^ flag
}

type Address struct {
	Name string `json:"name,omitempty"`
	Addr string `json:"addr"`
}

type Recipients struct {
	To      []Address `json:"to,omitempty"`
	Cc      []Address `json:"cc,omitempty"`
	ReplyTo []Address `json:"reply_to,omitempty"`
}

type Envelope struct {
	MessageID  string
	InReplyTo  string
	References []string
	Date       time.Time
	From       Address
	Subject    string
	Recipients Recipients
}

type NewMessage struct {
	UID      UID
	Flags    Flags
	Size     int64
	Envelope Envelope
	Snippet  string
	Text     string
}

type FlagUpdate struct {
	UID   UID
	Flags Flags
}

type FolderState struct {
	UIDValidity   uint32
	UIDNext       UID
	HighestModSeq uint64
}

type Mailbox struct {
	Name  string
	Role  mailapi.Role
	Delim string
}

type Folder struct {
	ID      FolderID
	Account AccountID
	Mailbox
	State  FolderState
	Unread uint32
}

type Summary struct {
	ID          MessageID
	Thread      ThreadID
	Date        time.Time
	AccountName string
	From        Address
	Subject     string
	Snippet     string
	Flags       Flags
}

type Message struct {
	Summary
	Account    AccountID
	Folder     FolderID
	FolderName string
	UID        UID
	MessageID  string
	InReplyTo  string
	Size       int64
	Recipients Recipients
}

type Location struct {
	ID      MessageID
	Account AccountID
	Folder  FolderID
	Name    string
	UID     UID
	Flags   Flags
}

type Cursor struct {
	Date time.Time
	ID   MessageID
}

type UIDRange struct {
	Min, Max UID
	Count    int
}
