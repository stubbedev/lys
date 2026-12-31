package bar

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/secretstest"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func TestTheLauncherReadsTheKeyringsLoginsAndTheirSecrets(t *testing.T) {
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "pw")
	c, err := client.Open(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for label, attrs := range map[string]map[string]string{
		"Mail":  {"username": "me@example.org", "server": "imap.example.org"},
		"Other": {"application": "x"},
	} {
		if err := c.StoreLogin(t.Context(), label, attrs, []byte("secret of "+label)); err != nil {
			t.Fatal(err)
		}
	}
	k := launcherKeyring{conn: bus.Conn(t)}
	items, err := k.Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(items, func(a, b search.KeyringItem) int { return cmp.Compare(a.Label, b.Label) })
	if len(items) != 2 || items[0].Label != "Mail" || items[0].Account != "me@example.org" || items[0].Service != "imap.example.org" || items[1].Account != "" {
		t.Fatalf("items %+v", items)
	}
	secret, err := k.Secret(t.Context(), items[0].ID)
	if err != nil || string(secret) != "secret of Mail" {
		t.Fatalf("secret %q, %v", secret, err)
	}
	if err := c.Delete(t.Context(), map[string]string{"username": "me@example.org", "server": "imap.example.org"}); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Secret(t.Context(), items[0].ID); !errors.Is(err, search.ErrKeyringItemGone) {
		t.Errorf("the secret of an item deleted since = %v, want ErrKeyringItemGone", err)
	}
}

func TestAKeyringOrVaultNotRunningListsNothingAndIsNotStarted(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	items, err := launcherKeyring{conn: conn}.Items(t.Context())
	if err != nil || items != nil {
		t.Errorf("a bus without a Secret Service: %+v, %v", items, err)
	}
	host := &bitwardenHost{client: func() (*vault.Client, error) { return vault.NewClient(conn), nil }}
	codes, err := launcherVault{host: host, conn: conn}.Items(t.Context())
	if err != nil || codes != nil {
		t.Errorf("a bus without lys-secrets' vault: %+v, %v", codes, err)
	}
	for _, name := range []string{secretbus.BusName, vault.ServiceName} {
		if running, err := busNameRunning(t.Context(), conn, name); err != nil || running {
			t.Errorf("%s running %v (%v) after the listings asked", name, running, err)
		}
	}
}

func TestFirstAttributeTakesTheFirstNameAnItemHas(t *testing.T) {
	attrs := map[string]string{"user": "second", "server": "s"}
	if got := firstAttribute(attrs, keyringAccountAttributes); got != "second" {
		t.Errorf("account %q", got)
	}
	attrs["username"] = "first"
	if got := firstAttribute(attrs, keyringAccountAttributes); got != "first" {
		t.Errorf("account %q, want username over user", got)
	}
	if got := firstAttribute(attrs, []string{"none"}); got != "" {
		t.Errorf("a missing attribute read %q", got)
	}
}

func TestTheLaunchersSecretsAreCopiedMarkedAndClearedAsTheVaultsAre(t *testing.T) {
	cfg := config.Defaults()
	cfg.Bitwarden.ClipboardClearSeconds = 30
	copies := &[]copied{}
	s := launcherSecrets{host: testBitwardenHost(nil, cfg, copies), invoke: func(fn func()) { fn() }}
	for _, tc := range []struct {
		expires, want time.Duration
	}{{0, 30 * time.Second}, {12 * time.Second, 12 * time.Second}, {time.Minute, 30 * time.Second}} {
		*copies = nil
		ttl, err := s.CopySecret(t.Context(), "hunter2", tc.expires)
		if err != nil || ttl != tc.want || len(*copies) != 1 || (*copies)[0].ttl != tc.want {
			t.Errorf("expiring in %v: cleared after %v (%v), copies %+v; want %v", tc.expires, ttl, err, *copies, tc.want)
			continue
		}
		if !slices.Equal((*copies)[0].content.Mimes, clipboard.SecretContent("hunter2").Mimes) {
			t.Errorf("copied as %v, want marked secret", (*copies)[0].content.Mimes)
		}
	}
	never := launcherSecrets{host: testBitwardenHost(nil, cfg, copies), invoke: func(func()) {}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := never.CopySecret(ctx, "x", 0); !errors.Is(err, context.Canceled) {
		t.Errorf("a copy the loop never ran = %v, want the context's end", err)
	}
}
