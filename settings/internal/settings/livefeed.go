package settings

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
)

// errNotFollowed is work asked of a program before it was reached.
var errNotFollowed = errors.New("the service was not reached")

func callWithin[T any](wait time.Duration, fn func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	return fn(ctx)
}

func doWithin(wait time.Duration, work func(context.Context) error) error {
	_, err := callWithin(wait, func(ctx context.Context) (struct{}, error) { return struct{}{}, work(ctx) })
	return err
}

func mergeTicks(what string, stop func() error, feeds ...<-chan struct{}) <-chan struct{} {
	out := make(chan struct{}, 1)
	var wg sync.WaitGroup
	for _, feed := range feeds {
		if feed == nil {
			continue
		}
		wg.Go(func() {
			for range feed {
				select {
				case out <- struct{}{}:
				default:
				}
			}
		})
	}
	go func() {
		wg.Wait()
		if err := stop(); err != nil {
			log.Printf("settings: stop following %s: %v", what, err)
		}
		close(out)
	}()
	return out
}

func followTicks(k *kit, ticks <-chan struct{}, reload func()) {
	if k.background == nil {
		return
	}
	go func() {
		for range ticks {
			k.invoke(reload)
		}
	}()
}

// followable is a program of the session that says when what it holds changed.
type followable interface {
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Close() error
}

// following is a program while a page follows it.
type following[S followable] struct {
	service S
	ticks   <-chan struct{}
	stop    func() error
}

// follow follows the service that dial reaches.
func follow[S followable](dial func() (S, error)) (following[S], error) {
	svc, err := dial()
	if err != nil {
		return following[S]{}, err
	}
	ticks, stop, err := svc.Changes(context.Background())
	if err != nil {
		return following[S]{}, errors.Join(err, svc.Close())
	}
	return following[S]{svc, ticks, stop}, nil
}

func (f following[S]) close() error { return errors.Join(f.stop(), f.service.Close()) }

// followed is a service that a panel follows for as long as it is open.
type followed[S followable] struct {
	at     *following[S]
	closed bool
}

// open follows the service that dial reaches off the loop, and has the panel
// load whenever it changes, now too; failed is told why it cannot be followed.
func (f *followed[S]) open(k *kit, dial func() (S, error), load func(), failed func(error)) {
	type opened struct {
		at  following[S]
		err error
	}
	asyncAlways(k, func() opened {
		at, err := follow(dial)
		return opened{at, err}
	}, func(o opened) {
		if o.err != nil {
			failed(o.err)
			return
		}
		f.at = &o.at
		if f.closed {
			f.close()
			return
		}
		followTicks(k, o.at.ticks, load)
		load()
	})
}

func (f *followed[S]) close() {
	f.closed = true
	at := f.at
	f.at = nil
	if at == nil {
		return
	}
	if err := at.close(); err != nil {
		log.Printf("settings: stop following a service: %v", err)
	}
}

// ask does work with the service, then done with what came of it.
func ask[S followable, T any](k *kit, f *followed[S], work func(context.Context, S) (T, error), done func(T, error)) {
	askWithin(k, f, dbusx.AnswerTimeout, work, done)
}

// askWithin is ask for work that may take as long as wait.
func askWithin[S followable, T any](k *kit, f *followed[S], wait time.Duration, work func(context.Context, S) (T, error), done func(T, error)) {
	type answer struct {
		value T
		err   error
	}
	at := f.at
	async(k, func() answer {
		if at == nil {
			return answer{err: errNotFollowed}
		}
		v, err := callWithin(wait, func(ctx context.Context) (T, error) { return work(ctx, at.service) })
		return answer{v, err}
	}, func(a answer) { done(a.value, a.err) })
}
