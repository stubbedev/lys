// Package keeper is what the services that keep a user's collections share, be
// they calendars or address books: it syncs each with where it is kept, says how
// each stands, changes items of several at once, follows the accounts whose
// servers have some, and remembers how changes are undone.
package keeper

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/standing"
)

// Never is a Poll of what is only read when it is told to have changed.
const Never = 100 * 366 * 24 * time.Hour

// How long to wait after a failure.
const (
	firstWait = 10 * time.Second
	lastWait  = time.Hour
)

// Retry is how long to wait before what failed is tried again.
func Retry() backoff.Exponential { return backoff.Exponential{Initial: firstWait, Max: lastWait} }

// Collection is a collection to sync, and where it is kept.
type Collection struct {
	Items  itemsync.Store
	Remote itemsync.Remote
	// Poll is how often to look for what changed.
	Poll time.Duration
	// Watch calls changed once it watches and after changes until ctx ends, nil
	// for a remote that cannot tell.
	Watch func(ctx context.Context, changed func()) error
	// Account is the account it is of, "" for none.
	Account string
	// Alone is one that is kept nowhere else, so that nothing is waited for.
	Alone bool
}

// Standing is how a collection stands: Failure is why it is Offline, and
// Waiting how many of its changes were not sent yet. Synced is when it last held
// all there was, zero for never.
type Standing struct {
	State   standing.State
	Failure string
	Waiting int32
	Synced  time.Time
}

// after is how one that stood as s stands once a look at now ended with err.
func (s Standing) after(err error, needsSignIn func(error) bool, now time.Time) Standing {
	switch {
	case err == nil:
		return Standing{State: standing.Ready, Synced: now}
	case needsSignIn(err):
		return Standing{State: standing.SignIn, Failure: err.Error(), Synced: s.Synced}
	default:
		return Standing{State: standing.Offline, Failure: err.Error(), Synced: s.Synced}
	}
}

// Together is how collections stand as one, with the lists they are found by:
// as the one that is worst off, and synced when the last of them was. A list
// that only has not ended yet says something where there is no collection alone.
func Together(lists, collections []Standing) Standing {
	if len(collections) == 0 {
		return worst(lists)
	}
	out := worst(collections)
	if l := worst(lists); l.Failure != "" && grade(l.State) > grade(out.State) {
		out.State, out.Failure = l.State, l.Failure
	}
	return out
}

func grade(s standing.State) int {
	return slices.Index([]standing.State{standing.Ready, standing.Syncing, standing.Offline, standing.SignIn}, s)
}

func worst(of []Standing) Standing {
	if len(of) == 0 {
		return Standing{State: standing.Ready}
	}
	out := of[0]
	for _, s := range of[1:] {
		if grade(s.State) > grade(out.State) {
			out.State, out.Failure = s.State, s.Failure
		}
		out.Waiting += s.Waiting
		if s.Synced.Before(out.Synced) {
			out.Synced = s.Synced
		}
	}
	return out
}

// Events are told what became of the collections, each by its ID.
type Events[ID ~string] interface {
	// Changed is of one whose items changed.
	Changed(id ID)
	// Conflicted tells how changes of both sides were kept.
	Conflicted(id ID, kept []Conflict)
	// Stands is of one that stands otherwise than before.
	Stands(id ID)
	// Synced is of one that was looked at, however that ended.
	Synced(id ID)
	// Refused are all changes that the server of one refuses.
	Refused(id ID, changes []itemsync.Record) error
}

// Conflict is an item both sides changed.
type Conflict struct {
	Kind       standing.ProblemKind
	Item, Copy itemsync.ID
}

// Config is what a Keeper is made of.
type Config[ID ~string] struct {
	Rules  itemsync.Rules
	Events Events[ID]
	NewID  func() string
	Now    func() time.Time
	// After is a channel that gets a value once d passed, of time awake.
	After func(d time.Duration) <-chan time.Time
	// NeedsSignIn reports a failure that signing in mends.
	NeedsSignIn func(error) bool
	Log         func(error)
}

// Keeper syncs collections.
type Keeper[ID ~string] struct {
	cfg  Config[ID]
	life context.Context
	end  context.CancelFunc

	mu   sync.Mutex
	kept map[ID]*open
}

// open is a collection that is synced.
type open struct {
	Collection
	engine *itemsync.Engine
	stop   context.CancelFunc
	done   chan struct{}
	stands Standing
}

// New is a Keeper of nothing yet, until Close or the end of life.
func New[ID ~string](life context.Context, cfg Config[ID]) *Keeper[ID] {
	k := &Keeper[ID]{cfg: cfg, kept: map[ID]*open{}}
	k.life, k.end = context.WithCancel(life) //nolint:gosec // Close cancels it
	return k
}

// Close stops the syncing.
func (k *Keeper[ID]) Close() {
	k.end()
	k.mu.Lock()
	var waits []chan struct{}
	for _, o := range k.kept {
		waits = append(waits, o.done)
	}
	k.mu.Unlock()
	for _, done := range waits {
		<-done
	}
}

// log says what failed, but for what the Keeper's end cut short.
func (k *Keeper[ID]) log(err error) {
	if k.life.Err() == nil {
		k.cfg.Log(err)
	}
}

// Open syncs c from now on, by id.
func (k *Keeper[ID]) Open(id ID, c Collection) error {
	engine, err := itemsync.New(itemsync.Config{
		Remote: c.Remote, Store: c.Items, Rules: k.cfg.Rules, Events: follower[ID]{k, id},
		NewID: k.cfg.NewID, Now: k.cfg.Now, After: k.cfg.After, Retry: Retry(),
	})
	if err != nil {
		return err
	}
	life, stop := context.WithCancel(k.life)
	o := &open{Collection: c, engine: engine, stop: stop, done: make(chan struct{}), stands: Standing{State: standing.Syncing}}
	if c.Alone {
		o.stands.State = standing.Ready
	}
	k.mu.Lock()
	k.kept[id] = o
	k.mu.Unlock()
	var running sync.WaitGroup
	running.Go(func() { _ = engine.Run(life, c.Poll) })
	if c.Watch != nil {
		running.Go(func() { k.watch(life, c.Watch, engine) })
	}
	go func() {
		defer close(o.done)
		running.Wait()
	}()
	return nil
}

// watch has a collection be read when it changes. One that cannot be watched is
// tried again.
func (k *Keeper[ID]) watch(ctx context.Context, watch func(context.Context, func()) error, engine *itemsync.Engine) {
	for failures := 1; ; failures++ {
		err := watch(ctx, func() { failures = 1; engine.Kick() })
		if ctx.Err() != nil {
			return
		}
		if failures == 1 {
			k.log(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-k.cfg.After(Retry().Delay(failures)):
			engine.Kick()
		}
	}
}

// Shut stops syncing a collection, if it is synced.
func (k *Keeper[ID]) Shut(id ID) {
	k.mu.Lock()
	o := k.kept[id]
	delete(k.kept, id)
	k.mu.Unlock()
	if o != nil {
		o.stop()
		<-o.done
	}
}

// Standing is how a collection stands, false for one that is not synced.
func (k *Keeper[ID]) Standing(id ID) (Standing, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	o, ok := k.kept[id]
	if !ok {
		return Standing{}, false
	}
	return o.stands, true
}

// Account is the account a collection is of, "" for none.
func (k *Keeper[ID]) Account(id ID) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if o, ok := k.kept[id]; ok {
		return o.Account
	}
	return ""
}

func (k *Keeper[ID]) kick(which func(account string) bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, o := range k.kept {
		if o.Account != "" && which(o.Account) {
			o.engine.Kick()
		}
	}
}

// KickAccount has the collections of an account be synced now.
func (k *Keeper[ID]) KickAccount(id string) {
	k.kick(func(account string) bool { return account == id })
}

// KickAccounts has those of all accounts be.
func (k *Keeper[ID]) KickAccounts() { k.kick(func(string) bool { return true }) }

// Kick has one collection be synced now.
func (k *Keeper[ID]) Kick(id ID) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if o, ok := k.kept[id]; ok {
		o.engine.Kick()
	}
}

// Retry looks at every collection now and sends what waits. They are Syncing
// once syncing is called.
func (k *Keeper[ID]) Retry(ctx context.Context, syncing func()) error {
	k.mu.Lock()
	var engines []*itemsync.Engine
	for _, o := range k.kept {
		if !o.Alone {
			o.stands.State = standing.Syncing
		}
		engines = append(engines, o.engine)
	}
	k.mu.Unlock()
	syncing()
	for _, e := range engines {
		if err := e.Retry(ctx); err != nil {
			return err
		}
	}
	return nil
}

// follower hears what the engine of a collection did. It implements
// itemsync.Events.
type follower[ID ~string] struct {
	k  *Keeper[ID]
	id ID
}

// Changed implements itemsync.Events.
func (f follower[ID]) Changed([]itemsync.ID) { f.k.cfg.Events.Changed(f.id) }

// Conflicted implements itemsync.Events.
func (f follower[ID]) Conflicted(conflicts []itemsync.Conflict) {
	kinds := map[itemsync.ConflictKind]standing.ProblemKind{
		itemsync.Copied: standing.Copied, itemsync.Revived: standing.Revived, itemsync.Restored: standing.Restored,
	}
	kept := make([]Conflict, len(conflicts))
	for i, c := range conflicts {
		kept[i] = Conflict{kinds[c.Kind], c.ID, c.Copy}
	}
	f.k.cfg.Events.Conflicted(f.id, kept)
}

// Synced implements itemsync.Events.
func (f follower[ID]) Synced(err error) {
	k := f.k
	waiting, refusedErr := k.sort(f.id)
	if refusedErr != nil {
		k.log(refusedErr)
	}
	k.mu.Lock()
	o, ok := k.kept[f.id]
	if !ok {
		k.mu.Unlock()
		return
	}
	former := o.stands
	o.stands = former.after(err, k.cfg.NeedsSignIn, k.cfg.Now())
	o.stands.Waiting = waiting
	former.Synced = o.stands.Synced
	changed := former != o.stands
	k.mu.Unlock()
	if changed {
		k.cfg.Events.Stands(f.id)
	}
	k.cfg.Events.Synced(f.id)
}

// sort counts the changes of a collection that wait, and tells of those its
// server refuses.
func (k *Keeper[ID]) sort(id ID) (waiting int32, err error) {
	engine, err := k.engine(id)
	if err != nil {
		return 0, nil
	}
	edits, err := engine.Edits(k.life)
	if err != nil {
		return 0, err
	}
	var refused []itemsync.Record
	for _, r := range edits {
		if r.Edit.State == itemsync.Refused {
			refused = append(refused, r)
		} else {
			waiting++
		}
	}
	return waiting, k.cfg.Events.Refused(id, refused)
}
