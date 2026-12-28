package discover_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/discover/discovertest"
	"github.com/stubbedev/lys/accounts/provider"
)

func find(t *testing.T, w discovertest.World, address string) accountsapi.Found {
	t.Helper()
	got, err := w.Finder(provider.Known).Find(t.Context(), address)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	return got
}

func TestAKnownDomainIsFoundWithoutAskingAnyone(t *testing.T) {
	w := discovertest.World{Down: errors.New("no network")}
	for address, want := range map[string]string{"ada@gmail.com": "google", "ada@Outlook.com": "microsoft", "ada@me.com": "icloud", "ada@fastmail.com": "fastmail", "ada@posteo.de": "posteo"} {
		got := find(t, w, address)
		if got.Provider != want || got.IMAP.Username != address || got.SMTP.Host == "" || len(got.Missing) != 0 || len(got.Tried) != 0 {
			t.Errorf("%s: %+v, want %s", address, got, want)
		}
	}
}

func TestADomainAProviderHostsIsFoundByItsExchanger(t *testing.T) {
	w := discovertest.World{MX: map[string][]string{"example.org": {"aspmx.l.google.com."}}}
	got := find(t, w, "ada@example.org")
	if got.Provider != "google" || got.IMAP.Host != "imap.gmail.com" || got.IMAP.Username != "ada@example.org" || len(got.Missing) != 0 {
		t.Fatalf("found %+v", got)
	}
	if want := []accountsapi.Attempt{{Where: "MX example.org", Found: true}}; !slices.Equal(got.Tried, want) {
		t.Fatalf("tried %+v, want %+v", got.Tried, want)
	}
}

func config(imap string) string {
	return `<clientConfig><emailProvider><incomingServer type="imap"><hostname>` + imap + `</hostname><port>993</port><socketType>SSL</socketType></incomingServer></emailProvider></clientConfig>`
}

const (
	own       = "GET https://autoconfig.example.org/mail/config-v1.1.xml"
	elsewhere = "GET https://autoconfig.thunderbird.net/v1.1/example.org"
)

func TestWhatADomainSaysItselfGoesFirst(t *testing.T) {
	w := discovertest.World{
		Web: map[string]discovertest.Answer{
			own:       {Status: http.StatusOK, Body: config("imap.example.org")},
			elsewhere: {Status: http.StatusOK, Body: config("other.example.net")},
		},
		SRV: map[string]net.SRV{
			"_imap._tcp.example.org":        {Target: "late.example.org.", Port: 143},
			"_submission._tcp.example.org":  {Target: "smtp.example.org.", Port: 587},
			"_submissions._tcp.example.org": {Target: "."},
		},
	}
	got := find(t, w, "ada@example.org")
	if got.Provider != "" || got.IMAP != (accountsapi.Server{Host: "imap.example.org", Port: 993, Security: accountsapi.TLS, Username: "ada@example.org"}) {
		t.Errorf("imap %+v of %q", got.IMAP, got.Provider)
	}
	if got.SMTP != (accountsapi.Server{Host: "smtp.example.org", Port: 587, Security: accountsapi.StartTLS, Username: "ada@example.org"}) {
		t.Errorf("smtp %+v", got.SMTP)
	}
	if want := []accountsapi.Protocol{accountsapi.CalDAV, accountsapi.CardDAV}; !slices.Equal(got.Missing, want) {
		t.Errorf("missing %q, want %q", got.Missing, want)
	}
}

func TestAProvidersServerMeansTheProvider(t *testing.T) {
	w := discovertest.World{Web: map[string]discovertest.Answer{elsewhere: {Status: http.StatusOK, Body: config("imap.gmail.com")}}}
	if got := find(t, w, "ada@example.org"); got.Provider != "google" || got.SMTP.Host != "smtp.gmail.com" || len(got.Missing) != 0 {
		t.Fatalf("found %+v", got)
	}
}

func TestCalendarsAndContactsAreFoundWhereDAVAnswers(t *testing.T) {
	w := discovertest.World{
		Web: map[string]discovertest.Answer{
			"PROPFIND https://example.org/.well-known/caldav":  {Status: http.StatusMovedPermanently, Location: "/remote.php/dav/"},
			"PROPFIND https://example.org/remote.php/dav/":     {Status: http.StatusUnauthorized},
			"PROPFIND https://dav.example.org:8443/books/":     {Status: http.StatusMultiStatus},
			"PROPFIND https://example.org/.well-known/carddav": {Status: http.StatusOK, Body: "a web site that answers anything"},
		},
		SRV: map[string]net.SRV{"_carddavs._tcp.example.org": {Target: "dav.example.org.", Port: 8443}},
		TXT: map[string][]string{"_carddavs._tcp.example.org": {"path=/books/"}},
	}
	got := find(t, w, "ada@example.org")
	if got.CalDAV != (accountsapi.DAV{URL: "https://example.org/remote.php/dav/", Username: "ada@example.org"}) {
		t.Errorf("caldav %+v", got.CalDAV)
	}
	if got.CardDAV != (accountsapi.DAV{URL: "https://dav.example.org:8443/books/", Username: "ada@example.org"}) {
		t.Errorf("carddav %+v", got.CardDAV)
	}
}

func TestADAVServerOfAnotherDomainIsFoundThroughTheDNS(t *testing.T) {
	got := find(t, discovertest.World{
		Web: map[string]discovertest.Answer{"PROPFIND https://cal.hoster.example/.well-known/caldav": {Status: http.StatusUnauthorized}},
		SRV: map[string]net.SRV{
			"_caldavs._tcp.example.org":  {Target: "cal.hoster.example.", Port: 443},
			"_carddavs._tcp.example.org": {Target: "gone.hoster.example.", Port: 443},
		},
	}, "ada@example.org")
	if got.CalDAV.URL != "https://cal.hoster.example/.well-known/caldav" || got.CardDAV != (accountsapi.DAV{}) {
		t.Errorf("caldav %+v, carddav %+v", got.CalDAV, got.CardDAV)
	}
}

func TestNothingFoundSaysWhatWasTried(t *testing.T) {
	loop := "https://example.org/.well-known/caldav"
	for name, c := range map[string]struct {
		world  discovertest.World
		failed string
	}{
		"nothing there":           {},
		"no network":              {discovertest.World{Down: errors.New("no network")}, "no network"},
		"a loop":                  {discovertest.World{Web: map[string]discovertest.Answer{"PROPFIND " + loop: {Status: http.StatusFound, Location: loop}}}, "redirects"},
		"a redirect in the clear": {discovertest.World{Web: map[string]discovertest.Answer{own: {Status: http.StatusFound, Location: "http://example.org/x"}}}, "not encrypted"},
		"a server error":          {discovertest.World{Web: map[string]discovertest.Answer{own: {Status: http.StatusInternalServerError}}}, "HTTP 500"},
		"not a clientConfig":      {discovertest.World{Web: map[string]discovertest.Answer{own: {Status: http.StatusOK, Body: "hello"}}}, "clientConfig"},
	} {
		got := find(t, c.world, "ada@example.org")
		if !slices.Equal(got.Missing, accountsapi.Protocols()) || got.Provider != "" {
			t.Errorf("%s: found %+v", name, got)
		}
		var why strings.Builder
		for _, a := range got.Tried {
			if a.Found || !strings.Contains(a.Where, "example.org") {
				t.Errorf("%s: %+v", name, a)
			}
			fmt.Fprintln(&why, a.Error)
		}
		failed := why.String()
		if len(got.Tried) != 12 || (c.failed == "") != (strings.TrimSpace(failed) == "") || !strings.Contains(failed, c.failed) {
			t.Errorf("%s: %d places tried, with failures %q, want %q", name, len(got.Tried), failed, c.failed)
		}
	}
}

func TestOnlyAnAddressIsLookedFor(t *testing.T) {
	for _, address := range []string{"", "ada", "Ada <ada@example.org>", "ada@", "ada@[127.0.0.1]", "ada@exa mple.org", "ada@-.org"} {
		if got, err := (discovertest.World{}).Finder(provider.Known).Find(t.Context(), address); !errors.Is(err, accountsapi.ErrBadAddress) {
			t.Errorf("%q: %+v, %v", address, got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (discovertest.World{}).Finder(provider.Known).Find(ctx, "ada@example.org"); !errors.Is(err, context.Canceled) {
		t.Errorf("a search that was given up: %v", err)
	}
}
