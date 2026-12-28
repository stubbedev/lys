package dav_test

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
)

// internet is servers by their host, and what DNS says.
type internet struct {
	hosts   map[string]http.Handler
	srv     map[string][]*net.SRV
	txt     map[string][]string
	failing bool
	visited []string
	leaked  []string
}

// RoundTrip implements http.RoundTripper.
func (i *internet) RoundTrip(r *http.Request) (*http.Response, error) {
	i.visited = append(i.visited, r.URL.String())
	h, ok := i.hosts[r.URL.Host]
	if !ok || r.URL.Scheme != "https" {
		return nil, errors.New("no such host")
	}
	if _, _, signed := r.BasicAuth(); signed && !strings.HasSuffix(r.URL.Hostname(), "example.org") {
		i.leaked = append(i.leaked, r.URL.Host)
	}
	in := r.Clone(r.Context())
	if in.Body == nil {
		in.Body = http.NoBody
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, in)
	resp := w.Result()
	resp.Request = r
	return resp, nil
}

func (i *internet) LookupSRV(_ context.Context, service, _, name string) (string, []*net.SRV, error) {
	if i.failing {
		return "", nil, &net.DNSError{Err: "server misbehaving", Name: name, IsTemporary: true}
	}
	if s, ok := i.srv[service+"."+name]; ok {
		return "", s, nil
	}
	return "", nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (i *internet) LookupTXT(_ context.Context, name string) ([]string, error) {
	if t, ok := i.txt[name]; ok {
		return t, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func redirectTo(to string) http.Handler {
	return http.RedirectHandler(to, http.StatusMovedPermanently)
}

func TestCollectionsAreFoundFromWhatTheUserTypes(t *testing.T) {
	server := davtest.New(davtest.Behaviour{Auth: davtest.Basic{}})
	server.Add(dav.Calendars, "work")
	server.Add(dav.AddressBooks, "people")
	at := func(target string, port uint16) []*net.SRV { return []*net.SRV{{Target: target + ".", Port: port}} }
	for _, tc := range []struct {
		name   string
		typed  string
		kind   dav.Kind
		net    internet
		origin string // of another server the user has to agree to
		err    error
		fails  bool
	}{
		{name: "the well-known address", typed: "ada@example.org", net: internet{hosts: map[string]http.Handler{"example.org": server}}},
		{name: "a domain", typed: "example.org", kind: dav.AddressBooks, net: internet{hosts: map[string]http.Handler{"example.org": server}}},
		{name: "a server without the well-known address", typed: "https://example.org/", net: internet{hosts: map[string]http.Handler{"example.org": server}}},
		{name: "a collection", typed: "https://example.org" + davtest.CalendarHome + "work/", net: internet{hosts: map[string]http.Handler{"example.org": server}}},
		{name: "a principal", typed: "https://example.org" + davtest.Principal, net: internet{hosts: map[string]http.Handler{"example.org": server}}},
		{name: "DNS", typed: "ada@example.org", net: internet{
			hosts: map[string]http.Handler{"dav.example.org": server}, srv: map[string][]*net.SRV{"caldavs.example.org": at("dav.example.org", 443)},
		}},
		{name: "DNS with a port and a path", typed: "ada@example.org", net: internet{
			hosts: map[string]http.Handler{"dav.example.org:8443": server}, srv: map[string][]*net.SRV{"caldavs.example.org": at("dav.example.org", 8443)},
			txt: map[string][]string{"_caldavs._tcp.example.org": {"path=" + davtest.Principal}},
		}},
		{name: "DNS that fails", typed: "ada@example.org", net: internet{failing: true, hosts: map[string]http.Handler{"example.org": server}}},
		{name: "a redirect within the site", typed: "ada@example.org", net: internet{
			hosts: map[string]http.Handler{"example.org": redirectTo("https://dav.example.org/"), "dav.example.org": server},
		}},
		{name: "a redirect to another site", typed: "ada@example.org", origin: "dav.host.example", net: internet{
			hosts: map[string]http.Handler{"example.org": redirectTo("https://dav.host.example/"), "dav.host.example": server},
		}},
		{name: "DNS of another site", typed: "ada@example.org", origin: "dav.host.example", net: internet{
			hosts: map[string]http.Handler{"dav.host.example": server}, srv: map[string][]*net.SRV{"caldavs.example.org": at("dav.host.example", 443)},
		}},
		{name: "DNS that offers no such service", typed: "ada@example.org", fails: true, net: internet{srv: map[string][]*net.SRV{"caldavs.example.org": at("", 0)}}},
		{name: "a wrong password", typed: "ada@example.org", err: dav.ErrUnauthorized, fails: true, net: internet{hosts: map[string]http.Handler{"example.org": davtest.New(davtest.Behaviour{Auth: davtest.Bearer{}})}}},
		{name: "a server of something else", typed: "ada@example.org", fails: true, net: internet{hosts: map[string]http.Handler{"example.org": http.NotFoundHandler()}}},
		{name: "plain HTTP", typed: "http://example.org/", fails: true},
		{name: "a user in the address", typed: "https://ada:pw@example.org/", fails: true},
		{name: "no domain", typed: "ada@", fails: true},
		{name: "a sentence", typed: "my calendar", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := dav.Discovery{
				HTTP: &http.Client{Transport: &tc.net}, Resolver: &tc.net, Limits: dav.DefaultLimits,
				Auth: &dav.Basic{Username: davtest.Username, Password: secret(davtest.Password)},
			}
			account, err := d.Find(t.Context(), tc.kind, tc.typed)
			if len(tc.net.leaked) != 0 {
				t.Fatalf("the password went to %v", tc.net.leaked)
			}
			if tc.origin != "" {
				if moved, ok := errors.AsType[*dav.OriginError](err); !ok || moved.To.Host != tc.origin {
					t.Fatalf("%v, want to be asked about %s", err, tc.origin)
				}
				return
			}
			if tc.fails {
				if err == nil || tc.err != nil && !errors.Is(err, tc.err) || strings.Contains(err.Error(), "pw") {
					t.Fatalf("%+v, %v", account, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("%v, after %v", err, tc.net.visited)
			}
			got, err := account.Collections(t.Context())
			if err != nil || len(got) != 1 || got[0].Name != map[dav.Kind]string{dav.Calendars: "work", dav.AddressBooks: "people"}[tc.kind] {
				t.Fatalf("%+v, %v", got, err)
			}
			if account.Collection == nil && (account.Principal.Path != davtest.Principal || account.Outbox.Path != davtest.Outbox || account.Inbox.Path != davtest.Inbox || len(account.Addresses) != 1 || account.Addresses[0] != davtest.Address) {
				t.Fatalf("%+v", account)
			}
		})
	}
}

func TestAServerAnswersWithoutASignIn(t *testing.T) {
	server := davtest.New(davtest.Behaviour{Auth: davtest.Basic{}})
	status := func(code int) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	world := &internet{hosts: map[string]http.Handler{
		"dav.example.org":  server,
		"open.example.org": status(http.StatusMultiStatus),
		"old.example.org":  redirectTo("https://dav.example.net/home/"),
		"dav.example.net":  server,
		"web.example.org":  status(http.StatusOK),
		"shut.example.org": status(http.StatusUnauthorized),
	}}
	for name, tc := range map[string]struct {
		at     string
		status int
	}{
		"https://dav.example.org/x":   {at: "https://dav.example.org/x"},
		"https://open.example.org/":   {at: "https://open.example.org/"},
		"https://old.example.org/":    {at: "https://dav.example.net/home/"},
		"https://web.example.org/":    {status: http.StatusOK},
		"https://shut.example.org/":   {status: http.StatusUnauthorized},
		"https://nobody.example.org/": {},
	} {
		u, err := url.Parse(name)
		if err != nil {
			t.Fatal(err)
		}
		at, err := dav.Discovery{HTTP: &http.Client{Transport: world}, Limits: dav.DefaultLimits, Resolver: world}.Answers(t.Context(), u)
		if tc.at != "" {
			if err != nil || at.String() != tc.at {
				t.Errorf("%s: %v, %v, want %s", name, at, err, tc.at)
			}
			continue
		}
		refused, ok := errors.AsType[*dav.StatusError](err)
		if err == nil || at != nil || ok != (tc.status != 0) || ok && refused.Code != tc.status {
			t.Errorf("%s: %v, %v, want status %d", name, at, err, tc.status)
		}
	}
}
