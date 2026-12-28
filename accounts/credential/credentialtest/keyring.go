// Package credentialtest is a keyring in memory that finds items as the
// Secret Service does.
package credentialtest

import (
	"context"
	"maps"
	"slices"
	"sync"
)

type item struct {
	attrs map[string]string
	value []byte
}

func (i item) has(attrs map[string]string) bool {
	for name, value := range attrs {
		if held, ok := i.attrs[name]; !ok || held != value {
			return false
		}
	}
	return true
}

type Keyring struct {
	mu    sync.Mutex
	items []item
	err   error
}

func New() *Keyring { return &Keyring{} }

// Fail has everything asked of the keyring fail with err, nil for no longer.
func (k *Keyring) Fail(err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.err = err
}

func (k *Keyring) Len() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.items)
}

func (k *Keyring) Lookup(_ context.Context, attrs map[string]string) ([]byte, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return nil, false, k.err
	}
	at := slices.IndexFunc(k.items, func(i item) bool { return i.has(attrs) })
	if at < 0 {
		return nil, false, nil
	}
	return slices.Clone(k.items[at].value), true, nil
}

func (k *Keyring) Store(_ context.Context, _ string, attrs map[string]string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	k.items = slices.DeleteFunc(k.items, func(i item) bool { return maps.Equal(i.attrs, attrs) })
	k.items = append(k.items, item{attrs: maps.Clone(attrs), value: slices.Clone(value)})
	return nil
}

func (k *Keyring) Delete(_ context.Context, attrs map[string]string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.err != nil {
		return k.err
	}
	k.items = slices.DeleteFunc(k.items, func(i item) bool { return i.has(attrs) })
	return nil
}
