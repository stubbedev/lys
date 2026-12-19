package launcher

import (
	"context"
	"sync"

	engine "github.com/stubbedev/lys/shell/service/launcher"
)

// The engine actor: one goroutine per session owns
// the engine.Session - mode loads run scripts and read the disk, so
// they stay off the UI loop - and talks to the surface over a command
// channel in and delivered closures out.

// engineCmd is a surface -> engine command, which the actor runs on
// its goroutine.
type engineCmd interface{ run(r *actorRun) }

type (
	cmdSetQuery struct{ query string }
	cmdActivate struct {
		target engine.Target
		kind   engine.ActivateKind
	}
	cmdActivateMulti struct{ indices []uint32 }
	cmdDelete        struct{ index uint32 }
	cmdModeNext      struct{}
	cmdModePrevious  struct{}
	cmdModeTo        struct{ index int }
	// cmdModeComplete opens the completer, or closes it when open: the
	// same key does both, so one opened by accident is no trap.
	cmdModeComplete struct{}
	// cmdPreview asks the active mode to describe item index for the
	// preview pane; the answer carries key back.
	cmdPreview struct {
		index uint32
		key   rowKey
	}
	// cmdRowActions asks the active mode what it does to a row, for the
	// row's context menu; the answer carries key back.
	cmdRowActions struct{ key rowKey }
	// cmdRunRowAction does one of a row's actions to it.
	cmdRunRowAction struct {
		index uint32
		verb  engine.RowVerb
	}
)

func (c cmdSetQuery) run(r *actorRun) {
	qctx, done, ok := r.a.startQuery(r.ctx)
	if !ok {
		return
	}
	r.sess.SetQuery(qctx, c.query)
	superseded := qctx.Err() != nil
	done()
	if !superseded {
		r.pushMatches()
	}
}

func (c cmdActivate) run(r *actorRun) { r.dispatch(r.sess.Activate(r.ctx, c.target, c.kind)) }

func (c cmdActivateMulti) run(r *actorRun) { r.dispatch(r.sess.ActivateMany(r.ctx, c.indices)) }

func (c cmdDelete) run(r *actorRun) { r.dispatch(r.sess.Delete(r.ctx, c.index)) }

func (cmdModeNext) run(r *actorRun) {
	r.sess.SwitchNext(r.ctx)
	r.refresh()
}

func (cmdModePrevious) run(r *actorRun) {
	r.sess.SwitchPrevious(r.ctx)
	r.refresh()
}

func (c cmdModeTo) run(r *actorRun) {
	r.sess.SwitchTo(r.ctx, c.index)
	r.refresh()
}

func (c cmdPreview) run(r *actorRun) {
	p, ok := r.sess.RowPreview(c.index)
	ev := enginePreview{key: c.key, preview: p, ok: ok}
	r.out.deliver(func() { r.out.sink.onPreview(ev) })
}

func (c cmdRowActions) run(r *actorRun) {
	ev := engineRowActions{key: c.key, actions: r.sess.RowActions(c.key.item)}
	r.out.deliver(func() { r.out.sink.onRowActions(ev) })
}

func (c cmdRunRowAction) run(r *actorRun) { r.dispatch(r.sess.RunRowAction(r.ctx, c.index, c.verb)) }

func (cmdModeComplete) run(r *actorRun) {
	if r.sess.Completing() {
		r.sess.CancelCompleter(r.ctx)
	} else if !r.sess.OpenCompleter(r.ctx) {
		return
	}
	r.refresh()
}

// engineState is a (re)loaded mode's state for the surface.
type engineState struct {
	prompt     string
	message    *string
	activeMode int
	modeNames  []string
	multi      bool
	// afterActivate marks a reload from an activation (script, dmenu)
	// rather than a mode switch; it governs filter clearing.
	afterActivate bool
	keepFilter    bool
	keepSelection bool
	newSelection  *uint32
	// password masks the input (ModeState.Password).
	password bool
	// previews is the active mode describing its rows for the preview
	// pane.
	previews bool
}

// engineMatches is a fresh match result.
type engineMatches struct {
	items   []engine.Item
	matched []uint32
}

// rowKey names the row a preview or a menu was asked for: an item of
// one loaded state, gen counting the states.
type rowKey struct {
	gen  uint64
	item uint32
}

// enginePreview is the active mode's description of a row; ok is false
// when it has none.
type enginePreview struct {
	key     rowKey
	preview engine.Preview
	ok      bool
}

// engineRowActions are what the active mode does to the row key names.
type engineRowActions struct {
	key     rowKey
	actions []engine.RowAction
}

// engineSink receives the actor's events; the surface implements it
// and every call arrives through deliver, on the UI loop.
type engineSink interface {
	onState(engineState)
	onMatches(engineMatches)
	onAction(engine.Action)
	onPreview(enginePreview)
	onRowActions(engineRowActions)
}

// actor is one session's engine goroutine. Its queue is unbounded and
// ordered: a query typed while a mode
// loads must still arrive, after the keys before it.
type actor struct {
	mu    sync.Mutex
	queue []engineCmd
	// endQuery ends the query in flight, which a newer one supersedes.
	endQuery context.CancelFunc
	wake     chan struct{}
	cancel   context.CancelFunc
}

// actorStart is where a session starts: the mode loaded and the query
// matched before the first matches go out.
type actorStart struct {
	mode  int
	query string
}

// actorOut is where the actor's events go: sink, reached through
// deliver, which hops onto the UI loop.
type actorOut struct {
	sink    engineSink
	deliver func(func())
}

// startActor runs the session's engine on a goroutine spawn starts.
func startActor(spawn func(func()), sess *engine.Session, start actorStart, out actorOut) *actor {
	ctx, cancel := context.WithCancel(context.Background())
	a := &actor{wake: make(chan struct{}, 1), cancel: cancel}
	r := &actorRun{a: a, ctx: ctx, sess: sess, out: out}
	spawn(func() { r.run(start) })
	return a
}

// send queues a command; after stop nothing reads it. A query ends the
// one in flight.
func (a *actor) send(c engineCmd) {
	a.mu.Lock()
	a.queue = append(a.queue, c)
	if _, query := c.(cmdSetQuery); query && a.endQuery != nil {
		a.endQuery()
	}
	a.mu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// next takes the oldest queued command, waiting for one; false once
// the actor stopped.
func (a *actor) next(ctx context.Context) (engineCmd, bool) {
	for {
		a.mu.Lock()
		if len(a.queue) > 0 {
			c := a.queue[0]
			a.queue = a.queue[1:]
			a.mu.Unlock()
			return c, true
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, false
		case <-a.wake:
		}
	}
}

// startQuery is the context of a query about to run, or false when the
// next queued command is a newer query that makes it moot.
func (a *actor) startQuery(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.queue) > 0 {
		if _, newer := a.queue[0].(cmdSetQuery); newer {
			return nil, nil, false
		}
	}
	qctx, cancel := context.WithCancel(ctx)
	a.endQuery = cancel
	return qctx, cancel, true
}

// stop ends the actor: modes in flight see their context cancelled.
func (a *actor) stop() {
	a.cancel()
}

// actorRun is one actor's goroutine: the session it owns and where
// its events go.
type actorRun struct {
	a    *actor
	ctx  context.Context
	sess *engine.Session
	out  actorOut
}

func (r *actorRun) run(start actorStart) {
	r.sess.SwitchTo(r.ctx, start.mode)
	if start.query != "" {
		r.sess.SetQuery(r.ctx, start.query)
	}
	r.refresh()
	for {
		cmd, ok := r.a.next(r.ctx)
		if !ok {
			return
		}
		cmd.run(r)
	}
}

// sendState sends the session's state; afterActivate marks the reload
// of an activation.
func (r *actorRun) sendState(afterActivate bool) {
	st := r.sess.State()
	ev := engineState{
		prompt: st.Prompt, message: st.Message, activeMode: r.sess.ActiveIndex(), modeNames: r.sess.ModeNames(),
		multi: st.MultiSelect, afterActivate: afterActivate, keepFilter: st.KeepFilter,
		keepSelection: st.KeepSelection, newSelection: st.NewSelection, password: st.Password,
		previews: r.sess.Previews(),
	}
	r.out.deliver(func() { r.out.sink.onState(ev) })
}

func (r *actorRun) pushMatches() {
	ev := engineMatches{items: r.sess.Items(), matched: r.sess.Matched()}
	r.out.deliver(func() { r.out.sink.onMatches(ev) })
}

// refresh sends the state and the matches after a mode change.
func (r *actorRun) refresh() {
	r.sendState(false)
	r.pushMatches()
}

// dispatch hands a terminal action to the surface, or refreshes it.
func (r *actorRun) dispatch(action engine.Action) {
	if _, nothing := action.(engine.ActionNothing); nothing {
		// The session already resolved reloads and switches; refresh
		// the surface on anything non-terminal.
		r.sendState(true)
		r.pushMatches()
		return
	}
	r.out.deliver(func() { r.out.sink.onAction(action) })
}
