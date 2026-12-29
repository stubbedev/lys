package service

import (
	"math"
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/digest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/vcard"
)

func each[A, B any](list []A, as func(A) B) []B {
	if len(list) == 0 {
		return nil
	}
	out := make([]B, len(list))
	for i, one := range list {
		out[i] = as(one)
	}
	return out
}

func fieldOf(f vcard.Field) contactsapi.Field {
	return contactsapi.Field{Value: f.Value, Purpose: contactsapi.Purpose(f.Tag)}
}

func fieldTo(f contactsapi.Field) vcard.Field {
	return vcard.Field{Value: f.Value, Tag: vcard.Tag(f.Purpose)}
}

func dateOf(d vcard.Date) contactsapi.Date {
	return contactsapi.Date{Year: int32(d.Year), Month: int32(d.Month), Day: int32(d.Day), Text: d.Text} //nolint:gosec // the parts of a date
}

func dateTo(d contactsapi.Date) vcard.Date {
	return vcard.Date{Year: int(d.Year), Month: time.Month(d.Month), Day: int(d.Day), Text: d.Text}
}

// contactOf is what a card says that clients show and change.
func contactOf(c vcard.Card) contactsapi.Contact {
	return contactsapi.Contact{
		FullName:  c.FullName,
		Name:      contactsapi.Name{Prefix: c.Name.Prefix, Given: c.Name.Given, Middle: c.Name.Additional, Family: c.Name.Family, Suffix: c.Name.Suffix},
		Nicknames: c.Nicknames, Organization: c.Organization, Units: c.Units, Title: c.Title,
		Emails: each(c.Emails, fieldOf), Phones: each(c.Phones, fieldOf), Links: each(c.Links, fieldOf),
		Handles: each(c.Handles, func(h vcard.Handle) contactsapi.Handle {
			return contactsapi.Handle{Service: h.Service, Name: h.Name, Purpose: contactsapi.Purpose(h.Tag)}
		}),
		Addresses: each(c.Addresses, func(a vcard.Address) contactsapi.Address {
			return contactsapi.Address{
				Box: a.Box, Extended: a.Extended, Street: a.Street, City: a.City, Region: a.Region, Code: a.Code, Country: a.Country, Purpose: contactsapi.Purpose(a.Tag),
			}
		}),
		Birthday: dateOf(c.Birthday), Anniversary: dateOf(c.Anniversary), Note: c.Note, Categories: c.Categories,
	}
}

func handleTo(h contactsapi.Handle) vcard.Handle {
	return vcard.Handle{Service: h.Service, Name: h.Name, Tag: vcard.Tag(h.Purpose)}
}

func addressTo(a contactsapi.Address) vcard.Address {
	return vcard.Address{
		Box: a.Box, Extended: a.Extended, Street: a.Street, City: a.City, Region: a.Region, Code: a.Code, Country: a.Country, Tag: vcard.Tag(a.Purpose),
	}
}

func samePurpose(a, b contactsapi.Purpose) bool {
	return a.Label == b.Label && a.Preferred == b.Preferred && slices.Equal(a.Types, b.Types)
}

func sameField(a, b contactsapi.Field) bool {
	return a.Value == b.Value && samePurpose(a.Purpose, b.Purpose)
}

func sameHandle(a, b contactsapi.Handle) bool {
	return a.Service == b.Service && a.Name == b.Name && samePurpose(a.Purpose, b.Purpose)
}

func sameAddress(a, b contactsapi.Address) bool {
	was, is := a, b
	was.Purpose, is.Purpose = contactsapi.Purpose{}, contactsapi.Purpose{}
	return reflect.DeepEqual(was, is) && samePurpose(a.Purpose, b.Purpose)
}

// part is one thing that a contact says: whether two say the same, and how a card
// says it as a contact does.
type part struct {
	same func(a, b contactsapi.Contact) bool
	set  func(c *vcard.Card, to contactsapi.Contact)
}

func one[T comparable](of func(contactsapi.Contact) T, set func(*vcard.Card, T)) part {
	return part{
		same: func(a, b contactsapi.Contact) bool { return of(a) == of(b) },
		set:  func(c *vcard.Card, to contactsapi.Contact) { set(c, of(to)) },
	}
}

func several[T any](of func(contactsapi.Contact) []T, same func(a, b T) bool, set func(*vcard.Card, []T)) part {
	return part{
		same: func(a, b contactsapi.Contact) bool { return slices.EqualFunc(of(a), of(b), same) },
		set:  func(c *vcard.Card, to contactsapi.Contact) { set(c, of(to)) },
	}
}

func equal(a, b string) bool { return a == b }

func parts() []part {
	return []part{
		one(func(c contactsapi.Contact) string { return c.FullName }, func(c *vcard.Card, to string) { c.FullName = to }),
		one(func(c contactsapi.Contact) contactsapi.Name { return c.Name }, func(c *vcard.Card, to contactsapi.Name) {
			c.Name = vcard.Name{Family: to.Family, Given: to.Given, Additional: to.Middle, Prefix: to.Prefix, Suffix: to.Suffix}
		}),
		several(func(c contactsapi.Contact) []string { return c.Nicknames }, equal, func(c *vcard.Card, to []string) { c.Nicknames = to }),
		one(func(c contactsapi.Contact) string { return c.Organization }, func(c *vcard.Card, to string) { c.Organization = to }),
		several(func(c contactsapi.Contact) []string { return c.Units }, equal, func(c *vcard.Card, to []string) { c.Units = to }),
		one(func(c contactsapi.Contact) string { return c.Title }, func(c *vcard.Card, to string) { c.Title = to }),
		several(func(c contactsapi.Contact) []contactsapi.Field { return c.Emails }, sameField, func(c *vcard.Card, to []contactsapi.Field) { c.Emails = each(to, fieldTo) }),
		several(func(c contactsapi.Contact) []contactsapi.Field { return c.Phones }, sameField, func(c *vcard.Card, to []contactsapi.Field) { c.Phones = each(to, fieldTo) }),
		several(func(c contactsapi.Contact) []contactsapi.Field { return c.Links }, sameField, func(c *vcard.Card, to []contactsapi.Field) { c.Links = each(to, fieldTo) }),
		several(func(c contactsapi.Contact) []contactsapi.Handle { return c.Handles }, sameHandle, func(c *vcard.Card, to []contactsapi.Handle) { c.Handles = each(to, handleTo) }),
		several(func(c contactsapi.Contact) []contactsapi.Address { return c.Addresses }, sameAddress, func(c *vcard.Card, to []contactsapi.Address) { c.Addresses = each(to, addressTo) }),
		one(func(c contactsapi.Contact) contactsapi.Date { return c.Birthday }, func(c *vcard.Card, to contactsapi.Date) { c.Birthday = dateTo(to) }),
		one(func(c contactsapi.Contact) contactsapi.Date { return c.Anniversary }, func(c *vcard.Card, to contactsapi.Date) { c.Anniversary = dateTo(to) }),
		one(func(c contactsapi.Contact) string { return c.Note }, func(c *vcard.Card, to string) { c.Note = to }),
		several(func(c contactsapi.Contact) []string { return c.Categories }, equal, func(c *vcard.Card, to []string) { c.Categories = to }),
	}
}

// stale reports that a card says something else by now where to is other than
// from, and not what to does.
func stale(c vcard.Card, from, to contactsapi.Contact) bool {
	is := contactOf(c)
	return slices.ContainsFunc(parts(), func(p part) bool { return !p.same(from, to) && !p.same(is, from) && !p.same(is, to) })
}

// applied is a card that says what to does where that is other than from.
func applied(c vcard.Card, from, to contactsapi.Contact) (vcard.Card, error) {
	for _, d := range [...]contactsapi.Date{to.Birthday, to.Anniversary} {
		if d.Month < 0 || d.Month > int32(time.December) || d.Day < 0 || d.Day > 31 || d.Year < 0 || d.Year > math.MaxInt16 {
			return vcard.Card{}, dbusx.ErrInvalidArgs.Errorf("%d-%d-%d is no date", d.Year, d.Month, d.Day)
		}
	}
	for _, p := range parts() {
		if !p.same(from, to) {
			p.set(&c, to)
		}
	}
	if c.DisplayName() == "" {
		if c.FullName = digest.Of(c).Name; c.FullName == "" {
			return vcard.Card{}, contactsapi.ErrNoName
		}
	}
	return c, nil
}
