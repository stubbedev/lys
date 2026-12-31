package client

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactstest"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

// now is a Tuesday.
var now = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

// served is a service of contacts as the bus has it, which refuses what it is
// told to.
type served struct {
	*service.Service
	t     *testing.T
	store *store.Store
	// refused fails every change, and unread every list.
	refused, unread error
	// before runs once before the next change of a contact, as if another were
	// quicker.
	before func()
	synced int
}

func (s *served) AllPeople(ctx context.Context, f contactsapi.Filter) ([]contactsapi.Summary, error) {
	var out []contactsapi.Summary
	for at := (contactsapi.Cursor{}); ; {
		page, err := s.People(ctx, f, at, contactsapi.MaxPeople)
		if err := errors.Join(err, s.unread); err != nil {
			return nil, err
		}
		out = append(out, page.People...)
		if at = page.Next; at == (contactsapi.Cursor{}) {
			return out, nil
		}
	}
}

func (s *served) Find(ctx context.Context, words string, limit uint32) (contactsapi.Found, error) {
	if s.unread != nil {
		return contactsapi.Found{}, s.unread
	}
	return s.Service.Find(ctx, words, int(limit))
}

func (s *served) Person(ctx context.Context, id contactsapi.CardID) (contactsapi.Person, error) {
	all, err := s.Persons(ctx, []contactsapi.CardID{id})
	if err != nil {
		return contactsapi.Person{}, err
	}
	if len(all) == 0 {
		return contactsapi.Person{}, contactsapi.ErrNoSuchPerson
	}
	return all[0], nil
}

func (s *served) Picture(ctx context.Context, id contactsapi.CardID, side uint32) ([]byte, error) {
	return s.Service.Picture(ctx, id, int(side))
}

func (s *served) Duplicates(ctx context.Context, limit uint32) ([]contactsapi.Pair, error) {
	return s.Service.Duplicates(ctx, int(limit))
}

func (s *served) Read(_ context.Context, file []byte) ([]contactsapi.Contact, error) {
	return s.Service.Read(file)
}

func (s *served) Sync(ctx context.Context) error {
	s.synced++
	return s.Service.Sync(ctx)
}

func (s *served) DeletePeople(ctx context.Context, ids []contactsapi.CardID) (contactsapi.Token, error) {
	if s.refused != nil {
		return "", s.refused
	}
	return s.Service.DeletePeople(ctx, ids)
}

func (s *served) ChangeContact(ctx context.Context, id contactsapi.CardID, from, to contactsapi.Contact) (contactsapi.Changed, error) {
	if s.refused != nil {
		return contactsapi.Changed{}, s.refused
	}
	if quicker := s.before; quicker != nil {
		s.before = nil
		quicker()
	}
	return s.Service.ChangeContact(ctx, id, from, to)
}

// book is a book of the service, by its name.
func (s *served) book(name string) contactsapi.BookID {
	s.t.Helper()
	books, err := s.Books(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}
	at := slices.IndexFunc(books, func(b contactsapi.Book) bool { return b.Name == name })
	if at < 0 {
		s.t.Fatalf("there is no book %q", name)
	}
	return books[at].ID
}

// holds adds cards to a book.
// holds puts cards in a book, in one change.
func (s *served) holds(book string, cards ...string) {
	s.t.Helper()
	if _, err := s.Import(s.t.Context(), s.book(book), []byte(strings.Join(cards, ""))); err != nil {
		s.t.Fatal(err)
	}
}

func (s *served) adds(book string) {
	s.t.Helper()
	if _, err := s.AddBook(s.t.Context(), contactsapi.NewBook{Kind: contactsapi.Local, Name: book}); err != nil {
		s.t.Fatal(err)
	}
}

// who is the person of a name.
func (s *served) who(name string) contactsapi.Person {
	s.t.Helper()
	all, err := s.AllPeople(s.t.Context(), contactsapi.Filter{})
	if err != nil {
		s.t.Fatal(err)
	}
	at := slices.IndexFunc(all, func(p contactsapi.Summary) bool { return p.Name == name })
	if at < 0 {
		s.t.Fatalf("there is nobody called %q in %v", name, all)
	}
	p, err := s.Person(s.t.Context(), all[at].ID)
	if err != nil {
		s.t.Fatal(err)
	}
	return p
}

// elsewhere changes the first card of a person as another program would.
func (s *served) elsewhere(name string, change func(*contactsapi.Contact)) {
	s.t.Helper()
	p := s.who(name)
	to := p.Cards[0].Contact
	change(&to)
	if _, err := s.Service.ChangeContact(s.t.Context(), p.Cards[0].ID, p.Cards[0].Contact, to); err != nil {
		s.t.Fatal(err)
	}
}

// others are the other programs, which write down what they are asked to do.
type others struct {
	mail   []mailapi.Summary
	bodies map[int64]mailapi.Body
	events []calendarapi.Occurrence
	notes  []notesapi.Entry
	// absent is why none of them answers, nil where they do.
	absent error

	// mu guards what they were asked, which is several things at once.
	mu       sync.Mutex
	composed []mailapi.NewMessage
	invited  []calendarapi.Draft
	opened   []any
}

func (o *others) From(_ context.Context, addr string, f mailapi.Filter, _ mailapi.Cursor, limit uint32) ([]mailapi.Summary, error) {
	var out []mailapi.Summary
	for _, m := range o.mail {
		if m.FromAddr == addr && (m.Attachments || !f.Attachments) && len(out) < int(limit) {
			out = append(out, m)
		}
	}
	return out, o.absent
}

func (o *others) Body(_ context.Context, id int64) (mailapi.Body, error) {
	return o.bodies[id], o.absent
}

type mailWindow struct{ *others }

func (o mailWindow) Compose(_ context.Context, m mailapi.NewMessage, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.composed = append(o.composed, m)
	return o.absent
}

func (o mailWindow) Open(_ context.Context, id int64, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, id)
	return o.absent
}

type events struct{ *others }

func (o events) Search(context.Context, string, uint32) ([]calendarapi.Occurrence, error) {
	return o.events, o.absent
}

func (o events) NewEvent(_ context.Context, d calendarapi.Draft, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.invited = append(o.invited, d)
	return o.absent
}

func (o events) OpenEvent(_ context.Context, k calendarapi.Key, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, k)
	return o.absent
}

type notes struct{ *others }

func (o notes) Search(context.Context, string, uint32) ([]notesapi.Entry, error) {
	return o.notes, o.absent
}

func (o notes) Open(_ context.Context, id notesapi.ID, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened = append(o.opened, id)
	return o.absent
}

func (o *others) around() Around {
	return Around{Mail: o, MailWindow: mailWindow{o}, Events: events{o}, EventWindow: events{o}, Notes: notes{o}, NoteWindow: notes{o}}
}

// disk has files by their paths.
type disk map[string][]byte

func (d disk) Read(path string) ([]byte, error) {
	data, ok := d[path]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return data, nil
}

func (d disk) Write(path string, data []byte) error {
	d[path] = data
	return nil
}

func (d disk) Share(name string, data []byte) (string, error) {
	return "/run/" + name, d.Write("/run/"+name, data)
}

// harness is the client in a window over a real service.
type harness struct {
	*windowtest.Host
	t        *testing.T
	c        *Client
	contacts *served
	around   *others
	disk     disk
	surface  *windowtest.Surface
	size     widget.Size
	logged   *logtest.Log
	// chosen is what the dialogs for files are answered with, and copied what
	// went to the clipboard.
	chosen string
	// asking leaves a dialog for files open until answer closes it.
	asking   bool
	settings []settingspage.Setting
	answer   func()
	copied   transfer.Content
	// router has the keyboard where a test follows it, as a window's does.
	router *widget.Router
}

func (hs *harness) OpenSetting(s settingspage.Setting) {
	hs.Needs("OpenSetting")
	hs.settings = append(hs.settings, s)
}

// follows has a router follow the keyboard, also when what has it is taken away.
func (hs *harness) follows() {
	hs.t.Helper()
	hs.router = &widget.Router{Root: hs.c.Root()}
	hs.Invoke(func() { widget.SetRemovedHook(hs.router.Forget) })
	hs.Settle()
}

// Focus puts the keyboard on w.
func (hs *harness) Focus(w widget.Widget) error {
	if hs.router != nil {
		if err := hs.router.SetFocus(w); err != nil {
			return err
		}
	}
	return hs.Host.Focus(w)
}

func (hs *harness) ChooseFolder(_ string, chose func(string)) {
	hs.Needs("ChooseFolder")
	chose(hs.chosen)
}

func (hs *harness) ChooseFiles(_ string, chose func([]string)) {
	hs.Needs("ChooseFiles")
	if hs.asking {
		hs.answer = func() { chose([]string{hs.chosen}) }
		return
	}
	chose([]string{hs.chosen})
}

func (hs *harness) SaveFile(_, name string, chose func(string)) {
	hs.Needs("SaveFile")
	hs.chosen = "/home/" + name
	chose(hs.chosen)
}

func (hs *harness) Copy(content transfer.Content) error {
	hs.Needs("Copy")
	hs.copied = content
	return nil
}

// signals has the client follow the contacts as the service's signals do, from
// the moment there is one: the service signals from a goroutine of its own.
type signals struct{ changed atomic.Pointer[func()] }

func (s *signals) follow() {
	if changed := s.changed.Load(); changed != nil {
		(*changed)()
	}
}

func (s *signals) People([]contactsapi.BookID) { s.follow() }
func (s *signals) Books([]contactsapi.Book)    { s.follow() }

type setup struct {
	style func(*config.StylingConfig)
	// faces are what text is drawn in, those of treetest for none.
	faces  widget.VariantFunc
	memory Remembered
	around *others
}

func newHarness(t *testing.T, fill func(*served), s setup) *harness {
	t.Helper()
	conf := config.Defaults()
	conf.Animations.Enabled = false
	if s.style != nil {
		s.style(&conf.Styling)
	}
	if s.faces == nil {
		s.faces = treetest.Variants(t)
	}
	theme := apptheme.New(conf)
	if s.around == nil {
		s.around = &others{}
	}
	hs := &harness{t: t, logged: &logtest.Log{}, around: s.around, disk: disk{}}
	follows := &signals{}
	held, under := contactstest.Stored(t, now, follows)
	hs.contacts = &served{Service: held, t: t, store: under}
	fill(hs.contacts)
	hs.Host = windowtest.New(t, theme.Sheet, func() { hs.c.Close() })
	memory := remember.In[Remembered](t.TempDir())
	if err := memory.Keep(s.memory); err != nil {
		t.Fatal(err)
	}
	hs.Run(func() {
		hs.c = New(Config{
			Font: s.faces(false, false), Scale: float64(conf.Styling.Scale),
			Host: hs, Service: hs.contacts, Around: hs.around.around(), Files: hs.disk, Sheet: theme.Sheet, KeySym: treetest.KeySym,
			Clock: shelllocale.ClockNames(), Zone: time.UTC, Now: func() time.Time { return now },
			Log: log.New(hs.logged, "", 0), Memory: memory,
		})
	})
	hs.surface = hs.Surface(hs.c.Root())
	hs.lay(hs.c.cfg.Px(windowWidth), hs.c.cfg.Px(windowHeight))
	hs.Open()
	hs.Use()
	changed := func() { hs.Invoke(hs.c.Changed) }
	follows.changed.Store(&changed)
	hs.Do(hs.c.Start)
	return hs
}

// lay lays the window out at a size.
func (hs *harness) lay(w, h int) {
	hs.t.Helper()
	hs.size = widget.Size{W: w, H: h}
	hs.Do(func() { widget.ArrangeOwn(hs.c.Root(), render.Rect{W: w, H: h}) })
}

// key presses sym with the keyboard where the client put it.
func (hs *harness) key(sym xkb.Keysym, mods app.Mods) {
	hs.t.Helper()
	hs.lay(hs.size.W, hs.size.H)
	at := hs.Focused
	hs.Run(func() {
		if at != nil && !widget.DescendsFrom(at, hs.c.Root()) {
			at = nil
		}
	})
	hs.Key(hs.c.Root(), at, hs.c.OnKey(), sym, mods)
}

// plain is text without the marks that keep what is put into a message apart from
// it.
func plain(text string) string { return strings.NewReplacer("\u2068", "", "\u2069", "").Replace(text) }

// press clicks a button by its name.
func (hs *harness) press(root widget.Widget, name string) {
	hs.t.Helper()
	var b *widget.Button
	hs.Run(func() {
		for _, one := range treetest.All[*widget.Button](root) {
			if b == nil && plain(widget.Describe(one).Name) == name {
				b = one
			}
		}
	})
	if b == nil {
		hs.t.Fatalf("there is no button %q", name)
	}
	hs.Do(b.OnClick)
}

// opens shows the person of a name.
func (hs *harness) opens(name string) {
	hs.t.Helper()
	id := hs.contacts.who(name).ID
	hs.Do(func() { hs.c.Open(id) })
}

// shown is a field of the card by its kind, the first of several, nil for none.
func (hs *harness) shown(k *kind) *field {
	if d := hs.c.page.card(); d != nil {
		if at := slices.IndexFunc(d.fields, func(f *field) bool { return f.kind == k }); at >= 0 {
			return d.fields[at]
		}
	}
	return nil
}

// field is a field that has to be shown.
func (hs *harness) field(k *kind) (f *field) {
	hs.t.Helper()
	hs.Run(func() { f = hs.shown(k) })
	if f == nil {
		hs.t.Fatalf("no field of %s is shown", k.name)
	}
	return f
}

// types begins to edit a field and puts text in the first of its parts.
func (hs *harness) types(k *kind, text string) *field {
	hs.t.Helper()
	f := hs.field(k)
	hs.Do(f.edit)
	hs.Do(func() { f.in.first.(*widget.Entry).SetText(text) })
	return f
}

// reads is everything the page says.
func (hs *harness) reads() (out []string) {
	hs.Run(func() {
		for _, text := range treetest.Labels(hs.c.page.body) {
			out = append(out, plain(text))
		}
	})
	return out
}

func (hs *harness) says(want string) {
	hs.t.Helper()
	if got := hs.reads(); !slices.Contains(got, want) {
		hs.t.Errorf("the page says %q and not %q", got, want)
	}
}

// listed are the titles in the list.
func (hs *harness) listed() (out []string) {
	hs.Run(func() {
		for _, e := range hs.c.list.rows.All() {
			out = append(out, e.title)
		}
	})
	return out
}

func (hs *harness) lists(want ...string) {
	hs.t.Helper()
	if got := hs.listed(); !slices.Equal(got, want) {
		hs.t.Errorf("the list has %q, want %q", got, want)
	}
}

// searches types text in the search and has the time go by that it rests.
func (hs *harness) searches(text string) {
	hs.t.Helper()
	hs.Do(func() {
		s := hs.c.list.search
		s.SetText(text)
		s.OnSearchChanged(text)
	})
}

func (hs *harness) said(want string) {
	hs.t.Helper()
	if got := plain(hs.Said().Text); got != want {
		hs.t.Errorf("the window said %q, want %q", got, want)
	}
}

// undoes takes back what the last toast told of.
func (hs *harness) undoes() {
	hs.t.Helper()
	do := hs.Said().Do
	if do == nil {
		hs.t.Fatal("nothing can be undone")
	}
	hs.Do(do)
}

// photo is a picture of w by h of one colour over another.
func photo(t *testing.T, w, h int, over, under color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(over), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(w/5, 2*h/3, 4*w/5, h), image.NewUniform(under), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(w/3, h/5, 2*w/3, 3*h/5), image.NewUniform(under), image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// lines are the lines of a card.
func lines(all ...string) string {
	var b bytes.Buffer
	for _, l := range slices.Concat([]string{"BEGIN:VCARD", "VERSION:3.0"}, all, []string{"END:VCARD"}) {
		b.WriteString(l + "\r\n")
	}
	return b.String()
}

// few are three people, of whom one is in two books.
func few(s *served) {
	s.adds("Work")
	s.holds(contactstest.Name,
		lines("UID:ana", "FN:Ana Silva", "N:Silva;Ana;;;", "EMAIL;TYPE=HOME:ana@example.org", "TEL;TYPE=CELL:+351 912 345 678", "X-SHOE-SIZE:38", "NOTE:Met in Porto"),
		lines("UID:ben", "FN:Ben Okafor", "N:Okafor;Ben;;;", "EMAIL:ben@example.org"),
		lines("UID:cleo", "FN:Cleo Marsh", "N:Marsh;Cleo;;;", "TEL:+44 20 7946 0958"))
	s.holds("Work", lines("UID:ana-work", "FN:Ana Silva", "N:Silva;Ana;;;", "EMAIL;TYPE=WORK:ana@work.example", "EMAIL:ana@example.org", "ORG:Harbour Office", "TITLE:Pilot"))
}
