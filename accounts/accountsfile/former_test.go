package accountsfile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
)

const withFormerKeys = `# mine
accounts:
  - id: work   # the first

    identity: {address: ada@example.org, name: Zoë}
    oauth: "google"
    poll: 1h30m0s # now and then
  - {id: home, name: Größe, poll: '90s', identity: {address: me@home.example}, oauth: google}
  - id: rest
    identity: {address: me@rest.example}
    provider: google
    poll:
`

const withTheirNamesNow = `# mine
accounts:
  - id: work   # the first

    identity: {address: ada@example.org, name: Zoë}
    provider: google
    poll-minutes: 90 # now and then
  - {id: home, name: Größe, poll-minutes: 2, identity: {address: me@home.example}, provider: google}
  - id: rest
    identity: {address: me@rest.example}
    provider: google
    poll-minutes:
`

func TestFormerKeysAreRenamedOnceAndNothingElseIsTouched(t *testing.T) {
	s := storeIn(t, t.TempDir())
	write(t, s.File, withFormerKeys)
	before, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []time.Duration{90 * time.Minute, 2 * time.Minute, DefaultPoll} {
		if a := before.Accounts[i]; a.Mail.Poll != want || a.Provider != "google" {
			t.Errorf("%s polls every %v at %s, want %v at google", a.ID, a.Mail.Poll, a.Provider, want)
		}
	}
	renamed, err := s.RenameKeys()
	if err != nil || len(renamed) != 5 {
		t.Fatalf("renamed %v, %v, want 5 keys", renamed, err)
	}
	if got := renamed[1].String(); got != "line 7: poll-minutes: 90, was poll: 1h30m0s" {
		t.Errorf("the second one is told as %q", got)
	}
	if data, err := os.ReadFile(s.File); err != nil || string(data) != withTheirNamesNow {
		t.Errorf("the file holds %v\n%s", err, data)
	}
	wantAccounts(t, s, 3)
	if again, err := s.RenameKeys(); err != nil || len(again) != 0 {
		t.Errorf("renamed again: %v, %v", again, err)
	}
}

func TestALinkWithFormerKeysIsReadAndLeftToWhoMadeIt(t *testing.T) {
	for name, link := range map[string]func(s Store, generated string) error{
		"the file": func(s Store, generated string) error {
			return errors.Join(os.MkdirAll(filepath.Dir(s.File), 0o700), os.Symlink(generated, s.File))
		},
		"its directory": func(s Store, generated string) error {
			return os.Symlink(filepath.Dir(generated), filepath.Dir(s.File))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, generated := storeIn(t, t.TempDir()), filepath.Join(t.TempDir(), FileName)
			write(t, generated, withFormerKeys)
			if err := link(s, generated); err != nil {
				t.Fatal(err)
			}
			wantAccounts(t, s, 3)
			renamed, err := s.RenameKeys()
			if len(renamed) != 0 || !errors.Is(err, accountsapi.ErrLinked) || !strings.Contains(err.Error(), "poll-minutes: 90, was poll: 1h30m0s") {
				t.Errorf("renamed %v, %v, want ErrLinked that names the keys", renamed, err)
			}
			if data, err := os.ReadFile(generated); err != nil || string(data) != withFormerKeys {
				t.Errorf("the linked file holds %v\n%s", err, data)
			}
		})
	}
}

func TestAFormerKeyThatCannotBeRenamedIsAMistakeThatNamesTheNewOne(t *testing.T) {
	for account, says := range map[string]string{
		"poll: often":               "line 2: poll: often is poll-minutes now",
		"poll: -5m":                 "want a whole number of minutes",
		"poll: 5m, poll-minutes: 5": "poll-minutes",
		`poll: "5\u006d"`:           "write poll-minutes: 5 in place of",
		"oauth: example":            provider.Known.NameList(),
	} {
		s := storeIn(t, t.TempDir())
		file := "accounts:\n  - {id: a, identity: {address: a@x.example}, imap: {host: h}, smtp: {host: h}, " + account + "}\n"
		write(t, s.File, file)
		if _, err := s.Load(); !errors.Is(err, accountsapi.ErrBadFile) || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want ErrBadFile with %q", account, err, says)
		}
	}
}
