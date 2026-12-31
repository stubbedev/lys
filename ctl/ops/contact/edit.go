package contact

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/editing"
	"github.com/stubbedev/lys/ctl/ops/internal/undoing"
)

// part is a part of a contact that can be cleared.
type part string

const (
	name         part = "name"
	email        part = "email"
	phone        part = "phone"
	organization part = "organization"
	birthday     part = part(contactsapi.Birthday)
	note         part = "note"
)

// Values are the parts.
func (part) Values() []string {
	return op.Strings([]part{name, email, phone, organization, birthday, note})
}

// clear has cards say nothing of the part.
func (p part) clear(cards []contactsapi.Contact) {
	for i := range cards {
		switch c := &cards[i]; p {
		case name:
			c.FullName, c.Name = "", contactsapi.Name{}
		case email:
			c.Emails = nil
		case phone:
			c.Phones = nil
		case organization:
			c.Organization = ""
		case birthday:
			c.Birthday = contactsapi.Date{}
		case note:
			c.Note = ""
		}
	}
}

// given are the parts that are said, and empty those of them that are said to be
// nothing.
func (s said) given() (given, empty []part) {
	for _, one := range []struct {
		part         part
		given, empty bool
	}{
		{name, s.Name != nil, s.Name != nil && *s.Name == ""},
		{email, len(s.Emails) > 0, slices.Contains(s.Emails, "")},
		{phone, len(s.Phones) > 0, slices.Contains(s.Phones, "")},
		{organization, s.Organization != nil, s.Organization != nil && *s.Organization == ""},
		{birthday, s.Birthday != nil, false},
		{note, s.Note != nil, s.Note != nil && *s.Note == ""},
	} {
		if one.given {
			given = append(given, one.part)
		}
		if one.empty {
			empty = append(empty, one.part)
		}
	}
	return given, empty
}

// of is the cards of one person with what is said. What a card says already
// changes there, and what none of them says goes to the one that is at.
func (s said) of(cards []contactsapi.Contact, at int) []contactsapi.Contact {
	out := slices.Clone(cards)
	if s.Name != nil {
		for i := range out {
			out[i].FullName, out[i].Name = *s.Name, contactsapi.Name{}
		}
	}
	say(out, at, s.Organization, func(c *contactsapi.Contact) *string { return &c.Organization })
	say(out, at, (*contactsapi.Date)(s.Birthday), func(c *contactsapi.Contact) *contactsapi.Date { return &c.Birthday })
	say(out, at, s.Note, func(c *contactsapi.Contact) *string { return &c.Note })
	sayAll(out, at, s.Emails, func(c *contactsapi.Contact) *[]contactsapi.Field { return &c.Emails })
	sayAll(out, at, s.Phones, func(c *contactsapi.Contact) *[]contactsapi.Field { return &c.Phones })
	return out
}

func say[T comparable](cards []contactsapi.Contact, at int, value *T, of func(*contactsapi.Contact) *T) {
	if value == nil {
		return
	}
	var nothing T
	found := false
	for i := range cards {
		if field := of(&cards[i]); *field != nothing {
			*field, found = *value, true
		}
	}
	if !found {
		*of(&cards[at]) = *value
	}
}

func sayAll(cards []contactsapi.Contact, at int, values []string, of func(*contactsapi.Contact) *[]contactsapi.Field) {
	if len(values) == 0 {
		return
	}
	found := make([]bool, len(values))
	kept := make([][]contactsapi.Field, len(cards))
	for v, value := range values {
		for i := range cards {
			had := *of(&cards[i])
			if j := slices.IndexFunc(had, func(f contactsapi.Field) bool { return strings.EqualFold(f.Value, value) }); j >= 0 {
				kept[i], found[v] = append(kept[i], contactsapi.Field{Value: value, Purpose: had[j].Purpose}), true
			}
		}
		if !found[v] {
			kept[at] = append(kept[at], contactsapi.Field{Value: value})
		}
	}
	for i := range cards {
		*of(&cards[i]) = kept[i]
	}
}

type editParams struct {
	Contact string
	said
	Clear []part
	Book  string
}

func (p editParams) check() error {
	given, empty := p.given()
	if len(empty) > 0 {
		return editing.Empty(empty[0])
	}
	if p.Book == "" && len(given)+len(p.Clear) == 0 {
		return editing.Nothing()
	}
	for _, one := range p.Clear {
		if slices.Contains(given, one) {
			return editing.Both(one)
		}
	}
	return nil
}

// Edited is a contact that is another than before.
type Edited struct {
	Contact
	undoing.Changes[contactsapi.Token]
}

func (e Edited) view() op.Document { return e.After(e.details(), nounName) }

func edit(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, editParams, Edited]{
		Verb: "edit", Effect: op.Write,
		Summary: locale.Key("contact-edit"),
		Help:    locale.Key("contact-edit-help"),
		Examples: []op.Example{
			{Args: `"Ana Smith" --organization Noma --clear birthday`, Does: locale.Key("contact-edit-example-1")},
			{Args: `ana@example.org --email ana@example.org --email ana@noma.example`, Does: locale.Key("contact-edit-example-2")},
		},
		Params: func(p *editParams) []op.Param {
			return slices.Concat(
				[]op.Param{completing(on, op.Arg("contact", &p.Contact, contactHelp)), op.Flag("name", &p.Name, locale.Key("contact-create-name"))},
				p.params(),
				[]op.Param{editing.Clear(&p.Clear), bookParam(on, &p.Book, "contact-edit-book")},
			)
		},
		Run: func(ctx context.Context, p people, params editParams) (Edited, error) {
			if err := params.check(); err != nil {
				return Edited{}, err
			}
			c, err := called(ctx, p, params.Contact)
			if err != nil {
				return Edited{}, err
			}
			return params.apply(ctx, p, c.ID)
		},
		View: Edited.view,
	})
}

func (p editParams) apply(ctx context.Context, on people, id contactsapi.CardID) (Edited, error) {
	person, err := personOf(ctx, on, id)
	if err != nil {
		return Edited{}, err
	}
	was := make([]contactsapi.Contact, len(person.Cards))
	for i, card := range person.Cards {
		was[i] = card.Contact
	}
	writable := max(0, slices.IndexFunc(person.Cards, func(c contactsapi.Card) bool { return !c.ReadOnly }))
	to := p.of(was, writable)
	for _, one := range p.Clear {
		one.clear(to)
	}
	step := func(change func(context.Context) (contactsapi.Changed, error)) func(context.Context) (contactsapi.Token, error) {
		return func(ctx context.Context) (contactsapi.Token, error) {
			changed, err := change(ctx)
			id = changed.Card
			return changed.Undo, err
		}
	}
	var steps []func(context.Context) (contactsapi.Token, error)
	for i, card := range person.Cards {
		if !reflect.DeepEqual(was[i], to[i]) {
			steps = append(steps, step(func(ctx context.Context) (contactsapi.Changed, error) {
				return on.ChangeContact(ctx, card.ID, was[i], to[i])
			}))
		}
	}
	if p.Book != "" {
		in, err := target(ctx, on, p.Book)
		if err != nil {
			return Edited{}, err
		}
		if len(person.Cards) > 1 {
			return Edited{}, op.Fail(op.Failed, "contact-error-several-cards", locale.Int("count", len(person.Cards)))
		}
		if card := person.Cards[0]; card.Book != in {
			steps = append(steps, step(func(ctx context.Context) (contactsapi.Changed, error) { return on.MoveCard(ctx, card.ID, in) }))
		}
	}
	changes, err := undoing.All(ctx, on.Undo, steps...)
	if err != nil {
		return Edited{}, err
	}
	is, err := personOf(ctx, on, id)
	return Edited{describe(is), changes}, err
}

func personOf(ctx context.Context, on people, id contactsapi.CardID) (contactsapi.Person, error) {
	found, err := on.Persons(ctx, []contactsapi.CardID{id})
	if err != nil {
		return contactsapi.Person{}, err
	}
	if len(found) == 0 {
		return contactsapi.Person{}, contactsapi.ErrNoSuchPerson
	}
	return found[0], nil
}
