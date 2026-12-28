package dav_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/mediatype"
)

func secret(password string) dav.Secret {
	return func(context.Context) ([]byte, error) { return []byte(password), nil }
}

func client(t *testing.T, s *davtest.Server, auth dav.Authorizer) *dav.Client {
	t.Helper()
	c, err := dav.New(dav.Config{URL: s.URL("/"), HTTP: s.Client(), Auth: auth, Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func anyone(t *testing.T, s *davtest.Server) *dav.Client { return client(t, s, nil) }

// digested lets in davtest's user by a SHA-256 digest of a nonce that
// wears out after some requests.
type digested struct {
	lasts, used, nonce int
}

func (d *digested) Challenge() string {
	return fmt.Sprintf(`Digest realm="r", qop="auth", algorithm=SHA-256, nonce="n%d", stale=true`, d.nonce)
}

func (d *digested) Admits(r *http.Request) bool {
	params := map[string]string{}
	answer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Digest ")
	for part := range strings.SplitSeq(answer, ", ") {
		k, v, _ := strings.Cut(part, "=")
		params[k] = strings.Trim(v, `"`)
	}
	sum := func(parts ...string) string {
		h := sha256.Sum256([]byte(strings.Join(parts, ":")))
		return hex.EncodeToString(h[:])
	}
	nonce := fmt.Sprintf("n%d", d.nonce)
	want := sum(sum(davtest.Username, "r", davtest.Password), nonce, params["nc"], params["cnonce"], "auth", sum(r.Method, r.URL.RequestURI()))
	if d.used >= d.lasts {
		d.nonce, d.used = d.nonce+1, 0
		return false
	}
	if !ok || params["response"] != want || params["nc"] != fmt.Sprintf("%08x", d.used+1) {
		return false
	}
	d.used++
	return true
}

// tokens are the access tokens of a sign-in: old until it is refreshed.
type tokens struct {
	access  string
	renewed string
	err     error
}

func (t *tokens) Access(context.Context) (string, error) { return t.access, nil }

func (t *tokens) Refresh(context.Context) (string, error) {
	if t.err == nil {
		t.access = t.renewed
	}
	return t.access, t.err
}

func TestEveryWayToSignIn(t *testing.T) {
	expired := errors.New("sign in again")
	for _, tc := range []struct {
		name   string
		server davtest.Auth
		auth   dav.Authorizer
		want   error
	}{
		{"basic", davtest.Basic{}, &dav.Basic{Username: davtest.Username, Password: secret(davtest.Password)}, nil},
		{"basic, wrong", davtest.Basic{}, &dav.Basic{Username: davtest.Username, Password: secret("no")}, dav.ErrUnauthorized},
		{"digest", &digested{lasts: 2}, dav.NewDigest(davtest.Username, secret(davtest.Password), rand.Reader), nil},
		{"digest, wrong", &digested{lasts: 2}, dav.NewDigest(davtest.Username, secret("no"), rand.Reader), dav.ErrUnauthorized},
		{"password with basic", davtest.Basic{}, dav.NewPassword(davtest.Username, secret(davtest.Password), rand.Reader), nil},
		{"password with digest", &digested{lasts: 2}, dav.NewPassword(davtest.Username, secret(davtest.Password), rand.Reader), nil},
		{"password, wrong", davtest.Basic{}, dav.NewPassword(davtest.Username, secret("no"), rand.Reader), dav.ErrUnauthorized},
		{"bearer", davtest.Bearer{Token: "new"}, &dav.Bearer{Tokens: &tokens{access: "new"}}, nil},
		{"bearer, revoked", davtest.Bearer{Token: "new"}, &dav.Bearer{Tokens: &tokens{access: "old", renewed: "new"}}, nil},
		{"bearer, of another", davtest.Bearer{Token: "new"}, &dav.Bearer{Tokens: &tokens{access: "old", renewed: "older"}}, dav.ErrUnauthorized},
		{"bearer, ended", davtest.Bearer{Token: "new"}, &dav.Bearer{Tokens: &tokens{access: "old", err: expired}}, expired},
		{"nobody", davtest.Basic{}, nil, dav.ErrUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := davtest.Start(t, davtest.Behaviour{Auth: tc.server})
			col := s.Add(dav.Calendars, "work")
			c := client(t, s, tc.auth)
			for i := range 5 {
				href := dav.Href(fmt.Sprintf("%s%d.ics", col.Path(), i))
				_, err := c.Create(t.Context(), col.URL(), dav.Item{Href: href, ContentType: dav.Calendars.ContentType(), Data: []byte("x")})
				if !errors.Is(err, tc.want) || err != nil && strings.Contains(err.Error(), davtest.Password) {
					t.Fatalf("request %d: %v, want %v", i, err, tc.want)
				}
			}
			if tc.want == nil && len(col.Items()) != 5 {
				t.Fatalf("the server holds %v", col.Items())
			}
		})
	}
}

// elsewhere is a server that keeps what it is sent, and answers with
// status.
func elsewhere(t *testing.T, status int) (*httptest.Server, *[]http.Header) {
	t.Helper()
	var got []http.Header
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Clone())
		w.WriteHeader(status)
	}))
	t.Cleanup(s.Close)
	return s, &got
}

func TestCredentialsNeverFollowARedirectToAnotherOrigin(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		status       int
		reached      bool
		origin       bool
	}{
		{"read, let in", http.MethodGet, http.StatusOK, true, false},
		{"read, asked to sign in", http.MethodGet, http.StatusUnauthorized, true, true},
		{"write", http.MethodPut, http.StatusOK, false, true},
		{"delete", http.MethodDelete, http.StatusOK, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other, got := elsewhere(t, tc.status)
			s := davtest.Start(t, davtest.Behaviour{Auth: davtest.Basic{}})
			s.Decide(func(*http.Request) davtest.Fate {
				return davtest.Fate{Status: http.StatusTemporaryRedirect, Header: http.Header{"Location": {other.URL + "/x"}}}
			})
			c := client(t, s, &dav.Basic{Username: davtest.Username, Password: secret(davtest.Password)})
			resp, err := c.Do(t.Context(), dav.Request{Method: tc.method, URL: s.URL("/x"), Accept: []int{http.StatusOK}})
			if err == nil {
				_ = resp.Body.Close()
			}
			moved, ok := errors.AsType[*dav.OriginError](err)
			if ok != tc.origin || !ok && err != nil || ok && moved.To.String() != other.URL+"/x" {
				t.Fatalf("%v", err)
			}
			if (len(*got) == 1) != tc.reached {
				t.Fatalf("the other server got %v", *got)
			}
			for _, h := range *got {
				if h.Get("Authorization") != "" {
					t.Fatalf("the credentials went along: %v", h)
				}
			}
		})
	}
}

func TestARequestIsSentOnWithItsMethodAndBody(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{Auth: davtest.Basic{}})
	col := s.Add(dav.Calendars, "work")
	s.Decide(func(r *http.Request) davtest.Fate {
		if to, ok := strings.CutPrefix(r.URL.Path, "/old"); ok {
			return davtest.Fate{Status: http.StatusMovedPermanently, Header: http.Header{"Location": {to}}}
		}
		return davtest.Fate{}
	})
	c := client(t, s, &dav.Basic{Username: davtest.Username, Password: secret(davtest.Password)})
	if _, err := c.Create(t.Context(), col.URL(), dav.Item{Href: dav.Href("/old" + col.Path() + "a.ics"), ContentType: "text/x", Data: []byte("body")}); err != nil {
		t.Fatal(err)
	}
	if got := col.Items(); got["a.ics"] != "body" {
		t.Fatalf("the server holds %v", got)
	}
	resp, err := c.Do(t.Context(), dav.Request{
		Method: http.MethodPut, URL: s.URL("/old" + col.Path() + "b.ics"), Body: struct{ *strings.Reader }{strings.NewReader("once")}, Accept: []int{http.StatusCreated},
	})
	if err == nil {
		_ = resp.Body.Close()
	}
	if refused, ok := errors.AsType[*dav.StatusError](err); !ok || refused.Code != http.StatusMovedPermanently {
		t.Fatalf("a body that can be sent once: %v", err)
	}
}

func TestRedirectsEnd(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	s.Decide(func(r *http.Request) davtest.Fate {
		return davtest.Fate{Status: http.StatusFound, Header: http.Header{"Location": {r.URL.Path + "x"}}}
	})
	if _, err := anyone(t, s).Propfind(t.Context(), s.URL("/"), 0, dav.PropETag); err == nil || !strings.Contains(err.Error(), "redirects") {
		t.Fatalf("%v", err)
	}
	if n := len(s.Requests()); n != 6 {
		t.Fatalf("%d requests, want the first and five redirects", n)
	}
}

func TestAPasswordDoesNotCrossTheNetworkInTheClear(t *testing.T) {
	auth := &dav.Basic{Username: "ada", Password: secret("pw")}
	for raw, ok := range map[string]bool{
		"https://dav.example.org/": true, "http://127.0.0.1:1/": true, "http://dav.example.org/": false, "https://ada@dav.example.org/": false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dav.New(dav.Config{URL: u, HTTP: http.DefaultClient, Auth: auth, Limits: dav.DefaultLimits}); (err == nil) != ok {
			t.Errorf("%s: %v", raw, err)
		}
	}
	if _, err := dav.New(dav.Config{URL: &url.URL{Scheme: "https", Host: "x"}, HTTP: http.DefaultClient}); err == nil {
		t.Error("a client without limits was made")
	}
}

func TestCredentialsStayWithinTheSite(t *testing.T) {
	home := &url.URL{Scheme: "https", Host: "caldav.icloud.com", Path: "/"}
	for to, within := range map[string]bool{
		"https://p12-caldav.icloud.com:443/1/": true, "https://CALDAV.icloud.com/": true, "https://icloud.com/": true,
		"https://evil.example/": false, "http://p12-caldav.icloud.com/": false, "https://icloud.com.evil.example/": false, "https://com/": false, "https://10.0.0.1/": false,
	} {
		sent := false
		c, err := dav.New(dav.Config{
			URL: home, Auth: &dav.Basic{Username: "ada", Password: secret("pw")}, Limits: dav.DefaultLimits,
			HTTP: &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				sent = true
				return nil, errors.New("sent")
			})},
		})
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(to)
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Propfind(t.Context(), u, 0, dav.PropETag)
		if _, refused := errors.AsType[*dav.OriginError](err); refused == within || sent != within {
			t.Errorf("%s: sent %v, %v", to, sent, err)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAnAnswerIsReadWithinItsLimits(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	col := s.Add(dav.Calendars, "work")
	col.Put("a.ics", strings.Repeat("x", 100))
	read := func(limits dav.Limits) error {
		c, err := dav.New(dav.Config{URL: s.URL("/"), HTTP: s.Client(), Limits: limits})
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.Get(t.Context(), col.URL(), dav.Href(col.Path()+"a.ics"))
		return err
	}
	if err := read(dav.Limits{Bytes: 100, Time: time.Minute}); err != nil {
		t.Errorf("an answer of just the limit: %v", err)
	}
	if err := read(dav.Limits{Bytes: 99, Time: time.Minute}); !errors.Is(err, dav.ErrTooLarge) {
		t.Errorf("an answer past the limit: %v", err)
	}
	release := make(chan struct{})
	s.Decide(func(*http.Request) davtest.Fate { <-release; return davtest.Fate{} })
	defer close(release)
	if err := read(dav.Limits{Bytes: 100, Time: time.Millisecond}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("an answer that does not come: %v", err)
	}
}

func TestAStatusIsTheErrorItMeans(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	col := s.Add(dav.Calendars, "work")
	all := []error{dav.ErrUnauthorized, dav.ErrForbidden, dav.ErrNotFound, dav.ErrChanged, dav.ErrSyncToken}
	for code, want := range map[int]int{401: 0, 403: 1, 404: 2, 410: 2, 412: 3, 500: -1} {
		s.Decide(func(*http.Request) davtest.Fate { return davtest.Fate{Status: code} })
		_, err := anyone(t, s).Get(t.Context(), col.URL(), dav.Href(col.Path()+"a.ics"))
		for i, e := range all {
			if errors.Is(err, e) != (i == want) {
				t.Errorf("%d is %v: %v", code, e, err)
			}
		}
	}
	for _, tc := range []struct {
		header http.Header
		want   time.Duration
	}{
		{http.Header{"Retry-After": {"120"}}, 2 * time.Minute},
		{http.Header{"Retry-After": {"Fri, 01 Jan 2027 00:01:00 GMT"}, "Date": {"Fri, 01 Jan 2027 00:00:00 GMT"}}, time.Minute},
		{http.Header{"Retry-After": {"soon"}}, 0},
		{nil, 0},
	} {
		s.Decide(func(*http.Request) davtest.Fate {
			return davtest.Fate{Status: http.StatusServiceUnavailable, Header: tc.header}
		})
		_, err := anyone(t, s).CTag(t.Context(), col.URL())
		if refused, ok := errors.AsType[*dav.StatusError](err); !ok || refused.RetryAfter() != tc.want {
			t.Errorf("%v: %v", tc.header, err)
		}
	}
}

func TestCollectionsAreMadeListedAndChanged(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	c := anyone(t, s)
	name, text, order, red := "Tide & time", "What <ebbs>", 3, hexcolor.RGB(255, 0, 0)
	look := dav.Look{Name: &name, Description: &text, Color: &red, Order: &order}
	home := s.URL(davtest.CalendarHome)
	if err := c.MakeCalendar(t.Context(), home.JoinPath("tide"), look, "VEVENT", "VTODO"); err != nil {
		t.Fatal(err)
	}
	s.Add(dav.Calendars, "team").SetReadOnly(true)
	s.Add(dav.AddressBooks, "people")
	got, err := c.Collections(t.Context(), dav.Calendars, home)
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	team, tide := got[0], got[1]
	if team.Name != "team" || !team.ReadOnly || team.Color != nil || team.Order != nil || !team.Syncs || team.Components != nil {
		t.Errorf("a calendar of another: %+v", team)
	}
	if tide.Name != name || tide.Description != text || *tide.Color != red || *tide.Order != 3 || tide.ReadOnly || !slices.Equal(tide.Components, []string{"VEVENT", "VTODO"}) || tide.URL.Path != davtest.CalendarHome+"tide/" {
		t.Errorf("the calendar made: %+v", tide)
	}
	renamed := "Tides"
	if err := c.Restyle(t.Context(), dav.Calendars, tide.URL, dav.Look{Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	if tide, err = c.Collection(t.Context(), dav.Calendars, tide.URL); err != nil || tide.Name != renamed || tide.Description != text {
		t.Errorf("after a new name: %+v, %v", tide, err)
	}
	if err := c.Restyle(t.Context(), dav.Calendars, team.URL, dav.Look{Name: &renamed}); !errors.Is(err, dav.ErrForbidden) {
		t.Errorf("renaming what is read-only: %v", err)
	}
	if _, err := c.Collection(t.Context(), dav.AddressBooks, tide.URL); err == nil {
		t.Error("a calendar was read as an address book")
	}
	if err := c.MakeAddressBook(t.Context(), s.URL(davtest.AddressBookHome+"kin/"), dav.Look{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if err := c.MakeAddressBook(t.Context(), s.URL(davtest.AddressBookHome+"kin/"), dav.Look{}); err == nil {
		t.Error("an address book was made twice")
	}
	if err := c.Remove(t.Context(), s.URL(davtest.AddressBookHome+"people/")); err != nil {
		t.Fatal(err)
	}
	books, err := c.Collections(t.Context(), dav.AddressBooks, s.URL(davtest.AddressBookHome))
	if err != nil || len(books) != 1 || books[0].Name != name {
		t.Errorf("the address books: %+v, %v", books, err)
	}
}

func TestWhatChangedIsToldSinceAToken(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{Page: 2})
	col := s.Add(dav.Calendars, "work")
	for _, n := range []string{"a", "b", "c", "d é"} {
		col.Put(n+".ics", n)
	}
	c := anyone(t, s)
	var names []dav.Href
	token := ""
	for more := true; more; {
		d, err := c.Changes(t.Context(), col.URL(), token)
		if err != nil {
			t.Fatal(err)
		}
		for _, stamp := range d.Changed {
			names = append(names, stamp.Href)
		}
		token, more = d.Token, d.More
	}
	in := func(name string) dav.Href { return dav.Href(col.Path() + name) }
	if want := []dav.Href{in("a.ics"), in("b.ics"), in("c.ics"), in("d%20%C3%A9.ics")}; !slices.Equal(names, want) {
		t.Fatalf("at first %v, want %v", names, want)
	}
	col.Put("b.ics", "b2")
	col.Delete("a.ics")
	d, err := c.Changes(t.Context(), col.URL(), token)
	if err != nil || len(d.Changed) != 1 || d.Changed[0].Href != in("b.ics") || !slices.Equal(d.Removed, []dav.Href{in("a.ics")}) || d.More {
		t.Fatalf("then %+v, %v", d, err)
	}
	if d, err = c.Changes(t.Context(), col.URL(), d.Token); err != nil || len(d.Changed)+len(d.Removed) != 0 {
		t.Fatalf("when nothing changed %+v, %v", d, err)
	}
	s.ForgetTokens()
	if _, err := c.Changes(t.Context(), col.URL(), d.Token); !errors.Is(err, dav.ErrSyncToken) {
		t.Fatalf("a token the server forgot: %v", err)
	}
	listed, err := c.List(t.Context(), col.URL())
	if err != nil || len(listed) != 3 {
		t.Fatalf("the items %+v, %v", listed, err)
	}
}

func TestItemsAreFetchedInBatches(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	col := s.Add(dav.AddressBooks, "people")
	var hrefs []dav.Href
	for i := range 120 {
		name := fmt.Sprintf("%03d.vcf", i)
		hrefs = append(hrefs, dav.Href(col.Path()+name))
		if i != 7 {
			col.Put(name, "card <"+name+">")
		}
	}
	items, err := anyone(t, s).Fetch(t.Context(), dav.AddressBooks, col.URL(), hrefs)
	if err != nil || len(items) != 119 {
		t.Fatalf("%d items, %v", len(items), err)
	}
	if first := items[0]; string(first.Data) != "card <000.vcf>" || first.ETag == "" || first.ContentType != dav.AddressBooks.ContentType() || first.Href != hrefs[0] {
		t.Errorf("%+v", first)
	}
	if n := len(s.Requests()); n != 3 {
		t.Errorf("%d requests for 120 items, want 3", n)
	}
}

func TestAChangeOnlyLandsOnTheVersionItWasMadeFrom(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	col := s.Add(dav.Calendars, "work")
	c, at := anyone(t, s), col.URL()
	item := dav.Item{Href: dav.Href(col.Path() + "a.ics"), ContentType: mediatype.Calendar, Data: []byte("1")}
	first, err := c.Create(t.Context(), at, item)
	if err != nil || first == "" {
		t.Fatalf("%q %v", first, err)
	}
	if _, err := c.Create(t.Context(), at, item); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("made twice: %v", err)
	}
	item.ETag, item.Data = first, []byte("2")
	second, err := c.Replace(t.Context(), at, item)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Replace(t.Context(), at, item); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("written over a later version: %v", err)
	}
	if err := c.Delete(t.Context(), at, dav.Stamp{Href: item.Href, ETag: first}); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("a later version deleted: %v", err)
	}
	if got, err := c.Get(t.Context(), at, item.Href); err != nil || string(got.Data) != "2" || got.ETag != second {
		t.Errorf("%+v, %v", got, err)
	}
	if err := c.Delete(t.Context(), at, dav.Stamp{Href: item.Href, ETag: second}); err != nil {
		t.Error(err)
	}
	if _, err := c.Get(t.Context(), at, item.Href); !errors.Is(err, dav.ErrNotFound) {
		t.Errorf("read after it was deleted: %v", err)
	}
	s.Behave(func(b *davtest.Behaviour) { b.Rewrite = func(d []byte) []byte { return append(d, '!') } })
	if etag, err := c.Create(t.Context(), at, item); err != nil || etag != "" {
		t.Errorf("a server that rewrites vouches for %q, %v", etag, err)
	}
	col.SetReadOnly(true)
	if _, err := c.Create(t.Context(), at, dav.Item{Href: dav.Href(col.Path() + "b.ics"), ContentType: mediatype.Calendar}); !errors.Is(err, dav.ErrForbidden) {
		t.Errorf("written to a calendar of another: %v", err)
	}
}

func TestSchedulingAndFreeBusy(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	col := s.Add(dav.Calendars, "work")
	c := anyone(t, s)
	from := time.Date(2027, 1, 1, 1, 0, 0, 0, time.FixedZone("", 3600))
	if _, err := c.FreeBusy(t.Context(), col.URL(), from, from.Add(time.Hour)); !errors.Is(err, dav.ErrForbidden) {
		t.Errorf("a server without free-busy: %v", err)
	}
	s.SetBusy([]byte("BUSY"))
	if got, err := c.FreeBusy(t.Context(), col.URL(), from, from.Add(time.Hour)); err != nil || string(got) != "BUSY" {
		t.Errorf("%q, %v", got, err)
	}
	got, err := c.Schedule(t.Context(), s.URL(davtest.Outbox), []byte("REQUEST"))
	if err != nil || len(got) != 1 || got[0].Recipient != davtest.Address || got[0].Status != "2.0;Success" || string(got[0].Data) != "BUSY" {
		t.Errorf("%+v, %v", got, err)
	}
	if posted := s.Posted(); len(posted) != 1 || string(posted[0]) != "REQUEST" {
		t.Errorf("the outbox got %q", posted)
	}
}
