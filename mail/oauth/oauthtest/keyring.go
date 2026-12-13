package oauthtest

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/mail/oauth"
)

type Keyring struct {
	mu    sync.Mutex
	items map[string][]byte
}

func NewKeyring() *Keyring { return &Keyring{items: map[string][]byte{}} }

func key(attrs map[string]string) string {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(attrs)) {
		b.WriteString(k + "=" + attrs[k] + ";")
	}
	return b.String()
}

func (k *Keyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.items[key(attrs)]
	return slices.Clone(v), ok, nil
}

func (k *Keyring) Store(_ context.Context, _ string, attrs map[string]string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items[key(attrs)] = slices.Clone(value)
	return nil
}

func (k *Keyring) Delete(_ context.Context, attrs map[string]string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.items, key(attrs))
	return nil
}

func (k *Keyring) Token(t *testing.T, account string, p oauth.Provider) (oauth.Token, bool) {
	t.Helper()
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.items[key(oauth.Attributes(account, p))]
	if !ok {
		return oauth.Token{}, false
	}
	var tok oauth.Token
	if err := json.Unmarshal(v, &tok); err != nil {
		t.Fatal(err)
	}
	return tok, true
}
