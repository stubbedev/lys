package passwords

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type fakeKeyring struct {
	kept    map[string]string
	labels  []string
	failure error
}

func (k *fakeKeyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	password, found := k.kept[attrs["xdg:schema"]+" "+attrs["server"]]
	return []byte(password), found, k.failure
}

func (k *fakeKeyring) Store(_ context.Context, label string, attrs map[string]string, value []byte) error {
	k.kept[attrs["xdg:schema"]+" "+attrs["server"]] = string(value)
	k.labels = append(k.labels, label)
	return k.failure
}

func server(t *testing.T, location string) vfs.Server {
	t.Helper()
	at, err := vfs.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	return at.Server
}

func TestAPasswordIsKeptForTheUserItLogsIn(t *testing.T) {
	keyring := &fakeKeyring{kept: map[string]string{}}
	if err := Store(t.Context(), keyring, server(t, "sftp://host.example/"), vfs.Credentials{User: "ann", Password: "one"}); err != nil {
		t.Fatal(err)
	}
	if got, found, err := Lookup(t.Context(), keyring, server(t, "sftp://ann@host.example/")); err != nil || !found || got != (vfs.Credentials{User: "ann", Password: "one"}) {
		t.Errorf("ann's: %+v, %v, %v", got, found, err)
	}
	for _, other := range []string{"sftp://host.example/", "sftp://bob@host.example/", "smb://ann@host.example/"} {
		if got, found, err := Lookup(t.Context(), keyring, server(t, other)); err != nil || found {
			t.Errorf("%s: %+v, %v, %v", other, got, found, err)
		}
	}
	if len(keyring.labels) != 1 || keyring.labels[0] != "Network password for sftp://host.example" {
		t.Errorf("labels %q", keyring.labels)
	}
}

func TestAKeyringThatFailsIsAnError(t *testing.T) {
	keyring := &fakeKeyring{kept: map[string]string{}, failure: errors.New("locked")}
	srv := server(t, "sftp://ann@host.example/")
	if _, found, err := Lookup(t.Context(), keyring, srv); !errors.Is(err, keyring.failure) || found {
		t.Errorf("lookup: %v, %v", found, err)
	}
	if err := Store(t.Context(), keyring, srv, vfs.Credentials{Password: "one"}); !errors.Is(err, keyring.failure) {
		t.Errorf("store: %v", err)
	}
}
