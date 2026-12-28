package itemsynctest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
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
	n := 0
	return func() string {
		n++
		return prefix + strconv.Itoa(n)
	}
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
// crashes also a crash at every point from the first change on. It fails the test when a change is
// lost that no other was made in knowledge of, when an item is there
// twice, or when both sides do not end up the same.
func Orders(t *testing.T, crashes bool, build func() World) {
	t.Helper()
	for _, first := range append(changes[:], creation) {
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
	for i := 0; ; i++ {
		var fired [2]bool
		for j := i; ; j++ {
			fired = playOne(t, both, [2]int{i, j}, never, build).onTime
			for crash := i; crashes && playOne(t, both, [2]int{i, j}, crash, build).crashed; crash++ {
			}
			if !fired[1] {
				break
			}
		}
		if !fired[0] {
			break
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
			for crash := range 25 {
				playOne(t, [2]change{creation, second}, [2]int{0, crash}, crash, build)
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
	r := &run{World: w, ops: ops, at: at, crash: crash, ids: Counter("id"), begun: Fields{UID: "item", title: "t0", note: "n0"}}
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
	r.done[i] = true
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

// settledAfter is how many syncs end a run once both changes are made,
// since the last may have been made in the middle of one, and maxSyncs
// how many a run may take.
const (
	settledAfter = 2
	maxSyncs     = 20
)

// play runs the order to its end and checks how it ended.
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
	quiet := 0
	for range maxSyncs {
		err := r.engine.Sync(ctx)
		if r.dead {
			r.start()
			if r.Restarted != nil {
				r.Restarted()
			}
			quiet = 0
			continue
		}
		if err != nil {
			return err
		}
		if next := slices.Index(r.done[:], false); next >= 0 {
			if err := r.change(ctx, next); err != nil {
				return err
			}
			quiet = 0
			continue
		}
		if quiet++; quiet == settledAfter {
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
	var here, there []string
	for _, held := range records {
		if held.Edit != nil {
			return fmt.Errorf("a change was not sent: %+v", held)
		}
		here = append(here, held.Shown().Data)
	}
	var items []Fields
	for _, c := range r.Server.Contents() {
		there = append(there, c.Data)
		items = append(items, ParseFields(c))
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
			if a[UID] == b[UID] || a[title] == b[title] && a[note] == b[note] {
				return fmt.Errorf("the item %v is there twice", a)
			}
		}
	}
	return nil
}

// gate has the run pause before and after do.
func gate[T any](ctx context.Context, r *run, name string, do func() (T, error)) (T, error) {
	var none T
	if err := r.pause(ctx, "before "+name); err != nil {
		return none, err
	}
	out, err := do()
	if crash := r.pause(ctx, "after "+name); crash != nil {
		return none, crash
	}
	return out, err
}

// gatedStore is the store of a run.
type gatedStore struct{ r *run }

func (g gatedStore) Update(ctx context.Context, do func(itemsync.Tx) error) error {
	_, err := gate(ctx, g.r, "a transaction", func() (struct{}, error) { return struct{}{}, g.r.Store.Update(ctx, do) })
	return err
}

// gatedRemote is the server of a run.
type gatedRemote struct{ r *run }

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
	return gate(ctx, g.r, "creating", func() (itemsync.Item, error) { return g.r.Remote.Create(ctx, name, c) })
}

func (g gatedRemote) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	return gate(ctx, g.r, "replacing", func() (itemsync.Item, error) { return g.r.Remote.Replace(ctx, at, c) })
}

func (g gatedRemote) Delete(ctx context.Context, at itemsync.Stamp) error {
	_, err := gate(ctx, g.r, "deleting", func() (struct{}, error) { return struct{}{}, g.r.Remote.Delete(ctx, at) })
	return err
}
