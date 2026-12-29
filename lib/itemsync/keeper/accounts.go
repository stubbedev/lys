package keeper

import (
	"context"
	"sync"
	"time"
)

// pollLists is how often the collections of an account are looked for.
const pollLists = 6 * time.Hour

// Accounts looks for the collections of accounts now and then.
type Accounts struct {
	// After is a channel that gets a value once d passed, of time awake.
	After func(d time.Duration) <-chan time.Time
	Log   func(error)

	mu       sync.Mutex
	followed map[string]*followed
}

type followed struct {
	kick chan struct{}
	stop context.CancelFunc
	done chan struct{}
}

// Stop ends the following of all accounts.
func (a *Accounts) Stop() {
	a.mu.Lock()
	was := a.followed
	a.followed = nil
	a.mu.Unlock()
	for _, f := range was {
		f.stop()
		<-f.done
	}
}

// Follow has list look for the collections of an account now, whenever Look asks
// for it and now and then, until Stop or the end of life.
func (a *Accounts) Follow(life context.Context, id string, list func(context.Context) error) {
	ctx, stop := context.WithCancel(life)
	f := &followed{kick: make(chan struct{}, 1), stop: stop, done: make(chan struct{})}
	a.mu.Lock()
	if a.followed == nil {
		a.followed = map[string]*followed{}
	}
	a.followed[id] = f
	a.mu.Unlock()
	go func() {
		defer close(f.done)
		for failures := 0; ; {
			wait := pollLists
			err := list(ctx)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				failures++
				wait = Retry().Delay(failures)
				if failures == 1 {
					a.Log(err)
				}
			} else {
				failures = 0
			}
			select {
			case <-ctx.Done():
				return
			case <-f.kick:
			case <-a.After(wait):
			}
		}
	}()
}

func (f *followed) look() {
	select {
	case f.kick <- struct{}{}:
	default:
	}
}

// Look has the collections of an account be looked for now.
func (a *Accounts) Look(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if f, ok := a.followed[id]; ok {
		f.look()
	}
}

// LookAll has those of every account be.
func (a *Accounts) LookAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, f := range a.followed {
		f.look()
	}
}
