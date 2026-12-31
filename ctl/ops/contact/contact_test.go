package contact

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/opstest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func now() time.Time { return time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC) }

// terminal is `lysctl contact` over the contacts of the test, which are Ada, who
// has two addresses, and two of the name Sam.
type terminal struct {
	t       *testing.T
	noun    op.Noun
	service *service.Service
}

func open(t *testing.T) terminal {
	t.Helper()
	dbustest.Session(t)
	s := contactstest.Serve(t, dbustest.SessionConn(t), now())
	emails := func(of ...string) []contactsapi.Field {
		out := make([]contactsapi.Field, len(of))
		for i, v := range of {
			out[i] = contactsapi.Field{Value: v, Purpose: contactsapi.Purpose{Types: []string{"work"}}}
		}
		return out
	}
	for _, c := range []contactsapi.Contact{
		{
			FullName: "Ada Lovelace", Emails: emails("ada@example.org", "ada@engine.example"), Phones: []contactsapi.Field{{Value: "+45 12 34"}}, Organization: "Engines", Title: "Analyst",
			Birthday: contactsapi.Date{Year: 1990, Month: 3, Day: 31}, Note: "Likes numbers",
		},
		{FullName: "Sam", Emails: emails("sam@one.example"), Birthday: contactsapi.Date{Month: 3, Day: 3}},
		{FullName: "Sam", Emails: emails("sam@two.example")},
	} {
		if _, err := s.AddContact(t.Context(), "", c); err != nil {
			t.Fatal(err)
		}
	}
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return terminal{t, noun(onContacts1(connections), now), s}
}

func (c terminal) run(args ...string) clitest.Outcome {
	return clitest.Run(c.noun, append([]string{"contact"}, args...)...)
}

func (c terminal) want(want string, args ...string) {
	c.t.Helper()
	if got := c.run(args...); got != (clitest.Outcome{Out: want}) {
		c.t.Errorf("%q: got %+v, want %q", args, got, want)
	}
}

func (c terminal) fails(with string, args ...string) {
	c.t.Helper()
	if got := c.run(args...); got.Status == 0 || !strings.Contains(got.Err, with) {
		c.t.Errorf("%q: got %+v, want it to fail with %q", args, got, with)
	}
}

const (
	adaRow = "Ada Lovelace\tada@example.org\t+45 12 34\tEngines\n"
	sams   = "Sam\tsam@one.example\t\t\nSam\tsam@two.example\t\t\n"
)

func TestContactsAreListedFoundAndShown(t *testing.T) {
	c := open(t)
	c.want(adaRow+sams, "list")
	c.want(adaRow, "search", "engin", "al")
	if got := c.run("search", "babbage"); got.Status != 0 || got.Out != "" || !strings.Contains(got.Err, "No contact has these words.") {
		t.Errorf("nobody found: %+v", got)
	}
	c.want("Name\tAda Lovelace\nOrganisation\tEngines\nTitle\tAnalyst\nEmail\tada@example.org (work), ada@engine.example (work)\nPhone\t+45 12 34\nLink\t\nAddress\t\nBirthday\t1990-03-31\nNote\tLikes numbers\n", "show", "ada lovelace")
	c.want("2026-03-31\tAda Lovelace\tbirthday\t36\n2027-03-03\tSam\tbirthday\t\n", "birthdays")
	c.want(contactstest.Name+"\tlocal\t\tup-to-date\t\n", "books")
	c.want("", "sync")
	if got := c.run("show", "sam@two.example"); got.Status != 0 || !strings.Contains(got.Out, "sam@two.example") {
		t.Errorf("by an address: %+v", got)
	}
	c.fails(`2 contacts are called "Sam"`, "show", "Sam")
	c.fails(`no contact is called "Babbage"`, "show", "Babbage")
	c.fails(`no contact is called "Ada"`, "show", "Ada")
}

func TestAContactIsAddedDeletedAndBroughtBack(t *testing.T) {
	c := open(t)
	c.want("Name\tBea Smith\nOrganisation\t\nTitle\t\nEmail\tbea@example.org, b@example.org\nPhone\t123\nLink\t\nAddress\t\nBirthday\t--02-29\nNote\t\nto undo:\tlysctl contact undo 3\n",
		"create", "Bea Smith", "--email", "bea@example.org", "--email", "b@example.org", "--phone", "123", "--birthday", "--02-29")
	c.fails("is not a day such as", "create", "Carl", "--birthday", "soon")
	c.fails(`no address book is called "Work"`, "create", "Carl", "--book", "Work")
	c.fails("", "delete", "Sam", "--yes")
	gone := c.run("delete", "Bea Smith", "--yes")
	_, token, ok := strings.Cut(strings.TrimSpace(gone.Out), "lysctl contact undo ")
	if gone.Status != 0 || !ok {
		t.Fatalf("delete: %+v", gone)
	}
	c.want(adaRow+sams, "list")
	c.want("to undo:\tlysctl contact undo 5\n", "undo", token)
	if got := c.run("show", "Bea Smith"); got.Status != 0 {
		t.Errorf("brought back: %+v", got)
	}
	c.fails("nothing to undo", "undo", token)
	c.want("to undo:\tlysctl contact undo 6\n", "undo", "5")
	c.want(adaRow+sams, "list")
}

func TestAContactIsEdited(t *testing.T) {
	c := open(t)
	record := func(name, organization, emails, phone, birthday, note, undo string) string {
		return "Name\t" + name + "\nOrganisation\t" + organization + "\nTitle\tAnalyst\nEmail\t" + emails + "\nPhone\t" + phone + "\nLink\t\nAddress\t\nBirthday\t" + birthday + "\nNote\t" + note + "\n" + undo
	}
	undo := func(change string) string { return "to undo:\tlysctl contact undo " + change + "\n" }
	const emails, likes = "ada@example.org (work), ada@engine.example (work)", "Likes numbers"
	c.want(record("Ada Lovelace", "Noma", emails, "+45 12 34", "--04-01", likes, undo("3")), "edit", "Ada Lovelace", "--organization", "Noma", "--birthday", "--04-01")
	c.want(record("Ada King", "Noma", "ada@engine.example (work), ada@king.example", "+45 12 34", "--04-01", likes, undo("4")),
		"edit", "ada@example.org", "--name", "Ada King", "--email", "ada@engine.example", "--email", "ada@king.example")
	c.want(record("Ada King", "Noma", "ada@engine.example (work), ada@king.example", "", "", likes, undo("5")), "edit", "Ada King", "--clear", "phone", "--clear", "birthday")
	c.want(record("Ada King", "Noma", "ada@engine.example (work), ada@king.example", "", "", likes, ""), "edit", "Ada King", "--organization", "Noma", "--book", contactstest.Name)
	c.want(undo("6"), "undo", "5")
	if got := c.run("show", "Ada King"); !strings.Contains(got.Out, "Birthday\t--04-01\n") {
		t.Errorf("taken back: %+v", got)
	}
	for with, args := range map[string][]string{
		"there is nothing to change":                           {"Ada King"},
		"note is both given and to be cleared":                 {"Ada King", "--note", "x", "--clear", "note"},
		"note is given as nothing: clear it with --clear note": {"Ada King", "--note", ""},
		"email is given as nothing":                            {"Ada King", "--email", ""},
		`"title" is not one of`:                                {"Ada King", "--clear", "title"},
		"is not a day such as":                                 {"Ada King", "--birthday", "soon"},
	} {
		if got := c.run(append([]string{"edit"}, args...)...); got.Status != int(op.Misused) || !strings.Contains(got.Err, with) {
			t.Errorf("%q: got %+v, want it misused with %q", args, got, with)
		}
	}
	c.fails(`no contact is called "Babbage"`, "edit", "Babbage", "--note", "x")
	c.fails(`2 contacts are called "Sam"`, "edit", "Sam", "--note", "x")
	c.fails(`no address book is called "Work"`, "edit", "Ada King", "--note", "x", "--book", "Work")
	if got := c.run("show", "Ada King"); !strings.Contains(got.Out, "Note\t"+likes+"\n") {
		t.Errorf("a refused edit changed something: %+v", got)
	}
}

func TestAContactOfSeveralCardsIsEditedWhereTheySayIt(t *testing.T) {
	field := func(values ...string) []contactsapi.Field {
		out := make([]contactsapi.Field, len(values))
		for i, v := range values {
			out[i] = contactsapi.Field{Value: v, Purpose: contactsapi.Purpose{Types: []string{"home"}}}
		}
		return out
	}
	text := func(s string) *string { return &s }
	cards := []contactsapi.Contact{{FullName: "Ada", Emails: field("a", "b"), Note: "one"}, {FullName: "Ada L", Emails: field("b", "c")}}
	got := said{Name: text("Ada K"), Emails: []string{"new", "B", "c"}, Organization: text("Noma"), Note: text("two")}.of(cards, 1)
	purpose := contactsapi.Purpose{Types: []string{"home"}}
	want := []contactsapi.Contact{
		{FullName: "Ada K", Emails: []contactsapi.Field{{Value: "B", Purpose: purpose}}, Note: "two"},
		{FullName: "Ada K", Emails: []contactsapi.Field{{Value: "new"}, {Value: "B", Purpose: purpose}, {Value: "c", Purpose: purpose}}, Organization: "Noma"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
	if cards[0].Emails[0].Value != "a" || cards[0].FullName != "Ada" {
		t.Errorf("the cards that were read are changed: %+v", cards)
	}
}

func TestAContactGoesToAnotherAddressBook(t *testing.T) {
	c := open(t)
	folder := t.TempDir()
	if _, err := c.service.AddBook(t.Context(), contactsapi.NewBook{Kind: contactsapi.Folder, Name: "Folder", Place: folder}); err != nil {
		t.Fatal(err)
	}
	got := c.run("edit", "Ada Lovelace", "--note", "moved", "--book", "Folder")
	_, undo, ok := strings.Cut(strings.TrimSpace(got.Out), "to undo:\t")
	if got.Status != 0 || !ok || !strings.Contains(got.Out, "Note\tmoved\n") {
		t.Fatalf("edit: %+v", got)
	}
	waittest.Until(t, func() bool {
		files, err := filepath.Glob(filepath.Join(folder, "*.vcf"))
		return err == nil && len(files) == 1
	}, "the card in the folder")
	for command := range strings.SplitSeq(undo, " && ") {
		if back := c.run(strings.Fields(command)[2:]...); back.Status != 0 {
			t.Fatalf("%s: %+v", command, back)
		}
	}
	if got := c.run("show", "Ada Lovelace"); !strings.Contains(got.Out, "Note\tLikes numbers\n") {
		t.Errorf("taken back: %+v", got)
	}
}

func TestContactsGoToAFileAndComeFromOne(t *testing.T) {
	c := open(t)
	file := filepath.Join(t.TempDir(), "all.vcf")
	c.want(file+"\t3 contacts written\n", "export", file)
	written, err := os.ReadFile(file)
	if err != nil || strings.Count(string(written), "BEGIN:VCARD") != 3 {
		t.Fatalf("%v: %s", err, written)
	}
	c.want(file+"\t1 contact written\n", "export", file, "Ada Lovelace")
	if err := os.WriteFile(file, []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Carl\r\nEND:VCARD\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.run("import", file); got.Status != 0 || !strings.HasPrefix(got.Out, "\t1 contact added") && !strings.HasPrefix(got.Out, "1 contact added") {
		t.Errorf("import: %+v", got)
	}
	c.fails("no such file", "import", file+"x")
	if err := os.WriteFile(file, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.fails("no contact in it", "import", file)
}

func TestContactsPastTheLimitsAreNotThere(t *testing.T) {
	dbustest.Session(t)
	connection := dbustest.SessionConn(t)
	s := contactstest.Serve(t, connection, now())
	folder := t.TempDir()
	card := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:x\r\nFN:Hidden\r\nBDAY:1990-01-01\r\nEND:VCARD\r\n"
	if err := os.WriteFile(filepath.Join(folder, "x.vcf"), []byte(card), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddBook(t.Context(), contactsapi.NewBook{Kind: contactsapi.Folder, Name: "Folder", Place: folder}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddContact(t.Context(), "", contactsapi.Contact{FullName: "Shown"}); err != nil {
		t.Fatal(err)
	}
	client := contactsapi.NewClient(connection)
	waittest.Until(t, func() bool {
		found, err := client.Search(t.Context(), "Hidden", 1)
		return err == nil && len(found) == 1
	}, "the folder to be read")
	for _, c := range []opstest.Case{
		{Verb: "birthdays", Want: `[]`},
		{Verb: "show", Args: `{"contact":"Hidden"}`, Fails: `the fake service: no contact is called "Hidden"`},
		{Verb: "delete", Args: `{"contact":"Hidden"}`, Fails: `the fake service: no contact is called "Hidden"`},
		{Verb: "edit", Args: `{"contact":"Hidden","note":"x"}`, Fails: `the fake service: no contact is called "Hidden"`},
		{Verb: "edit", Args: `{"contact":"Shown","book":"Folder"}`, Fails: `the fake service: no address book is called "Folder"`},
		{Verb: "create", Args: `{"name":"a","book":"Folder"}`, Fails: `the fake service: no address book is called "Folder"`},
	} {
		c.Denied = opstest.Denied{op.Path: {folder}}
		c.Run(t, noun(clitest.Service[people](client), now))
	}
	if all, err := client.Search(t.Context(), "Hidden", 5); err != nil || len(all) != 1 {
		t.Errorf("the one past the limits: %+v, %v", all, err)
	}
}

func TestTheContactsAreFollowed(t *testing.T) {
	dbustest.Session(t)
	s := contactstest.Serve(t, dbustest.SessionConn(t), now())
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	p, err := onContacts1(connections).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var told []int
	for all, err := range follow(t.Context(), p) {
		if err != nil {
			t.Fatal(err)
		}
		if told = append(told, len(all)); len(told) == 2 {
			break
		}
		if _, err := s.AddContact(t.Context(), "", contactsapi.Contact{FullName: "Ada"}); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(told, []int{0, 1}) {
		t.Errorf("followed %v contacts", told)
	}
}
