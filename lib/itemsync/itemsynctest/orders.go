package itemsynctest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/itemsync"
)

// World is what a sync runs between.
type World struct {
	Store  itemsync.Store
	Remote itemsync.Remote
	Server Server
	// Restarted is called when the engine starts again after a crash; nil
	// for nothing to do.
	Restarted func()
	// Nameless is a Remote whose server has no place for the UID of an
	// item, an itemsync.Partial.
	Nameless bool
}

// Quiet are Events that nobody hears.
type Quiet struct{}

// Changed implements itemsync.Events.
func (Quiet) Changed([]itemsync.ID) {}

// Conflicted implements itemsync.Events.
func (Quiet) Conflicted([]itemsync.Conflict) {}

// Synced implements itemsync.Events.
func (Quiet) Synced(error) {}

// Counter makes the texts prefix1, prefix2 and so on.
func Counter(prefix string) func() string {
	var n atomic.Int64
	return func() string { return prefix + strconv.FormatInt(n.Add(1), 10) }
}

// The fields the changes of a run set.
const (
	title = "matter"
	note  = "remark"
)

// change is one of the two changes of a run.
type change struct {
	name string
	// remote is a change by another client.
	remote bool
	// field is what it sets, "" for a deletion.
	field string
	// creates is a change that makes the item.
	creates bool
	// stale is a change by a user who began before the run did.
	stale bool
}

// changes are the changes a run is made of. A change of the title and one
// of the note stand for any two that can be merged.
var changes = [...]change{
	{name: "local title", field: title},
	{name: "local title begun before", field: title, stale: true},
	{name: "local deletion"},
	{name: "remote title", remote: true, field: title},
	{name: "remote note", remote: true, field: note},
	{name: "remote deletion", remote: true},
}

// creation makes the item, so it only goes first.
var creation = change{name: "creation", field: title, creates: true}

// Orders runs a sync with two changes, in every order: each two changes
// there are, each at every point between two steps of the sync, and with
// crashes also a crash at every point from the first change on. It fails
// the test when a change is lost that no other was made in knowledge of,
// when an item is there twice, or when both sides do not end up the same.
//
// Orders that cannot differ are run once. An engine touches the world only
// through its Store and its Remote and keeps nothing between syncs, so the
// end of one step and the beginning of the next are one point, and a crash
// after steps that only read is the crash before them. A user who makes
// the first change saw what everybody sees, whenever they began.
func Orders(t *testing.T, crashes bool, build func() World) {
	t.Helper()
	for _, first := range append(changes[:], creation) {
		if first.stale {
			continue
		}
		for _, second := range changes {
			t.Run(first.name+", "+second.name, func(t *testing.T) {
				t.Parallel()
				orders(t, crashes, [2]change{first, second}, build)
			})
		}
	}
}

// never is a point that no run gets to.
const never = -1

func orders(t *testing.T, crashes bool, both [2]change, build func() World) {
	for i, onTime := 0, true; onTime; i++ {
		onTime = false
		for j, second := i, true; second; j++ {
			whole := playOne(t, both, [2]int{i, j}, never, build)
			onTime = onTime || whole.onTime[0]
			second = whole.onTime[1]
			if !crashes {
				continue
			}
			for _, crash := range whole.crashes {
				if crash >= whole.late && j > whole.late {
					break
				}
				second = playOne(t, both, [2]int{i, j}, crash, build).onTime[1] || second
			}
		}
	}
}

// OneOrderOfEach runs each two changes of Orders, one right after the other,
// and an item made with a crash at each point that follows. It suits a
// World that is slow to build: it tests the store or the server, where
// Orders tests the engine.
func OneOrderOfEach(t *testing.T, build func() World) {
	t.Helper()
	for _, first := range changes {
		for _, second := range changes {
			t.Run(first.name+", "+second.name, func(t *testing.T) {
				playOne(t, [2]change{first, second}, [2]int{0, 0}, never, build)
			})
		}
	}
	for _, second := range changes {
		t.Run(creation.name+", "+second.name, func(t *testing.T) {
			for crash := 0; playOne(t, [2]change{creation, second}, [2]int{0, crash}, crash, build).crashed; crash++ {
			}
		})
	}
}

// playOne runs one order. When it fails it is run again to tell its
// story.
func playOne(t *testing.T, both [2]change, at [2]int, crash int, build func() World) *run {
	t.Helper()
	r := newRun(build(), both, at, crash)
	if err := r.play(t.Context()); err != nil {
		told := newRun(build(), both, at, crash)
		told.tells = true
		t.Fatalf("changes at the points %d and %d, crash at %d: %v\nagain: %v\n%s", at[0], at[1], crash, err, told.play(t.Context()), told.story)
	}
	return r
}

// run is one order.
type run struct {
	World
	engine *itemsync.Engine
	ids    func() string
	ops    [2]change
	at     [2]int
	crash  int

	step    int
	dead    bool
	crashed bool
	// moved is that something was written since the last point, and
	// crashes are the points from the first change on where that was so.
	moved   bool
	crashes []int
	// late is the step before which a change was made because the sync had
	// ended, past every step when both were made on time. Orders whose
	// second point is later still are the same from there on.
	late int
	// writes counts what the engine wrote.
	writes int
	// inside is set while a change is made, whose own steps are not
	// points of the run.
	inside bool
	done   [2]bool
	onTime [2]bool
	made   [2]bool
	// knew is that the second change was made in knowledge of the first.
	knew  bool
	id    itemsync.ID
	begun Fields
	// tells is a run that writes its story down, for one that failed.
	tells bool
	story string
}

func newRun(w World, ops [2]change, at [2]int, crash int) *run {
	r := &run{World: w, ops: ops, at: at, crash: crash, late: math.MaxInt, ids: Counter("id"), begun: Fields{UID: "item", title: "t0", note: "n0"}}
	r.start()
	return r
}

// start starts the engine, the first time or after a crash.
func (r *run) start() {
	engine, err := itemsync.New(itemsync.Config{
		Remote: gatedRemote{r}, Store: gatedStore{r}, Rules: Rules{}, Events: Quiet{},
		NewID: r.ids, Now: func() time.Time { return time.Unix(0, 0) }, After: time.After,
		Retry: backoff.Exponential{Initial: time.Second, Max: time.Minute},
	})
	if err != nil {
		panic(err)
	}
	r.engine, r.dead = engine, false
}

var errCrash = errors.New("the engine is no more")

// pause is a point of the run: the changes and the crash that are to
// happen now do.
func (r *run) pause(ctx context.Context, before string) error {
	if r.dead {
		return errCrash
	}
	if r.inside {
		return nil
	}
	step := r.step
	r.step++
	r.tell("%d: %s\n", step, before)
	for i := range r.ops {
		if !r.done[i] && r.at[i] == step {
			r.onTime[i] = true
			if err := r.change(ctx, i); err != nil {
				return err
			}
		}
	}
	if r.moved && r.done[0] {
		r.crashes = append(r.crashes, step)
	}
	r.moved = false
	if step == r.crash {
		r.tell("crash\n")
		r.dead, r.crashed = true, true
		return errCrash
	}
	return nil
}

// tell adds to the story of a run that tells it.
func (r *run) tell(format string, args ...any) {
	if r.tells {
		r.story += fmt.Sprintf(format, args...)
	}
}

// token is the value change i sets its field to.
func token(i int) string { return "change" + strconv.Itoa(i) }

// change makes change i.
func (r *run) change(ctx context.Context, i int) error {
	r.inside = true
	defer func() { r.inside = false }()
	r.done[i], r.moved = true, true
	seen, made, err := r.make(ctx, i)
	if err != nil {
		return fmt.Errorf("%s: %w", r.ops[i].name, err)
	}
	r.made[i] = made
	if i == 1 && r.made[0] {
		r.knew = seen[r.ops[0].field] == token(0)
	}
	r.tell("%s, made %v of %v\n", r.ops[i].name, made, seen)
	return nil
}

// make makes change i, and tells what it was made from and whether there
// was something to change.
func (r *run) make(ctx context.Context, i int) (seen Fields, made bool, err error) {
	op := r.ops[i]
	switch {
	case op.creates:
		r.id, err = r.engine.Create(ctx, r.begun.With(op.field, token(i)).Content())
		return Fields{}, true, err
	case op.remote:
		items := r.Server.Contents()
		if len(items) == 0 {
			return nil, false, nil
		}
		name := slices.Min(slices.Collect(maps.Keys(items)))
		seen = ParseFields(items[name])
		if op.field == "" {
			r.Server.Remove(name)
		} else {
			r.Server.Put(name, seen.With(op.field, token(i)).Content())
		}
		return seen, true, nil
	}
	records, err := Records(ctx, r.Store)
	if err != nil {
		return nil, false, err
	}
	var shown *itemsync.Content
	if held, ok := records[r.id]; ok {
		shown = held.Shown()
	}
	if op.field == "" {
		if shown == nil {
			return nil, false, nil
		}
		return ParseFields(*shown), true, r.engine.Delete(ctx, r.id, *shown)
	}
	from := r.begun.Content()
	if shown != nil && !op.stale {
		from = *shown
	}
	seen = ParseFields(from)
	_, err = r.engine.Edit(ctx, r.id, from, seen.With(op.field, token(i)).Content())
	return seen, true, err
}

// maxSyncs is how many syncs a run may take.
const maxSyncs = 20

// play runs the order to its end, which is a sync that finds nothing to
// do, and checks how it ended.
func (r *run) play(ctx context.Context) error {
	if !r.ops[0].creates {
		r.inside = true
		r.Server.Put("item", r.begun.Content())
		if err := r.engine.Sync(ctx); err != nil {
			return err
		}
		records, err := Records(ctx, r.Store)
		if err != nil {
			return err
		}
		for id, held := range records {
			r.id, r.begun = id, ParseFields(*held.Shown())
		}
		r.inside = false
	}
	for range maxSyncs {
		idle := !slices.Contains(r.done[:], false)
		written := r.writes
		err := r.engine.Sync(ctx)
		if r.dead {
			r.start()
			if r.Restarted != nil {
				r.Restarted()
			}
			continue
		}
		if err != nil {
			return err
		}
		if next := slices.Index(r.done[:], false); next >= 0 {
			r.late = r.step
			if err := r.change(ctx, next); err != nil {
				return err
			}
			continue
		}
		if idle && r.writes == written {
			return r.judge(ctx)
		}
	}
	return errors.New("the sync does not come to an end")
}

// judge checks how the run ended.
func (r *run) judge(ctx context.Context) error {
	records, err := Records(ctx, r.Store)
	if err != nil {
		return err
	}
	if held, ok := records[r.id]; ok && r.ops[0].creates && ParseFields(*held.Shown())[UID] != r.begun[UID] {
		return fmt.Errorf("the item made here has become %v", held.Shown())
	}
	var here, there []string
	var items []Fields
	for _, held := range records {
		if held.Edit != nil {
			return fmt.Errorf("a change was not sent: %+v", held)
		}
		item := ParseFields(*held.Shown())
		items = append(items, item)
		if r.Nameless {
			item = item.without(UID)
		}
		here = append(here, item.Content().Data)
	}
	for _, c := range r.Server.Contents() {
		there = append(there, ParseFields(c).Content().Data)
	}
	slices.Sort(here)
	slices.Sort(there)
	if !slices.Equal(here, there) {
		return fmt.Errorf("here are %q, on the server %q", here, there)
	}
	r.tell("in the end %v\n", items)
	first, second := r.ops[0], r.ops[1]
	replaced := r.made[1] && r.knew && (second.field == "" || second.field == first.field)
	lives := [2]bool{r.made[0] && first.field != "" && !replaced, r.made[1] && second.field != ""}
	want := 1
	switch {
	case lives[0] && lives[1] && first.field == second.field:
		want = 2
	case !lives[0] && !lives[1] && (r.made[0] || r.made[1]):
		want = 0
	}
	// When the answer to the first change was lost, nobody here can tell
	// that the other client knew of it, so it is kept.
	spare := 0
	if r.crashed && r.knew && second.remote {
		spare = 1
	}
	if len(items) < want || len(items) > want+spare {
		return fmt.Errorf("%d items, want %d", len(items), want)
	}
	for i, alive := range lives {
		held := 0
		for _, f := range items {
			if f[r.ops[i].field] == token(i) {
				held++
			}
		}
		if alive && held != 1 {
			return fmt.Errorf("the %s is in %d items", r.ops[i].name, held)
		}
	}
	for i, a := range items {
		for _, b := range items[i+1:] {
			if a[UID] != "" && a[UID] == b[UID] || a[title] == b[title] && a[note] == b[note] {
				return fmt.Errorf("the item %v is there twice", a)
			}
		}
	}
	return nil
}

// gate has the run pause before do.
func gate[T any](ctx context.Context, r *run, name string, do func() (T, error)) (T, error) {
	if err := r.pause(ctx, name); err != nil {
		var none T
		return none, err
	}
	return do()
}

// wrote notes that the engine changed the world, or tried to.
func (r *run) wrote() {
	r.moved = true
	r.writes++
}

// gatedStore is the store of a run.
type gatedStore struct{ r *run }

func (g gatedStore) Update(ctx context.Context, do func(itemsync.Tx) error) error {
	_, err := gate(ctx, g.r, "a transaction", func() (struct{}, error) {
		return struct{}{}, g.r.Store.Update(ctx, func(tx itemsync.Tx) error { return do(watchedTx{tx, g.r}) })
	})
	return err
}

// watchedTx notes what is written.
type watchedTx struct {
	itemsync.Tx
	r *run
}

func (w watchedTx) SetToken(ctx context.Context, token itemsync.Token) error {
	w.r.wrote()
	return w.Tx.SetToken(ctx, token)
}

func (w watchedTx) Write(ctx context.Context, records []itemsync.Record) error {
	w.r.wrote()
	return w.Tx.Write(ctx, records)
}

func (w watchedTx) Drop(ctx context.Context, ids []itemsync.ID) error {
	w.r.wrote()
	return w.Tx.Drop(ctx, ids)
}

// gatedRemote is the server of a run.
type gatedRemote struct{ r *run }

func (g gatedRemote) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	if p, ok := g.r.Remote.(itemsync.Partial); ok {
		return p.Whole(kept, got)
	}
	return got, false
}

func (g gatedRemote) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	return gate(ctx, g.r, "looking for changes", func() (itemsync.Changes, error) { return g.r.Remote.Changes(ctx, since) })
}

func (g gatedRemote) Fetch(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Item, error) {
	return gate(ctx, g.r, "fetching", func() ([]itemsync.Item, error) { return g.r.Remote.Fetch(ctx, refs) })
}

func (g gatedRemote) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	return gate(ctx, g.r, "finding", func() (*itemsync.Item, error) { return g.r.Remote.Find(ctx, name) })
}

func (g gatedRemote) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	return gate(ctx, g.r, "creating", func() (itemsync.Item, error) {
		g.r.wrote()
		return g.r.Remote.Create(ctx, name, c)
	})
}

func (g gatedRemote) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return gate(ctx, g.r, "replacing", func() (itemsync.Item, error) {
		g.r.wrote()
		return g.r.Remote.Replace(ctx, at, c)
	})
}

func (g gatedRemote) Delete(ctx context.Context, at itemsync.Stamp) error {
	_, err := gate(ctx, g.r, "deleting", func() (struct{}, error) {
		g.r.wrote()
		return struct{}{}, g.r.Remote.Delete(ctx, at)
	})
	return err
}
