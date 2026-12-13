package store

import (
	"fmt"
	"time"
)

type (
	AccountID int64
	FolderID  int64
	MessageID int64
	ThreadID  int64
	UID       uint32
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

type Folder struct {
	ID      FolderID
	Account AccountID
	Name    string
	Role    Role
	State   FolderState
	Unread  uint32
}

type Summary struct {
	ID      MessageID
	Thread  ThreadID
	Date    time.Time
	From    Address
	Subject string
	Snippet string
	Flags   Flags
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
