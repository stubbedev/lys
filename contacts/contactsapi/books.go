package contactsapi

import (
	"context"

	"github.com/stubbedev/lys/lib/itemsync/standing"
)

// BookID names an address book for as long as there is one.
type BookID string

// Kind is where an address book is kept.
type Kind = standing.Kind

const (
	// Local is kept by lys-contacts alone.
	Local = standing.Local
	// Folder is a folder of .vcf files.
	Folder Kind = "vcf-folder"
	// Online is on the server of an account.
	Online = standing.Online
)

// Book is one address book.
type Book struct {
	ID   BookID
	Kind Kind
	Name string
	// Account is the id of the account it is of, "" for none.
	Account string
	// Place is the folder it is read from, "" for others.
	Place    string
	ReadOnly bool
	// Usual is the one that new contacts go to.
	Usual bool
	State standing.State
	// Error is why it is standing.Offline, in words.
	Error string
	// Waiting is how many changes were not sent yet.
	Waiting int32
}

// NewBook is an address book to add: a Local one, or a Folder, whose Place is the
// folder; one of those without a Name is called what it says itself. An account
// has those that its server has.
type NewBook struct {
	Kind  Kind
	Name  string
	Place string
}

// AddedBook is an address book that was added, and what takes it away again.
type AddedBook struct {
	ID   BookID
	Undo Token
}

// Books are all address books, by account.
func (c Client) Books(ctx context.Context) ([]Book, error) {
	return ask[[]Book](ctx, c, "list the address books", "Books")
}

func (c Client) AddBook(ctx context.Context, n NewBook) (AddedBook, error) {
	return ask[AddedBook](ctx, c, "add the address book "+n.Name, "AddBook", n)
}

func (c Client) RenameBook(ctx context.Context, id BookID, name string) (Token, error) {
	return ask[Token](ctx, c, "rename an address book to "+name, "RenameBook", id, name)
}

// RemoveBook takes the address book away: a Local one with all it has, and of a
// Folder only the showing. An Online one stays for as long as its account does.
func (c Client) RemoveBook(ctx context.Context, id BookID) (Token, error) {
	return ask[Token](ctx, c, "remove the address book "+string(id), "RemoveBook", id)
}

// SetUsual has new contacts go to the address book.
func (c Client) SetUsual(ctx context.Context, id BookID) (Token, error) {
	return ask[Token](ctx, c, "make the address book "+string(id)+" the usual one", "SetUsual", id)
}

// Sync has every address book looked at now, and what waits sent.
func (c Client) Sync(ctx context.Context) error {
	return c.tell(ctx, "sync the address books", "Sync")
}

// What became of a change that did not go as it was made.
type ProblemKind = standing.ProblemKind

const (
	Refused  = standing.Refused
	Copied   = standing.Copied
	Revived  = standing.Revived
	Restored = standing.Restored
)

// Problem is a change that did not go as it was made. Card is the contact, and
// Copy the new one of a Copied; Text is what the server said, in its
// words.
type Problem struct {
	ID         int64
	Kind       standing.ProblemKind
	Book       BookID
	Card, Copy CardID
	Name       string
	Text       string
	At         int64
}

// Problems are those nobody settled yet, the newest first.
func (c Client) Problems(ctx context.Context) ([]Problem, error) {
	return ask[[]Problem](ctx, c, "list the changes that did not go through", "Problems")
}

// Settle is done with a problem: a Refused change is given up, and any
// other was only to be known.
func (c Client) Settle(ctx context.Context, id int64) error {
	return c.tell(ctx, "settle a change that did not go through", "Settle", id)
}
