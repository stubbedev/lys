package accountsapi

import (
	"slices"
	"strings"
	"testing"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAnIDIsMadeOfTheNamesWords(t *testing.T) {
	for name, want := range map[string]ID{
		"Work":                   "work",
		"  Ada's  Mail (2) ":     "ada-s-mail-2",
		"ada@example.org":        "ada-example-org",
		"Ærø":                    "r",
		strings.Repeat("x", 100): ID(strings.Repeat("x", maxID)),
	} {
		if got, err := IDFor(name); err != nil || got != want {
			t.Errorf("IDFor(%q) = %q, %v, want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"", "  ", "日本"} {
		if got, err := IDFor(name); err == nil {
			t.Errorf("IDFor(%q) = %q", name, got)
		}
	}
}

func TestNamesOnTheWireAreParsedOrRefused(t *testing.T) {
	for _, s := range Services() {
		if got, err := ParseService(string(s)); err != nil || got != s {
			t.Errorf("service %q: %q, %v", s, got, err)
		}
	}
	for _, s := range States() {
		if got, err := ParseState(string(s)); err != nil || got != s {
			t.Errorf("state %q: %q, %v", s, got, err)
		}
	}
	for _, p := range Protocols() {
		if got, err := ParseProtocol(string(p)); err != nil || got != p || !slices.Contains(Services(), p.Service()) {
			t.Errorf("protocol %q: %q, %v, of %q", p, got, err, p.Service())
		}
	}
	_, service := ParseService("news")
	_, state := ParseState("fine")
	_, protocol := ParseProtocol("pop3")
	_, id := ParseID("Bad_Id")
	for name, err := range map[string]error{"service": service, "state": state, "protocol": protocol, "id": id} {
		if err == nil {
			t.Errorf("an unknown %s was parsed", name)
		}
	}
}

func TestTheModelTravelsOnTheBus(t *testing.T) {
	for _, v := range []any{Account{}, Status{}, Token{}, OAuthClient{}, Found{}} {
		if sig := dbus.SignatureOf(v).String(); sig == "" || strings.ContainsRune(sig, 'v') {
			t.Errorf("%T travels as %q", v, sig)
		}
	}
}

func account() Account {
	return Account{
		ID: "work", Name: "Work", Identity: Identity{Address: "ada@example.org"},
		Aliases: []Identity{{Name: "Lists", Address: "lists@example.org"}, {Address: "b@example.org"}}, Services: []Service{ServiceMail},
		Mail: MailSettings{IMAP: Server{Host: "imap.example.org", Port: 993}, Watch: []string{Inbox}, Poll: 1},
	}
}

func TestEqualTellsAnyChangeOfAnAccount(t *testing.T) {
	if !account().Equal(account()) {
		t.Fatal("an account differs from its copy")
	}
	for name, change := range map[string]func(*Account){
		"a watched folder": func(a *Account) { a.Mail.Watch = append(a.Mail.Watch, "More") },
		"the imap port":    func(a *Account) { a.Mail.IMAP.Port++ },
		"the name":         func(a *Account) { a.Name = "Other" },
		"the poll":         func(a *Account) { a.Mail.Poll++ },
		"a signature":      func(a *Account) { a.Identity.Signature += "!" },
		"an alias":         func(a *Account) { a.Aliases = a.Aliases[:1] },
		"a service":        func(a *Account) { a.Services = append(a.Services, ServiceTodos) },
	} {
		changed := account()
		change(&changed)
		if account().Equal(changed) {
			t.Errorf("%s: a changed account is equal", name)
		}
	}
}

func TestAnAccountIsEachOfItsIdentitiesAndNoOther(t *testing.T) {
	if id, ok := account().IdentityOf("Lists@Example.org"); !ok || id.Name != "Lists" {
		t.Errorf("an alias by its address in other case: %+v %t", id, ok)
	}
	if id, ok := account().IdentityOf("ada@example.org"); !ok || id != account().Identity {
		t.Errorf("the primary identity: %+v %t", id, ok)
	}
	if _, ok := account().IdentityOf("me@home.example"); ok {
		t.Error("another account's address is this account's identity")
	}
}

func TestUsingLeavesOutTheAccountsOfOtherServices(t *testing.T) {
	all := []Account{account(), {ID: "calendars", Services: []Service{ServiceCalendar}}}
	if got := Using(all, ServiceCalendar); len(got) != 1 || got[0].ID != "calendars" || len(all) != 2 || all[0].ID != "work" {
		t.Fatalf("accounts with calendars %+v of %+v", got, all)
	}
}

func TestWhatWasTriedIsSaid(t *testing.T) {
	got := NotFound{
		{Where: "https://autoconfig.example.org", Error: "no such host"}, {Where: "_imaps._tcp.example.org"}, {Where: "_submissions._tcp.example.org", Found: true},
	}.Error()
	if want := "https://autoconfig.example.org: no such host\n_imaps._tcp.example.org: nothing there\n_submissions._tcp.example.org: found"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
