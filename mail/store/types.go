package store

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/mail/envelope"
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

func (f Flags) literal() string { return strconv.Itoa(int(f)) }

func (f Flags) With(flag Flags, set bool) Flags {
	if set {
		return f | flag
	}
	return f &^ flag
}

type NewMessage struct {
	UID         UID
	Flags       Flags
	Size        int64
	Envelope    envelope.Envelope
	Snippet     string
	Text        string
	Attachments bool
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

func (s FolderState) Fetched() bool { return s.UIDNext != 0 }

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
	FolderName  string
	From        envelope.Address
	Subject     string
	Snippet     string
	Flags       Flags
	Attachments bool
}

type Message struct {
	Summary
	Account    AccountID
	Folder     FolderID
	UID        UID
	MessageID  string
	InReplyTo  string
	Size       int64
	Recipients envelope.Recipients
}

type Location struct {
	ID      MessageID
	Account AccountID
	Folder  FolderID
	Name    string
	UID     UID
	Flags   Flags
}

type Pending struct {
	Location
	Changed Flags
}

type Filter struct {
	Read        mailapi.ReadState
	Flagged     bool
	Attachments bool
	Since       time.Time
	Before      time.Time
}

type Cursor struct {
	Date time.Time
	ID   MessageID
}

type UIDRange struct {
	Min, Max UID
	Count    int
}
