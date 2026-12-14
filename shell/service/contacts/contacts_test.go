package contacts

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const ada = "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada Lovelace\r\nORG:Analytical Engines;Research\r\n" +
	"item1.EMAIL;TYPE=work:ada@example.org\r\nEMAIL:ada@home.example\r\nTEL;TYPE=cell:+44 20\r\n 7946 0000\r\nEND:VCARD\r\n"

func TestAVCardGivesNameOrgAddressesAndPhones(t *testing.T) {
	got := ParseVCards(ada + "BEGIN:VCARD\nN:Hopper;Grace;;;\nTEL;VALUE=uri:tel:+1-555\nEND:VCARD\n" +
		"BEGIN:VCARD\nVERSION:2.1\nFN;ENCODING=QUOTED-PRINTABLE:Ren=C3=A9=\ne\nEMAIL;INTERNET:rene@x\nEND:VCARD\n")
	want := []Contact{
		{Name: "Ada Lovelace", Org: "Analytical Engines", Emails: []string{"ada@example.org", "ada@home.example"}, Phones: []string{"+44 207946 0000"}},
		{Name: "Grace Hopper", Phones: []string{"+1-555"}},
		{Name: "Renée", Emails: []string{"rene@x"}},
	}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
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
		if got := ParseVCards(data); len(got) != 0 {
			t.Errorf("%q gave %+v", data, got)
		}
	}
	if got := ParseVCards("BEGIN:VCARD\r\n:broken\r\nFN:Kept\r\nEND:VCARD\r\n"); len(got) != 1 || got[0].Name != "Kept" {
		t.Errorf("a broken line lost its card: %+v", got)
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

func davServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		got, _ := io.ReadAll(r.Body)
		if r.Method != "REPORT" || r.Header.Get("Depth") != "1" || user != "ada" || pass != "secret" || !strings.Contains(string(got), "address-data") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const multistatusBody = `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:card="urn:ietf:params:xml:ns:carddav">
<d:response><d:href>/a.vcf</d:href><d:propstat><d:prop><card:address-data>BEGIN:VCARD
FN:Grace
EMAIL:grace@navy.example
END:VCARD
</card:address-data></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>
<d:response><d:href>/b.vcf</d:href><d:propstat><d:prop><card:address-data/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>
</d:multistatus>`

func TestACardDAVAddressBookIsReadWithOneReport(t *testing.T) {
	srv := davServer(t, http.StatusMultiStatus, multistatusBody)
	dav := &CardDAV{URL: srv.URL + "/book/", Username: "ada", Password: "secret", Client: srv.Client()}
	list, err := dav.Contacts(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "Grace" || list[0].File != "" {
		t.Fatalf("%+v %v", list, err)
	}
	dav.Password = "wrong"
	if _, err := dav.Contacts(context.Background()); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("a refused sign-in: %v", err)
	}
	broken := davServer(t, http.StatusMultiStatus, "<not xml")
	if _, err := (&CardDAV{URL: broken.URL, Username: "ada", Password: "secret", Client: broken.Client()}).Contacts(context.Background()); err == nil {
		t.Fatal("a response that is no XML was read")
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
