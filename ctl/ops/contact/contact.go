// Package contact is the operations on the contacts and their address books.
package contact

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/undoing"
	"github.com/stubbedev/lys/lib/itemsync/standing"
)

const nounName = "contact"

// Noun is `lysctl contact`.
func Noun(c *dial.Connections) op.Noun { return noun(onContacts1(c), time.Now) }

func noun(on op.Service[people], now func() time.Time) op.Noun {
	on = op.Within(on, func(p people, limits op.Limits) people { return limited{people: p, limits: limits} })
	return op.Noun{
		Name:    nounName,
		Area:    op.Apps,
		Summary: locale.Key("contact-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), search(on), show(on), birthdays(on, now), create(on), edit(on), remove(on), undoing.Operation(on, contactsapi.Program, people.Undo, takenBack), importFile(on), exportFile(on), books(on), sync(on), watch(on),
			}
		},
	}
}

// Detail is one address, number or link of several.
type Detail struct {
	Value string `json:"value"`
	// Label is what it is for, empty for nothing said.
	Label string `json:"label,omitempty"`
}

func (d Detail) String() string {
	if d.Label == "" {
		return d.Value
	}
	return d.Value + " (" + d.Label + ")"
}

// Contact is one person, with what all their cards say.
type Contact struct {
	ID           contactsapi.CardID `json:"id"`
	Name         string             `json:"name"`
	Organization string             `json:"organization,omitempty"`
	Title        string             `json:"title,omitempty"`
	Emails       []Detail           `json:"emails,omitempty"`
	Phones       []Detail           `json:"phones,omitempty"`
	Links        []Detail           `json:"links,omitempty"`
	Addresses    []Detail           `json:"addresses,omitempty"`
	Birthday     string             `json:"birthday,omitempty"`
	Note         string             `json:"note,omitempty"`
}

func forWhat(p contactsapi.Purpose) string { return cmp.Or(p.Label, strings.Join(p.Types, ", ")) }

func written(d contactsapi.Date) string {
	switch {
	case d.Month == 0 || d.Day == 0:
		return d.Text
	case d.Year == 0:
		return fmt.Sprintf("--%02d-%02d", d.Month, d.Day)
	default:
		return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day)
	}
}

func describe(p contactsapi.Person) Contact {
	out := Contact{ID: p.ID, Name: p.Name, Organization: p.Organization}
	add := func(to []Detail, value string, for_ contactsapi.Purpose) []Detail {
		if value == "" || slices.ContainsFunc(to, func(d Detail) bool { return strings.EqualFold(d.Value, value) }) {
			return to
		}
		return append(to, Detail{Value: value, Label: forWhat(for_)})
	}
	for _, card := range p.Cards {
		c := card.Contact
		for _, f := range c.Emails {
			out.Emails = add(out.Emails, f.Value, f.Purpose)
		}
		for _, f := range c.Phones {
			out.Phones = add(out.Phones, f.Value, f.Purpose)
		}
		for _, f := range c.Links {
			out.Links = add(out.Links, f.Value, f.Purpose)
		}
		for _, a := range c.Addresses {
			parts := slices.DeleteFunc([]string{a.Box, a.Extended, a.Street, a.Code, a.City, a.Region, a.Country}, func(s string) bool { return s == "" })
			out.Addresses = add(out.Addresses, strings.Join(parts, ", "), a.Purpose)
		}
		out.Title, out.Birthday, out.Note = cmp.Or(out.Title, c.Title), cmp.Or(out.Birthday, written(c.Birthday)), cmp.Or(out.Note, c.Note)
	}
	return out
}

func (c Contact) called(name string) bool {
	return string(c.ID) == name || strings.EqualFold(c.Name, name) || slices.ContainsFunc(c.Emails, func(d Detail) bool { return strings.EqualFold(d.Value, name) })
}

func first(of []Detail) string {
	if len(of) == 0 {
		return ""
	}
	return of[0].Value
}

func each(of []Detail) string {
	out := make([]string, len(of))
	for i, d := range of {
		out[i] = d.String()
	}
	return strings.Join(out, ", ")
}

var contactFields = op.Fields[Contact]{
	{Label: "contact-label-name", Value: func(c Contact) op.Value { return op.Text(c.Name) }},
	{Label: "contact-label-email", Value: func(c Contact) op.Value { return op.Text(first(c.Emails)) }},
	{Label: "contact-label-phone", Value: func(c Contact) op.Value { return op.Text(first(c.Phones)) }},
	{Label: "contact-label-organization", Value: func(c Contact) op.Value { return op.Text(c.Organization).In(op.Muted) }},
}

func (c Contact) details() op.Document {
	field := func(label locale.Key, of func(Contact) string) op.Field[Contact] {
		return op.Field[Contact]{Label: label, Value: func(c Contact) op.Value { return op.Text(of(c)) }}
	}
	return op.Fields[Contact]{
		field("contact-label-name", func(c Contact) string { return c.Name }),
		field("contact-label-organization", func(c Contact) string { return c.Organization }),
		field("contact-label-title", func(c Contact) string { return c.Title }),
		field("contact-label-email", func(c Contact) string { return each(c.Emails) }),
		field("contact-label-phone", func(c Contact) string { return each(c.Phones) }),
		field("contact-label-link", func(c Contact) string { return each(c.Links) }),
		field("contact-label-address", func(c Contact) string { return each(c.Addresses) }),
		field("contact-label-birthday", func(c Contact) string { return c.Birthday }),
		field("contact-label-note", func(c Contact) string { return c.Note }),
	}.Record(c)
}

// full are the people of found, in their order.
func full(ctx context.Context, p people, found []contactsapi.Summary) ([]Contact, error) {
	out := make([]Contact, 0, len(found))
	for some := range slices.Chunk(found, contactsapi.MaxPeople) {
		ids := make([]contactsapi.CardID, len(some))
		for i, one := range some {
			ids[i] = one.ID
		}
		persons, err := p.Persons(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, one := range persons {
			out = append(out, describe(one))
		}
	}
	return out, nil
}

func everybody(ctx context.Context, p people) ([]Contact, error) {
	all, err := p.AllPeople(ctx, contactsapi.Filter{})
	if err != nil {
		return nil, err
	}
	return full(ctx, p, all)
}

// called is the one person that goes by name: their name, one of their
// addresses, or an id.
func called(ctx context.Context, p people, name string) (Contact, error) {
	found, err := p.Search(ctx, name, contactsapi.MaxFound)
	if err != nil {
		return Contact{}, err
	}
	some, err := full(ctx, p, append(found, contactsapi.Summary{ID: contactsapi.CardID(name)}))
	if err != nil {
		return Contact{}, err
	}
	return named.One(named.Kind{NoneCalled: "contact-error-none-called", SeveralCalled: "contact-error-several-called"}, some, name, Contact.called)
}

func completing(on op.Service[people], p op.Param) op.Param {
	return p.Completing(named.Completing(on, everybody, func(c Contact) op.Candidate {
		return op.Candidate{Value: c.Name, Help: locale.Verbatim(cmp.Or(first(c.Emails), first(c.Phones)))}
	}))
}

func list(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, op.None, []Contact]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("contact-list"),
		Help:    locale.Key("contact-list-help"),
		Run:     func(ctx context.Context, p people, _ op.None) ([]Contact, error) { return everybody(ctx, p) },
		View:    contactFields.Table(locale.Key("contact-list-empty"), nil),
	})
}

func search(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, []string, []Contact]{
		Verb: "search", Effect: op.Read,
		Summary: locale.Key("contact-search"),
		Help:    locale.Key("contact-search-help"),
		Params: func(words *[]string) []op.Param {
			return []op.Param{op.Arg("words", words, locale.Key("contact-search-words"))}
		},
		Run: func(ctx context.Context, p people, words []string) ([]Contact, error) {
			found, err := p.Search(ctx, strings.Join(words, " "), contactsapi.MaxFound)
			if err != nil {
				return nil, err
			}
			return full(ctx, p, found)
		},
		View: contactFields.Table(locale.Key("contact-search-empty"), nil),
	})
}

const contactHelp locale.Key = "contact-param-contact"

func show(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, string, Contact]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Key("contact-show"),
		Params: func(name *string) []op.Param {
			return []op.Param{completing(on, op.Arg("contact", name, contactHelp))}
		},
		Run:  called,
		View: Contact.details,
	})
}

// Day is a birthday or an anniversary that comes.
type Day struct {
	Name     string               `json:"name"`
	Occasion contactsapi.Occasion `json:"occasion"`
	Date     string               `json:"date"`
	// Years is how many it will be, 0 for not known.
	Years int `json:"years,omitempty"`
}

func birthdays(on op.Service[people], now func() time.Time) op.Operation {
	fields := op.Fields[Day]{
		{Label: "contact-label-date", Value: func(d Day) op.Value { return op.Text(d.Date) }},
		{Label: "contact-label-name", Value: func(d Day) op.Value { return op.Text(d.Name) }},
		{Label: "contact-label-occasion", Value: func(d Day) op.Value { return op.Text(d.Occasion).In(op.Muted) }},
		{Label: "contact-label-years", Value: func(d Day) op.Value { return op.If(d.Years > 0, op.Count(d.Years)) }},
	}
	return op.New(on, op.Spec[people, op.None, []Day]{
		Verb: "birthdays", Effect: op.Read,
		Summary: locale.Key("contact-birthdays"),
		Run: func(ctx context.Context, p people, _ op.None) ([]Day, error) {
			days, err := p.Days(ctx)
			if err != nil {
				return nil, err
			}
			who := make([]contactsapi.Summary, len(days))
			for i, d := range days {
				who[i].ID = d.Person
			}
			there, err := full(ctx, p, who)
			if err != nil {
				return nil, err
			}
			out := make([]Day, 0, len(days))
			for _, d := range days {
				if slices.ContainsFunc(there, func(c Contact) bool { return c.ID == d.Person }) {
					at, years := d.Next(now())
					out = append(out, Day{Name: d.Name, Occasion: d.Occasion, Date: at.Format(time.DateOnly), Years: years})
				}
			}
			slices.SortStableFunc(out, func(a, b Day) int { return strings.Compare(a.Date, b.Date) })
			return out, nil
		},
		View: fields.Table(locale.Key("contact-birthdays-empty"), nil),
	})
}

// Book is an address book and how it stands with where it is kept.
type Book struct {
	ID       contactsapi.BookID `json:"id"`
	Name     string             `json:"name"`
	Kind     contactsapi.Kind   `json:"kind"`
	Account  string             `json:"account,omitempty"`
	Folder   string             `json:"folder,omitempty"`
	ReadOnly bool               `json:"read_only"`
	State    standing.State     `json:"state"`
	Error    string             `json:"error,omitempty"`
	// Waiting is how many changes were not sent yet.
	Waiting int32 `json:"waiting"`
}

func books(on op.Service[people]) op.Operation {
	fields := op.Fields[Book]{
		{Label: "contact-label-book", Value: func(b Book) op.Value { return op.Text(b.Name) }},
		{Label: "ctl-label-kind", Value: func(b Book) op.Value { return op.Text(b.Kind) }},
		{Label: "contact-label-from", Value: func(b Book) op.Value { return op.Text(cmp.Or(b.Account, b.Folder)).In(op.Muted) }},
		{Label: "ctl-label-state", Value: func(b Book) op.Value { return op.Text(b.State) }},
		{Label: "ctl-label-error", Value: func(b Book) op.Value { return op.If(b.Error != "", op.Text(b.Error).In(op.Bad)) }},
	}
	return op.New(on, op.Spec[people, op.None, []Book]{
		Verb: "books", Effect: op.Read,
		Summary: locale.Key("contact-books"),
		Help:    locale.Key("contact-books-help"),
		Run: func(ctx context.Context, p people, _ op.None) ([]Book, error) {
			all, err := p.Books(ctx)
			out := make([]Book, len(all))
			for i, b := range all {
				out[i] = Book{ID: b.ID, Name: b.Name, Kind: b.Kind, Account: b.Account, Folder: b.Place, ReadOnly: b.ReadOnly, State: b.State, Error: b.Error, Waiting: b.Waiting}
			}
			return out, err
		},
		View: fields.Table(locale.Key("contact-list-empty"), nil),
	})
}

func sync(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, op.None, op.None]{
		Verb: "sync", Effect: op.Write, Public: true,
		Summary: locale.Key("contact-sync"),
		Run:     func(ctx context.Context, p people, _ op.None) (op.None, error) { return op.None{}, p.Sync(ctx) },
		View:    op.Done,
	})
}

func watch(on op.Service[people]) op.Operation {
	return op.Watch(on, op.WatchSpec[people, op.None, []Contact]{
		Verb:    "watch",
		Summary: locale.Key("contact-watch"),
		Run:     func(ctx context.Context, p people, _ op.None) iter.Seq2[[]Contact, error] { return follow(ctx, p) },
		View:    contactFields.Table(locale.Key("contact-list-empty"), nil),
	})
}
