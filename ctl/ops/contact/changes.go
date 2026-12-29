package contact

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// ownerOnly are the permissions of a file of contacts.
const ownerOnly = 0o600

func bookParam(on op.Service[people], name *string, help locale.Key) op.Param {
	return op.Flag("book", name, help).Completing(named.Completing(on, func(ctx context.Context, p people) ([]contactsapi.Book, error) { return p.Books(ctx) },
		func(b contactsapi.Book) op.Candidate {
			return op.Candidate{Value: b.Name, Help: locale.Verbatim(b.Place)}
		}))
}

// target is where a new contact goes: to the address book that goes by name, or
// for "" to the usual one.
func target(ctx context.Context, p people, name string) (contactsapi.BookID, error) {
	all, err := p.Books(ctx)
	if err != nil {
		return "", err
	}
	if name == "" {
		if at := slices.IndexFunc(all, func(b contactsapi.Book) bool { return b.Usual }); at >= 0 {
			return all[at].ID, nil
		}
		return "", op.Fail(op.Failed, "contact-error-no-usual")
	}
	b, err := named.One(named.Kind{NoneCalled: "contact-error-no-book", SeveralCalled: "contact-error-several-books"}, all, name, func(b contactsapi.Book, name string) bool {
		return strings.EqualFold(b.Name, name) || string(b.ID) == name || b.Place == name
	})
	return b.ID, err
}

// Birthday is a day as a person writes it, with its year or as --MM-DD without.
type Birthday contactsapi.Date

// UnmarshalText reads a Birthday.
func (b *Birthday) UnmarshalText(text []byte) error {
	written := string(text)
	if day, err := time.Parse(time.DateOnly, written); err == nil {
		*b = Birthday{Year: int32(day.Year()), Month: int32(day.Month()), Day: int32(day.Day())} //nolint:gosec // a year of four digits
		return nil
	}
	const leapYear = "2000"
	if day, err := time.Parse(time.DateOnly, leapYear+strings.TrimPrefix(written, "-")); err == nil && strings.HasPrefix(written, "--") {
		*b = Birthday{Month: int32(day.Month()), Day: int32(day.Day())} //nolint:gosec // a month and a day
		return nil
	}
	return locale.Fail("contact-error-not-day", locale.Str("value", strconv.Quote(written)))
}

type createParams struct {
	Name         string
	Emails       []string
	Phones       []string
	Organization string
	Birthday     Birthday
	Note         string
	Book         string
}

func (p createParams) contact() contactsapi.Contact {
	fields := func(values []string) []contactsapi.Field {
		out := make([]contactsapi.Field, len(values))
		for i, v := range values {
			out[i].Value = v
		}
		return out
	}
	return contactsapi.Contact{
		FullName: p.Name, Emails: fields(p.Emails), Phones: fields(p.Phones), Organization: p.Organization, Birthday: contactsapi.Date(p.Birthday), Note: p.Note,
	}
}

func create(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, createParams, Contact]{
		Verb: "new", Effect: op.Write,
		Summary:  locale.Key("contact-new"),
		Examples: []op.Example{{Args: `"Ana Smith" --email ana@example.org --birthday 1990-03-31`, Does: locale.Key("contact-new-example")}},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("name", &p.Name, locale.Key("contact-new-name")),
				op.Flag("email", &p.Emails, locale.Key("contact-new-email")),
				op.Flag("phone", &p.Phones, locale.Key("contact-new-phone")),
				op.Flag("organization", &p.Organization, locale.Key("contact-new-organization")),
				op.Flag("birthday", &p.Birthday, locale.Key("contact-new-birthday")),
				op.Flag("note", &p.Note, locale.Key("contact-new-note")),
				bookParam(on, &p.Book, "contact-new-book"),
			}
		},
		Run: func(ctx context.Context, p people, params createParams) (Contact, error) {
			to, err := target(ctx, p, params.Book)
			if err != nil {
				return Contact{}, err
			}
			made, err := p.AddContact(ctx, to, params.contact())
			if err != nil {
				return Contact{}, err
			}
			return called(ctx, p, string(made.Card))
		},
		View: Contact.details,
	})
}

// Changed is what was changed, and how that is taken back.
type Changed struct {
	Name string `json:"name,omitempty"`
	// Contacts is how many contacts it was.
	Contacts int64 `json:"contacts"`
	// Undo is what `lysctl contact undo` takes the change back by, for as long
	// as lys-contacts runs.
	Undo contactsapi.Token `json:"undo"`
}

func (c Changed) view(what locale.Key) op.Document {
	return op.Answer(op.Text(c.Name), op.Message(locale.Say(what, locale.Int("count", c.Contacts))), op.Text("lysctl contact undo "+c.Undo).In(op.Muted))
}

func remove(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, string, Changed]{
		Verb: "delete", Effect: op.Destructive,
		Summary: locale.Key("contact-delete"),
		Help:    locale.Key("contact-delete-help"),
		Params: func(name *string) []op.Param {
			return []op.Param{completing(on, op.Arg("contact", name, contactHelp))}
		},
		Confirm: func(name string) locale.Text { return locale.Say("contact-delete-confirm", named.Quoted(name)) },
		Run: func(ctx context.Context, p people, name string) (Changed, error) {
			c, err := called(ctx, p, name)
			if err != nil {
				return Changed{}, err
			}
			back, err := p.DeletePeople(ctx, []contactsapi.CardID{c.ID})
			return Changed{Name: c.Name, Contacts: 1, Undo: back}, err
		},
		View: func(c Changed) op.Document { return c.view("contact-deleted") },
	})
}

func undo(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, string, op.None]{
		Verb: "undo", Effect: op.Write,
		Summary: locale.Key("contact-undo"),
		Help:    locale.Key("contact-undo-help"),
		Params: func(token *string) []op.Param {
			return []op.Param{op.Arg("change", token, locale.Key("contact-undo-change"))}
		},
		Run: func(ctx context.Context, p people, token string) (op.None, error) {
			_, err := p.Undo(ctx, contactsapi.Token(token))
			return op.None{}, err
		},
		View: op.Done,
	})
}

type importParams struct {
	File op.File
	Book string
}

func importFile(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, importParams, Changed]{
		Verb: "import", Effect: op.Write,
		Summary: locale.Key("contact-import"),
		Help:    locale.Key("contact-import-help"),
		Params: func(p *importParams) []op.Param {
			return []op.Param{op.Arg("file", &p.File, locale.Key("contact-import-file")), bookParam(on, &p.Book, "contact-new-book")}
		},
		Files: func(_ context.Context, _ people, p *importParams) (op.Files, error) {
			return op.Files{Reads: []string{string(p.File)}}, nil
		},
		Run: func(ctx context.Context, p people, params importParams) (Changed, error) {
			to, err := target(ctx, p, params.Book)
			if err != nil {
				return Changed{}, err
			}
			file, err := os.ReadFile(string(params.File))
			if err != nil {
				return Changed{}, err
			}
			brought, err := p.Import(ctx, to, file)
			return Changed{Contacts: brought.Contacts, Undo: brought.Undo}, err
		},
		View: func(c Changed) op.Document { return c.view("contact-imported") },
	})
}

type exportParams struct {
	File     op.File
	Contacts []string
}

// Exported is a file that contacts were written to.
type Exported struct {
	File     string `json:"file"`
	Contacts int    `json:"contacts"`
}

func exportFile(on op.Service[people]) op.Operation {
	return op.New(on, op.Spec[people, exportParams, Exported]{
		Verb: "export", Effect: op.Write,
		Summary: locale.Key("contact-export"),
		Params: func(p *exportParams) []op.Param {
			return []op.Param{op.Arg("file", &p.File, locale.Key("contact-export-file")), completing(on, op.OptionalArg("contacts", &p.Contacts, locale.Key("contact-export-contacts")))}
		},
		Files: func(_ context.Context, _ people, p *exportParams) (op.Files, error) {
			return op.Files{Changes: []string{string(p.File)}}, nil
		},
		Run: func(ctx context.Context, p people, params exportParams) (Exported, error) {
			some, err := chosen(ctx, p, params.Contacts)
			if err != nil {
				return Exported{}, err
			}
			ids := make([]contactsapi.CardID, len(some))
			for i, c := range some {
				ids[i] = c.ID
			}
			if len(ids) == 0 {
				return Exported{}, op.Fail(op.Failed, "contact-list-empty")
			}
			file, err := p.Export(ctx, ids)
			if err != nil {
				return Exported{}, err
			}
			if err := atomicfile.WriteFile(string(params.File), file, ownerOnly); err != nil {
				return Exported{}, err
			}
			return Exported{File: string(params.File), Contacts: len(ids)}, nil
		},
		View: func(e Exported) op.Document {
			return op.Answer(op.Text(e.File), op.Message(locale.Say("contact-exported", locale.Int("count", e.Contacts))))
		},
	})
}

// chosen are the people that names go by, everybody for none.
func chosen(ctx context.Context, p people, names []string) ([]Contact, error) {
	if len(names) == 0 {
		return everybody(ctx, p)
	}
	out := make([]Contact, len(names))
	for i, name := range names {
		var err error
		if out[i], err = called(ctx, p, name); err != nil {
			return nil, err
		}
	}
	return out, nil
}
