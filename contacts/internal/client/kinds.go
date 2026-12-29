package client

import (
	"cmp"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/vcard"
)

// detail is one thing that a card says: its parts, in the order its kind has
// them in, and what it is for.
type detail struct {
	parts   []string
	purpose contactsapi.Purpose
}

func (d detail) empty() bool {
	return !slices.ContainsFunc(d.parts, func(p string) bool { return p != "" })
}

// kind is a kind of thing that cards say, any number of times unless it is one.
type kind struct {
	// name is the message that names it, and one that there is one at most.
	name string
	one  bool
	// parts are the messages that name the parts of one, asked for each by
	// itself. Those without a message are kept and not shown.
	parts []string
	// choices are what a part is one of, nil for one that is typed.
	choices map[int]func(cfg Config) []string
	// purposes are what one of them is for, nil for a kind that does not say.
	purposes []purpose
	lines    bool
	// beside is that the parts are typed side by side, not below each other.
	beside bool
	// start is the part to type first, and follows clears those that follow from
	// what is typed, nil for a kind without any.
	start   int
	follows func(parts []string)
	// text is how it reads, the parts themselves for nil.
	text func(cfg Config, parts []string) string
	// refused is the message of why parts cannot be, "" for those that can.
	refused func(parts []string) string
	// opens is the address that it opens, "" for one that is to be read alone, and
	// does what that is called.
	opens func(parts []string) string
	does  doing
	// same is what two that say the same have in common, the parts for nil.
	same func(parts []string) string

	read  func(c contactsapi.Contact) []detail
	write func(c *contactsapi.Contact, all []detail)
}

// doing is what there is to do with a detail.
type doing struct{ name, icon string }

// purpose is a choice of what a detail is for.
type purpose struct {
	name string
	typ  string
}

var (
	homeOrWork = []purpose{{"contacts-home", vcard.Home}, {"contacts-work", vcard.Work}, {"contacts-other", ""}}
	phoneTypes = []purpose{{"contacts-mobile", vcard.Mobile}, {"contacts-home", vcard.Home}, {"contacts-work", vcard.Work}, {"contacts-fax", vcard.Fax}, {"contacts-other", ""}}
)

func one(value string) []detail {
	if value == "" {
		return nil
	}
	return []detail{{parts: []string{value}}}
}

func first(all []detail) string {
	if len(all) == 0 {
		return ""
	}
	return all[0].parts[0]
}

func texts(values []string) []detail {
	out := make([]detail, len(values))
	for i, v := range values {
		out[i] = detail{parts: []string{v}}
	}
	return out
}

func values(all []detail) []string {
	var out []string
	for _, d := range all {
		out = append(out, d.parts[0])
	}
	return out
}

func details(fields []contactsapi.Field) []detail {
	out := make([]detail, len(fields))
	for i, f := range fields {
		out[i] = detail{parts: []string{f.Value}, purpose: f.Purpose}
	}
	return out
}

func fields(all []detail) []contactsapi.Field {
	var out []contactsapi.Field
	for _, d := range all {
		out = append(out, contactsapi.Field{Value: d.parts[0], Purpose: d.purpose})
	}
	return out
}

// The parts of a date.
const (
	datePartDay = iota
	datePartMonth
	datePartYear
	datePartText
)

func dateDetail(d contactsapi.Date) []detail {
	if d == (contactsapi.Date{}) {
		return nil
	}
	number := func(n int32) string {
		if n == 0 {
			return ""
		}
		return strconv.Itoa(int(n))
	}
	return []detail{{parts: []string{number(d.Day), number(d.Month), number(d.Year), d.Text}}}
}

var errNoDate = errors.New("there is no such day")

// dateOf is the date of parts. A day of no known year may be the 29th of
// February.
func dateOf(parts []string) (contactsapi.Date, error) {
	if text := parts[datePartText]; text != "" {
		return contactsapi.Date{Text: text}, nil
	}
	var d contactsapi.Date
	for i, to := range map[int]*int32{datePartDay: &d.Day, datePartMonth: &d.Month, datePartYear: &d.Year} {
		if parts[i] == "" {
			continue
		}
		n, err := strconv.ParseUint(parts[i], 10, 14)
		if err != nil {
			return contactsapi.Date{}, errNoDate
		}
		*to = int32(n)
	}
	if !validDay(d) {
		return contactsapi.Date{}, errNoDate
	}
	return d, nil
}

func validDay(d contactsapi.Date) bool {
	const leap = 2000
	year := int(d.Year)
	if year == 0 {
		year = leap
	}
	at := dayOf(year, d)
	return d.Day > 0 && d.Month > 0 && at.Day() == int(d.Day) && int(at.Month()) == int(d.Month)
}

func dayOf(year int, d contactsapi.Date) time.Time {
	return time.Date(year, time.Month(d.Month), int(d.Day), 0, 0, 0, 0, time.UTC)
}

func writeDate(all []detail) contactsapi.Date {
	if len(all) == 0 {
		return contactsapi.Date{}
	}
	d, err := dateOf(all[0].parts)
	if err != nil {
		panic("contacts: a date is written that was refused")
	}
	return d
}

func dateKind(name string, read func(contactsapi.Contact) contactsapi.Date, at func(*contactsapi.Contact) *contactsapi.Date) *kind {
	return &kind{
		name: name, one: true, parts: []string{"contacts-day", "contacts-month", "contacts-year", ""},
		beside:  true,
		choices: map[int]func(Config) []string{datePartMonth: func(cfg Config) []string { return cfg.Clock.Months[:] }},
		text: func(cfg Config, parts []string) string {
			d, err := dateOf(parts)
			switch {
			case d.Text != "":
				return d.Text
			case err != nil:
				return i18n.Detail(parts...)
			}
			if d.Year == 0 {
				return locale.T().Get("contacts-day-of-month", i18n.Int("day", int64(d.Day)), i18n.Str("month", cfg.Clock.Months[d.Month-1]))
			}
			return shelllocale.Desktop().Date(dayOf(int(d.Year), d))
		},
		refused: func(parts []string) string {
			if _, err := dateOf(parts); err != nil {
				return "contacts-refused-date"
			}
			return ""
		},
		read:  func(c contactsapi.Contact) []detail { return dateDetail(read(c)) },
		write: func(c *contactsapi.Contact, all []detail) { *at(c) = writeDate(all) },
	}
}

// phoneKey is the digits of a number, by which two are the same.
func phoneKey(parts []string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) || r == '+' {
			return r
		}
		return -1
	}, parts[0])
}

// fromStranger is an address as it may be opened, "" for one that may not: cards
// come from others.
func fromStranger(uri string) string {
	if !urischeme.FromStranger(uri) {
		return ""
	}
	return uri
}

// geoSearch asks the maps of the user for a place by its words.
const geoSearch = "geo:0,0?q="

// The parts of a name that are taken by themselves.
const (
	namePartGiven  = 1
	namePartFamily = 3
	namePartFull   = 5
)

var (
	nameKind = &kind{
		name: "contacts-name", one: true, parts: []string{"contacts-prefix", "contacts-given", "contacts-middle", "contacts-family", "contacts-suffix", ""},
		start:   namePartGiven,
		follows: func(parts []string) { parts[namePartFull] = "" },
		text:    func(_ Config, parts []string) string { return cmp.Or(parts[namePartFull], words(parts[:namePartFull])) },
		read: func(c contactsapi.Contact) []detail {
			d := detail{parts: []string{c.Name.Prefix, c.Name.Given, c.Name.Middle, c.Name.Family, c.Name.Suffix, c.FullName}}
			if d.empty() {
				return nil
			}
			return []detail{d}
		},
		write: func(c *contactsapi.Contact, all []detail) {
			if len(all) == 0 {
				c.Name, c.FullName = contactsapi.Name{}, ""
				return
			}
			p := all[0].parts
			c.Name, c.FullName = contactsapi.Name{Prefix: p[0], Given: p[1], Middle: p[2], Family: p[3], Suffix: p[4]}, p[5]
		},
	}
	organizationKind = &kind{
		name: "contacts-organization", one: true, parts: []string{"contacts-organization"},
		read:  func(c contactsapi.Contact) []detail { return one(c.Organization) },
		write: func(c *contactsapi.Contact, all []detail) { c.Organization = first(all) },
	}
	unitKind = &kind{
		name: "contacts-unit", parts: []string{"contacts-unit"},
		read:  func(c contactsapi.Contact) []detail { return texts(c.Units) },
		write: func(c *contactsapi.Contact, all []detail) { c.Units = values(all) },
	}
	titleKind = &kind{
		name: "contacts-job", one: true, parts: []string{"contacts-job"},
		read:  func(c contactsapi.Contact) []detail { return one(c.Title) },
		write: func(c *contactsapi.Contact, all []detail) { c.Title = first(all) },
	}
	nicknameKind = &kind{
		name: "contacts-nickname", parts: []string{"contacts-nickname"},
		read:  func(c contactsapi.Contact) []detail { return texts(c.Nicknames) },
		write: func(c *contactsapi.Contact, all []detail) { c.Nicknames = values(all) },
	}
	emailKind = &kind{
		name: "contacts-email", parts: []string{"contacts-email"}, purposes: homeOrWork,
		refused: func(parts []string) string {
			if !strings.Contains(parts[0], "@") {
				return "contacts-refused-email"
			}
			return ""
		},
		does:  doing{"contacts-write", symbolic.Mail},
		same:  func(parts []string) string { return strings.ToLower(parts[0]) },
		read:  func(c contactsapi.Contact) []detail { return details(c.Emails) },
		write: func(c *contactsapi.Contact, all []detail) { c.Emails = fields(all) },
	}
	phoneKind = &kind{
		name: "contacts-phone", parts: []string{"contacts-phone"}, purposes: phoneTypes,
		refused: func(parts []string) string {
			if phoneKey(parts) == "" {
				return "contacts-refused-phone"
			}
			return ""
		},
		opens: func(parts []string) string { return fromStranger(urischeme.Tel + url.PathEscape(phoneKey(parts))) },
		does:  doing{"contacts-call", symbolic.Phone},
		same:  phoneKey,
		read:  func(c contactsapi.Contact) []detail { return details(c.Phones) },
		write: func(c *contactsapi.Contact, all []detail) { c.Phones = fields(all) },
	}
	addressKind = &kind{
		name: "contacts-address", parts: []string{"contacts-street", "contacts-code", "contacts-city", "contacts-region", "contacts-country", "contacts-extended", "contacts-box"},
		purposes: homeOrWork, lines: true,
		text: func(_ Config, parts []string) string { return addressText(parts) },
		opens: func(parts []string) string {
			return geoSearch + url.QueryEscape(strings.ReplaceAll(addressText(parts), "\n", ", "))
		},
		does: doing{"contacts-map", symbolic.MapPin},
		read: func(c contactsapi.Contact) []detail {
			out := make([]detail, len(c.Addresses))
			for i, a := range c.Addresses {
				out[i] = detail{parts: []string{a.Street, a.Code, a.City, a.Region, a.Country, a.Extended, a.Box}, purpose: a.Purpose}
			}
			return out
		},
		write: func(c *contactsapi.Contact, all []detail) {
			c.Addresses = nil
			for _, d := range all {
				p := d.parts
				c.Addresses = append(c.Addresses, contactsapi.Address{
					Street: p[0], Code: p[1], City: p[2], Region: p[3], Country: p[4], Extended: p[5], Box: p[6], Purpose: d.purpose,
				})
			}
		},
	}
	linkKind = &kind{
		name: "contacts-link", parts: []string{"contacts-link"}, purposes: homeOrWork,
		opens: func(parts []string) string {
			if u, err := url.Parse(parts[0]); err == nil && u.Scheme == "" {
				return fromStranger(urischeme.HTTPS + parts[0])
			}
			return fromStranger(parts[0])
		},
		does:  doing{"contacts-open-link", symbolic.Globe},
		read:  func(c contactsapi.Contact) []detail { return details(c.Links) },
		write: func(c *contactsapi.Contact, all []detail) { c.Links = fields(all) },
	}
	handleKind = &kind{
		name: "contacts-handle", parts: []string{"contacts-handle-service", "contacts-handle-name"},
		text: func(_ Config, parts []string) string { return i18n.Detail(parts...) },
		read: func(c contactsapi.Contact) []detail {
			out := make([]detail, len(c.Handles))
			for i, h := range c.Handles {
				out[i] = detail{parts: []string{h.Service, h.Name}, purpose: h.Purpose}
			}
			return out
		},
		write: func(c *contactsapi.Contact, all []detail) {
			c.Handles = nil
			for _, d := range all {
				c.Handles = append(c.Handles, contactsapi.Handle{Service: d.parts[0], Name: d.parts[1], Purpose: d.purpose})
			}
		},
	}
	birthdayKind = dateKind("contacts-birthday", func(c contactsapi.Contact) contactsapi.Date { return c.Birthday },
		func(c *contactsapi.Contact) *contactsapi.Date { return &c.Birthday })
	anniversaryKind = dateKind("contacts-anniversary", func(c contactsapi.Contact) contactsapi.Date { return c.Anniversary },
		func(c *contactsapi.Contact) *contactsapi.Date { return &c.Anniversary })
	noteKind = &kind{
		name: "contacts-note", one: true, parts: []string{"contacts-note"}, lines: true,
		read:  func(c contactsapi.Contact) []detail { return one(c.Note) },
		write: func(c *contactsapi.Contact, all []detail) { c.Note = first(all) },
	}
)

// kinds are what the card shows of a person below their name, in its order.
var kinds = []*kind{
	emailKind, phoneKind, handleKind, addressKind, linkKind, birthdayKind, anniversaryKind,
	nicknameKind, organizationKind, unitKind, titleKind, noteKind,
}

func addressText(parts []string) string {
	place := strings.Join(strings.Fields(parts[1]+" "+parts[2]), " ")
	return strings.Join(slices.DeleteFunc([]string{parts[0], parts[5], parts[6], place, parts[3], parts[4]}, func(s string) bool { return s == "" }), "\n")
}

func words(parts []string) string {
	return strings.Join(slices.DeleteFunc(slices.Clone(parts), func(s string) bool { return s == "" }), " ")
}

// reads is how d reads.
func (k *kind) reads(cfg Config, d detail) string {
	if k.text != nil {
		return k.text(cfg, d.parts)
	}
	return words(d.parts)
}

// doable reports that there is something to do with d.
func (k *kind) doable(d detail) bool {
	return k.does.name != "" && (k.opens == nil || k.opens(d.parts) != "")
}

// blank are the parts of one that says nothing yet.
func (k *kind) blank() []string { return make([]string, len(k.parts)) }

// likeness is what d has in common with another that says the same.
func (k *kind) likeness(d detail) string {
	if k.same != nil {
		return k.same(d.parts)
	}
	return strings.Join(d.parts, "\x00")
}

// errElsewhere is a change of what has become another meanwhile.
var errElsewhere = errors.New("it has become another meanwhile")

// change has a card say to where it said from: the zero detail of either is one
// that is not there. What it is for stays as the card has it, unless that is what
// changes. It is errElsewhere of a card that says from no more.
func (k *kind) change(c *contactsapi.Contact, from, to detail) error {
	all := k.read(*c)
	at := -1
	if !from.empty() {
		if at = slices.IndexFunc(all, func(d detail) bool { return k.likeness(d) == k.likeness(from) }); at < 0 {
			return errElsewhere
		}
	}
	switch {
	case to.empty() && at < 0:
		return nil
	case to.empty():
		all = slices.Delete(all, at, at+1)
	case at < 0 && k.one && len(all) > 0:
		return errElsewhere
	case at < 0:
		all = append(all, to)
	default:
		if reflect.DeepEqual(from.purpose, to.purpose) {
			to.purpose = all[at].purpose
		}
		all[at] = to
	}
	k.write(c, all)
	return nil
}
