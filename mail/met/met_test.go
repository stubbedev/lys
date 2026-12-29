package met

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/mail/store"
)

func TestMain(m *testing.M) { testhome.Run(m) }

// known is a Store of addresses, told or not, and the Contacts that hear of them.
type known struct {
	meets chan struct{}

	mu     sync.Mutex
	untold []store.Met
	heard  []string
	fails  error
	logged int
}

func (k *known) Meets() <-chan struct{} { return k.meets }

func (k *known) Untold(_ context.Context, limit int) ([]store.Met, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return slices.Clone(k.untold[:min(limit, len(k.untold))]), nil
}

func (k *known) Told(_ context.Context, met []store.Met) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.untold = k.untold[len(met):]
	return nil
}

func (k *known) Meet(_ context.Context, met []contactsapi.Met) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fails != nil {
		return k.fails
	}
	k.heard = append(k.heard, fmt.Sprintf("%d from %s %d/%d", len(met), met[0].Mailbox.Address, met[0].Sent, met[0].Received))
	return nil
}

// failing has the Contacts fail with err, nil for not any more.
func (k *known) failing(err error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.fails = err
}

func (k *known) log(error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.logged++
}

func (k *known) add(n int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i := range n {
		k.untold = append(k.untold, store.Met{ID: int64(i), Name: "N", Addr: fmt.Sprintf("a%d@x", i), Sent: 2, Received: 1})
	}
	select {
	case k.meets <- struct{}{}:
	default:
	}
}

func telling(t *testing.T, do func(*testing.T, *known)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		k := &known{meets: make(chan struct{}, 1)}
		ctx, stop := context.WithCancel(t.Context())
		defer func() { stop(); synctest.Wait() }()
		go Teller{Store: k, Contacts: k, After: time.After, Log: k.log}.Run(ctx)
		synctest.Wait()
		do(t, k)
	})
}

func (k *known) want(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	k.mu.Lock()
	defer k.mu.Unlock()
	if !slices.Equal(k.heard, want) {
		t.Errorf("heard %q, want %q", strings.Join(k.heard, ", "), strings.Join(want, ", "))
	}
}

func TestThoseWhomMailIsWithAreToldInParts(t *testing.T) {
	telling(t, func(t *testing.T, k *known) {
		k.add(contactsapi.MaxMet + 1)
		k.want(t)
		time.Sleep(settle)
		k.want(t, "500 from a0@x 2/1", "1 from a500@x 2/1")
		if len(k.untold) != 0 {
			t.Errorf("%d are left", len(k.untold))
		}
	})
}

func TestContactsThatDoNotAnswerAreToldLater(t *testing.T) {
	for name, tt := range map[string]struct {
		fails  error
		logged int
	}{"broken": {errors.New("broken"), 1}, "not installed": {dbusx.ErrNotRunning, 0}} {
		t.Run(name, func(t *testing.T) {
			telling(t, func(t *testing.T, k *known) {
				k.failing(tt.fails)
				k.add(1)
				time.Sleep(settle)
				k.want(t)
				k.failing(nil)
				time.Sleep(retry)
				k.want(t, "1 from a0@x 2/1")
				if k.logged != tt.logged {
					t.Errorf("logged %d times, want %d", k.logged, tt.logged)
				}
			})
		})
	}
}
