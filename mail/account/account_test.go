package account

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/security"
	"github.com/stubbedev/lys/secrets/client"
)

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
	cfg, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Accounts) != 2 {
		t.Fatalf("accounts %+v", cfg.Accounts)
	}
	work, home := cfg.Accounts[0], cfg.Accounts[1]
	if work.ID != "work" || work.Name != "Work" || work.Identity != (Identity{Name: "Ada", Address: "ada@example.org", Signature: "Ada Lovelace\n\tAnalyst"}) {
		t.Errorf("work %+v", work)
	}
	if got := work.Identities(); !slices.Equal(got, []Identity{work.Identity, {Name: "Ada (Lists)", Address: "lists@example.org"}, {Address: "countess@example.org", Signature: "The Countess"}}) {
		t.Errorf("work identities %+v", got)
	}
	if got := home.Identities(); len(got) != 1 || got[0] != home.Identity || home.Aliases != nil {
		t.Errorf("home identities %+v", got)
	}
	if work.IMAP != (Server{Host: "imap.example.org", Port: 993, Security: security.TLS, Username: "ada@example.org"}) {
		t.Errorf("work imap %+v", work.IMAP)
	}
	if work.SMTP != (Server{Host: "smtp.example.org", Port: 587, Security: security.StartTLS, Username: "ada"}) {
		t.Errorf("work smtp %+v", work.SMTP)
	}
	if !slices.Equal(work.Hide, []string{"Calendar", "Lists"}) || !work.Hides("Calendar") || work.Hides(Inbox) || home.Hide != nil || home.Hides("Calendar") {
		t.Errorf("work hides %q, home %q", work.Hide, home.Hide)
	}
	if !work.Watches("Lists") || !work.Watches(Inbox) || work.Watches("Calendar") {
		t.Errorf("work watches %q", work.Watch)
	}
	if !slices.Equal(work.Watch, []string{Inbox, "Lists"}) || work.Archive != "Archive" || work.Trash != "Bin" || work.Sent != "Sent Items" || work.Drafts != "Entwürfe" || work.InitialFetch != 200 || work.Poll != 5*time.Minute {
		t.Errorf("work folders and timing %+v", work)
	}
	if home.Name != "home" || home.IMAP.Port != 1993 || home.SMTP.Port != 465 || home.InitialFetch != DefaultInitialFetch || home.Poll != DefaultPoll || !slices.Equal(home.Watch, []string{Inbox}) {
		t.Errorf("home %+v", home)
	}
	if got := work.IMAP.Address(); got != "imap.example.org:993" {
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
		if _, err := Parse([]byte(doc)); err == nil {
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
		if cfg, err := Parse([]byte(doc)); !errors.Is(err, errNoAccountList) {
			t.Errorf("%s: %+v %v, want %v", name, cfg, err, errNoAccountList)
		}
	}
	cfg, err := Parse([]byte("accounts: []\n"))
	if err != nil || cfg.Accounts == nil || len(cfg.Accounts) != 0 {
		t.Fatalf("an empty accounts list: %+v %v", cfg, err)
	}
	data, err := Encode(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := Parse(data); err != nil || len(cfg.Accounts) != 0 {
		t.Fatalf("no accounts written as %q read back as %+v %v", data, cfg, err)
	}
}

func TestLoadTellsAMissingFileFromABrokenOne(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(filepath.Join(dir, "absent.yaml"))
	if err != nil || len(cfg.Accounts) != 0 {
		t.Fatalf("a missing file: %+v %v", cfg, err)
	}
	broken := filepath.Join(dir, "broken.yaml")
	if err := os.WriteFile(broken, []byte("accounts: ["), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(broken); err == nil || !strings.Contains(err.Error(), broken) {
		t.Fatalf("a broken file: %v", err)
	}
}

type keyring map[string][]byte

func key(attrs map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(attrs)) {
		b.WriteString(k + "=" + attrs[k] + ";")
	}
	return b.String()
}

func (k keyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	if attrs["account"] == "broken" {
		return nil, false, errors.New("bus down")
	}
	v, ok := k[key(attrs)]
	return v, ok, nil
}

func TestPasswordReadsTheAccountsItemAndNamesWhatIsMissing(t *testing.T) {
	k := keyring{key(Attributes("work", IMAP)): []byte("hunter2")}
	got, err := Password(context.Background(), k, "work", IMAP)
	if err != nil || string(got) != "hunter2" {
		t.Fatalf("password %q %v", got, err)
	}
	_, err = Password(context.Background(), k, "work", SMTP)
	if !errors.Is(err, client.ErrNoPassword) || !strings.Contains(err.Error(), "work") || !strings.Contains(err.Error(), "smtp") {
		t.Fatalf("a missing password: %v", err)
	}
	if _, err := Password(context.Background(), k, "broken", IMAP); err == nil || errors.Is(err, client.ErrNoPassword) || !strings.Contains(err.Error(), "bus down") {
		t.Fatalf("a failing keyring: %v", err)
	}
}

func TestEncodeRoundTripsEveryField(t *testing.T) {
	cfg, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(data)
	if err != nil {
		t.Fatalf("the encoded accounts do not parse: %v\n%s", err, data)
	}
	if !slices.EqualFunc(cfg.Accounts, again.Accounts, Account.Equal) {
		t.Fatalf("round trip %+v, want %+v", again.Accounts, cfg.Accounts)
	}
	if strings.Contains(string(data), "INBOX") {
		t.Errorf("INBOX is always watched, yet it was written:\n%s", data)
	}
}

func TestEncodeLeavesUnsetValuesToTheirDefaults(t *testing.T) {
	data, err := Encode(Config{Accounts: []Account{{
		ID: "new", Identity: Identity{Address: "me@new.example"},
		IMAP: Server{Host: "imap.new.example", Security: security.StartTLS}, SMTP: Server{Host: "smtp.new.example", Security: security.TLS},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Accounts[0]
	if a.Name != "new" || a.IMAP.Port != 143 || a.SMTP.Port != 465 || a.IMAP.Username != "me@new.example" || a.InitialFetch != DefaultInitialFetch || a.Poll != DefaultPoll {
		t.Errorf("defaults %+v", a)
	}
}

func TestEncodeRefusesWhatParseRefuses(t *testing.T) {
	for name, a := range map[string]Account{
		"id":       {ID: "Not An ID", Identity: Identity{Address: "a@b.example"}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}},
		"address":  {ID: "a", Identity: Identity{Address: "nobody"}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}},
		"host":     {ID: "a", Identity: Identity{Address: "a@b.example"}, SMTP: Server{Host: "h"}},
		"security": {ID: "a", Identity: Identity{Address: "a@b.example"}, IMAP: Server{Host: "h", Security: "plain"}, SMTP: Server{Host: "h"}},
		"alias":    {ID: "a", Identity: Identity{Address: "a@b.example"}, Aliases: []Identity{{Address: "a@b.example"}}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}},
	} {
		if data, err := Encode(Config{Accounts: []Account{a}}); err == nil {
			t.Errorf("%s: encoded an invalid account:\n%s", name, data)
		}
	}
	twice := Account{ID: "a", Identity: Identity{Address: "a@b.example"}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}}
	if _, err := Encode(Config{Accounts: []Account{twice, twice}}); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Errorf("two accounts of one id: %v", err)
	}
}

func TestSaveWritesAtomicallyAndPrivately(t *testing.T) {
	path := filepath.Join(t.TempDir(), mailapi.Program, FileName)
	cfg := Config{Accounts: []Account{{ID: "a", Identity: Identity{Address: "a@b.example"}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}}}}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
	loaded, err := Load(path)
	if err != nil || len(loaded.Accounts) != 1 || loaded.Accounts[0].ID != "a" {
		t.Fatalf("loaded %+v, %v", loaded, err)
	}
	if err := Save(path, Config{Accounts: []Account{{ID: "BAD"}}}); err == nil {
		t.Fatal("saved an invalid account")
	}
	if again, err := Load(path); err != nil || len(again.Accounts) != 1 {
		t.Fatalf("a refused save changed the file: %+v, %v", again, err)
	}
}

func TestSaveRefusesALinkedFile(t *testing.T) {
	dir := t.TempDir()
	managed := filepath.Join(dir, "generated.yaml")
	if err := os.WriteFile(managed, []byte("accounts: []\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, FileName)
	if err := os.Symlink(managed, path); err != nil {
		t.Fatal(err)
	}
	err := Save(path, Config{})
	if !errors.Is(err, ErrLinked) || !strings.Contains(err.Error(), path) {
		t.Fatalf("saving over a link: %v, want ErrLinked naming the file", err)
	}
	if target, err := os.Readlink(path); err != nil || target != managed {
		t.Fatalf("the link was replaced: %q, %v", target, err)
	}
}

func TestEncodeIsCanonical(t *testing.T) {
	sparse := Config{Accounts: []Account{{ID: "a", Identity: Identity{Address: "a@b.example"}, IMAP: Server{Host: "h"}, SMTP: Server{Host: "h"}}}}
	once, err := Encode(sparse)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(once)
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Encode(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if string(once) != string(twice) {
		t.Fatalf("encoding what was encoded changed it:\n%s\n---\n%s", once, twice)
	}
}

func TestEqualTellsAnyChangeOfAnAccount(t *testing.T) {
	cfg, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	work := cfg.Accounts[0]
	same := work
	same.Watch = slices.Clone(work.Watch)
	if !work.Equal(same) {
		t.Fatal("an account differs from its copy")
	}
	for name, change := range map[string]func(*Account){
		"a watched folder": func(a *Account) { a.Watch = append(slices.Clone(a.Watch), "More") },
		"the imap port":    func(a *Account) { a.IMAP.Port++ },
		"the name":         func(a *Account) { a.Name = "Other" },
		"the poll":         func(a *Account) { a.Poll++ },
		"a signature":      func(a *Account) { a.Identity.Signature += "!" },
		"an alias":         func(a *Account) { a.Aliases = a.Aliases[:1] },
	} {
		changed := work
		changed.Watch = slices.Clone(work.Watch)
		change(&changed)
		if work.Equal(changed) {
			t.Errorf("%s: a changed account is equal", name)
		}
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
	cfg, err := Parse([]byte(signingIn))
	if err != nil {
		t.Fatal(err)
	}
	gmail, office, own := cfg.Accounts[0], cfg.Accounts[1], cfg.Accounts[2]
	if gmail.OAuth == nil || gmail.OAuth.Provider.Name != "google" || gmail.OAuth.Client != (oauth.Client{ID: "123.apps.googleusercontent.com", Secret: "not-so-secret"}) {
		t.Fatalf("gmail signs in with %+v", gmail.OAuth)
	}
	if gmail.IMAP != (Server{Host: "imap.gmail.com", Port: 993, Security: security.TLS, Username: "ada@gmail.example"}) || gmail.SMTP != (Server{Host: "smtp.gmail.com", Port: 465, Security: security.TLS, Username: "ada@gmail.example"}) {
		t.Errorf("gmail's servers %+v %+v", gmail.IMAP, gmail.SMTP)
	}
	if office.OAuth.Provider.Name != "microsoft" || office.OAuth.Client.Secret != "" || office.IMAP.Host != "outlook.office365.com" || office.SMTP != (Server{Host: "smtp.office365.com", Port: 587, Security: security.StartTLS, Username: "ada@office.example"}) {
		t.Errorf("office %+v %+v %+v", office.OAuth, office.IMAP, office.SMTP)
	}
	if own.IMAP != (Server{Host: "imap.own.example", Port: 1993, Security: security.TLS, Username: "ada@own.example"}) || own.SMTP.Port != 587 {
		t.Errorf("servers given beside a provider %+v %+v", own.IMAP, own.SMTP)
	}
	data, err := Encode(cfg)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(data)
	if err != nil {
		t.Fatalf("the encoded sign-in accounts do not parse: %v\n%s", err, data)
	}
	if !maps.Equal(again.OAuthClients, cfg.OAuthClients) || !slices.EqualFunc(again.Accounts, cfg.Accounts, Account.Equal) {
		t.Fatalf("round trip %+v, want %+v", again, cfg)
	}
}

func TestParseRefusesASignInWithoutItsClient(t *testing.T) {
	account := "accounts:\n  - id: gmail\n    identity: {address: a@x}\n    oauth: google\n"
	_, err := Parse([]byte(account))
	if !errors.Is(err, ErrNoClient) || !strings.Contains(err.Error(), "oauth-clients.google.client-id") || !strings.Contains(err.Error(), "account gmail") {
		t.Fatalf("a sign-in account without a client: %v", err)
	}
	for name, doc := range map[string]string{
		"another provider's client": "oauth-clients:\n  microsoft: {client-id: x}\n" + account,
		"an empty client id":        "oauth-clients:\n  google: {client-id: ''}\n" + account,
		"a padded client id":        "oauth-clients:\n  google: {client-id: ' x'}\n" + account,
		"an unknown provider":       "oauth-clients:\n  google: {client-id: x}\naccounts:\n  - id: y\n    identity: {address: a@x}\n    oauth: yahoo\n",
		"an unknown client":         "oauth-clients:\n  yahoo: {client-id: x}\naccounts: []\n",
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if _, err := Parse([]byte("oauth-clients:\n  google: {client-id: x}\n" + account)); err != nil {
		t.Errorf("a sign-in account with its client: %v", err)
	}
}

func TestAnAccountSendsAsEachOfItsIdentitiesAndNoOther(t *testing.T) {
	cfg, err := Parse([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	work := cfg.Accounts[0]
	if id, ok := work.IdentityOf("Lists@Example.org"); !ok || id.Name != "Ada (Lists)" {
		t.Errorf("an alias by its address in other case: %+v %t", id, ok)
	}
	if id, ok := work.IdentityOf("ada@example.org"); !ok || id != work.Identity {
		t.Errorf("the primary identity: %+v %t", id, ok)
	}
	if _, ok := work.IdentityOf("me@home.example"); ok {
		t.Error("another account's address is this account's identity")
	}
}

func TestEveryProviderHasAServerOfEachProtocolAndAnyOtherNone(t *testing.T) {
	for _, p := range oauth.All() {
		for _, proto := range []Protocol{IMAP, SMTP} {
			s, err := DefaultServer(p, proto)
			if err != nil {
				t.Errorf("%s %s: %v", p.Name, proto, err)
				continue
			}
			parsed, err := parseServer(proto, rawServerOf(s), "")
			if err != nil || parsed != s || s.Port == 0 {
				t.Errorf("%s %s: %+v reads back as %+v, %v", p.Name, proto, s, parsed, err)
			}
		}
	}
	for _, proto := range []Protocol{IMAP, SMTP} {
		for _, sec := range security.Securities() {
			if _, err := parseServer(proto, rawServer{Host: "h", Security: string(sec)}, ""); err != nil {
				t.Errorf("%s over %s has no default port: %v", proto, sec, err)
			}
		}
	}
	if _, err := DefaultServer(oauth.Provider{Name: "nobody"}, IMAP); err == nil || !strings.Contains(err.Error(), "nobody") {
		t.Errorf("a provider with no servers: %v", err)
	}
	google, _ := oauth.Lookup("google")
	if _, err := DefaultServer(google, Protocol("pop3")); err == nil || !strings.Contains(err.Error(), "pop3") {
		t.Errorf("a protocol google has no server of: %v", err)
	}
}

func TestOnlyGmailSavesWhatItSends(t *testing.T) {
	cfg, err := Parse([]byte(signingIn))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false, false} {
		if got := cfg.Accounts[i].ServerSavesSent(); got != want {
			t.Errorf("account %s saves what it sends: %t, want %t", cfg.Accounts[i].ID, got, want)
		}
	}
}
