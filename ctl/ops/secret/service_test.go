package secret

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/secrets/secretstest"
)

const password = "login-pw"

func reach(t *testing.T) (op.Service[keyring], keyring) {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	on := onKeyring(connections)
	k, err := on.Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return on, k
}

func TestTheServiceOverTheSecretService(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	server := secretstest.Start(t, bus.Conn(t), password)
	_, k := reach(t)

	if err := k.Store(t.Context(), Stored{Label: "Router", Attributes: map[string]string{"device": "router"}}, hidden); err != nil {
		t.Fatal(err)
	}
	collections, err := k.Collections(t.Context())
	if err != nil || len(collections) != 1 || collections[0].Items != 1 || collections[0].Locked {
		t.Fatalf("collections: got %+v, %v; want an unlocked one with one secret", collections, err)
	}
	items, err := k.Items(t.Context(), "device=router")
	if err != nil || len(items) != 1 {
		t.Fatalf("items: got %+v, %v; want one", items, err)
	}
	it := items[0]
	if it.Label != "Router" || it.Collection != collections[0].Path || it.Locked || time.Since(it.Modified) > time.Hour {
		t.Errorf("got %+v, want the router's of a moment ago", it)
	}
	if none, err := k.Items(t.Context(), "printer"); err != nil || len(none) != 0 {
		t.Errorf("a query nothing matches: got %+v, %v", none, err)
	}
	server.Lock()
	if locked, err := k.Items(t.Context(), ""); err != nil || len(locked) != 1 || !locked[0].Locked || !locked[0].Modified.IsZero() {
		t.Errorf("while locked: got %+v, %v; want a locked one without a time", locked, err)
	}
	if _, err := k.Read(t.Context(), it.Path); err == nil || op.KindOf(err) != op.Refused {
		t.Errorf("a dismissed prompt: got %v, want a refusal", err)
	}
	server.Answer(password)
	if got, err := k.Read(t.Context(), it.Path); err != nil || got != hidden {
		t.Errorf("read: got %q, %v", got, err)
	}
	server.Lock()
	server.Answer(password)
	if err := errors.Join(k.Unlock(t.Context(), it.Collection), k.Remove(t.Context(), it.Path)); err != nil {
		t.Error(err)
	}
	if left, err := k.Items(t.Context(), ""); err != nil || len(left) != 0 {
		t.Errorf("left after the removal: %+v, %v", left, err)
	}
	for _, path := range []string{it.Path, "/not a path"} {
		if _, err := k.Read(t.Context(), path); err == nil {
			t.Errorf("read %q, which is not there", path)
		}
	}
}

func TestNoKeyringIsNotRunning(t *testing.T) {
	dbustest.Start(t).UseAsSessionBus(t)
	on, k := reach(t)
	if _, err := k.Collections(t.Context()); err == nil || on.Kind(err) != op.NotRunning {
		t.Errorf("got %v, want an error that says the keyring is not running", err)
	}
}
