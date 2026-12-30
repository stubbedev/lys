package contact

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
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
	t    *testing.T
	noun op.Noun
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
	return terminal{t, noun(onContacts1(connections), now)}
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
