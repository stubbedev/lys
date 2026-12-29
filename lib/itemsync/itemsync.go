// Package itemsync keeps a collection of items here the same as one on a
// server, without waiting for the server: a change is made here at once,
// kept in a queue, and sent when the server can be reached. It serves
// calendars and address books over DAV, and any other server that a
// Remote can be written for.
//
// Nothing that anyone wrote is lost. Every change carries what it was
// made from, so two changes to one item are told from one after the
// other: they are merged field by field, and where that cannot be done
// both are kept, the change made here as a new item. A change to an item
// that the other side deleted brings the item back.
//
// The engine may be stopped between any two steps. What is sent is noted
// before it is sent, so a request whose answer was lost is recognised in
// what the server holds instead of being taken for a stranger's change.
package itemsync

import (
	"context"
	"errors"
	"time"
)

// ID names an item here for as long as it exists.
type ID string

// Name is what a Remote is told to call an item it makes, so that the
// item is found again when the answer is lost. It is never used twice.
type Name string

// Ref is where an item is on the server.
type Ref string

// ETag is the version of an item on the server.
type ETag string

// Token is how far the changes of a server were read, "" for not at all.
type Token string

// Content is an item: its media type and its bytes.
type Content struct {
	Type string
	Data string
}

// Revision is an item at one version.
type Revision struct {
	ETag ETag
	Content
}

// Item is an item as a server holds it.
type Item struct {
	Ref Ref
	Revision
	// Marked is an item that still has the mark of a Marking Remote.
	Marked bool
}

// Stamp is the version an item on the server is at.
type Stamp struct {
	Ref  Ref
	ETag ETag
	// Name is what the item was made under, if it was made here.
	Name Name
}

// Change is an item that a server says is new or changed.
type Change struct {
	Stamp
	// Content is what it now holds, nil for a server that has to be asked
	// for it.
	Content *Content
	// Marked is as Item has it.
	Marked bool
}

// Changes are what changed on a server since a Token.
type Changes struct {
	Changed []Change
	Removed []Ref
	// Complete is a server that cannot tell what changed, and lists every
	// item it holds instead.
	Complete bool
	// Next is where the next look begins.
	Next Token
	// More is a server that told a part; the rest follows from Next.
	More bool
}

// What a Remote answers that it did not do what it was asked. Any other
// error leaves open whether it did.
var (
	// ErrToken is a server that does not know what changed since a Token.
	ErrToken = errors.New("the server no longer knows what changed since the last sync")
	// ErrConflict is an item that is at another version than the one
	// named, or that exists when it was to be made.
	ErrConflict = errors.New("the item changed on the server")
	// ErrGone is an item that the server no longer has.
	ErrGone = errors.New("the item is gone from the server")
	// ErrRefused is a change that the server will not take however often
	// it is sent: the collection is read-only, or the item is invalid.
	ErrRefused = errors.New("the server refuses the change")
)

// RetryAfter is an error of a server that says how long to leave it
// alone for.
type RetryAfter interface {
	error
	RetryAfter() time.Duration
}

// Remote is a collection on a server. The engine calls it from one
// goroutine at a time.
type Remote interface {
	// Changes tells what changed since a Token this Remote gave, or
	// everything it holds for "". A token it does not know is ErrToken.
	Changes(ctx context.Context, since Token) (Changes, error)
	// Fetch reads items, leaving out those that are gone.
	Fetch(ctx context.Context, refs []Ref) ([]Item, error)
	// Find looks for the item Create made under name, nil when there is
	// none. It finds it whatever became of the content since.
	Find(ctx context.Context, name Name) (*Item, error)
	// Create makes an item under name. It is ErrConflict when Create made
	// one under that name before, for a server that can tell: the engine
	// asks Find before it makes one again. What it returns is what the server
	// holds, which may be written another way than what it was sent.
	Create(ctx context.Context, name Name, c Content) (Item, error)
	// Replace writes c over the item at the version at names, and returns
	// it as Create does. It is ErrConflict at another version and ErrGone
	// for one that is not there.
	Replace(ctx context.Context, at Stamp, c Content) (Item, error)
	// Delete removes the item at the version at names, with the errors of
	// Replace.
	Delete(ctx context.Context, at Stamp) error
}

// Partial is a Remote whose server has no place for all that an item
// says: what it does not hold is kept here alone. A Remote made around one
// has to be Partial as well.
type Partial interface {
	Remote
	// Whole is what an item that was kept is once the server holds got of
	// it: what got says, and what the server has no place for from kept.
	// The server is owed the item where got had it become something else
	// that the server does not know of, such as the next time of a todo.
	Whole(kept, got Content) (whole Content, owed bool)
}

// Marking is a Remote that leaves a mark on an item it makes, by which Find
// knows it. The mark is there until the engine has the item recorded with its
// Ref: whatever stops the engine before leaves a mark, and never an item that
// is made twice. A Remote made around one has to be Marking as well.
type Marking interface {
	Remote
	// Unmark takes the mark off the item at the version at names, with the
	// errors of Replace, and gives what the server then holds. Replace takes it
	// off as well. A mark that another client may still look for stays.
	Unmark(ctx context.Context, at Stamp) (Item, error)
}

// Store keeps the records of one collection.
type Store interface {
	// Update runs do in a transaction: what it wrote is kept whole once
	// Update returns nil, and not at all when do fails. Transactions run
	// one after the other.
	Update(ctx context.Context, do func(Tx) error) error
}

// Tx reads and writes records within one transaction. The records it
// gives are the caller's to keep but not to change in place.
type Tx interface {
	// Token is where the next look at the server begins.
	Token(ctx context.Context) (Token, error)
	SetToken(ctx context.Context, t Token) error
	// Stamps are the versions of all items that have a Ref.
	Stamps(ctx context.Context) (map[Ref]ETag, error)
	// ByRef and ByID are the records there are of those named, in any
	// order.
	ByRef(ctx context.Context, refs []Ref) ([]Record, error)
	ByID(ctx context.Context, ids []ID) ([]Record, error)
	// Edits are the records with an Edit, by when it is due and then by ID.
	Edits(ctx context.Context) ([]Record, error)
	// Write adds or replaces records, by their ID.
	Write(ctx context.Context, records []Record) error
	// Drop removes records.
	Drop(ctx context.Context, ids []ID) error
}

// Rules are what the engine has to know of what items hold.
type Rules interface {
	// Same reports that a and b say the same, though a server may have
	// written one of them its own way.
	Same(a, b Content) bool
	// Merge is what local and remote made of base together; ok is false
	// when they changed the same thing to different ends.
	Merge(base, local, remote Content) (merged Content, ok bool)
	// Copy is c as an item of its own beside the one it was, with an
	// identity made from id: servers refuse two items with one UID.
	Copy(c Content, id ID) Content
}
