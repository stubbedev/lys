// Package met tells the contacts whom mail is with, so that they are offered as
// recipients.
package met

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mail/store"
)

// Store is what knows whom mail is with; a store.Store does.
type Store interface {
	Meets() <-chan struct{}
	Untold(ctx context.Context, limit int) ([]store.Met, error)
	Told(ctx context.Context, met []store.Met) error
}

// Contacts are told; a contactsapi.Client tells them.
type Contacts interface {
	Meet(ctx context.Context, met []contactsapi.Met) error
}

const (
	// settle is how long mail that comes is waited for, so that a folder that is
	// read for the first time is told of at once.
	settle = 5 * time.Second
	// retry is how long contacts that did not answer are left alone, which may
	// not be installed.
	retry = 10 * time.Minute
)

// Teller tells Contacts whom Store knows.
type Teller struct {
	Store    Store
	Contacts Contacts
	After    func(time.Duration) <-chan time.Time
	Log      func(error)
}

// Run tells of those there are and of each that comes, until ctx ends.
func (t Teller) Run(ctx context.Context) {
	for {
		err := t.tell(ctx)
		if ctx.Err() != nil {
			return
		}
		wait := settle
		if err == nil {
			select {
			case <-ctx.Done():
				return
			case <-t.Store.Meets():
			}
		} else {
			wait = retry
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Log(err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.After(wait):
		}
	}
}

func (t Teller) tell(ctx context.Context) error {
	for {
		some, err := t.Store.Untold(ctx, contactsapi.MaxMet)
		if err != nil || len(some) == 0 {
			return err
		}
		met := make([]contactsapi.Met, len(some))
		for i, m := range some {
			met[i] = contactsapi.Met{Mailbox: contactsapi.Mailbox{Name: m.Name, Address: m.Addr}, Sent: m.Sent, Received: m.Received}
		}
		if err := t.Contacts.Meet(ctx, met); err != nil {
			return fmt.Errorf("tell the contacts whom mail is with: %w", err)
		}
		if err := t.Store.Told(ctx, some); err != nil {
			return err
		}
	}
}
