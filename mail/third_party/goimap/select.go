package imap

// SelectOptions contains options for the SELECT or EXAMINE command.
type SelectOptions struct {
	ReadOnly  bool
	CondStore bool           // requires CONDSTORE
	QResync   *SelectQResync // requires QRESYNC, enabled
}

// SelectQResync is what the client knew of a mailbox when it last held it
// open (RFC 7162 section 3.2.5): the server reports the messages expunged
// since ModSeq as SelectData.Vanished and those changed as
// SelectData.Changed.
type SelectQResync struct {
	UIDValidity uint32
	ModSeq      uint64
	// KnownUIDs, when not empty, narrows the expunges reported to these.
	KnownUIDs UIDSet
}

// SelectChange is a message whose flags changed since the ModSeq a QRESYNC
// selection named.
type SelectChange struct {
	UID    UID
	Flags  []Flag
	ModSeq uint64
}

// SelectData is the data returned by a SELECT command.
//
// In the old RFC 2060, PermanentFlags, UIDNext and UIDValidity are optional.
type SelectData struct {
	// Flags defined for this mailbox
	Flags []Flag
	// Flags that the client can change permanently
	PermanentFlags []Flag
	// Number of messages in this mailbox (aka. "EXISTS")
	NumMessages uint32
	// Sequence number of the first unseen message. Obsolete, IMAP4rev1 only.
	// Server-only, not supported in imapclient.
	FirstUnseenSeqNum uint32
	// Number of recent messages in this mailbox. Obsolete, IMAP4rev1 only.
	// Server-only, not supported in imapclient.
	NumRecent   uint32
	UIDNext     UID
	UIDValidity uint32

	List *ListData // requires IMAP4rev2

	HighestModSeq uint64 // requires CONDSTORE

	// Vanished and Changed answer SelectOptions.QResync.
	Vanished UIDSet
	Changed  []SelectChange

	// ReadOnly indicates that the mailbox is read-only.
	ReadOnly bool
}
