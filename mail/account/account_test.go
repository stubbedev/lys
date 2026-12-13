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
