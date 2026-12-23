package vault

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/secrets/vault"
)

type host struct {
	vault.Host

	locked, synced atomic.Int32
}

func (*host) Status() vault.Status {
	return vault.Status{State: vault.StateUnlocked, Email: "ada@example.org", Items: 1, LastSync: time.Unix(100, 0), Err: vault.ErrUnreachable}
}

func (*host) Items() ([]vault.Item, error) {
	return []vault.Item{{ID: "id-1", Type: vault.ItemLogin, Name: "GitHub", Reprompt: true, URIs: []string{"https://github.com"}, Fields: []vault.Field{vault.FieldPassword, vault.FieldTOTP}}}, nil
}

func (*host) Field(_ string, f vault.Field, password string) (vault.Value, error) {
	switch {
	case f != vault.FieldTOTP:
		return vault.Value{}, vault.ErrNoSuchField
	case password == "":
		return vault.Value{}, vault.ErrRepromptRequired
	case password != master:
		return vault.Value{}, vault.ErrWrongPassword
	}
	return vault.Value{Text: "123456", Expires: time.Unix(130, 0)}, nil
}

func (h *host) Lock() { h.locked.Add(1) }

func (h *host) Sync(context.Context) error {
	h.synced.Add(1)
	return nil
}

func reach(t *testing.T) (op.Service[bitwarden], bitwarden) {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	on := onVault1(connections)
	b, err := on.Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return on, b
}

func TestTheServiceOverVault1(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	served := &host{}
	release, err := vault.NewDaemon(t.Context(), served, uint32(os.Getuid()), time.Now).Export(bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	_, b := reach(t)

	st, err := b.Status(t.Context())
	if err != nil || !st.LastSync.Equal(time.Unix(100, 0)) {
		t.Errorf("status: got %+v, %v", st, err)
	}
	st.LastSync = time.Time{}
	if want := (Status{State: "unlocked", Email: "ada@example.org", Items: 1, Error: vault.ErrUnreachable.Error()}); st != want {
		t.Errorf("status: got %+v, want %+v", st, want)
	}
	want := []Item{{ID: "id-1", Type: "login", Name: "GitHub", Reprompt: true, URIs: []string{"https://github.com"}, Fields: []string{"password", "totp"}}}
	if got, err := b.Items(t.Context(), "github"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("items: got %+v, %v; want %+v", got, err, want)
	}
	if got, err := b.Items(t.Context(), "gitlab"); err != nil || len(got) != 0 {
		t.Errorf("items nothing matches: got %+v, %v", got, err)
	}
	code, err := b.Value(t.Context(), "id-1", "totp", master)
	if err != nil || code.Value != "123456" || !code.Expires.Equal(time.Unix(130, 0)) {
		t.Errorf("value: got %+v, %v", code, err)
	}
	for _, tc := range []struct {
		field    Field
		password string
		kind     op.Kind
	}{{"totp", "", op.Refused}, {"totp", "guess", op.Refused}, {"password", master, op.Failed}} {
		if _, err := b.Value(t.Context(), "id-1", tc.field, tc.password); err == nil || op.KindOf(err) != tc.kind {
			t.Errorf("%s with %q: got %v, want an error of kind %v", tc.field, tc.password, err, tc.kind)
		}
	}
	if err := errors.Join(b.Lock(t.Context()), b.Sync(t.Context())); err != nil || served.locked.Load() != 1 || served.synced.Load() != 1 {
		t.Errorf("lock and sync: got %v with %d and %d calls", err, served.locked.Load(), served.synced.Load())
	}
}

func TestNoVaultIsNotRunning(t *testing.T) {
	dbustest.Start(t).UseAsSessionBus(t)
	on, b := reach(t)
	if _, err := b.Status(t.Context()); err == nil || on.Kind(err) != op.NotRunning {
		t.Errorf("got %v, want an error that says the vault is not running", err)
	}
	if err := b.Lock(t.Context()); err != nil {
		t.Errorf("a vault that does not run holds nothing to lock: got %v", err)
	}
}
