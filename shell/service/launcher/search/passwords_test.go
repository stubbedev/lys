package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logtest"
)

// fakeKeyring is a login collection; an item it does not hold is gone.
type fakeKeyring struct {
	items   []KeyringItem
	secrets map[string]string
	err     error
	reads   []string
}

func (k *fakeKeyring) Items(context.Context) ([]KeyringItem, error) { return k.items, k.err }

func (k *fakeKeyring) Secret(_ context.Context, id string) ([]byte, error) {
	k.reads = append(k.reads, id)
	s, ok := k.secrets[id]
	if !ok {
		return nil, ErrKeyringItemGone
	}
	return []byte(s), nil
}

// fakeSecrets records what was copied as a secret and when it expires.
type fakeSecrets struct {
	mu      sync.Mutex
	copied  []string
	expires []time.Duration
	err     error
}

func (s *fakeSecrets) CopySecret(_ context.Context, text string, expires time.Duration) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return 0, s.err
	}
	s.copied = append(s.copied, text)
	s.expires = append(s.expires, expires)
	return 30 * time.Second, nil
}

func keyringFixture() *fakeKeyring {
	return &fakeKeyring{
		items: []KeyringItem{
			{ID: "/org/freedesktop/secrets/collection/login/1", Label: "Mail", Account: "me@example.org", Service: "imap.example.org"},
			{ID: "/org/freedesktop/secrets/collection/login/2", Label: "Wi-Fi Home"},
		},
		secrets: map[string]string{"/org/freedesktop/secrets/collection/login/1": "hunter2", "/org/freedesktop/secrets/collection/login/2": "wpa-secret"},
	}
}

func keyringRows(t *testing.T, p *Passwords) []Entry {
	t.Helper()
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	return rows
}

func TestAKeyringLoginCopiesItsPasswordAsASecret(t *testing.T) {
	k, secrets := keyringFixture(), &fakeSecrets{}
	p := NewPasswords(k, secrets)
	rows := keyringRows(t, p)
	if len(rows) != 2 || rows[0].Title != "Mail" || rows[0].Subtitle != "me@example.org · imap.example.org" || rows[1].Subtitle != "" {
		t.Fatalf("rows %+v", rows)
	}
	for _, r := range rows {
		if r.Learn != "keyring:"+r.Data.(KeyringItem).ID || r.Preview.Any() || r.LargeType != "" || strings.Contains(r.Title+r.Subtitle+r.Keywords, "hunter2") {
			t.Errorf("a row shows or learns more than its id: %+v", r)
		}
	}
	if len(k.reads) != 0 {
		t.Fatalf("secrets read while listing: %v", k.reads)
	}
	actions := p.Actions(rows[0])
	if got := actionTitles(actions); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy-password"), shelllocale.T("launcher-action-copy-username")}) {
		t.Errorf("actions %q", got)
	}
	closes(t, actions[0].Run(context.Background()))
	if !slices.Equal(secrets.copied, []string{"hunter2"}) || secrets.expires[0] != 0 {
		t.Errorf("copied %q, expiring %v", secrets.copied, secrets.expires)
	}
	if o := actions[1].Run(context.Background()); o != (Copy{Text: "me@example.org"}) {
		t.Errorf("Copy Username = %#v, want the account in plain text", o)
	}
	if got := actionTitles(p.Actions(rows[1])); !slices.Equal(got, []string{shelllocale.T("launcher-action-copy-password")}) {
		t.Errorf("an item without an account offers %q", got)
	}
}

func TestAKeyringItemGoneOrACopyThatFailsSaysSo(t *testing.T) {
	logtest.Capture(t)
	k, secrets := keyringFixture(), &fakeSecrets{}
	p := NewPasswords(k, secrets)
	rows := keyringRows(t, p)
	delete(k.secrets, rows[0].Data.(KeyringItem).ID)
	o, ok := p.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-keyring-item-gone", i18n.Str("item", "Mail")) || !errors.Is(o.Err, ErrKeyringItemGone) {
		t.Errorf("a gone item: %#v", o)
	}
	secrets.err = errors.New("no clipboard")
	if _, ok := p.Actions(rows[1])[0].Run(context.Background()).(Failed); !ok || len(secrets.copied) != 0 {
		t.Errorf("a copy that failed closed the panel, copied %q", secrets.copied)
	}
}

func TestAKeyringThatCannotBeAskedShowsNoLogins(t *testing.T) {
	logtest.Capture(t)
	p := NewPasswords(&fakeKeyring{err: errors.New(dbusx.NameServiceUnknown)}, &fakeSecrets{})
	if rows := keyringRows(t, p); rows != nil {
		t.Errorf("rows %+v without a Secret Service", rows)
	}
}

func TestTheRootOffersTheSecretSourcesOnlyWithASecretClipboard(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchPasswords, config.SearchVerificationCodes, config.SearchPasswordGenerator, config.SearchBitwardenSend}
	deps := Deps{Getenv: func(string) string { return "" }, Keyring: keyringFixture(), Bitwarden: vaultDeps(codesFixture(), &fakeSecrets{})}
	kinds := func(root *Level) []string {
		var out []string
		for _, p := range root.Providers {
			out = append(out, fmt.Sprintf("%T", p))
		}
		return out
	}
	got := kinds(NewRoot(cfg, config.PowerConfig{}, deps, t.TempDir()))
	if want := []string{"*search.Passwords", "*search.VerificationCodes", "*search.PasswordGenerator", "*search.BitwardenSend"}; !slices.Equal(got, want) {
		t.Errorf("providers %q, want %q", got, want)
	}
	deps.Bitwarden.Secrets = nil
	if got := kinds(NewRoot(cfg, config.PowerConfig{}, deps, t.TempDir())); len(got) != 0 {
		t.Errorf("providers %q without a secret clipboard, want none", got)
	}
}
