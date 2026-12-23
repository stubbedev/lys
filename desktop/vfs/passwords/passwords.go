// Package passwords keeps the passwords of network locations in the keyring
// of the user, the same ones for every program of lys.
package passwords

import (
	"cmp"
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/vfs"
)

// Keyring is the user's keyring (secrets/client.Keychain).
type Keyring interface {
	Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error)
	Store(ctx context.Context, label string, attrs map[string]string, value []byte) error
}

func attributes(srv vfs.Server) map[string]string {
	return map[string]string{"xdg:schema": "dev.stubbe.lys.NetworkPassword", "server": srv.String()}
}

// Lookup is what the user of srv logs in with, false when nothing is kept,
// as for a server without a user.
func Lookup(ctx context.Context, keyring Keyring, srv vfs.Server) (vfs.Credentials, bool, error) {
	if srv.User == "" {
		return vfs.Credentials{}, false, nil
	}
	password, found, err := keyring.Lookup(ctx, attributes(srv))
	if err != nil {
		return vfs.Credentials{}, false, fmt.Errorf("look up the password for %s: %w", srv, err)
	}
	if !found {
		return vfs.Credentials{}, false, nil
	}
	return vfs.Credentials{User: srv.User, Domain: srv.Domain, Password: string(password)}, true, nil
}

// Store keeps the password of cred for the user it logs in on srv.
func Store(ctx context.Context, keyring Keyring, srv vfs.Server, cred vfs.Credentials) error {
	as := srv
	as.User, as.Domain = cmp.Or(cred.User, srv.User), cmp.Or(cred.Domain, srv.Domain)
	if err := keyring.Store(ctx, "Network password for "+srv.String(), attributes(as), []byte(cred.Password)); err != nil {
		return fmt.Errorf("remember the password for %s: %w", srv, err)
	}
	return nil
}
