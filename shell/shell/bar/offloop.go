package bar

import (
	"context"
	"log"
	"sync"
	"time"
)

const offLoopTimeout = 5 * time.Second

type firstRead struct {
	chrome interface{ SetVisible(on bool) }
	read   bool
}

func (f *firstRead) setChrome(c moduleChrome) { f.hideUntilRead(c) }

func (f *firstRead) hideUntilRead(c interface{ SetVisible(on bool) }) {
	f.chrome = c
	c.SetVisible(f.read)
}

func (f *firstRead) reveal() {
	if f.read {
		return
	}
	f.read = true
	if f.chrome != nil {
		f.chrome.SetVisible(true)
	}
}

func mountOffLoop(ctx ModuleContext, start func()) {
	if ctx.App == nil {
		start()
		return
	}
	ctx.Go(start)
}

func returnToLoop(ctx ModuleContext, fn func()) {
	if ctx.App == nil {
		fn()
		return
	}
	ctx.Invoke(fn)
}

// serviceWrite is a control's write to a service: write runs off the
// loop, bounded as boundedWrite bounds it, and its error, nil on
// success, comes back to done on the loop.
func serviceWrite(ctx ModuleContext, write func(context.Context) error, done func(error)) {
	ctx.Go(func() {
		err := boundedWrite(ctx, write)
		ctx.Invoke(func() { done(err) })
	})
}

// boundedWrite runs write, off the loop, under offLoopTimeout within
// the module's life.
func boundedWrite(ctx ModuleContext, write func(context.Context) error) error {
	c, cancel := context.WithTimeout(ctx.Life(), offLoopTimeout)
	defer cancel()
	return write(c)
}

type offLoopRead[T any] struct {
	ctx    ModuleContext
	module string
	read   func(context.Context) (T, error)
	shown  shownRead[T]

	mu    sync.Mutex
	busy  bool
	again bool
	// asked is set while the next read to start has a request to answer.
	asked bool
}

func newOffLoopRead[T any](ctx ModuleContext, module string, read func(context.Context) (T, error), apply func(T)) *offLoopRead[T] {
	return &offLoopRead[T]{ctx: ctx, module: module, read: read, shown: shownRead[T]{apply: apply}}
}

// request asks for a fresh read, applied whatever it holds.
func (r *offLoopRead[T]) request() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = true
	r.start()
}

// tick reads again for a source that may have changed.
func (r *offLoopRead[T]) tick() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.start()
}

func (r *offLoopRead[T]) start() {
	if r.busy {
		r.again = true
		return
	}
	r.busy = true
	r.ctx.Go(r.run)
}

func (r *offLoopRead[T]) first() {
	if r.ctx.App != nil {
		r.request()
		return
	}
	ctx, cancel := context.WithTimeout(r.ctx.Life(), offLoopTimeout)
	defer cancel()
	v, err := r.read(ctx)
	if err != nil {
		log.Printf("%s: first read: %v", r.module, err)
		return
	}
	r.shown.show(v)
}

func (r *offLoopRead[T]) run() {
	r.mu.Lock()
	asked := r.asked
	r.asked = false
	r.mu.Unlock()
	life := r.ctx.Life()
	ctx, cancel := context.WithTimeout(life, offLoopTimeout)
	v, err := r.read(ctx)
	cancel()
	if life.Err() != nil {
		return
	}
	r.ctx.Invoke(func() {
		switch {
		case err != nil:
			log.Printf("%s: refresh: %v", r.module, err)
		case asked:
			r.shown.show(v)
		default:
			r.shown.follow(v)
		}
		r.settle(asked && err != nil)
	})
}

// settle ends a read, unanswered when it failed one that was asked for,
// which the next then answers.
func (r *offLoopRead[T]) settle(unanswered bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = r.asked || unanswered
	if !r.again {
		r.busy = false
		return
	}
	r.again = false
	r.ctx.Go(r.run)
}

// sourceSubscription follows a source until ctx ends or stop, which reports
// what ending it met.
type sourceSubscription func(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)

// infallibleStop is subscribe as a sourceSubscription, for a source whose
// stop cannot fail.
func infallibleStop(subscribe func(context.Context) (<-chan struct{}, func(), error)) sourceSubscription {
	return func(ctx context.Context) (<-chan struct{}, func() error, error) {
		ticks, stop, err := subscribe(ctx)
		if err != nil {
			return nil, nil, err
		}
		return ticks, func() error {
			stop()
			return nil
		}, nil
	}
}

// stopFollowing runs stop and logs what it met under what.
func stopFollowing(what string, stop func() error) {
	if err := stop(); err != nil {
		log.Printf("%s: stop following: %v", what, err)
	}
}

// readFollow is how a module follows a source: when to read it, how,
// and what a reading does.
type readFollow[T any] struct {
	subscribe sourceSubscription
	read      func(context.Context) (T, error)
	apply     func(T)
}

func followReads[T any](ctx ModuleContext, module string, gate *firstRead, follow readFollow[T]) *offLoopRead[T] {
	reads := newOffLoopRead(ctx, module, follow.read, func(v T) {
		follow.apply(v)
		gate.reveal()
	})
	mountOffLoop(ctx, func() {
		ticks, stop, err := follow.subscribe(ctx.Life())
		reads.first()
		if err != nil {
			log.Printf("%s: subscribe: %v", module, err)
			return
		}
		reads.on(ticks, func() { stopFollowing(module, stop) })
	})
	return reads
}

func (r *offLoopRead[T]) on(ch <-chan struct{}, stop func()) {
	drain(r.ctx, ch, stop, func(struct{}) { r.tick() })
}
