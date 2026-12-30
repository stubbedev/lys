package contactsbus_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactsbus"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var now = time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)

func contacts(t *testing.T) (contactsapi.Client, *dbustest.Bus) {
	t.Helper()
	bus := dbustest.Start(t)
	contactstest.Serve(t, bus.Conn(t), now)
	return contactsapi.NewClient(bus.Conn(t)), bus
}

func ada() contactsapi.Contact {
	return contactsapi.Contact{
		Name: contactsapi.Name{Given: "Ada", Family: "Lovelace"}, Birthday: contactsapi.Date{Year: 1815, Month: 12, Day: 10},
		Emails:    []contactsapi.Field{{Value: "ada@x.test", Purpose: contactsapi.Purpose{Label: "Boat"}}},
		Addresses: []contactsapi.Address{{City: "London"}}, Handles: []contactsapi.Handle{{Service: "matrix", Name: "@ada:x"}},
	}
}

func holds[T any](list []T, err error) error {
	if err == nil && len(list) == 0 {
		err = errors.New("nothing")
	}
	return err
}

func named[T any](_ T, err error) func(error) error {
	return func(want error) error {
		if !errors.Is(err, want) {
			return errors.Join(errors.New("another failure"), err)
		}
		return nil
	}
}

func done[T any](_ T, err error) error { return err }

// Every method of the client is called once, so that what it sends is what the
// service takes, and what that answers is what the client reads.
func TestEveryCallGoesThroughTheBus(t *testing.T) {
	c, _ := contacts(t)
	ctx := t.Context()
	added, err := c.AddContact(ctx, "", ada())
	if err != nil {
		t.Fatal(err)
	}
	other, err := c.AddContact(ctx, "", contactsapi.Contact{FullName: "Countess", Emails: ada().Emails})
	if err != nil {
		t.Fatal(err)
	}
	book, err := c.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Local, Name: "Work"})
	if err != nil {
		t.Fatal(err)
	}
	who, err := c.Person(ctx, added.Card)
	if err != nil {
		t.Fatal(err)
	}
	was := who.Cards[0].Contact
	if was.FullName != "Ada Lovelace" || !reflect.DeepEqual(was.Emails[0].Purpose.Label, "Boat") || was.Birthday != ada().Birthday || was.Handles[0].Name != "@ada:x" {
		t.Errorf("it came back as %+v", was)
	}
	group, err := c.AddGroup(ctx, "", "Friends", []contactsapi.CardID{added.Card})
	if err != nil {
		t.Fatal(err)
	}
	file, err := c.Export(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var face bytes.Buffer
	if err := png.Encode(&face, image.NewGray(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	to := was
	to.Note = "x"
	both := []contactsapi.CardID{added.Card, other.Card}
	first := []string{"Persons", "Books", "People", "AllPeople", "Search", "Find", "ByAddress", "Days", "Groups", "Memberships", "Recipients", "Duplicates", "Read", "ExportBook", "Picture", "SetPicture", "ChangeContact", "SetMembers"}
	calls := map[string]func() error{
		"Books":      func() error { return holds(c.Books(ctx)) },
		"RenameBook": func() error { return done(c.RenameBook(ctx, book.ID, "Office")) },
		"SetUsual":   func() error { return done(c.SetUsual(ctx, book.ID)) },
		"Sync":       func() error { return c.Sync(ctx) },
		"Problems":   func() error { return done(c.Problems(ctx)) },
		"Settle":     func() error { return c.Settle(ctx, 1) },
		"People": func() error {
			page, err := c.People(ctx, contactsapi.Filter{}, contactsapi.Cursor{}, 5)
			return holds(page.People, err)
		},
		"AllPeople": func() error { return holds(c.AllPeople(ctx, contactsapi.Filter{Group: group.ID})) },
		"Search":    func() error { return holds(c.Search(ctx, "al", 5)) },
		"Find": func() error {
			found, err := c.Find(ctx, "xada", 5)
			return holds(found.People, errors.Join(err, holds([]rune(found.Instead), nil)))
		},
		"Persons":     func() error { return holds(c.Persons(ctx, both)) },
		"ByAddress":   func() error { return holds(c.ByAddress(ctx, []string{"Ada@x.test"})) },
		"Days":        func() error { return holds(c.Days(ctx)) },
		"Groups":      func() error { return holds(c.Groups(ctx)) },
		"Memberships": func() error { return holds(c.Memberships(ctx, both)) },
		"Duplicates":  func() error { return holds(c.Duplicates(ctx, 5)) },
		"Recipients":  func() error { return holds(c.Recipients(ctx, "ad", 5)) },
		"Read":        func() error { return holds(c.Read(ctx, file)) },
		"ExportBook":  func() error { return done(c.ExportBook(ctx, book.ID)) },
		"SetPicture":  func() error { return done(c.SetPicture(ctx, added.Card, face.Bytes())) },
		"Picture":     func() error { return named(c.Picture(ctx, other.Card, 8))(contactsapi.ErrNoPicture) },
		"RenameGroup": func() error { return done(c.RenameGroup(ctx, group.ID, "Pals")) },
		"SetMembers":  func() error { return done(c.SetMembers(ctx, group.ID, both, nil)) },
		"DeleteGroup": func() error { return named(c.DeleteGroup(ctx, "none"))(contactsapi.ErrNoSuchGroup) },
		"Meet": func() error {
			return c.Meet(ctx, []contactsapi.Met{{Mailbox: contactsapi.Mailbox{Address: "x@y"}, Sent: 1}})
		},
		"ChangeContact": func() error { return done(c.ChangeContact(ctx, added.Card, was, to)) },
		"KeepApart":     func() error { return done(c.KeepApart(ctx, added.Card, other.Card)) },
		"Join":          func() error { return done(c.Join(ctx, both)) },
		"Part":          func() error { return done(c.Part(ctx, added.Card)) },
		"MoveCard":      func() error { return done(c.MoveCard(ctx, other.Card, book.ID)) },
		"Import":        func() error { return done(c.Import(ctx, "", file)) },
		"ForgetAddress": func() error { return named(c.ForgetAddress(ctx, "none@x"))(contactsapi.ErrNoSuchPerson) },
		"DeletePeople":  func() error { return done(c.DeletePeople(ctx, []contactsapi.CardID{added.Card})) },
		"DeleteCard":    func() error { return named(c.DeleteCard(ctx, "none"))(contactsapi.ErrNoSuchPerson) },
		"RemoveBook":    func() error { return named(c.RemoveBook(ctx, "none"))(contactsapi.ErrNoSuchBook) },
		"Undo":          func() error { return named(c.Undo(ctx, "none"))(contactsapi.ErrNoUndo) },
	}
	before := []string{"AddContact", "AddBook", "Person", "AddGroup", "Export", "Changes"}
	client := reflect.TypeFor[contactsapi.Client]()
	for method := range client.Methods() {
		if _, called := calls[method.Name]; !called && !slices.Contains(before, method.Name) {
			t.Errorf("%s is not called", method.Name)
		}
	}
	middle := []string{"Meet", "KeepApart", "Join", "Part", "MoveCard", "DeletePeople"}
	rest := slices.DeleteFunc(slices.Sorted(maps.Keys(calls)), func(name string) bool { return slices.Contains(first, name) || slices.Contains(middle, name) })
	for _, name := range slices.Concat(first, middle, rest) {
		if err := calls[name](); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAChangeTicksItsClients(t *testing.T) {
	c, _ := contacts(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ticks, ended, err := c.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddContact(ctx, "", ada()); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticks, "a change")
	stop()
	if err := ended(); err != nil && !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestOneServiceHasTheContacts(t *testing.T) {
	_, bus := contacts(t)
	conn := bus.Conn(t)
	s := contactstest.New(t, now, contactsbus.Signals{Conn: conn, Failed: func(err error) { t.Log(err) }})
	if release, err := contactsbus.Serve(conn, s); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Errorf("another: %v", err)
		release()
	}
}
