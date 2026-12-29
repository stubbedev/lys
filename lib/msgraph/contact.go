package msgraph

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/vcard"
)

// fieldDisplayName is the property that something is shown as.
const fieldDisplayName = "displayName"

// fieldEmails is the property that has the mail addresses of a contact.
const fieldEmails = "emailAddresses"

// contact is a contact as Microsoft Graph has it, as far as it is read here.
type contact struct {
	identity

	DisplayName string `json:"displayName"`
	GivenName   string `json:"givenName"`
	Surname     string `json:"surname"`
	MiddleName  string `json:"middleName"`
	Title       string `json:"title"`
	Generation  string `json:"generation"`
	NickName    string `json:"nickName"`
	CompanyName string `json:"companyName"`
	Department  string `json:"department"`
	JobTitle    string `json:"jobTitle"`

	Emails         []emailAddress `json:"emailAddresses"`
	BusinessPhones []string       `json:"businessPhones"`
	HomePhones     []string       `json:"homePhones"`
	MobilePhone    string         `json:"mobilePhone"`
	HomeAddress    address        `json:"homeAddress"`
	WorkAddress    address        `json:"businessAddress"`
	OtherAddress   address        `json:"otherAddress"`

	Birthday   *time.Time `json:"birthday"`
	Notes      string     `json:"personalNotes"`
	Categories []string   `json:"categories"`
	HomePage   string     `json:"businessHomePage"`
}

type address struct {
	Street  string `json:"street"`
	City    string `json:"city"`
	State   string `json:"state"`
	Code    string `json:"postalCode"`
	Country string `json:"countryOrRegion"`
}

// ContactFolder is the folder of contacts folder, as ContactFolders has it.
func (c *Client) ContactFolder(folder Collection) itemsync.Partial { return c.contactFolder(folder) }

func (c *Client) contactFolder(col Collection) *folder {
	path := []string{pathMe, pathContacts}
	f := &folder{client: c}
	if col.ID != "" {
		path = []string{pathMe, pathFolders, col.ID, pathContacts}
		f.delta = c.at(nil, append(slices.Clone(path), pathDelta)...)
	}
	f.Items = restsync.Items{
		Client: c.http, URL: c.at(nil, path...), Header: preferences(), ETag: fieldETag,
		Shape: contactShape{restsync.Codec[vcard.Card, contact]{
			Fields: contactFields(), Parse: parseCard, Format: formatCard,
			New: func(r contact) vcard.Card { return vcard.Card{Version: vcard.V3, UID: r.ID, Modified: r.Modified} },
		}},
	}
	f.find = func(ctx context.Context, name itemsync.Name) (found json.RawMessage, err error) {
		err = c.search(ctx, f.URL, name, func(value json.RawMessage) error {
			found = value
			return nil
		})
		return found, err
	}
	return f
}

// contactShape is a contact as a card and as Microsoft has it.
type contactShape struct {
	restsync.Codec[vcard.Card, contact]
}

// Change implements restsync.Shape. The addresses are one property, so that
// those that stay are sent with the names Microsoft has beside them, which a
// card has no place for.
func (s contactShape) Change(resource json.RawMessage, c itemsync.Content) (restsync.Props, error) {
	props, err := s.Codec.Change(resource, c)
	emails, changed := props[fieldEmails].([]emailAddress)
	if err != nil || !changed {
		return props, err
	}
	var was contact
	if err := json.Unmarshal(resource, &was); err != nil {
		return nil, err
	}
	for i, e := range emails {
		if at := slices.IndexFunc(was.Emails, func(w emailAddress) bool { return w.Address == e.Address }); at >= 0 {
			emails[i].Name = was.Emails[at].Name
		}
	}
	return props, nil
}

var errCard = errors.New("an item is one person")

func parseCard(c itemsync.Content) (vcard.Card, error) {
	cards, err := vcard.Read([]byte(c.Data))
	if err != nil {
		return vcard.Card{}, err
	}
	if len(cards) != 1 || cards[0].Kind == vcard.Group {
		return vcard.Card{}, errCard
	}
	return cards[0], cards[0].Err
}

func formatCard(c vcard.Card) (itemsync.Content, error) {
	c.FullName = cmp.Or(c.FullName, c.DisplayName())
	data, err := vcard.Encode(c)
	return itemsync.Content{Type: mediatype.VCard, Data: string(data)}, err
}

type cardField = restsync.Field[vcard.Card, contact]

// contactFields are what both a card and a contact of Microsoft's say.
func contactFields() restsync.Fields[vcard.Card, contact] {
	return restsync.Fields[vcard.Card, contact]{
		{
			Write: func(c vcard.Card) (restsync.Props, error) {
				return restsync.Props{
					fieldDisplayName: c.DisplayName(), "givenName": c.Name.Given, "surname": c.Name.Family, "middleName": c.Name.Additional,
					"title": c.Name.Prefix, "generation": c.Name.Suffix,
				}, nil
			},
			Read: func(c *vcard.Card, r contact) error {
				c.FullName = strings.TrimSpace(r.DisplayName)
				c.Name = vcard.Name{Family: r.Surname, Given: r.GivenName, Additional: r.MiddleName, Prefix: r.Title, Suffix: r.Generation}
				return nil
			},
		},
		joinedField("nickName", func(c *vcard.Card) *[]string { return &c.Nicknames }, func(r contact) string { return r.NickName }),
		restsync.Text("companyName", func(c *vcard.Card) *string { return &c.Organization }, func(r contact) string { return r.CompanyName }),
		joinedField("department", func(c *vcard.Card) *[]string { return &c.Units }, func(r contact) string { return r.Department }),
		restsync.Text("jobTitle", func(c *vcard.Card) *string { return &c.Title }, func(r contact) string { return r.JobTitle }),
		{Write: writeEmails, Read: readEmails},
		{Write: writePhones, Read: readPhones},
		addressField("homeAddress", vcard.Home, func(r contact) address { return r.HomeAddress }),
		addressField("businessAddress", vcard.Work, func(r contact) address { return r.WorkAddress }),
		addressField("otherAddress", "", func(r contact) address { return r.OtherAddress }),
		{Write: writeBirthday, Read: readBirthday},
		restsync.Text("personalNotes", func(c *vcard.Card) *string { return &c.Note }, func(r contact) string { return r.Notes }),
		{
			Write: func(c vcard.Card) (restsync.Props, error) {
				return restsync.Props{"categories": sorted(c.Categories)}, nil
			},
			Read: func(c *vcard.Card, r contact) error {
				c.Categories = r.Categories
				return nil
			},
		},
		{Write: writePage, Read: readPage},
	}
}

// joinedField is several texts that Microsoft has one of.
func joinedField(name string, of func(*vcard.Card) *[]string, from func(contact) string) cardField {
	return cardField{
		Write: func(c vcard.Card) (restsync.Props, error) {
			return restsync.Props{name: strings.Join(*of(&c), ", ")}, nil
		},
		Read: func(c *vcard.Card, r contact) error {
			*of(c) = nonEmpty(from(r))
			return nil
		},
	}
}

// atWork reports the link of a card that Microsoft has a place for.
func atWork(f vcard.Field) bool { return f.Is(vcard.Work) }

func writePage(c vcard.Card) (restsync.Props, error) {
	page := ""
	if i := slices.IndexFunc(c.Links, atWork); i >= 0 {
		page = c.Links[i].Value
	}
	return restsync.Props{"businessHomePage": page}, nil
}

// readPage takes all links of work away when the server has none: the one
// it was told of stood for them.
func readPage(c *vcard.Card, r contact) error {
	c.Links = slices.Clone(c.Links)
	i := slices.IndexFunc(c.Links, atWork)
	switch {
	case r.HomePage == "":
		c.Links = slices.DeleteFunc(c.Links, atWork)
	case i >= 0:
		c.Links[i].Value = r.HomePage
	default:
		c.Links = append(c.Links, vcard.Field{Value: r.HomePage, Types: []string{vcard.Work}})
	}
	return nil
}

func nonEmpty(text string) []string {
	if text == "" {
		return nil
	}
	return []string{text}
}

func values(fields []vcard.Field) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.Value
	}
	return out
}

// folded are the fields of a card once a server that was told of sent among
// them says now: those with what else the card says of them, new ones of the
// types, and the ones the server has no place for.
func folded(had []vcard.Field, sent, now []string, types ...string) []vcard.Field {
	var out []vcard.Field
	for _, f := range had {
		if !slices.Contains(sent, f.Value) || slices.Contains(now, f.Value) {
			out = append(out, f)
		}
	}
	for _, value := range now {
		if !slices.Contains(values(had), value) {
			out = append(out, vcard.Field{Value: value, Types: types})
		}
	}
	return out
}

func writeEmails(c vcard.Card) (restsync.Props, error) {
	out := []emailAddress{}
	for _, e := range c.Emails {
		out = append(out, emailAddress{Address: e.Value})
	}
	return restsync.Props{fieldEmails: out}, nil
}

func readEmails(c *vcard.Card, r contact) error {
	var now []string
	for _, e := range r.Emails {
		now = append(now, e.Address)
	}
	c.Emails = folded(c.Emails, values(c.Emails), now)
	return nil
}

// phones are the numbers of c by Microsoft's places: one to carry along,
// and else those at work and at home, which is also where one is that does
// not say. There is none for a fax.
func phones(c vcard.Card) (mobile string, work, home []string) {
	for _, p := range c.Phones {
		switch {
		case p.Is(vcard.Fax):
		case p.Is(vcard.Mobile) && mobile == "":
			mobile = p.Value
		case p.Is(vcard.Work):
			work = append(work, p.Value)
		default:
			home = append(home, p.Value)
		}
	}
	return mobile, work, home
}

func writePhones(c vcard.Card) (restsync.Props, error) {
	mobile, work, home := phones(c)
	return restsync.Props{"mobilePhone": mobile, "businessPhones": append([]string{}, work...), "homePhones": append([]string{}, home...)}, nil
}

func readPhones(c *vcard.Card, r contact) error {
	mobile, work, home := phones(*c)
	c.Phones = folded(c.Phones, nonEmpty(mobile), nonEmpty(r.MobilePhone), vcard.Mobile)
	c.Phones = folded(c.Phones, work, r.BusinessPhones, vcard.Work)
	c.Phones = folded(c.Phones, home, r.HomePhones, vcard.Home)
	return nil
}

// placeOf is which of Microsoft's three places a belongs in, by its type.
func placeOf(a vcard.Address) string {
	for _, place := range []string{vcard.Home, vcard.Work} {
		if a.Is(place) {
			return place
		}
	}
	return ""
}

// addressField is the postal address of a card for a place, the first of
// several. It stands for all of them when the server has none any more.
func addressField(name, place string, from func(contact) address) cardField {
	at := func(c vcard.Card) int {
		return slices.IndexFunc(c.Addresses, func(a vcard.Address) bool { return placeOf(a) == place })
	}
	return cardField{
		Write: func(c vcard.Card) (restsync.Props, error) {
			var out address
			if i := at(c); i >= 0 {
				a := c.Addresses[i]
				out = address{a.Street, a.City, a.Region, a.Code, a.Country}
			}
			return restsync.Props{name: out}, nil
		},
		Read: func(c *vcard.Card, r contact) error {
			now, i := from(r), at(*c)
			c.Addresses = slices.Clone(c.Addresses)
			if now == (address{}) {
				c.Addresses = slices.DeleteFunc(c.Addresses, func(a vcard.Address) bool { return placeOf(a) == place })
			} else {
				if i < 0 {
					c.Addresses = append(c.Addresses, vcard.Address{Types: nonEmpty(place)})
					i = len(c.Addresses) - 1
				}
				a := &c.Addresses[i]
				a.Street, a.City, a.Region, a.Code, a.Country = now.Street, now.City, now.State, now.Code, now.Country
			}
			return nil
		},
	}
}

// writeBirthday tells a birthday, for which Microsoft wants a year.
func writeBirthday(c vcard.Card) (restsync.Props, error) {
	b := c.Birthday
	if b.Year == 0 || b.Month == 0 || b.Day == 0 {
		return restsync.Props{"birthday": nil}, nil
	}
	return restsync.Props{"birthday": time.Date(b.Year, b.Month, b.Day, 0, 0, 0, 0, time.UTC)}, nil
}

func readBirthday(c *vcard.Card, r contact) error {
	c.Birthday = vcard.Date{}
	if r.Birthday != nil {
		y, m, d := r.Birthday.UTC().Date()
		c.Birthday = vcard.Date{Year: y, Month: m, Day: d}
	}
	return nil
}
