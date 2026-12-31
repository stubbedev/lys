// Package digest is what a contact card is listed, found and told from others
// by.
package digest

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/foldtext"
	"github.com/stubbedev/lys/lib/vcard"
)

// Trait is what cards of one person may share.
type Trait struct {
	Kind  contactsapi.Likeness
	Value string
}

// Card is a card in short.
type Card struct {
	UID                        string
	Group                      bool
	Name, Sort                 string
	Organization, Email, Phone string
	Picture                    string
	Traits                     []Trait
	Members, Categories        []string
	Birthday, Anniversary      vcard.Date
	// Names and Rest are the words it is found by, those of its name and all
	// others.
	Names, Rest string
}

// Of is c in short. One of no name is called by what else it says.
func Of(c vcard.Card) Card {
	d := Card{
		UID: c.UID, Group: c.Kind == vcard.Group, Name: c.DisplayName(), Organization: c.Organization,
		Picture: pictureKey(c.Photo), Birthday: c.Birthday, Anniversary: c.Anniversary, Categories: c.Categories,
	}
	for _, m := range c.Members {
		d.Members = append(d.Members, UIDKey(m))
	}
	if d.Name == "" && len(c.Phones) > 0 {
		d.Name = c.Phones[0].Value
	}
	d.Sort = sortKey(d.Name, c.Name.Prefix)
	d.Email, d.Phone = first(c.Emails), first(c.Phones)
	if name := cmpName(c); name != "" {
		d.Traits = append(d.Traits, Trait{contactsapi.SameName, name})
	}
	for _, e := range c.Emails {
		d.trait(contactsapi.SameEmail, AddressKey(e.Value))
	}
	for _, p := range c.Phones {
		d.trait(contactsapi.SamePhone, PhoneKey(p.Value))
	}
	d.words(c)
	return d
}

// sortKey is what name is listed by, without the titles that its card says are
// some: which words are one is not told by the name.
func sortKey(name, titles string) string {
	words, titled := strings.Fields(Plain(name)), Words(titles)
	for len(words) > 1 && len(titled) > 0 {
		title := Words(words[0])
		if len(title) == 0 || slices.ContainsFunc(title, func(w string) bool { return !slices.Contains(titled, w) }) {
			break
		}
		words = words[1:]
	}
	return strings.Join(words, " ")
}

func (d *Card) trait(k contactsapi.Likeness, value string) {
	if t := (Trait{k, value}); value != "" && !slices.Contains(d.Traits, t) {
		d.Traits = append(d.Traits, t)
	}
}

func first(fields []vcard.Field) string {
	if at := slices.IndexFunc(fields, func(f vcard.Field) bool { return f.Preferred }); at >= 0 {
		return fields[at].Value
	}
	if len(fields) > 0 {
		return fields[0].Value
	}
	return ""
}

// letters are those that are not another with an accent and yet typed as one.
var letters = strings.NewReplacer("ø", "o", "æ", "ae", "œ", "oe", "đ", "d", "ð", "d", "ł", "l", "ß", "ss", "þ", "th", "ı", "i")

// Plain is s as it is compared: in small letters, without accents, its words one
// space apart.
func Plain(s string) string {
	return strings.Join(strings.Fields(letters.Replace(foldtext.Plain(s))), " ")
}

// Words are the words of s, plain.
func Words(s string) []string {
	return strings.FieldsFunc(Plain(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// cmpName is the name of a person as another card of theirs has it: its words,
// whichever comes first. A name of one word is no name that tells people apart.
func cmpName(c vcard.Card) string {
	name := c.FullName
	if name == "" {
		name = c.Name.String()
	}
	words := Words(name)
	if len(words) < 2 {
		return ""
	}
	slices.Sort(words)
	return strings.Join(words, " ")
}

// UIDKey is a UID as members of a group name it, however either is written.
func UIDKey(uid string) string {
	return strings.ToLower(strings.TrimPrefix(strings.ToLower(uid), "urn:uuid:"))
}

// AddressKey is an email address as it is compared, "" for what is none.
func AddressKey(address string) string {
	address = strings.ToLower(strings.TrimSpace(address))
	if strings.IndexByte(address, '@') <= 0 {
		return ""
	}
	return address
}

// A number is told by its last telling digits, since one may be written with the
// code of its country and with that of its network, and by none that has less
// than fewest.
const (
	telling = 8
	fewest  = 6
)

// PhoneKey is a phone number as it is compared, "" for one too short to be
// somebody's own.
func PhoneKey(number string) string {
	d := digits(number)
	if len(d) < fewest {
		return ""
	}
	return d[max(0, len(d)-telling):]
}

func digits(number string) string {
	number, _, _ = strings.Cut(number, ";")
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, number)
}

func pictureKey(p vcard.Photo) string {
	data, err := p.Data()
	switch {
	case p.IsZero() || err != nil:
		return ""
	case len(data) == 0:
		data = []byte(p.URL)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:12])
}

// shortest is how many digits of a number find it.
const shortest = 3

func (d *Card) words(c vcard.Card) {
	names := []string{Plain(d.Name)}
	add := func(to *[]string, texts ...string) {
		for _, t := range texts {
			if t = Plain(t); t != "" && !slices.Contains(*to, t) {
				*to = append(*to, t)
			}
		}
	}
	add(&names, c.Name.String())
	add(&names, c.Nicknames...)
	parts := Words(d.Name)
	if len(parts) > 1 {
		initials := make([]rune, len(parts))
		for i, w := range parts {
			initials[i], _ = utf8.DecodeRuneInString(w)
		}
		add(&names, string(initials), string([]rune{initials[0], initials[len(initials)-1]}))
	}
	var rest []string
	add(&rest, c.Organization, c.Title, c.Note)
	add(&rest, c.Units...)
	add(&rest, c.Categories...)
	for _, e := range c.Emails {
		add(&rest, e.Value, e.Label)
	}
	for _, p := range c.Phones {
		n := digits(p.Value)
		for at := range max(0, len(n)-shortest+1) {
			add(&rest, n[at:])
		}
	}
	for _, l := range c.Links {
		add(&rest, l.Value)
	}
	for _, h := range c.Handles {
		add(&rest, h.Name)
	}
	for _, a := range c.Addresses {
		add(&rest, a.Street, a.City, a.Region, a.Code, a.Country)
	}
	d.Names, d.Rest = strings.Join(names, " "), strings.Join(rest, " ")
}

// Query is what was typed as the words of cards are written: a number that was
// typed in parts is one.
func Query(typed string) string {
	number := strings.ContainsFunc(typed, unicode.IsDigit) && !strings.ContainsFunc(typed, func(r rune) bool {
		return !unicode.IsDigit(r) && !strings.ContainsRune("+-()/. ", r)
	})
	if number {
		return digits(typed)
	}
	return Plain(typed)
}
