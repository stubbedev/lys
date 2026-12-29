package itemsync_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// server is a Remote that counts what it is sent and fails when told to.
type server struct {
	*itemsynctest.Remote
	sent []string
	// fails is the error of each request that changes something, nil for
	// none.
	fails error
	// late are what a request that failed does all the same, once the
	// server was asked for it.
	late   []func()
	delays bool
	// answers takes the place of Changes.
	answers func(itemsync.Token) (itemsync.Changes, error)
	// whole takes the place of Whole.
	whole func(kept, got itemsync.Content) (itemsync.Content, bool)
}

func (s *server) Whole(kept, got itemsync.Content) (itemsync.Content, bool) {
	if s.whole != nil {
		return s.whole(kept, got)
	}
	return s.Remote.Whole(kept, got)
}

func (s *server) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	if s.answers != nil {
		return s.answers(since)
	}
	return s.Remote.Changes(ctx, since)
}

func (s *server) Find(ctx context.Context, name itemsync.Name) (*itemsync.Item, error) {
	item, err := s.Remote.Find(ctx, name)
	for _, do := range s.late {
		do()
	}
	s.late = nil
	return item, err
}

func (s *server) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	s.sent = append(s.sent, "create "+c.Data)
	if s.fails != nil {
		if s.delays {
			s.late = append(s.late, func() { _, _ = s.Remote.Create(ctx, name, c) })
		}
		return itemsync.Item{}, s.fails
	}
	return s.Remote.Create(ctx, name, c)
}

func (s *server) Replace(ctx context.Context, at itemsync.Stamp, c itemsync.Content) (itemsync.Item, error) {
	s.sent = append(s.sent, "replace "+c.Data)
	if s.fails != nil {
		return itemsync.Item{}, s.fails
	}
	return s.Remote.Replace(ctx, at, c)
}

func (s *server) Delete(ctx context.Context, at itemsync.Stamp) error {
	s.sent = append(s.sent, "delete")
	if s.fails != nil {
		return s.fails
	}
	return s.Remote.Delete(ctx, at)
}

// told are the Events of a kit.
type told struct {
	itemsynctest.Quiet
	conflicts []itemsync.Conflict
	changed   []itemsync.ID
	synced    chan error
}

func (e *told) Changed(ids []itemsync.ID) { e.changed = append(e.changed, ids...) }

func (e *told) Conflicted(c []itemsync.Conflict) { e.conflicts = append(e.conflicts, c...) }

func (e *told) Synced(err error) { e.synced <- err }

type kit struct {
	*itemsync.Engine
	t      *testing.T
	server *server
	store  *itemsynctest.Store
	told   *told
	now    time.Time
	waits  chan time.Duration
	wake   chan time.Time
}

func newKit(t *testing.T) *kit {
	t.Helper()
	k := &kit{
		t: t, server: &server{Remote: itemsynctest.NewRemote(false)}, store: itemsynctest.NewStore(), told: &told{synced: make(chan error, 1)},
		now: time.Unix(1000, 0), waits: make(chan time.Duration, 1), wake: make(chan time.Time),
	}
	var err error
	k.Engine, err = itemsync.New(itemsync.Config{
		Remote: k.server, Store: k.store, Rules: itemsynctest.Rules{}, Events: k.told, NewID: itemsynctest.Counter("id"),
		Now:   func() time.Time { return k.now },
		After: func(d time.Duration) <-chan time.Time { k.waits <- d; return k.wake },
		Retry: backoff.Exponential{Initial: time.Second, Max: 4 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (k *kit) sync() {
	k.t.Helper()
	if err := k.Sync(k.t.Context()); err != nil {
		k.t.Fatal(err)
	}
}

func (k *kit) record(id itemsync.ID) (itemsync.Record, bool) {
	k.t.Helper()
	records, err := itemsynctest.Records(k.t.Context(), k.store)
	if err != nil {
		k.t.Fatal(err)
	}
	r, ok := records[id]
	return r, ok
}

func (k *kit) create(title string) itemsync.ID {
	k.t.Helper()
	id, err := k.Create(k.t.Context(), titled(title))
	if err != nil {
		k.t.Fatal(err)
	}
	return id
}

func (k *kit) edit(id itemsync.ID, from, to itemsync.Content) itemsync.ID {
	k.t.Helper()
	at, err := k.Edit(k.t.Context(), id, from, to)
	if err != nil {
		k.t.Fatal(err)
	}
	return at
}

func (k *kit) wantSent(want ...string) {
	k.t.Helper()
	if !slices.Equal(k.server.sent, want) {
		k.t.Fatalf("the server was sent %q, want %q", k.server.sent, want)
	}
	k.server.sent = nil
}

func titled(title string) itemsync.Content { return itemsynctest.Fields{"title": title}.Content() }

func TestChangesAreSentOnceAsWhatTheyCameTo(t *testing.T) {
	k := newKit(t)
	id := k.create("a")
	k.edit(id, titled("a"), titled("b"))
	short := k.create("never there")
	if err := k.Delete(t.Context(), short, titled("never there")); err != nil {
		t.Fatal(err)
	}
	k.sync()
	k.wantSent("create title=b\n")
	k.edit(id, titled("b"), titled("c"))
	k.edit(id, titled("c"), titled("b"))
	k.sync()
	k.wantSent()
	k.edit(id, titled("b"), titled("c"))
	if err := k.Delete(t.Context(), id, titled("c")); err != nil {
		t.Fatal(err)
	}
	k.sync()
	k.wantSent("delete")
	if r, ok := k.record(id); ok {
		t.Fatalf("a deleted item is remembered as %+v", r)
	}
}

func TestARefusedChangeStaysUntilTheUserDecides(t *testing.T) {
	k := newKit(t)
	id := k.create("a")
	k.sync()
	k.server.sent = nil
	k.server.Refuse(func(c itemsync.Content) error {
		if c == titled("bad") {
			return fmt.Errorf("%w: too bad", itemsync.ErrRefused)
		}
		return nil
	})
	k.edit(id, titled("a"), titled("bad"))
	good := k.create("good")
	k.sync()
	k.wantSent("replace title=bad\n", "create title=good\n")
	r, _ := k.record(id)
	if r.Edit == nil || r.Edit.State != itemsync.Refused || *r.Shown() != titled("bad") || r.Edit.Failure == "" {
		t.Fatalf("%+v", r.Edit)
	}
	if r, _ := k.record(good); r.Edit != nil {
		t.Fatalf("the change after it was not sent: %+v", r.Edit)
	}
	k.sync()
	k.wantSent()
	if err := k.Retry(t.Context()); err != nil {
		t.Fatal(err)
	}
	k.sync()
	k.wantSent("replace title=bad\n")
	for _, one := range []itemsync.ID{id, good, "none"} {
		if err := k.RetryOne(t.Context(), one); err != nil {
			t.Fatal(err)
		}
	}
	k.sync()
	k.wantSent("replace title=bad\n")
	if err := k.Discard(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	k.sync()
	k.wantSent()
	if r, _ := k.record(id); r.Edit != nil || *r.Shown() != titled("a") {
		t.Fatalf("after giving it up %+v", r)
	}
	k.edit(id, titled("a"), titled("bad"))
	k.sync()
	k.edit(id, titled("bad"), titled("better"))
	k.sync()
	k.wantSent("replace title=bad\n", "replace title=better\n")
}

// What something on the server made of an item is sent there, until it was.
func TestTheServerGetsWhatItIsOwed(t *testing.T) {
	k := newKit(t)
	id := k.create("monday")
	k.sync()
	k.server.sent = nil
	k.server.whole = func(_, got itemsync.Content) (itemsync.Content, bool) {
		if got == titled("done") {
			return titled("tuesday"), true
		}
		return got, false
	}
	for ref := range k.server.Contents() {
		k.server.Put(ref, titled("done"))
	}
	k.server.fails = errors.New("down")
	for range 2 {
		if err := k.Sync(t.Context()); !errors.Is(err, k.server.fails) {
			t.Fatalf("a sync that failed: %v", err)
		}
		k.wantSent("replace title=tuesday\n")
		if r, _ := k.record(id); r.Edit == nil || *r.Shown() != titled("tuesday") {
			t.Fatalf("%+v", r)
		}
		if err := k.Retry(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	k.server.fails = nil
	k.sync()
	k.wantSent("replace title=tuesday\n")
	k.sync()
	k.wantSent()
	if r, _ := k.record(id); r.Edit != nil || *r.Shown() != titled("tuesday") {
		t.Fatalf("%+v", r)
	}
}

// busy is a server that asks to be left alone.
type busy struct{ wait time.Duration }

func (busy) Error() string { return "busy" }

func (b busy) RetryAfter() time.Duration { return b.wait }

func TestAChangeThatFailsWaitsLongerEachTime(t *testing.T) {
	k := newKit(t)
	id := k.create("a")
	k.server.fails = errors.New("down")
	for _, wait := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second} {
		if err := k.Sync(t.Context()); !errors.Is(err, k.server.fails) {
			t.Fatalf("a sync that failed: %v", err)
		}
		k.wantSent("create title=a\n")
		if r, _ := k.record(id); !r.Edit.Due.Equal(k.now.Add(wait)) || r.Edit.Failure != "down" {
			t.Fatalf("%+v, want to wait %v", r.Edit, wait)
		}
		k.now = k.now.Add(wait - 1)
		k.sync()
		k.wantSent()
		k.now = k.now.Add(1)
	}
	k.server.fails = busy{wait: time.Hour}
	if err := k.Sync(t.Context()); !errors.Is(err, k.server.fails) {
		t.Fatal(err)
	}
	if r, _ := k.record(id); !r.Edit.Due.Equal(k.now.Add(time.Hour)) {
		t.Fatalf("%+v, want to wait as long as the server asks", r.Edit)
	}
	k.server.fails, k.server.sent = nil, nil
	k.edit(id, titled("a"), titled("b"))
	k.now = k.now.Add(-24 * time.Hour)
	k.sync()
	k.wantSent("create title=b\n")
}

// An item whose making was answered with an error, not found when it was
// looked for, and then made all the same is there once.
func TestARequestThatIsLateMakesNoTwin(t *testing.T) {
	k := newKit(t)
	id := k.create("a")
	k.server.fails, k.server.delays = errors.New("timeout"), true
	if err := k.Sync(t.Context()); err == nil {
		t.Fatal("the request did not fail")
	}
	k.server.fails = nil
	k.now = k.now.Add(time.Minute)
	k.sync()
	k.sync()
	records, err := itemsynctest.Records(t.Context(), k.store)
	if err != nil || len(records) != 1 || records[id].Edit != nil || len(k.server.Contents()) != 1 {
		t.Fatalf("here %+v, there %v, %v", records, k.server.Contents(), err)
	}
}

func TestAChangeIsMadeToWhatTheUserSaw(t *testing.T) {
	k := newKit(t)
	saw := itemsynctest.Fields{"title": "a", "note": "n"}
	k.server.Put("x", saw.Content())
	k.sync()
	id := k.told.changed[0]
	k.server.Put("x", saw.With("title", "theirs").Content())
	k.sync()

	if at := k.edit(id, saw.Content(), saw.With("note", "mine").Content()); at != id {
		t.Fatalf("a change of another field went to %s", at)
	}
	both := itemsynctest.Fields{"title": "theirs", "note": "mine"}
	if r, _ := k.record(id); *r.Shown() != both.Content() {
		t.Fatalf("the item holds %q", r.Shown().Data)
	}
	if err := k.Delete(t.Context(), id, saw.Content()); !errors.Is(err, itemsync.ErrChanged) {
		t.Fatalf("an item deleted that the user did not see so: %v", err)
	}
	at := k.edit(id, saw.Content(), saw.With("title", "mine").Content())
	if at == id || !slices.Equal(k.told.conflicts, []itemsync.Conflict{{Kind: itemsync.Copied, ID: id, Copy: at}}) {
		t.Fatalf("a change of the same field went to %s, %v", at, k.told.conflicts)
	}
	k.sync()
	if got := k.server.Contents(); len(got) != 2 || got["x"] != both.Content() {
		t.Fatalf("the server holds %v", got)
	}

	if err := k.Delete(t.Context(), id, both.Content()); err != nil {
		t.Fatal(err)
	}
	k.sync()
	k.edit(id, both.Content(), both.Content())
	k.sync()
	if r, ok := k.record(id); !ok || r.Edit != nil || *r.Shown() != both.Content() || len(k.server.Contents()) != 2 {
		t.Fatalf("a deletion undone after it was sent: %+v, the server holds %v", r, k.server.Contents())
	}
}

func TestAServerThatContradictsItselfEndsTheSync(t *testing.T) {
	k := newKit(t)
	x, y := titled("x"), titled("y")
	k.server.answers = func(since itemsync.Token) (itemsync.Changes, error) {
		return itemsync.Changes{Next: "1", More: since == "1"}, nil
	}
	k.sync()
	if err := k.Sync(t.Context()); err == nil {
		t.Fatal("a server that never comes to an end was asked until it did")
	}
	k.server.answers = func(itemsync.Token) (itemsync.Changes, error) {
		at := func(etag itemsync.ETag, c *itemsync.Content) itemsync.Change {
			return itemsync.Change{Ref: "/x", ETag: etag, Content: c}
		}
		return itemsync.Changes{Changed: []itemsync.Change{at("1", &x), at("2", &y)}, Next: "2"}, nil
	}
	k.sync()
	records, err := itemsynctest.Records(t.Context(), k.store)
	if err != nil || len(records) != 1 || *records[k.told.changed[0]].Shown() != y {
		t.Fatalf("an item told of twice is %+v, %v", records, err)
	}
	k.server.answers = func(itemsync.Token) (itemsync.Changes, error) { return itemsync.Changes{}, itemsync.ErrToken }
	if err := k.Sync(t.Context()); !errors.Is(err, itemsync.ErrToken) {
		t.Fatalf("a server that knows no token at all: %v", err)
	}
}

func TestRunSyncsWhenThereIsAReason(t *testing.T) {
	k := newKit(t)
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- k.Run(ctx, time.Hour) }()
	step := func(why string, wait time.Duration, failed error) {
		t.Helper()
		if err := <-k.told.synced; !errors.Is(err, failed) || (err == nil) != (failed == nil) {
			t.Fatalf("%s: %v, want %v", why, err, failed)
		}
		if got := <-k.waits; got != wait {
			t.Fatalf("%s: waits %v, want %v", why, got, wait)
		}
	}
	step("at first", time.Hour, nil)
	k.server.fails = errors.New("down")
	k.create("a")
	step("a change", time.Second, k.server.fails)
	k.now = k.now.Add(time.Second)
	k.wake <- k.now
	step("a second failure", 2*time.Second, k.server.fails)
	k.wake <- k.now
	step("not due yet", 2*time.Second, nil)
	k.now, k.server.fails = k.now.Add(2*time.Second), nil
	k.wake <- k.now
	step("the server is back", time.Hour, nil)
	if len(k.server.Contents()) != 1 {
		t.Fatalf("the server holds %v", k.server.Contents())
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Fatalf("Run ended with %v", err)
	}
}

func TestAnEngineNeedsAWaitThatGrows(t *testing.T) {
	if _, err := itemsync.New(itemsync.Config{}); err == nil {
		t.Fatal("an engine that would retry without a pause was made")
	}
}
