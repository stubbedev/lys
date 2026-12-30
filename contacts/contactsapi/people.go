package contactsapi

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// CardID names a contact card for as long as there is one. The cards of one
// person each name that person.
type CardID string

// The most of what one call answers or takes.
const (
	MaxPeople = 1000
	MaxFound  = 100
	MaxFile   = 64 << 20
)

// Summary is a person as a list shows them, or a group. ID is one of their
// cards, the same for as long as there is that.
type Summary struct {
	ID   CardID
	Name string
	// Sort is what they are listed by: the name in small letters, without
	// accents and the titles before it.
	Sort         string
	Organization string
	Email, Phone string
	// Picture is another whenever the picture is, "" for none.
	Picture string
}

// Section is the letter a person is listed under, in capitals, "#" for a name
// that begins with none.
func (s Summary) Section() string {
	_, size := utf8.DecodeRuneInString(s.Sort)
	first := s.Sort[:size]
	if letter := strings.ToUpper(first); letter != first {
		return letter
	}
	return "#"
}

// Untitled is the name without the titles that Sort leaves out, the whole of it
// for somebody who is listed by nothing.
func (s Summary) Untitled() string {
	words, listed := strings.Fields(s.Name), len(strings.Fields(s.Sort))
	if listed == 0 || listed > len(words) {
		return s.Name
	}
	return strings.Join(words[len(words)-listed:], " ")
}

// Filter is which people to list: those with a card in Book, those of Group, or,
// for neither, all.
type Filter struct {
	Book  BookID
	Group GroupID
}

// Cursor is where the next page of a list begins, the zero Cursor its start.
type Cursor struct {
	Sort string
	Row  int64
}

// Page is a part of a list. Next is the zero Cursor after its last.
type Page struct {
	People []Summary
	Next   Cursor
}

// People are at most limit people from after on, by name.
func (c Client) People(ctx context.Context, f Filter, after Cursor, limit uint32) (Page, error) {
	return ask[Page](ctx, c, "list the people", "People", f, after, limit)
}

// AllPeople are the people of f, by name.
func (c Client) AllPeople(ctx context.Context, f Filter) ([]Summary, error) {
	var out []Summary
	for at := (Cursor{}); ; {
		page, err := c.People(ctx, f, at, MaxPeople)
		if err != nil {
			return nil, err
		}
		out = append(out, page.People...)
		if at = page.Next; at == (Cursor{}) {
			return out, nil
		}
	}
}

// Search are at most limit people whom words fit: each word begins one of a name
// or of anything else their cards say, or is their initials or a part of a
// number. Those written to most come first.
func (c Client) Search(ctx context.Context, words string, limit uint32) ([]Summary, error) {
	return ask[[]Summary](ctx, c, fmt.Sprintf("search the people for %q", words), "Search", words, limit)
}

// Found is what Find found.
type Found struct {
	People []Summary
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string
}

// Find is Search for what a person types: where that finds too little it takes
// a word that no card has for a mistyped one, and then for a part of others.
func (c Client) Find(ctx context.Context, words string, limit uint32) (Found, error) {
	return ask[Found](ctx, c, fmt.Sprintf("find people by %q", words), "Find", words, limit)
}

// Person is one person with all their cards, the one they are called by first.
type Person struct {
	Summary
	Cards []Card
}

// Card is one contact card. Its picture is one of its own.
type Card struct {
	ID       CardID
	Book     BookID
	ReadOnly bool
	Picture  bool
	Contact  Contact
}

// Persons are the people of ids, in their order, without those there are none
// of.
func (c Client) Persons(ctx context.Context, ids []CardID) ([]Person, error) {
	return ask[[]Person](ctx, c, fmt.Sprintf("read %d people", len(ids)), "Persons", ids)
}

// Person is the person of id.
func (c Client) Person(ctx context.Context, id CardID) (Person, error) {
	all, err := c.Persons(ctx, []CardID{id})
	if err != nil {
		return Person{}, err
	}
	if len(all) == 0 {
		return Person{}, ErrNoSuchPerson
	}
	return all[0], nil
}

// Known is a person an address is of.
type Known struct {
	Address string
	Summary Summary
}

// ByAddress are the people that addresses are of, each by the address as it was
// asked for. An address of several people is of the first.
func (c Client) ByAddress(ctx context.Context, addresses []string) ([]Known, error) {
	return ask[[]Known](ctx, c, fmt.Sprintf("the people of %d addresses", len(addresses)), "ByAddress", addresses)
}

// MaxSide is the largest side of a Picture.
const MaxSide = 1024

// Picture is the middle of the picture of a person as a PNG of side by side, or,
// for 0, the picture as it was given.
func (c Client) Picture(ctx context.Context, id CardID, side uint32) ([]byte, error) {
	return ask[[]byte](ctx, c, "the picture of "+string(id), "Picture", id, side)
}

// Occasion is what a day of a person is.
type Occasion string

const (
	Birthday    Occasion = "birthday"
	Anniversary Occasion = "anniversary"
)

// Day is a birthday or an anniversary, its Year 0 where it is not known.
type Day struct {
	Person   CardID
	Name     string
	Occasion Occasion
	Year     int32
	Month    int32
	Day      int32
}

// Next is the first time the day comes on or after the day of now, and how many
// years it is then, 0 where that is not known. The 29th of February is the 28th
// in a year without one.
func (d Day) Next(now time.Time) (at time.Time, years int) {
	y, m, day := now.Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, now.Location())
	for ; ; y++ {
		at = time.Date(y, time.Month(d.Month), int(d.Day), 0, 0, 0, 0, now.Location())
		if at.Month() != time.Month(d.Month) {
			at = time.Date(y, time.Month(d.Month)+1, 0, 0, 0, 0, 0, now.Location())
		}
		if !at.Before(today) {
			break
		}
	}
	if d.Year > 0 {
		years = max(0, y-int(d.Year))
	}
	return at, years
}

// Days are the birthdays and anniversaries of everyone, by month and day.
func (c Client) Days(ctx context.Context) ([]Day, error) {
	return ask[[]Day](ctx, c, "list the birthdays", "Days")
}
