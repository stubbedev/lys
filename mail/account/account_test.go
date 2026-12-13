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
)

const full = `
accounts:
  - id: work
    name: Work
    identity: {name: Ada, address: ada@example.org}
    imap: {host: imap.example.org}
    smtp: {host: smtp.example.org, security: starttls, username: ada}
    watch: [Lists, inbox]
    archive: Archive
    trash: Bin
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
	if work.ID != "work" || work.Name != "Work" || work.Identity != (Identity{Name: "Ada", Address: "ada@example.org"}) {
		t.Errorf("work %+v", work)
	}
	if work.IMAP != (Server{Host: "imap.example.org", Port: 993, Security: TLS, Username: "ada@example.org"}) {
		t.Errorf("work imap %+v", work.IMAP)
	}
	if work.SMTP != (Server{Host: "smtp.example.org", Port: 587, Security: StartTLS, Username: "ada"}) {
		t.Errorf("work smtp %+v", work.SMTP)
	}
	if !slices.Equal(work.Watch, []string{Inbox, "Lists"}) || work.Archive != "Archive" || work.Trash != "Bin" || work.InitialFetch != 200 || work.Poll != 5*time.Minute {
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
		"fetch":            "accounts:\n  - id: a\n    initial-fetch: 0\n    " + base,
		"short poll":       "accounts:\n  - id: a\n    poll: 1s\n    " + base,
		"bad trash":        "accounts:\n  - id: a\n    trash: \"a\\nb\"\n    " + base,
		"not yaml":         "accounts: [",
		"accounts not seq": "accounts: 3",
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
	if cfg, err := Parse(nil); err != nil || len(cfg.Accounts) != 0 {
		t.Errorf("an empty file: %+v %v", cfg, err)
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
	if !errors.Is(err, ErrNoPassword) || !strings.Contains(err.Error(), "work") || !strings.Contains(err.Error(), "smtp") {
		t.Fatalf("a missing password: %v", err)
	}
	if _, err := Password(context.Background(), k, "broken", IMAP); err == nil || errors.Is(err, ErrNoPassword) || !strings.Contains(err.Error(), "bus down") {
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
	if !slices.EqualFunc(cfg.Accounts, again.Accounts, func(a, b Account) bool {
		return slices.Equal(a.Watch, b.Watch) && a.ID == b.ID && a.Name == b.Name && a.Identity == b.Identity && a.IMAP == b.IMAP && a.SMTP == b.SMTP && a.Archive == b.Archive && a.Trash == b.Trash && a.InitialFetch == b.InitialFetch && a.Poll == b.Poll
	}) {
		t.Fatalf("round trip %+v, want %+v", again.Accounts, cfg.Accounts)
	}
	if strings.Contains(string(data), "INBOX") {
		t.Errorf("INBOX is always watched, yet it was written:\n%s", data)
	}
}

func TestEncodeLeavesUnsetValuesToTheirDefaults(t *testing.T) {
	data, err := Encode(Config{Accounts: []Account{{
		ID: "new", Identity: Identity{Address: "me@new.example"},
		IMAP: Server{Host: "imap.new.example", Security: StartTLS}, SMTP: Server{Host: "smtp.new.example", Security: TLS},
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
	path := filepath.Join(t.TempDir(), "lys-mail", FileName)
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
	} {
		changed := work
		changed.Watch = slices.Clone(work.Watch)
		change(&changed)
		if work.Equal(changed) {
			t.Errorf("%s: a changed account is equal", name)
		}
	}
}
