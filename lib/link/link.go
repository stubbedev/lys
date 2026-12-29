// Package link is the address of anything in an app of lys, by which every
// other one, and any program, opens it: lys:note/work/plan.md.
package link

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/urischeme"
)

// Kind is what an address leads to, in small letters.
type Kind string

// The kinds: a note by its notesapi.ID, a person by the contactsapi.CardID of
// one of their cards, a message as a mailapi.Link has it, an event or a todo of
// the calendar by its UID, and a day in it, as DayOf has it.
const (
	Note    Kind = "note"
	Contact Kind = "contact"
	Message Kind = "message"
	Event   Kind = "event"
	Todo    Kind = "todo"
	Day     Kind = "day"
)

// Address is what an app calls one of its things.
type Address struct {
	Kind Kind
	ID   string
	// At is where in it to go, as its app calls the place, "" for nowhere.
	At string
}

// DayOf is the address of the day t is on, in t's zone.
func DayOf(t time.Time) Address { return Address{Kind: Day, ID: t.Format(time.DateOnly)} }

// Date is the day an address of the kind Day is of, at its midnight in UTC.
func (a Address) Date() (time.Time, error) {
	t, err := time.Parse(time.DateOnly, a.ID)
	if a.Kind != Day || err != nil {
		return time.Time{}, fmt.Errorf("%s: not a day: %w", a, ErrNone)
	}
	return t, nil
}

// ErrNone is what is no address of anything in an app of lys.
var ErrNone = errors.New("not a lys: link")

// Parse reads uri.
func Parse(uri string) (Address, error) {
	rest, ours := urischeme.Cut(uri, urischeme.Lys)
	rest, at, _ := strings.Cut(rest, "#")
	kind, id, _ := strings.Cut(rest, "/")
	id, err := url.PathUnescape(id)
	at, badly := url.PathUnescape(at)
	if !ours || err != nil || badly != nil || id == "" || kind == "" || strings.Trim(kind, "abcdefghijklmnopqrstuvwxyz") != "" {
		return Address{}, fmt.Errorf("%q: %w", uri, ErrNone)
	}
	return Address{Kind: Kind(kind), ID: id, At: at}, nil
}

// Safe reports a link that may open at a click though whoever wrote it is not
// known: one to something in an app of lys, to the web or to write a mail.
func Safe(address string) bool {
	_, err := Parse(address)
	return err == nil || urischeme.FromStranger(address)
}

// String is the address as a URI.
func (a Address) String() string {
	uri := urischeme.Lys + string(a.Kind) + "/" + Escape(a.ID)
	if a.At == "" {
		return uri
	}
	return uri + "#" + url.PathEscape(a.At)
}

// Escape is a path as a link writes it, its slashes left as they are. No part
// of it reads as a scheme.
func Escape(path string) string {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(part), ":", "%3A")
	}
	return strings.Join(parts, "/")
}
