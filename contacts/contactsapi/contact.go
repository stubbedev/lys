package contactsapi

import "context"

// Contact is what a card says that lys shows and changes. What else a card has
// stays as it is.
type Contact struct {
	// FullName is what to call them, "" to have it made of Name.
	FullName     string
	Name         Name
	Nicknames    []string
	Organization string
	// Units are the parts of the organisation, the larger first.
	Units     []string
	Title     string
	Emails    []Field
	Phones    []Field
	Links     []Field
	Handles   []Handle
	Addresses []Address
	Birthday  Date
	// Anniversary is a day that comes back every year.
	Anniversary Date
	Note        string
	Categories  []string
}

// Name is a name in its parts.
type Name struct{ Prefix, Given, Middle, Family, Suffix string }

// Purpose is what one detail of several is for: its types in small letters, home,
// work, cell and others, the label somebody gave it, and whether it is the one
// to use first.
type Purpose struct {
	Types     []string
	Label     string
	Preferred bool
}

// Field is an email address, a phone number or a link.
type Field struct {
	Value   string
	Purpose Purpose
}

// Handle is a name at a messaging service.
type Handle struct {
	Service, Name string
	Purpose       Purpose
}

// Address is a postal address.
type Address struct {
	Box, Extended, Street, City, Region, Code, Country string
	Purpose                                            Purpose
}

// Date is a day: each part 0 for not known, or Text, what a card says that is no
// date.
type Date struct {
	Year, Month, Day int32
	Text             string
}

// Changed is a contact that was made or changed, and what undoes that.
type Changed struct {
	Card CardID
	Undo Token
}

// AddContact makes a card in an address book, the usual one for "".
func (c Client) AddContact(ctx context.Context, to BookID, contact Contact) (Changed, error) {
	return ask[Changed](ctx, c, "add a contact", "AddContact", to, contact)
}

// ChangeContact makes the card be as to in what that has other than from, which
// the user saw.
func (c Client) ChangeContact(ctx context.Context, id CardID, from, to Contact) (Changed, error) {
	return ask[Changed](ctx, c, "change a contact", "ChangeContact", id, from, to)
}

// SetPicture gives the card a picture, a file of one, or none for no bytes.
func (c Client) SetPicture(ctx context.Context, id CardID, picture []byte) (Changed, error) {
	return ask[Changed](ctx, c, "change a picture", "SetPicture", id, picture)
}

// MoveCard puts the card in another address book.
func (c Client) MoveCard(ctx context.Context, id CardID, to BookID) (Changed, error) {
	return ask[Changed](ctx, c, "move a contact", "MoveCard", id, to)
}

// DeletePeople deletes people with all their cards.
func (c Client) DeletePeople(ctx context.Context, ids []CardID) (Token, error) {
	return ask[Token](ctx, c, "delete people", "DeletePeople", ids)
}

// DeleteCard deletes one card.
func (c Client) DeleteCard(ctx context.Context, id CardID) (Token, error) {
	return ask[Token](ctx, c, "delete a contact", "DeleteCard", id)
}

// Pair are two people who may be one, and why: they share a name, or an email
// address or a phone number.
type Pair struct {
	A, B Summary
	Why  Likeness
}

// Likeness is what two people share.
type Likeness string

const (
	SameName  Likeness = "same-name"
	SameEmail Likeness = "same-email"
	SamePhone Likeness = "same-phone"
)

// Duplicates are at most limit pairs of people who may be one.
func (c Client) Duplicates(ctx context.Context, limit uint32) ([]Pair, error) {
	return ask[[]Pair](ctx, c, "look for people who are there twice", "Duplicates", limit)
}

// Join shows people as one. Their cards stay as they are.
func (c Client) Join(ctx context.Context, ids []CardID) (Token, error) {
	return ask[Token](ctx, c, "join people", "Join", ids)
}

// Part shows a card as a person of its own, for good.
func (c Client) Part(ctx context.Context, id CardID) (Token, error) {
	return ask[Token](ctx, c, "part a person", "Part", id)
}

// KeepApart has two people not be offered as one again.
func (c Client) KeepApart(ctx context.Context, a, b CardID) (Token, error) {
	return ask[Token](ctx, c, "keep two people apart", "KeepApart", a, b)
}
