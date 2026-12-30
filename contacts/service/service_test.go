package service_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
)

// world is a service and what it talks to, in a bubble of synctest.
type world struct {
	path string
	t    *testing.T
	*service.Service
	store *store.Store
	cfg   service.Config

	mu      sync.Mutex
	people  int
	books   int
	fetched int
	// stands is how an account was last told to stand.
	stands string
}

func (w *world) People([]contactsapi.BookID) { w.count(&w.people) }
func (w *world) Books([]contactsapi.Book)    { w.count(&w.books) }

func (w *world) count(n *int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	*n++
}

// signals are the world's as the service tells them.
type signals struct{ w *world }

func (s signals) People(ids []contactsapi.BookID) { s.w.People(ids) }
func (s signals) Books(all []contactsapi.Book)    { s.w.Books(all) }

func bubble(t *testing.T, do func(*testing.T, *world)) {
	t.Helper()
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		w := &world{t: t}
		w.cfg = service.Config{
			Signals: signals{w}, Now: time.Now, After: time.After, NewID: itemsynctest.Counter("id"), NeedsSignIn: func(error) bool { return false },
			Stands: func(account string, at keeper.Standing) { w.stands = account + " " + string(at.State) },
			Decode: contactstest.Decode, LocalName: contactstest.Name, Log: func(err error) { t.Log(err) },
			Fetch: func(context.Context, string) ([]byte, error) {
				w.count(&w.fetched)
				return picture(t, 80, 40), nil
			},
		}
		w.path = filepath.Join(dir, "contacts.db")
		w.open()
		defer w.shut()
		do(t, w)
	})
}

func (w *world) open() {
	w.t.Helper()
	db, err := store.Open(w.t.Context(), w.path)
	if err != nil {
		w.t.Fatal(err)
	}
	w.store, w.cfg.Store = db, db
	if w.Service, err = service.New(w.t.Context(), w.cfg); err != nil {
		w.t.Fatal(errors.Join(err, db.Close()))
	}
	synctest.Wait()
}

func (w *world) shut() {
	w.t.Helper()
	if err := errors.Join(w.Close(), w.store.Close()); err != nil {
		w.t.Error(err)
	}
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		return v
	}
}

func refused[T any](t *testing.T, want error) func(T, error) {
	return func(_ T, err error) {
		t.Helper()
		if !errors.Is(err, want) {
			t.Errorf("refused as %v, want %v", err, want)
		}
	}
}

// shows is everyone by name, with how many cards each has.
func (w *world) shows() string {
	w.t.Helper()
	page := must[contactsapi.Page](w.t)(w.Service.People(w.t.Context(), contactsapi.Filter{}, contactsapi.Cursor{}, 100))
	var out []string
	for _, p := range page.People {
		one := must[[]contactsapi.Person](w.t)(w.Persons(w.t.Context(), []contactsapi.CardID{p.ID}))
		out = append(out, fmt.Sprintf("%s:%d", p.Name, len(one[0].Cards)))
	}
	return strings.Join(out, " ")
}

func (w *world) want(when, want string) {
	w.t.Helper()
	if got := w.shows(); got != want {
		w.t.Errorf("%s: %q, want %q", when, got, want)
	}
}

func (w *world) undo(token contactsapi.Token) contactsapi.Token {
	w.t.Helper()
	return must[contactsapi.Token](w.t)(w.Undo(w.t.Context(), token))
}

func (w *world) book(name string) contactsapi.BookID {
	w.t.Helper()
	return must[contactsapi.AddedBook](w.t)(w.AddBook(w.t.Context(), contactsapi.NewBook{Kind: contactsapi.Local, Name: name})).ID
}

func someone(name string, addresses ...string) contactsapi.Contact {
	c := contactsapi.Contact{FullName: name}
	for _, a := range addresses {
		c.Emails = append(c.Emails, contactsapi.Field{Value: a, Purpose: contactsapi.Purpose{Types: []string{"home"}}})
	}
	return c
}

func (w *world) add(to contactsapi.BookID, c contactsapi.Contact) contactsapi.CardID {
	w.t.Helper()
	return must[contactsapi.Changed](w.t)(w.AddContact(w.t.Context(), to, c)).Card
}

func (w *world) export(ids ...contactsapi.CardID) string {
	w.t.Helper()
	return string(must[[]byte](w.t)(w.Export(w.t.Context(), ids)))
}

func picture(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		for y := range height {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 9, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAContactIsAddedChangedAndDeletedAndEachIsUndone(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		w.want("at first", "")
		refused[contactsapi.Changed](t, contactsapi.ErrNoName)(w.AddContact(ctx, "", contactsapi.Contact{Note: "who?"}))
		added := must[contactsapi.Changed](t)(w.AddContact(ctx, "", someone("Ada", "ada@x.test")))
		w.want("added", "Ada:1")

		was := must[[]contactsapi.Person](t)(w.Persons(ctx, []contactsapi.CardID{added.Card}))[0].Cards[0].Contact
		to := was
		to.FullName, to.Birthday = "Ada Lovelace", contactsapi.Date{Year: 1815, Month: 12, Day: 10}
		changed := must[contactsapi.Changed](t)(w.ChangeContact(ctx, added.Card, was, to))
		w.want("changed", "Ada Lovelace:1")
		if days := must[[]contactsapi.Day](t)(w.Days(ctx)); len(days) != 1 || days[0].Name != "Ada Lovelace" {
			t.Errorf("birthdays: %+v", days)
		}
		other := was
		other.FullName = "Countess"
		refused[contactsapi.Changed](t, contactsapi.ErrChanged)(w.ChangeContact(ctx, added.Card, was, other))
		other = was
		other.Note = "mathematician"
		must[contactsapi.Changed](t)(w.ChangeContact(ctx, added.Card, was, other))
		w.want("changed in something else meanwhile", "Ada Lovelace:1")

		again := w.undo(changed.Undo)
		w.want("undone", "Ada:1")
		if !strings.Contains(w.export(), "NOTE:mathematician") {
			t.Error("undoing one change undid another")
		}
		w.undo(again)
		w.want("done again", "Ada Lovelace:1")
		refused[contactsapi.Token](t, contactsapi.ErrNoUndo)(w.Undo(ctx, changed.Undo))

		before := w.export()
		gone := must[contactsapi.Token](t)(w.DeletePeople(ctx, []contactsapi.CardID{added.Card}))
		w.want("deleted", "")
		refused[contactsapi.Token](t, contactsapi.ErrNoSuchPerson)(w.DeleteCard(ctx, added.Card))
		w.undo(gone)
		if after := w.export(added.Card); after != before {
			t.Errorf("what was deleted came back as\n%s\nwas\n%s", after, before)
		}
		bad := was
		bad.Birthday.Month = 13
		refused[contactsapi.Changed](t, dbusx.ErrInvalidArgs)(w.ChangeContact(ctx, added.Card, was, bad))
	})
}

func TestACardKeepsWhatNobodyEdited(t *testing.T) {
	odd := map[string]string{
		"4.0": "BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:odd\r\nitem1.TEL;VALUE=uri;PREF=1;TYPE=\"voice,home\":tel:+1-555;ext=2\r\nFN;ALTID=1;LANGUAGE=en:Odd One\r\nX-Strange;x=\"a:b\":\\n;,\r\nRELATED;TYPE=friend:urn:uuid:6\r\nEND:VCARD\r\n",
		"3.0": "BEGIN:VCARD\nVERSION:3.0\nUID:odd\nN:One;Odd;;;\nFN:Odd One\nitem1.X-ABDATE:2001-01-01\nitem1.X-ABLabel:_$!<Other>!$_\nitem2.EMAIL:a@x\nitem2.X-ABLabel:Boat\nPHOTO;ENCODING=b;TYPE=JPEG:AA\n AA\nEND:VCARD\n",
		"2.1": "BEGIN:VCARD\r\nVERSION:2.1\r\nUID:odd\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:One;Odd=C3=A9\r\nFN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:Odd=C3=A9 One\r\nTEL;CELL:12\r\nX-Q;ENCODING=QUOTED-PRINTABLE:a=\r\nb\r\nEND:VCARD\r\n",
	}
	for version, card := range odd {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "all.vcf")
			beside := "BEGIN:VCARD\nVERSION:3.0\nN:;;;;\nFN:Beside\nEND:VCARD\n"
			if err := os.WriteFile(path, []byte(card+beside), 0o600); err != nil {
				t.Fatal(err)
			}
			s := contactstest.New(t, time.Unix(0, 0), contactstest.Silent{})
			ctx := t.Context()
			if _, err := s.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Folder, Place: dir}); err != nil {
				t.Fatal(err)
			}
			var page contactsapi.Page
			waittest.Until(t, func() bool {
				var err error
				if page, err = s.People(ctx, contactsapi.Filter{}, contactsapi.Cursor{}, 9); err != nil {
					t.Fatal(err)
				}
				return len(page.People) == 2
			}, "the folder to be read")
			id := page.People[1].ID
			who, err := s.Persons(ctx, []contactsapi.CardID{id})
			if err != nil {
				t.Fatal(err)
			}
			was := who[0].Cards[0].Contact
			to := was
			to.Note = "new"
			changed, err := s.ChangeContact(ctx, id, was, to)
			if err != nil {
				t.Fatal(err)
			}
			written := func(with bool) string {
				t.Helper()
				var held string
				waittest.Until(t, func() bool {
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					held = string(data)
					return strings.Contains(held, "NOTE") == with
				}, "the file to be written")
				return held
			}
			lines := func(s string) []string {
				return slices.DeleteFunc(strings.FieldsFunc(s, func(r rune) bool { return r == '\r' || r == '\n' }), func(l string) bool { return strings.HasPrefix(l, "NOTE") })
			}
			if got := written(true); !slices.Equal(lines(got), lines(card+beside)) {
				t.Errorf("after an edit:\n%s\nof\n%s", got, card+beside)
			}
			if _, err := s.Undo(ctx, changed.Undo); err != nil {
				t.Fatal(err)
			}
			if got := written(false); got != card+beside {
				t.Errorf("after undoing it:\n%s\nof\n%s", got, card)
			}
		})
	}
}

func TestPeopleAreJoinedOfferedAndTakenApart(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		work := w.book("Work")
		a := w.add("", someone("Ada Lovelace", "ada@x.test"))
		w.add(work, someone("Ada Lovelace", "ada@x.test"))
		w.want("certainly one", "Ada Lovelace:2")
		c := w.add("", someone("Ada L", "ada@x.test"))
		w.want("perhaps another", "Ada L:1 Ada Lovelace:2")
		pairs := must[[]contactsapi.Pair](t)(w.Duplicates(ctx, 10))
		if len(pairs) != 1 || pairs[0].Why != contactsapi.SameEmail {
			t.Fatalf("offered: %+v", pairs)
		}
		file := w.export()

		apart := must[contactsapi.Token](t)(w.KeepApart(ctx, a, c))
		if pairs := must[[]contactsapi.Pair](t)(w.Duplicates(ctx, 10)); len(pairs) != 0 {
			t.Errorf("still offered: %+v", pairs)
		}
		joined := must[contactsapi.Token](t)(w.Join(ctx, []contactsapi.CardID{c, a}))
		w.want("joined after all", "Ada Lovelace:3")
		if w.export() != file {
			t.Error("joining wrote to the cards")
		}
		refused[contactsapi.Token](t, dbusx.ErrInvalidArgs)(w.Join(ctx, []contactsapi.CardID{c, a}))
		refused[contactsapi.Token](t, dbusx.ErrInvalidArgs)(w.KeepApart(ctx, c, a))
		w.undo(joined)
		w.want("not joined", "Ada L:1 Ada Lovelace:2")
		w.undo(apart)
		if pairs := must[[]contactsapi.Pair](t)(w.Duplicates(ctx, 10)); len(pairs) != 1 {
			t.Errorf("offered again: %+v", pairs)
		}

		parted := must[contactsapi.Token](t)(w.Part(ctx, a))
		w.want("parted", "Ada L:1 Ada Lovelace:1 Ada Lovelace:1")
		refused[contactsapi.Token](t, dbusx.ErrInvalidArgs)(w.Part(ctx, a))
		w.undo(parted)
		w.want("one again", "Ada L:1 Ada Lovelace:2")
	})
}

func TestACardMovesWithWhomItWasJoined(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		work, third := w.book("Work"), w.book("Third")
		a, b := w.add("", someone("Ada")), w.add("", someone("Countess"))
		must[contactsapi.Token](t)(w.Join(ctx, []contactsapi.CardID{a, b}))
		w.want("joined", "Ada:2")
		moved := must[contactsapi.Changed](t)(w.MoveCard(ctx, b, work))
		w.want("moved", "Ada:2")
		in := must[contactsapi.Page](t)(w.Service.People(ctx, contactsapi.Filter{Book: work}, contactsapi.Cursor{}, 5))
		if len(in.People) != 1 || moved.Card == b {
			t.Errorf("in the other address book: %+v as %s", in.People, moved.Card)
		}
		refused[contactsapi.Changed](t, dbusx.ErrInvalidArgs)(w.MoveCard(ctx, moved.Card, work))
		refused[contactsapi.Changed](t, contactsapi.ErrNoSuchBook)(w.MoveCard(ctx, moved.Card, "none"))
		again := w.undo(moved.Undo)
		w.want("back", "Ada:2")
		if in := must[contactsapi.Page](t)(w.Service.People(ctx, contactsapi.Filter{Book: work}, contactsapi.Cursor{}, 5)); len(in.People) != 0 {
			t.Errorf("it is still in the other: %+v", in.People)
		}
		w.undo(again)
		w.want("moved again", "Ada:2")
		must[contactsapi.Changed](t)(w.MoveCard(ctx, moved.Card, third))
		w.want("and on", "Ada:2")
	})
}

func TestGroupsAreMadeFilledRenamedAndDeleted(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		work := w.book("Work")
		a, b, c := w.add("", someone("Ada", "a@x")), w.add("", someone("Bo", "b@x")), w.add(work, someone("Carl"))
		groups := func() string {
			var out []string
			for _, g := range must[[]contactsapi.Group](t)(w.Groups(ctx)) {
				page := must[contactsapi.Page](t)(w.Service.People(ctx, contactsapi.Filter{Group: g.ID}, contactsapi.Cursor{}, 9))
				names := make([]string, len(page.People))
				for i, p := range page.People {
					names[i] = p.Name
				}
				out = append(out, g.Name+"="+strings.Join(names, ","))
			}
			return strings.Join(out, " ")
		}
		want := func(when, want string) {
			t.Helper()
			if got := groups(); got != want {
				t.Errorf("%s: %q, want %q", when, got, want)
			}
		}
		g := must[contactsapi.AddedGroup](t)(w.AddGroup(ctx, "", " My  friends ", []contactsapi.CardID{a, c}))
		want("made", "My friends=Ada")
		w.want("a group is nobody", "Ada:1 Bo:1 Carl:1")
		must[contactsapi.Token](t)(w.SetMembers(ctx, g.ID, []contactsapi.CardID{b}, nil))
		changed := must[contactsapi.Token](t)(w.SetMembers(ctx, g.ID, []contactsapi.CardID{b}, []contactsapi.CardID{a}))
		want("one in, one out", "My friends=Bo")
		refused[contactsapi.Token](t, dbusx.ErrInvalidArgs)(w.SetMembers(ctx, g.ID, []contactsapi.CardID{c}, nil))
		w.undo(changed)
		want("undone", "My friends=Ada,Bo")
		if in := must[[]contactsapi.Membership](t)(w.Memberships(ctx, []contactsapi.CardID{a, b, c})); len(in) != 1 || in[0] != (contactsapi.Membership{Group: g.ID, People: 2}) {
			t.Errorf("they are in %+v", in)
		}
		if in := must[[]contactsapi.Membership](t)(w.Memberships(ctx, []contactsapi.CardID{c})); len(in) != 0 {
			t.Errorf("who is in none is in %+v", in)
		}
		if to := must[[]contactsapi.Recipient](t)(w.Recipients(ctx, "frie", 5)); len(to) != 1 || len(to[0].To) != 2 || to[0].Group != g.ID {
			t.Errorf("to write to: %+v", to)
		}
		if named := must[contactsapi.AddedGroup](t)(w.RenameGroup(ctx, g.ID, "Pals")); named.ID != g.ID {
			t.Errorf("renamed, it is %q", named.ID)
		}
		want("renamed", "Pals=Ada,Bo")
		gone := must[contactsapi.Token](t)(w.DeleteGroup(ctx, g.ID))
		want("deleted", "")
		w.want("with nobody in it", "Ada:1 Bo:1 Carl:1")
		w.undo(gone)
		want("back", "Pals=Ada,Bo")
		refused[contactsapi.AddedGroup](t, dbusx.ErrInvalidArgs)(w.AddGroup(ctx, "", "  ", nil))
		refused[contactsapi.Token](t, contactsapi.ErrNoSuchGroup)(w.DeleteGroup(ctx, "group/none"))

		tagged := someone("Dee")
		tagged.Categories = []string{"Choir", "Chess"}
		w.add("", tagged)
		all := must[[]contactsapi.Group](t)(w.Groups(ctx))
		choir := all[slices.IndexFunc(all, func(g contactsapi.Group) bool { return g.Name == "Choir" })].ID
		must[contactsapi.Token](t)(w.SetMembers(ctx, choir, []contactsapi.CardID{a}, nil))
		named := must[contactsapi.AddedGroup](t)(w.RenameGroup(ctx, choir, "Singers"))
		want("a category is one", "Pals=Ada,Bo Chess=Dee Singers=Ada,Dee")
		must[contactsapi.Token](t)(w.DeleteGroup(ctx, named.ID))
		want("without it", "Pals=Ada,Bo Chess=Dee")
	})
}

func TestAFileComesAndGoes(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		file := []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nN:;;;;\r\nFN:Ada\r\nX-KEPT:yes\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nUID:b\r\nN:;;;;\r\nFN:Bo\r\nEND:VCARD\r\n")
		if read := must[[]contactsapi.Contact](t)(w.Read(file)); len(read) != 2 || read[0].FullName != "Ada" {
			t.Errorf("it has %+v", read)
		}
		first := must[contactsapi.Imported](t)(w.Import(ctx, "", file))
		w.want("imported", "Ada:1 Bo:1")
		again := must[contactsapi.Imported](t)(w.Import(ctx, "", bytes.Replace(file, []byte("FN:Bo"), []byte("FN:Bob"), 1)))
		w.want("imported again", "Ada:1 Bob:1")
		if out := w.export(); again.Contacts != 2 || !strings.Contains(out, "X-KEPT:yes") {
			t.Errorf("exported: %s", out)
		}
		w.undo(again.Undo)
		w.want("undone", "Ada:1 Bo:1")
		w.undo(first.Undo)
		w.want("all undone", "")
		for _, none := range []string{"", "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"} {
			refused[contactsapi.Imported](t, contactsapi.ErrNoContact)(w.Import(ctx, "", []byte(none)))
		}
	})
}

func TestAnAddressBookIsRemovedAndComesBack(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		work := w.book("Work")
		w.add(work, someone("Carl"))
		gone := must[contactsapi.Token](t)(w.RemoveBook(ctx, work))
		w.want("removed", "")
		w.undo(gone)
		w.want("back", "Carl:1")
		must[contactsapi.Token](t)(w.SetUsual(ctx, work))
		w.add("", someone("Dee"))
		if in := must[contactsapi.Page](t)(w.Service.People(ctx, contactsapi.Filter{Book: work}, contactsapi.Cursor{}, 5)); len(in.People) != 2 {
			t.Errorf("the usual one has %+v", in.People)
		}
		named := must[contactsapi.Token](t)(w.RenameBook(ctx, work, "Office"))
		all := must[[]contactsapi.Book](t)(w.Service.Books(ctx))
		if len(all) != 2 || all[1].Name != "Office" || !all[1].Usual || all[0].Name != contactstest.Name {
			t.Errorf("address books: %+v", all)
		}
		w.undo(named)
		must[contactsapi.Token](t)(w.RemoveBook(ctx, all[0].ID))
		refused[contactsapi.Token](t, dbusx.ErrRefused)(w.RemoveBook(ctx, work))
		refused[contactsapi.AddedBook](t, dbusx.ErrInvalidArgs)(w.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Online, Name: "x"}))
		refused[contactsapi.AddedBook](t, dbusx.ErrInvalidArgs)(w.AddBook(ctx, contactsapi.NewBook{Kind: contactsapi.Folder, Place: "/none"}))
	})
}

// server is an account's, whose one address book is a remote.
type server struct {
	remote  itemsync.Remote
	none    bool
	grouped bool

	mu       sync.Mutex
	readOnly bool
	name     string
}

func (s *server) Collections(context.Context) ([]service.Collection, error) {
	if s.none {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return []service.Collection{{Place: "p", Name: s.name, ReadOnly: s.readOnly}}, nil
}

func (s *server) Remote(string) itemsync.Remote { return s.remote }

func (s *server) Rename(_ context.Context, _, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.name = name
	return nil
}

func (s *server) called() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.name
}

// close has the server take no more changes.
func (s *server) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readOnly = true
}

func (s *server) Groups() bool { return s.grouped }

func TestAServerWithoutGroupsGetsNone(t *testing.T) {
	for _, grouped := range []bool{true, false} {
		bubble(t, func(t *testing.T, w *world) {
			ctx := t.Context()
			there := itemsynctest.NewRemote(false)
			if err := w.SetAccounts(ctx, []service.Account{{ID: "acc", Server: &server{remote: there, name: "Cloud", grouped: grouped}}}); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			all := must[[]contactsapi.Book](t)(w.Service.Books(ctx))
			cloud := all[slices.IndexFunc(all, func(b contactsapi.Book) bool { return b.Kind == contactsapi.Online })]
			if grouped {
				must[contactsapi.AddedGroup](t)(w.AddGroup(ctx, cloud.ID, "Pals", nil))
			} else {
				refused[contactsapi.AddedGroup](t, dbusx.ErrRefused)(w.AddGroup(ctx, cloud.ID, "Pals", nil))
			}
			synctest.Wait()
			if got := len(there.Contents()) == 1; got != grouped {
				t.Errorf("with groups %v, the server got one: %v", grouped, got)
			}
		})
	}
}

func TestAnAccountBringsItsAddressBooks(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		there := itemsynctest.NewRemote(false)
		there.Put("a", vcf("UID:a|FN:Ada|PHOTO;VALUE=uri:https://x.test/a.png"))
		on := &server{remote: there, name: "Cloud"}
		if err := w.SetAccounts(ctx, []service.Account{{ID: "acc", Server: on}}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		w.want("synced", "Ada:1")
		if w.stands != "acc up-to-date" {
			t.Errorf("it is told to stand %q", w.stands)
		}
		all := must[[]contactsapi.Book](t)(w.Service.Books(ctx))
		cloud := all[slices.IndexFunc(all, func(b contactsapi.Book) bool { return b.Kind == contactsapi.Online })]
		if cloud.Name != "Cloud" || cloud.Account != "acc" || cloud.Place != "" {
			t.Errorf("it is %+v", cloud)
		}
		w.add(cloud.ID, someone("Bo"))
		if n := len(there.Contents()); n != 2 {
			t.Errorf("the server holds %d", n)
		}
		refused[contactsapi.Token](t, dbusx.ErrRefused)(w.RemoveBook(ctx, cloud.ID))
		must[contactsapi.Token](t)(w.RenameBook(ctx, cloud.ID, "Sky"))
		if name := on.called(); name != "Sky" {
			t.Errorf("the server calls it %s", name)
		}

		id := must[[]contactsapi.Summary](t)(w.Search(ctx, "ada", 1))[0].ID
		for range 2 {
			got := must[[]byte](t)(w.Picture(ctx, id, 20))
			if img, err := png.Decode(bytes.NewReader(got)); err != nil || img.Bounds() != image.Rect(0, 0, 20, 20) {
				t.Errorf("a picture of %v, %v", img, err)
			}
		}
		must[[]byte](t)(w.Picture(ctx, id, 10))
		if w.fetched != 1 {
			t.Errorf("the picture was fetched %d times", w.fetched)
		}

		on.close()
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		refused[contactsapi.Token](t, contactsapi.ErrReadOnly)(w.DeleteCard(ctx, id))
		refused[contactsapi.Changed](t, contactsapi.ErrReadOnly)(w.AddContact(ctx, cloud.ID, someone("Carl")))
		if err := w.SetAccounts(ctx, nil); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		w.want("without the account", "")
	})
}

func vcf(card string) itemsync.Content {
	return itemsync.Content{Type: mediatype.VCard, Data: "BEGIN:VCARD\r\nVERSION:3.0\r\n" + strings.ReplaceAll(card, "|", "\r\n") + "\r\nEND:VCARD\r\n"}
}

func TestAPictureIsSetShownAndTakenAway(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		id := w.add("", someone("Ada"))
		refused[[]byte](t, contactsapi.ErrNoPicture)(w.Picture(ctx, id, 32))
		set := must[contactsapi.Changed](t)(w.SetPicture(ctx, id, picture(t, 900, 300)))
		img, err := contactstest.Decode(must[[]byte](t)(w.Picture(ctx, id, 0)))
		if err != nil || img.Bounds() != image.Rect(0, 0, 512, 170) {
			t.Errorf("as given: %v, %v", img.Bounds(), err)
		}
		first := must[[]contactsapi.Summary](t)(w.Search(ctx, "ada", 1))[0].Picture
		w.undo(set.Undo)
		refused[[]byte](t, contactsapi.ErrNoPicture)(w.Picture(ctx, id, 32))
		if now := must[[]contactsapi.Summary](t)(w.Search(ctx, "ada", 1))[0].Picture; first == "" || now != "" {
			t.Errorf("its picture was %q and is %q", first, now)
		}
		refused[contactsapi.Changed](t, dbusx.ErrInvalidArgs)(w.SetPicture(ctx, id, []byte("no picture")))
		refused[[]byte](t, dbusx.ErrInvalidArgs)(w.Picture(ctx, id, contactsapi.MaxSide+1))

		must[contactsapi.Imported](t)(w.Import(ctx, "", []byte(vcf("FN:Eve|PHOTO;VALUE=uri:https://tracker.test/1.png").Data)))
		eve := must[[]contactsapi.Summary](t)(w.Search(ctx, "eve", 1))[0].ID
		refused[[]byte](t, contactsapi.ErrNoPicture)(w.Picture(ctx, eve, 32))
		if w.fetched != 0 {
			t.Error("a card from a file had its picture fetched")
		}
	})
}

func TestChangesAreToldOnceTheyAreMade(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		people, books := w.people, w.books
		w.add("", someone("Ada"))
		if w.people == people {
			t.Error("a new contact was told to nobody")
		}
		w.book("Work")
		if w.books == books {
			t.Error("a new address book was told to nobody")
		}
		people = w.people
		must[[]contactsapi.Summary](t)(w.Search(t.Context(), "ada", 5))
		if w.people != people {
			t.Error("a search was told")
		}
	})
}

func TestAChangeOfAnEarlierRunIsNotUndone(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		old := must[contactsapi.Changed](t)(w.AddContact(ctx, "", contactsapi.Contact{FullName: "Ada"}))
		w.shut()
		w.cfg.FirstUndo = 1 << 40
		w.open()
		added := must[contactsapi.Changed](t)(w.AddContact(ctx, "", contactsapi.Contact{FullName: "Bo"}))
		refused[contactsapi.Token](t, contactsapi.ErrNoUndo)(w.Undo(ctx, old.Undo))
		w.want("both", "Ada:1 Bo:1")
		w.undo(added.Undo)
		w.want("the last undone", "Ada:1")
	})
}

func TestAnAddressIsForgottenAndComesBack(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		if err := w.Meet(ctx, []contactsapi.Met{{Mailbox: contactsapi.Mailbox{Address: "x@y.test"}, Sent: 1}}); err != nil {
			t.Fatal(err)
		}
		offered := func() int {
			return len(must[[]contactsapi.Recipient](t)(w.Recipients(ctx, "x@", 5)))
		}
		token := must[contactsapi.Token](t)(w.ForgetAddress(ctx, "X@y.test"))
		if n := offered(); n != 0 {
			t.Errorf("%d offered", n)
		}
		w.undo(token)
		if n := offered(); n != 1 {
			t.Errorf("%d offered after undoing it", n)
		}
		refused[contactsapi.Token](t, contactsapi.ErrNoSuchPerson)(w.ForgetAddress(ctx, "z@y.test"))
		if err := w.Meet(ctx, make([]contactsapi.Met, contactsapi.MaxMet+1)); !errors.Is(err, dbusx.ErrInvalidArgs) {
			t.Errorf("too many at once: %v", err)
		}
	})
}
