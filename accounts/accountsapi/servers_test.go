package accountsapi

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

func TestAMailServerIsReadWithThePortThatChoosesItsSecurity(t *testing.T) {
	for text, want := range map[string]Server{
		"mail.example.org":      {Host: "mail.example.org", Security: TLS},
		"mail.example.org:465":  {Host: "mail.example.org", Port: 465, Security: TLS},
		"mail.example.org:587":  {Host: "mail.example.org", Port: 587, Security: StartTLS},
		"mail.example.org:2525": {Host: "mail.example.org", Port: 2525, Security: TLS},
	} {
		if got, err := ParseServer(SMTP, text); err != nil || got != want {
			t.Errorf("ParseServer(%q) = %+v, %v, want %+v", text, got, err, want)
		}
	}
	for _, text := range []string{"", ":465", "mail.example.org:0", "mail.example.org:70000", "mail.example.org:smtp", "https://mail.example.org", "mail example"} {
		if got, err := ParseServer(SMTP, text); !errors.Is(err, ErrNoServer) {
			t.Errorf("ParseServer(%q) = %+v, %v", text, got, err)
		}
	}
}

func TestADAVServerIsReadAsAHostOrAnHTTPSAddress(t *testing.T) {
	const path = "/remote.php/dav/"
	for text, want := range map[string]string{
		"cloud.example.org":              "https://cloud.example.org" + path,
		"https://cloud.example.org/":     "https://cloud.example.org" + path,
		"cloud.example.org:8443":         "https://cloud.example.org:8443" + path,
		"https://cloud.example.org/dav/": "https://cloud.example.org/dav/",
	} {
		if got, err := ParseDAV(text, path); err != nil || got.URL != want {
			t.Errorf("ParseDAV(%q) = %+v, %v, want %s", text, got, err, want)
		}
	}
	const root = "https://dav.example.org/"
	if got, err := ParseDAV(root, ""); err != nil || got.URL != root {
		t.Errorf("without a path to go by, %s is read as %+v, %v", root, got, err)
	}
	for _, text := range []string{"", "http://cloud.example.org", urischeme.HTTPS, "cloud example"} {
		if got, err := ParseDAV(text, path); !errors.Is(err, ErrNoServer) {
			t.Errorf("ParseDAV(%q) = %+v, %v", text, got, err)
		}
	}
}

func TestAnAddressIsBare(t *testing.T) {
	if got, err := ParseAddress("ada@example.org"); err != nil || got != "ada@example.org" {
		t.Errorf("%q, %v", got, err)
	}
	for _, s := range []string{"", "ada", "Ada <ada@example.org>"} {
		if got, err := ParseAddress(s); err == nil {
			t.Errorf("%q is read as %q", s, got)
		}
	}
}

func TestTurningAServiceOnSaysWhichServersAreLacking(t *testing.T) {
	a := Account{Services: []Service{ServiceContacts}, CardDAV: DAV{URL: "https://dav.example.org/"}}
	if got := a.Lacking(); len(got) != 0 {
		t.Errorf("it lacks %v", got)
	}
	on := a.Turned(ServiceTodos, true).Turned(ServiceMail, true).Turned(ServiceCalendar, true)
	if !slices.Equal(on.Services, Services()) || !slices.Equal(on.Lacking(), []Protocol{IMAP, SMTP, CalDAV}) {
		t.Errorf("used for %v it lacks %v", on.Services, on.Lacking())
	}
	served := on.Served(Found{IMAP: Server{Host: "imap.example.org"}, SMTP: Server{Host: "smtp.example.org"}}, []Protocol{IMAP}).Called("ada")
	if !slices.Equal(served.Lacking(), []Protocol{SMTP, CalDAV}) || served.Mail.IMAP.Username != "ada" || served.CardDAV.Username != "ada" || served.CalDAV != (DAV{}) {
		t.Errorf("served: %+v", served)
	}
	if off := on.Turned(ServiceContacts, false); off.Uses(ServiceContacts) || off.CardDAV != a.CardDAV || !slices.Equal(a.Services, []Service{ServiceContacts}) {
		t.Errorf("turned off: %+v of %+v", off, a)
	}
}
