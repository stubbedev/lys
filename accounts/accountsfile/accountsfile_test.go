package accountsfile

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
)

var onlyMail = []accountsapi.Service{accountsapi.ServiceMail}

const full = `
accounts:
  - id: work
    name: Work
    identity:
      name: Ada
      address: ada@example.org
      signature: "Ada Lovelace\n\tAnalyst"
    aliases:
      - {name: Ada (Lists), address: lists@example.org}
      - {address: countess@example.org, signature: The Countess}
    imap: {host: imap.example.org}
    smtp: {host: smtp.example.org, security: starttls, username: ada}
    watch: [Lists, inbox]
    hide: [Calendar, Lists]
    archive: Archive
    trash: Bin
    sent: Sent Items
    drafts: Entwürfe
    initial-fetch: 200
    poll: 5m
  - id: home
    identity: {address: me@home.example}
    imap: {host: mail.home.example, port: 1993}
    smtp: {host: mail.home.example}
`

func TestParseReadsEveryFieldWithItsDefaults(t *testing.T) {
	cfg, err := Parse(provider.Known, []byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Accounts) != 2 {
		t.Fatalf("accounts %+v", cfg.Accounts)
	}
	work, home := cfg.Accounts[0], cfg.Accounts[1]
	if work.ID != "work" || work.Name != "Work" || work.Identity != (accountsapi.Identity{Name: "Ada", Address: "ada@example.org", Signature: "Ada Lovelace\n\tAnalyst"}) {
		t.Errorf("work %+v", work)
	}
	if got := work.Identities(); !slices.Equal(got, []accountsapi.Identity{work.Identity, {Name: "Ada (Lists)", Address: "lists@example.org"}, {Address: "countess@example.org", Signature: "The Countess"}}) {
		t.Errorf("work identities %+v", got)
	}
	if got := home.Identities(); len(got) != 1 || got[0] != home.Identity || home.Aliases != nil {
		t.Errorf("home identities %+v", got)
	}
	if work.Mail.IMAP != (accountsapi.Server{Host: "imap.example.org", Port: 993, Security: accountsapi.TLS, Username: "ada@example.org"}) {
		t.Errorf("work imap %+v", work.Mail.IMAP)
	}
	if work.Mail.SMTP != (accountsapi.Server{Host: "smtp.example.org", Port: 587, Security: accountsapi.StartTLS, Username: "ada"}) {
		t.Errorf("work smtp %+v", work.Mail.SMTP)
	}
	if !slices.Equal(work.Mail.Hide, []string{"Calendar", "Lists"}) || !work.Mail.Hides("Calendar") || work.Mail.Hides(accountsapi.Inbox) || home.Mail.Hide != nil || home.Mail.Hides("Calendar") {
		t.Errorf("work hides %q, home %q", work.Mail.Hide, home.Mail.Hide)
	}
	if !work.Mail.Watches("Lists") || !work.Mail.Watches(accountsapi.Inbox) || work.Mail.Watches("Calendar") {
		t.Errorf("work watches %q", work.Mail.Watch)
	}
	if !slices.Equal(work.Mail.Watch, []string{accountsapi.Inbox, "Lists"}) || work.Mail.Archive != "Archive" || work.Mail.Trash != "Bin" || work.Mail.Sent != "Sent Items" || work.Mail.Drafts != "Entwürfe" || work.Mail.InitialFetch != 200 || work.Mail.Poll != 5*time.Minute {
		t.Errorf("work folders and timing %+v", work)
	}
	if home.Name != "home" || home.Mail.IMAP.Port != 1993 || home.Mail.SMTP.Port != 465 || home.Mail.InitialFetch != DefaultInitialFetch || home.Mail.Poll != DefaultPoll || !slices.Equal(home.Mail.Watch, []string{accountsapi.Inbox}) {
		t.Errorf("home %+v", home)
	}
	if got := work.Mail.IMAP.Address(); got != "imap.example.org:993" {
		t.Errorf("address %q", got)
	}
}

func TestParseRefusesWhatIsWrong(t *testing.T) {
	base := "identity: {address: a@x}\n    imap: {host: h}\n    smtp: {host: h}\n"
	for name, doc := range map[string]string{
		"unknown key":      "accounts:\n  - id: a\n    colour: red\n    " + base,
		"bad id":           "accounts:\n  - id: Bad_Id\n    " + base,
		"no id":            "accounts:\n  - " + base,
		"duplicate id":     "accounts:\n  - id: a\n    " + base + "  - id: a\n    " + base,
		"bad address":      "accounts:\n  - id: a\n    identity: {address: not an address}\n    imap: {host: h}\n    smtp: {host: h}\n",
		"named address":    "accounts:\n  - id: a\n    identity: {address: 'Ada <a@x>'}\n    imap: {host: h}\n    smtp: {host: h}\n",
		"no host":          "accounts:\n  - id: a\n    identity: {address: a@x}\n    imap: {}\n    smtp: {host: h}\n",
		"plain security":   "accounts:\n  - id: a\n    identity: {address: a@x}\n    imap: {host: h, security: none}\n    smtp: {host: h}\n",
		"port":             "accounts:\n  - id: a\n    identity: {address: a@x}\n    imap: {host: h, port: 70000}\n    smtp: {host: h}\n",
		"watched twice":    "accounts:\n  - id: a\n    watch: [x, x]\n    " + base,
		"empty watch":      "accounts:\n  - id: a\n    watch: ['']\n    " + base,
		"hidden twice":     "accounts:\n  - id: a\n    hide: [x, x]\n    " + base,
		"empty hide":       "accounts:\n  - id: a\n    hide: ['']\n    " + base,
		"hidden inbox":     "accounts:\n  - id: a\n    hide: [Inbox]\n    " + base,
		"fetch":            "accounts:\n  - id: a\n    initial-fetch: 0\n    " + base,
		"short poll":       "accounts:\n  - id: a\n    poll: 1s\n    " + base,
		"bad trash":        "accounts:\n  - id: a\n    trash: \"a\\nb\"\n    " + base,
		"bad drafts":       "accounts:\n  - id: a\n    drafts: \"a\\rb\"\n    " + base,
		"not yaml":         "accounts: [",
		"alias twice":      "accounts:\n  - id: a\n    aliases: [{address: b@x}, {address: B@x}]\n    " + base,
		"alias of primary": "accounts:\n  - id: a\n    aliases: [{address: A@x}]\n    " + base,
		"alias address":    "accounts:\n  - id: a\n    aliases: [{address: 'B <b@x>'}]\n    " + base,
		"long signature":   "accounts:\n  - id: a\n    identity: {address: a@x, signature: " + strings.Repeat("s", MaxSignature+1) + "}\n    imap: {host: h}\n    smtp: {host: h}\n",
		"control in sig":   "accounts:\n  - id: a\n    aliases: [{address: b@x, signature: \"a\\u0007\"}]\n    " + base,
		"newline in name":  "accounts:\n  - id: a\n    identity: {address: a@x, name: \"A\\nB\"}\n    imap: {host: h}\n    smtp: {host: h}\n",
		"accounts not seq": "accounts: 3",
	} {
		if _, err := Parse(provider.Known, []byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

func TestParseReadsNoAccountsOnlyFromAnEmptyList(t *testing.T) {
	for name, doc := range map[string]string{
		"an empty file":         "",
		"blank lines":           "\n  \n",
		"a comment":             "# accounts\n",
		"no accounts key":       "oauth-clients:\n  google: {client-id: x}\n",
		"a null accounts list":  "accounts:\n",
		"an explicit null list": "accounts: null\n",
	} {
		if cfg, err := Parse(provider.Known, []byte(doc)); !errors.Is(err, errNoAccountList) {
			t.Errorf("%s: %+v %v, want %v", name, cfg, err, errNoAccountList)
		}
	}
	cfg, err := Parse(provider.Known, []byte("accounts: []\n"))
	if err != nil || cfg.Accounts == nil || len(cfg.Accounts) != 0 {
		t.Fatalf("an empty accounts list: %+v %v", cfg, err)
	}
	data, err := Encode(provider.Known, Config{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := Parse(provider.Known, data); err != nil || len(cfg.Accounts) != 0 {
		t.Fatalf("no accounts written as %q read back as %+v %v", data, cfg, err)
	}
}

func TestEncodeRoundTripsEveryField(t *testing.T) {
	cfg, err := Parse(provider.Known, []byte(full))
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(provider.Known, cfg)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(provider.Known, data)
	if err != nil {
		t.Fatalf("the encoded accounts do not parse: %v\n%s", err, data)
	}
	if !slices.EqualFunc(cfg.Accounts, again.Accounts, accountsapi.Account.Equal) {
		t.Fatalf("round trip %+v, want %+v", again.Accounts, cfg.Accounts)
	}
	if strings.Contains(string(data), "INBOX") {
		t.Errorf("INBOX is always watched, yet it was written:\n%s", data)
	}
}

func TestEncodeLeavesUnsetValuesToTheirDefaults(t *testing.T) {
	data, err := Encode(provider.Known, Config{Accounts: []accountsapi.Account{{
		ID: "new", Identity: accountsapi.Identity{Address: "me@new.example"},
		Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "imap.new.example", Security: accountsapi.StartTLS}, SMTP: accountsapi.Server{Host: "smtp.new.example", Security: accountsapi.TLS}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(provider.Known, data)
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Accounts[0]
	if a.Name != "new" || a.Mail.IMAP.Port != 143 || a.Mail.SMTP.Port != 465 || a.Mail.IMAP.Username != "me@new.example" || a.Mail.InitialFetch != DefaultInitialFetch || a.Mail.Poll != DefaultPoll {
		t.Errorf("defaults %+v", a)
	}
}

func TestEncodeRefusesWhatParseRefuses(t *testing.T) {
	for name, a := range map[string]accountsapi.Account{
		"id":       {ID: "Not An ID", Identity: accountsapi.Identity{Address: "a@b.example"}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h"}, SMTP: accountsapi.Server{Host: "h"}}},
		"address":  {ID: "a", Identity: accountsapi.Identity{Address: "nobody"}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h"}, SMTP: accountsapi.Server{Host: "h"}}},
		"host":     {ID: "a", Identity: accountsapi.Identity{Address: "a@b.example"}, Services: onlyMail, Mail: accountsapi.MailSettings{SMTP: accountsapi.Server{Host: "h"}}},
		"security": {ID: "a", Identity: accountsapi.Identity{Address: "a@b.example"}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h", Security: "plain"}, SMTP: accountsapi.Server{Host: "h"}}},
		"alias":    {ID: "a", Identity: accountsapi.Identity{Address: "a@b.example"}, Aliases: []accountsapi.Identity{{Address: "a@b.example"}}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h"}, SMTP: accountsapi.Server{Host: "h"}}},
	} {
		if data, err := Encode(provider.Known, Config{Accounts: []accountsapi.Account{a}}); err == nil {
			t.Errorf("%s: encoded an invalid account:\n%s", name, data)
		}
	}
	twice := accountsapi.Account{ID: "a", Identity: accountsapi.Identity{Address: "a@b.example"}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h"}, SMTP: accountsapi.Server{Host: "h"}}}
	if _, err := Encode(provider.Known, Config{Accounts: []accountsapi.Account{twice, twice}}); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Errorf("two accounts of one id: %v", err)
	}
}

func TestEncodeIsCanonical(t *testing.T) {
	sparse := Config{Accounts: []accountsapi.Account{{ID: "a", Identity: accountsapi.Identity{Address: "a@b.example"}, Services: onlyMail, Mail: accountsapi.MailSettings{IMAP: accountsapi.Server{Host: "h"}, SMTP: accountsapi.Server{Host: "h"}}}}}
	once, err := Encode(provider.Known, sparse)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(provider.Known, once)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Encode(provider.Known, parsed)
	if err != nil {
		t.Fatal(err)
	}
	if string(once) != string(twice) {
		t.Fatalf("encoding what was encoded changed it:\n%s\n---\n%s", once, twice)
	}
}

const signingIn = `
oauth-clients:
  google: {client-id: 123.apps.googleusercontent.com, client-secret: not-so-secret}
  microsoft: {client-id: 00000000-1111-2222-3333-444444444444}
accounts:
  - id: gmail
    identity: {address: ada@gmail.example}
    oauth: google
  - id: office
    identity: {address: ada@office.example}
    oauth: microsoft
  - id: own
    identity: {address: ada@own.example}
    oauth: google
    imap: {host: imap.own.example, port: 1993}
    smtp: {host: smtp.own.example, security: starttls}
`

func TestParseReadsSignInAccountsWithTheirProvidersServers(t *testing.T) {
	cfg, err := Parse(provider.Known, []byte(signingIn))
	if err != nil {
		t.Fatal(err)
	}
	gmail, office, own := cfg.Accounts[0], cfg.Accounts[1], cfg.Accounts[2]
	if gmail.Provider != "google" || cfg.OAuthClients["google"] != (provider.Client{ID: "123.apps.googleusercontent.com", Secret: "not-so-secret"}) {
		t.Fatalf("gmail signs in with %+v", gmail.Provider)
	}
	if gmail.Mail.IMAP != (accountsapi.Server{Host: "imap.gmail.com", Port: 993, Security: accountsapi.TLS, Username: "ada@gmail.example"}) || gmail.Mail.SMTP != (accountsapi.Server{Host: "smtp.gmail.com", Port: 465, Security: accountsapi.TLS, Username: "ada@gmail.example"}) {
		t.Errorf("gmail's servers %+v %+v", gmail.Mail.IMAP, gmail.Mail.SMTP)
	}
	if office.Provider != "microsoft" || office.Mail.IMAP.Host != "outlook.office365.com" || office.Mail.SMTP != (accountsapi.Server{Host: "smtp.office365.com", Port: 587, Security: accountsapi.StartTLS, Username: "ada@office.example"}) {
		t.Errorf("office %+v %+v %+v", office.Provider, office.Mail.IMAP, office.Mail.SMTP)
	}
	if own.Mail.IMAP != (accountsapi.Server{Host: "imap.own.example", Port: 1993, Security: accountsapi.TLS, Username: "ada@own.example"}) || own.Mail.SMTP.Port != 587 {
		t.Errorf("servers given beside a provider %+v %+v", own.Mail.IMAP, own.Mail.SMTP)
	}
	data, err := Encode(provider.Known, cfg)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(provider.Known, data)
	if err != nil {
		t.Fatalf("the encoded sign-in accounts do not parse: %v\n%s", err, data)
	}
	if !maps.Equal(again.OAuthClients, cfg.OAuthClients) || !slices.EqualFunc(again.Accounts, cfg.Accounts, accountsapi.Account.Equal) {
		t.Fatalf("round trip %+v, want %+v", again, cfg)
	}
}

func parseOne(t *testing.T, account string) accountsapi.Account {
	t.Helper()
	cfg, err := Parse(provider.Known, []byte("accounts:\n  - {id: a, identity: {address: a@x.example}, "+account+"}\n"))
	if err != nil {
		t.Fatalf("%s: %v", account, err)
	}
	return cfg.Accounts[0]
}

func TestAnAccountIsUsedForTheServicesItNames(t *testing.T) {
	const own = "imap: {host: h}, smtp: {host: h}"
	for account, want := range map[string][]accountsapi.Service{
		own:                           onlyMail,
		"services: [], " + own:        {},
		"services: [mail], " + own:    onlyMail,
		"services: [], oauth: google": {},
		"services: [todos, mail, calendar, contacts], provider: google":                                   accountsapi.Services(),
		"services: [todos, calendar], provider: microsoft":                                                {accountsapi.ServiceCalendar, accountsapi.ServiceTodos},
		"services: [contacts], carddav: {url: 'https://dav.x.example/'}":                                  {accountsapi.ServiceContacts},
		"services: [calendar], caldav: {url: 'http://localhost:5232/a/'}":                                 {accountsapi.ServiceCalendar},
		"services: [calendar], provider: nextcloud, caldav: {url: 'https://c.x.example/remote.php/dav/'}": {accountsapi.ServiceCalendar},
	} {
		a := parseOne(t, account)
		if !slices.Equal(a.Services, want) {
			t.Errorf("%s: used for %q, want %q", account, a.Services, want)
		}
		data, err := Encode(provider.Known, Config{Accounts: []accountsapi.Account{a}})
		if err != nil {
			t.Fatal(err)
		}
		if again, err := Parse(provider.Known, data); err != nil || !again.Accounts[0].Equal(a) {
			t.Errorf("%s: written as\n%s\nand read back as %+v, %v", account, data, again.Accounts, err)
		}
	}
}

func TestParseRefusesAServiceItCannotReach(t *testing.T) {
	for account, says := range map[string]string{
		"services: [news], provider: google":                                "news",
		"services: [mail, mail], provider: google":                          "twice",
		"services: [mail], provider: nextcloud":                             "imap host",
		"services: [calendar], provider: nextcloud":                         "calendar",
		"services: [contacts], caldav: {url: 'https://dav.x.example/'}":     "contacts",
		"services: [calendar], caldav: {url: 'http://dav.x.example/'}":      "https",
		"services: [calendar], caldav: {url: 'https://a:b@dav.x.example/'}": "https",
		"services: [calendar], caldav: {username: a}":                       "caldav url",
		"provider: google, oauth: google":                                   "former name",
		"provider: example":                                                 "want google",
		"oauth: fastmail":                                                   "want google, microsoft",
	} {
		_, err := Parse(provider.Known, []byte("accounts:\n  - {id: a, identity: {address: a@x.example}, "+account+"}\n"))
		if err == nil || !strings.Contains(err.Error(), says) || !strings.Contains(err.Error(), "account a") {
			t.Errorf("%s: %v, want an error on %q", account, err, says)
		}
	}
}

func TestAnAccountOfAKnownProviderIsWrittenWithoutItsServers(t *testing.T) {
	data, err := Encode(provider.Known, Config{Accounts: []accountsapi.Account{parseOne(t, "provider: fastmail, services: [mail, calendar]")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, unwanted := range []string{"imap", "smtp", "caldav", "username", "oauth"} {
		if strings.Contains(string(data), unwanted) {
			t.Errorf("%s was written though the provider says it:\n%s", unwanted, data)
		}
	}
}

func TestParseReadsAnAccountWhoseClientIsNotSet(t *testing.T) {
	if a := parseOne(t, "oauth: google"); a.Provider != "google" {
		t.Fatalf("provider %q", a.Provider)
	}
	for name, doc := range map[string]string{
		"an empty client id":  "oauth-clients:\n  google: {client-id: ''}\naccounts: []\n",
		"a padded client id":  "oauth-clients:\n  google: {client-id: ' x'}\naccounts: []\n",
		"an unknown client":   "oauth-clients:\n  yahoo: {client-id: x}\naccounts: []\n",
		"a nameless provider": "oauth-clients:\n  '': {client-id: x}\naccounts: []\n",
	} {
		if _, err := Parse(provider.Known, []byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(full))
	f.Add([]byte(signingIn))
	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := Parse(provider.Known, data)
		if err != nil {
			return
		}
		written, err := Encode(provider.Known, cfg)
		if err != nil {
			t.Fatalf("what was read cannot be written: %v", err)
		}
		again, err := Parse(provider.Known, written)
		if err != nil || !slices.EqualFunc(again.Accounts, cfg.Accounts, accountsapi.Account.Equal) {
			t.Fatalf("read back as %+v, %v, want %+v\n%s", again.Accounts, err, cfg.Accounts, written)
		}
	})
}
