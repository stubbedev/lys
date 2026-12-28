package contacts

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretstest"
)

const ada = "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada Lovelace\r\nORG:Analytical Engines;Research\r\n" +
	"item1.EMAIL;TYPE=work:ada@example.org\r\nEMAIL:ada@home.example\r\nTEL;TYPE=cell:+44 20\r\n 7946 0000\r\nEND:VCARD\r\n"

func TestAVCardGivesNameOrgAddressesAndPhones(t *testing.T) {
	got, err := ParseVCards([]byte(ada + "BEGIN:VCARD\nN:Hopper;Grace;;;\nTEL;VALUE=uri:tel:+1-555\nEND:VCARD\n" +
		"BEGIN:VCARD\nVERSION:2.1\nFN;ENCODING=QUOTED-PRINTABLE:Ren=C3=A9=\ne\nEMAIL;INTERNET:rene@x\nEND:VCARD\n" +
		"BEGIN:VCARD\nVERSION:2.1\nORG;QUOTED-PRINTABLE:Acme=\n\nFN;ENCODING=QUOTED-PRINTABLE:Zo=C3=AB=\n Ann=\n Lee\nTEL:1\nEND:VCARD\n"))
	want := []Contact{
		{Name: "Ada Lovelace", Org: "Analytical Engines", Emails: []string{"ada@example.org", "ada@home.example"}, Phones: []string{"+44 207946 0000"}},
		{Name: "Grace Hopper", Phones: []string{"+1-555"}},
		{Name: "Renée", Emails: []string{"rene@x"}},
		{Name: "Zoë Ann Lee", Org: "Acme", Phones: []string{"1"}},
	}
	if err != nil || len(got) != len(want) {
		t.Fatalf("%+v %v", got, err)
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].Org != want[i].Org || !slices.Equal(got[i].Emails, want[i].Emails) || !slices.Equal(got[i].Phones, want[i].Phones) {
			t.Errorf("card %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWhatIsNoCardIsLeftOut(t *testing.T) {
	for _, data := range []string{
		"", "FN:Outside\r\n", "BEGIN:VCARD\r\nNOTE:nameless\r\nEND:VCARD\r\n", "BEGIN:VCARD\r\nFN:Never ends\r\n",
		"BEGIN:VCALENDAR\r\nFN:x\r\nEND:VCALENDAR\r\n",
	} {
		if got, err := ParseVCards([]byte(data)); err != nil || len(got) != 0 {
			t.Errorf("%q gave %+v", data, got)
		}
	}
	if got, err := ParseVCards([]byte("BEGIN:VCARD\r\n:broken\r\nFN:Kept\r\nEND:VCARD\r\n")); err != nil || len(got) != 1 || got[0].Name != "Kept" {
		t.Errorf("a broken line lost its card: %+v", got)
	}
	if _, err := ParseVCards([]byte("BEGIN:VCARD\r\n" + strings.Repeat("BEGIN:X\r\n", contentline.MaxDepth))); !errors.Is(err, contentline.ErrTooLarge) {
		t.Errorf("a card nested past the bound: %v", err)
	}
}

func folderOf(files fstest.MapFS) *Folder { return &Folder{FS: files, Dir: "/book"} }

func TestAFolderReadsItsVCardsAndKnowsWhenOneIsGone(t *testing.T) {
	files := fstest.MapFS{
		"ada.vcf":         {Data: []byte(ada)},
		"sub/grace.VCARD": {Data: []byte("BEGIN:VCARD\nFN:Grace\nEMAIL:grace@navy.example\nEND:VCARD\n")},
		"notes.txt":       {Data: []byte("BEGIN:VCARD\nFN:Not a card file\nEND:VCARD\n")},
	}
	b := NewBook(folderOf(files))
	list, err := b.Contacts(context.Background())
	if err != nil || len(list) != 2 || list[0].Name != "Ada Lovelace" || list[0].File != "/book/ada.vcf" || list[1].File != "/book/sub/grace.VCARD" {
		t.Fatalf("%+v %v", list, err)
	}
	if held, err := b.Holds(list[1]); !held || err != nil {
		t.Fatalf("a card still there: %t %v", held, err)
	}
	delete(files, "sub/grace.VCARD")
	if held, err := b.Holds(list[1]); held || err != nil {
		t.Fatalf("a card whose file is gone: %t %v", held, err)
	}
	files["ada.vcf"] = &fstest.MapFile{Data: []byte("BEGIN:VCARD\nFN:Someone else\nEND:VCARD\n")}
	if held, _ := b.Holds(list[0]); held {
		t.Fatal("a card edited out of its file is held")
	}
	if held, _ := b.Holds(Contact{Name: "From the network"}); !held {
		t.Fatal("a card from the network is not held")
	}
}

func TestNameOfIsTheContactHoldingTheAddress(t *testing.T) {
	b := NewBook(folderOf(fstest.MapFS{"ada.vcf": {Data: []byte(ada)}}))
	if name, ok, err := b.NameOf(context.Background(), "ADA@home.example"); !ok || err != nil || name != "Ada Lovelace" {
		t.Fatalf("%q %t %v", name, ok, err)
	}
	if _, ok, _ := b.NameOf(context.Background(), "nobody@x"); ok {
		t.Fatal("an unknown address has a name")
	}
}

type failing struct{}

func (failing) Contacts(context.Context) ([]Contact, error) { return nil, errors.New("down") }

func TestAFailingSourceLeavesTheOthersAndSaysWhy(t *testing.T) {
	b := NewBook(folderOf(fstest.MapFS{"ada.vcf": {Data: []byte(ada)}}), failing{})
	list, err := b.Contacts(context.Background())
	if len(list) != 1 || err == nil || !strings.Contains(err.Error(), "down") {
		t.Fatalf("%+v %v", list, err)
	}
	if !NewBook(nil).Empty() || b.Empty() {
		t.Fatal("Empty")
	}
}

type counting struct{ n int }

func (c *counting) Contacts(context.Context) ([]Contact, error) {
	c.n++
	return []Contact{{Name: "x"}}, nil
}

// A failing source is read again only once stale too, and its failure
// is returned by the reading that failed alone; one ended by its
// context is read again at once.
func TestACachedSourceThatFailedIsReadAgainOnlyOnceStale(t *testing.T) {
	now := time.Unix(1000, 0)
	src := &flaky{}
	c := &Cached{Source: src, TTL: time.Minute, Now: func() time.Time { return now }}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Contacts(ctx); err == nil || src.n != 1 {
		t.Fatalf("a cancelled reading: %v, read %d", err, src.n)
	}
	if _, err := c.Contacts(context.Background()); err == nil || src.n != 2 {
		t.Fatalf("after a cancelled reading: %v, read %d", err, src.n)
	}
	for range 3 {
		if _, err := c.Contacts(context.Background()); err != nil {
			t.Fatalf("the failure was returned again: %v", err)
		}
	}
	if src.n != 2 {
		t.Fatalf("read %d times within the TTL of a failure", src.n)
	}
	now = now.Add(time.Minute)
	if _, err := c.Contacts(context.Background()); err == nil || src.n != 3 {
		t.Fatalf("once stale: %v, read %d", err, src.n)
	}
}

type flaky struct{ n int }

func (f *flaky) Contacts(context.Context) ([]Contact, error) {
	f.n++
	return nil, errors.New("down")
}

func TestACachedSourceIsReadAgainOnlyOnceStale(t *testing.T) {
	now := time.Unix(1000, 0)
	src := &counting{}
	c := &Cached{Source: src, TTL: time.Minute, Now: func() time.Time { return now }}
	for range 3 {
		if _, err := c.Contacts(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if src.n != 1 {
		t.Fatalf("read %d times within the TTL", src.n)
	}
	now = now.Add(time.Minute)
	if _, err := c.Contacts(context.Background()); err != nil || src.n != 2 {
		t.Fatalf("read %d times once stale (%v)", src.n, err)
	}
}

// davServer answers a REPORT signed in as ada with "secret" with status
// and body, one signed in otherwise with 401, counting the requests.
func davServer(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		got, _ := io.ReadAll(r.Body)
		if r.Method != "REPORT" || r.Header.Get("Depth") != "1" || !strings.Contains(string(got), "address-data") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if user, pass, _ := r.BasicAuth(); user != "ada" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &asked
}

// secretService is lys-secrets' Secret Service on a private bus, holding
// password, when not "", for ada at url.
func secretService(t *testing.T, url, password string) client.Keyring {
	t.Helper()
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login")
	conn := bus.Conn(t)
	if password != "" {
		c, err := client.Open(context.Background(), conn)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err := c.StoreLogin(context.Background(), "lys-shell CardDAV", Attributes(url, "ada"), []byte(password)); err != nil {
			t.Fatal(err)
		}
	}
	return client.NewKeychain(conn)
}

const multistatusBody = `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav">
<d:response><d:href>/a.vcf</d:href><d:propstat><d:prop><card:address-data>BEGIN:VCARD
FN:Grace
EMAIL:grace@navy.example
END:VCARD
</card:address-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>
<d:response><d:href>/b.vcf</d:href><d:propstat><d:prop><card:address-data/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>
</d:multistatus>`

func TestACardDAVAddressBookIsReadWithOneReportSignedInWithTheStoredPassword(t *testing.T) {
	srv, _ := davServer(t, http.StatusMultiStatus, multistatusBody)
	url := srv.URL + "/book/"
	server := &CardDAV{URL: url, Username: "ada", Keyring: secretService(t, url, "secret"), Client: srv.Client()}
	list, err := server.Contacts(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "Grace" || list[0].File != "" {
		t.Fatalf("%+v %v", list, err)
	}
	broken, _ := davServer(t, http.StatusMultiStatus, "<not xml")
	if _, err := (&CardDAV{URL: broken.URL, Username: "ada", Keyring: secretService(t, broken.URL, "secret"), Client: broken.Client()}).Contacts(context.Background()); err == nil {
		t.Fatal("a response that is no XML was read")
	}
}

// A password the Secret Service does not hold fails before the server is
// asked, naming where to store it, and a Cached book says so once:
// further uses within the TTL neither ask again nor fail again.
func TestAMissingCardDAVPasswordFailsOnceAndPrecisely(t *testing.T) {
	srv, asked := davServer(t, http.StatusMultiStatus, multistatusBody)
	url := srv.URL + "/book/"
	now := time.Unix(1000, 0)
	book := NewBook(nil, &Cached{
		Source: &CardDAV{URL: url, Username: "ada", Keyring: secretService(t, url, ""), Client: srv.Client()},
		TTL:    time.Minute, Now: func() time.Time { return now },
	})
	_, err := book.Contacts(context.Background())
	want := "address book " + url + ": the password of ada: no password in the Secret Service (store one under url=" + url + " username=ada xdg:schema=" + Schema + ")"
	if !errors.Is(err, client.ErrNoPassword) || errors.Is(err, dav.ErrUnauthorized) || !strings.Contains(err.Error(), want) {
		t.Fatalf("a missing password: %v, want %q", err, want)
	}
	for range 3 {
		if list, err := book.Contacts(context.Background()); err != nil || len(list) != 0 {
			t.Fatalf("a use after the failure: %+v %v", list, err)
		}
	}
	if n := asked.Load(); n != 0 {
		t.Fatalf("the server was asked %d times without a password", n)
	}
	now = now.Add(time.Minute)
	if _, err := book.Contacts(context.Background()); !errors.Is(err, client.ErrNoPassword) {
		t.Fatalf("once stale the password is not looked up again: %v", err)
	}
}

// A password the server refuses is dav.ErrUnauthorized, not a missing one.
func TestAWrongCardDAVPasswordFailsAsRefused(t *testing.T) {
	srv, asked := davServer(t, http.StatusMultiStatus, multistatusBody)
	url := srv.URL + "/book/"
	server := &CardDAV{URL: url, Username: "ada", Keyring: secretService(t, url, "wrong"), Client: srv.Client()}
	_, err := server.Contacts(context.Background())
	if !errors.Is(err, dav.ErrUnauthorized) || errors.Is(err, client.ErrNoPassword) || !strings.Contains(err.Error(), "address book "+url) || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("a refused password: %v", err)
	}
	if n := asked.Load(); n != 1 {
		t.Fatalf("the server was asked %d times, want 1", n)
	}
}

func TestWithoutAUserNameNoPasswordIsSent(t *testing.T) {
	var auth atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _, ok := r.BasicAuth()
		auth.Store(ok)
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, multistatusBody)
	}))
	t.Cleanup(srv.Close)
	list, err := (&CardDAV{URL: srv.URL, Client: srv.Client()}).Contacts(context.Background())
	if err != nil || len(list) != 1 || auth.Load() {
		t.Fatalf("%+v %v, signed in %v", list, err, auth.Load())
	}
}

func TestAUserNameWithoutASecretServiceIsRefused(t *testing.T) {
	err := (&CardDAV{URL: "https://dav.example.org/book", Username: "ada"}).Check()
	if err == nil || !strings.Contains(err.Error(), "no session bus to read the password of ada") {
		t.Fatalf("%v", err)
	}
}

func TestAPasswordNeverCrossesTheNetworkInTheClear(t *testing.T) {
	for _, u := range []string{"http://dav.example.org/book", "ftp://localhost/x", "::"} {
		if err := (&CardDAV{URL: u}).Check(); err == nil {
			t.Errorf("%q was accepted", u)
		}
	}
	for _, u := range []string{"https://dav.example.org/book", "http://localhost:5232/a", "http://127.0.0.1/a", "http://[::1]/a"} {
		if err := (&CardDAV{URL: u}).Check(); err != nil {
			t.Errorf("%q: %v", u, err)
		}
	}
}
