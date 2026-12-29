package contactsapi

import (
	"context"
	"fmt"
)

// GroupID names a group: a card that lists its members, or a category that cards
// say they are of.
type GroupID string

// Group is people of one address book.
type Group struct {
	ID       GroupID
	Book     BookID
	Name     string
	People   int32
	ReadOnly bool
}

// Membership is a group, and how many of some people are in it.
type Membership struct {
	Group  GroupID
	People int32
}

// AddedGroup is a group that was made, and what undoes that.
type AddedGroup struct {
	ID   GroupID
	Undo Token
}

// Groups are all groups, by address book and name.
func (c Client) Groups(ctx context.Context) ([]Group, error) {
	return ask[[]Group](ctx, c, "list the groups", "Groups")
}

// Memberships are the groups that any of ids is in.
func (c Client) Memberships(ctx context.Context, ids []CardID) ([]Membership, error) {
	return ask[[]Membership](ctx, c, fmt.Sprintf("list the groups of %d people", len(ids)), "Memberships", ids)
}

// AddGroup makes a group of an address book, the usual one for "", with the
// people of ids who have a card there.
func (c Client) AddGroup(ctx context.Context, in BookID, name string, ids []CardID) (AddedGroup, error) {
	return ask[AddedGroup](ctx, c, "add the group "+name, "AddGroup", in, name, ids)
}

func (c Client) RenameGroup(ctx context.Context, id GroupID, name string) (AddedGroup, error) {
	return ask[AddedGroup](ctx, c, "rename a group to "+name, "RenameGroup", id, name)
}

// DeleteGroup deletes the group, and nobody in it.
func (c Client) DeleteGroup(ctx context.Context, id GroupID) (Token, error) {
	return ask[Token](ctx, c, "delete a group", "DeleteGroup", id)
}

// SetMembers puts people in a group and takes others out of it. One with no card
// in its address book cannot be put in it.
func (c Client) SetMembers(ctx context.Context, id GroupID, in, out []CardID) (Token, error) {
	return ask[Token](ctx, c, "change who is in a group", "SetMembers", id, in, out)
}

// Mailbox is a name and an address to write to.
type Mailbox struct{ Name, Address string }

// Recipient is what an address field offers: one address, or all of a group. ID
// is the person or the group's card, "" for somebody who was only written to or
// heard from.
type Recipient struct {
	Name    string
	Group   GroupID
	ID      CardID
	Picture string
	To      []Mailbox
}

// Recipients are at most limit people and groups that words fit, those written to
// most first. For no words they are those alone.
func (c Client) Recipients(ctx context.Context, words string, limit uint32) ([]Recipient, error) {
	return ask[[]Recipient](ctx, c, fmt.Sprintf("the recipients for %q", words), "Recipients", words, limit)
}

// Met is somebody whom the user wrote to or heard from, and in how many mails in
// all.
type Met struct {
	Mailbox        Mailbox
	Sent, Received int64
}

// MaxMet is how many one call of Meet takes.
const MaxMet = 500

// Meet has those whom mail went to and came from be offered as recipients, and be
// ranked by how much. It may be told of the same again.
func (c Client) Meet(ctx context.Context, met []Met) error {
	return c.tell(ctx, "remember whom mail is with", "Meet", met)
}

// ForgetAddress has an address that no card has not be offered any more.
func (c Client) ForgetAddress(ctx context.Context, address string) (Token, error) {
	return ask[Token](ctx, c, "forget "+address, "ForgetAddress", address)
}
