package mailapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/mail/header"
)

// Link is what a message keeps while it moves from folder to folder: its
// account and its Message-ID.
type Link struct{ Account, MessageID string }

// ParseLink reads the lys: address of a message.
func ParseLink(uri string) (Link, error) {
	a, err := link.Parse(uri)
	if err != nil {
		return Link{}, err
	}
	account, given, _ := strings.Cut(a.ID, "/")
	id, ok := header.MessageID(given)
	if a.Kind != link.Message || account == "" || !ok {
		return Link{}, fmt.Errorf("%q links to no message", uri)
	}
	return Link{Account: account, MessageID: id}, nil
}

// String is the address by which any program opens the message.
func (l Link) String() string {
	return link.Address{Kind: link.Message, ID: l.Account + "/" + l.MessageID}.String()
}

// Link is the link to the message, false for one that was sent without a
// Message-ID.
func (e Envelope) Link() (Link, bool) {
	return Link{Account: e.Account, MessageID: e.MessageID}, e.MessageID != ""
}

// Linked is the id of the message that l leads to, whichever folder it is in.
func (c Client) Linked(ctx context.Context, l Link) (int64, error) {
	return ask[int64](ctx, c, fmt.Sprintf("the message of %s", l), "Linked", l.Account, l.MessageID)
}
