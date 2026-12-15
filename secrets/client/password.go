package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Keyring looks secrets up by their attributes (Keychain).
type Keyring interface {
	Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error)
}

// ErrNoPassword is a password the Secret Service holds no item for.
var ErrNoPassword = errors.New("no password in the Secret Service")

// Password is the secret k holds under attrs. One it holds none of is
// ErrNoPassword, naming the attributes to store it under.
func Password(ctx context.Context, k Keyring, attrs map[string]string) ([]byte, error) {
	value, found, err := k.Lookup(ctx, attrs)
	if err != nil {
		return nil, fmt.Errorf("read the password: %w", err)
	}
	if !found {
		return nil, fmt.Errorf("%w (store one under %s)", ErrNoPassword, attributeList(attrs))
	}
	return value, nil
}

// attributeList is attrs as name=value pairs, by name.
func attributeList(attrs map[string]string) string {
	pairs := make([]string, 0, len(attrs))
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		pairs = append(pairs, name+"="+attrs[name])
	}
	return strings.Join(pairs, " ")
}
