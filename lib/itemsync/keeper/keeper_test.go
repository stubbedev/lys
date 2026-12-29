package keeper

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/itemsync/remote"
	"github.com/stubbedev/lys/lib/itemsync/standing"
)

var (
	errSignIn  = errors.New("the password is wrong")
	errNoRoute = errors.New("no route")
)

// heard are the events of a Keeper, in short.
type heard struct {
	mu       sync.Mutex
	changed  int
	stands   int
	synced   int
	refused  []itemsync.ID
	conflict []Conflict
}

func (h *heard) hears(what func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	what()
}

func (h *heard) Changed(string) { h.hears(func() { h.changed++ }) }
func (h *heard) Conflicted(_ string, kept []Conflict) {
	h.hears(func() { h.conflict = append(h.conflict, kept...) })
}
func (h *heard) Stands(string) { h.hears(func() { h.stands++ }) }
func (h *heard) Synced(string) { h.hears(func() { h.synced++ }) }
func (h *heard) Refused(_ string, changes []itemsync.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.refused = nil
	for _, r := range changes {
		h.refused = append(h.refused, r.ID)
	}
	return nil
}

// server is a Remote that fails with its error, and that refuses to be
// written to.
type server struct {
	*itemsynctest.Remote
	down    error
	refuses bool
}

func (s *server) Changes(ctx context.Context, since itemsync.Token) (itemsync.Changes, error) {
	if s.down != nil {
		return itemsync.Changes{}, s.down
	}
	return s.Remote.Changes(ctx, since)
}

func (s *server) Create(ctx context.Context, name itemsync.Name, c itemsync.Content) (itemsync.Item, error) {
	if s.refuses {
		return itemsync.Item{}, itemsync.ErrRefused
	}
	return s.Remote.Create(ctx, name, c)
}

func content(title string) *itemsync.Content {
	c := itemsynctest.Fields{"title": title}.Content()
	return &c
}

func keeping(t *testing.T) (*Keeper[string], *heard) {
	t.Helper()
	h := &heard{}
	k := New(t.Context(), Config[string]{
		Rules: itemsynctest.Rules{}, Events: h, NewID: itemsynctest.Counter("id"), Now: time.Now, After: time.After,
		NeedsSignIn: func(err error) bool { return errors.Is(err, errSignIn) }, Log: func(err error) { t.Log(err) },
	})
	t.Cleanup(k.Close)
	return k, h
}

func open1(t *testing.T, k *Keeper[string], id string, r itemsync.Remote, alone bool) *itemsynctest.Store {
	t.Helper()
	store := itemsynctest.NewStore()
	account := "work"
	if alone {
		account = ""
	}
	if err := k.Open(id, Collection{Items: store, Remote: r, Poll: time.Hour, Account: account, Alone: alone}); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestACollectionStandsAsItsServerAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k, _ := keeping(t)
		s := &server{Remote: itemsynctest.NewRemote(true)}
		open1(t, k, "a", s, false)
		for _, tt := range []struct {
			down error
			want standing.State
		}{{nil, standing.Ready}, {errNoRoute, standing.Offline}, {errSignIn, standing.SignIn}, {nil, standing.Ready}} {
			synctest.Wait()
			s.down = tt.down
			k.KickAccount("work")
			synctest.Wait()
			got, ok := k.Standing("a")
			if !ok || got.State != tt.want || (got.Failure != "") != (tt.down != nil) {
				t.Errorf("for %v it stands %+v, want %s", tt.down, got, tt.want)
			}
		}
		if _, ok := k.Standing("b"); ok {
			t.Error("there is one that was never opened")
		}
		k.Shut("a")
		if _, ok := k.Standing("a"); ok || k.Account("a") != "" {
			t.Error("one that was shut is still kept")
		}
	})
}

func TestWhenACollectionWasSyncedIsKeptWhileItsServerIsAway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k, h := keeping(t)
		s := &server{Remote: itemsynctest.NewRemote(true), down: errNoRoute}
		open1(t, k, "a", s, false)
		synctest.Wait()
		if at, _ := k.Standing("a"); !at.Synced.IsZero() {
			t.Errorf("one that never was synced was at %s", at.Synced)
		}
		s.down = nil
		k.Kick("a")
		synctest.Wait()
		first := time.Now()
		stands, synced := h.stands, h.synced
		time.Sleep(time.Minute)
		k.Kick("a")
		synctest.Wait()
		if at, _ := k.Standing("a"); !at.Synced.Equal(first.Add(time.Minute)) || h.stands != stands || h.synced != synced+1 {
			t.Errorf("synced at %s, told %d times of a change and %d times of the sync", at.Synced, h.stands-stands, h.synced-synced)
		}
		s.down = errNoRoute
		k.Kick("a")
		synctest.Wait()
		if at, _ := k.Standing("a"); at.State != standing.Offline || !at.Synced.Equal(first.Add(time.Minute)) {
			t.Errorf("without its server it stands %+v", at)
		}
	})
}

func TestCollectionsStandTogetherAsTheWorstOfThem(t *testing.T) {
	early, late := time.Unix(100, 0), time.Unix(200, 0)
	ready := func(at time.Time) Standing { return Standing{State: standing.Ready, Synced: at} }
	offline := Standing{State: standing.Offline, Failure: "no route", Synced: early}
	signIn := Standing{State: standing.SignIn, Failure: "no token"}
	for name, tt := range map[string]struct {
		lists, collections []Standing
		want               Standing
	}{
		"all well":                          {[]Standing{ready(early)}, []Standing{ready(late), ready(late)}, ready(late)},
		"the last of them counts":           {nil, []Standing{ready(late), ready(early)}, ready(early)},
		"one offline":                       {nil, []Standing{ready(late), offline}, offline},
		"one signed out":                    {nil, []Standing{offline, signIn, ready(late)}, signIn},
		"found by none yet":                 {[]Standing{{State: standing.Syncing}}, nil, Standing{State: standing.Syncing}},
		"an account that has none":          {[]Standing{ready(late)}, nil, ready(late)},
		"looked for again":                  {[]Standing{{State: standing.Syncing}}, []Standing{ready(late)}, ready(late)},
		"the list fails, not what is known": {[]Standing{offline}, []Standing{ready(late)}, Standing{State: standing.Offline, Failure: "no route", Synced: late}},
	} {
		if got := Together(tt.lists, tt.collections); got != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}

func TestWhatAServerRefusesIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k, h := keeping(t)
		open1(t, k, "a", &server{Remote: itemsynctest.NewRemote(true), refuses: true}, false)
		steps, err := k.Write(t.Context(), []Step[string]{{In: "a", After: content("x")}})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if !slices.Equal(h.refused, []itemsync.ID{steps[0].Item}) {
			t.Fatalf("refused: %v, want %s", h.refused, steps[0].Item)
		}
		if err := k.Discard(t.Context(), "a", steps[0].Item); err != nil {
			t.Fatal(err)
		}
		k.Kick("a")
		synctest.Wait()
		if len(h.refused) > 0 {
			t.Errorf("given up, %v is refused", h.refused)
		}
	})
}

func TestStepsAreTakenTogetherAndUndone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k, _ := keeping(t)
		a, b := open1(t, k, "a", remote.Local{}, true), open1(t, k, "b", remote.Local{}, true)
		holds := func(when string, store *itemsynctest.Store, want ...string) {
			t.Helper()
			synctest.Wait()
			for i, w := range want {
				want[i] = content(w).Data
			}
			if got, _ := itemsynctest.Shown(t, store); !slices.Equal(got, want) {
				t.Errorf("%s: %q, want %q", when, got, want)
			}
		}
		made, err := k.Write(t.Context(), []Step[string]{{In: "a", After: content("1")}, {In: "a", After: content("2")}})
		if err != nil {
			t.Fatal(err)
		}
		holds("made", a, "1", "2")
		moved, err := k.Write(t.Context(), []Step[string]{
			{In: "a", Item: made[0].Item, Before: content("1")}, {In: "b", After: content("1")}, {In: "a", Item: made[1].Item, Before: content("2"), After: content("3")},
		})
		if err != nil {
			t.Fatal(err)
		}
		holds("moved", a, "3")
		holds("moved", b, "1")
		var back []Step[string]
		for _, st := range slices.Backward(moved) {
			back = append(back, st.Back())
		}
		if _, err := k.Write(t.Context(), back); err != nil {
			t.Fatal(err)
		}
		holds("undone", a, "1", "2")
		holds("undone", b)
		if _, err := k.Write(t.Context(), []Step[string]{{In: "a", After: content("4")}, {In: "gone", After: content("4")}}); !errors.Is(err, ErrNotKept) {
			t.Errorf("into a collection there is none of: %v", err)
		}
		holds("refused", a, "1", "2")
	})
}

func TestWhatWasChangedSinceIsNotReverted(t *testing.T) {
	both := itemsynctest.Fields{"title": "new", "note": "since"}.Content()
	for name, tt := range map[string]struct {
		step Step[string]
		held *itemsync.Content
		want bool
	}{
		"made, untouched":        {Step[string]{After: content("a")}, content("a"), true},
		"made, changed":          {Step[string]{After: content("a")}, content("b"), false},
		"made, gone":             {Step[string]{After: content("a")}, nil, false},
		"deleted, still gone":    {Step[string]{Before: content("a")}, nil, true},
		"deleted, there again":   {Step[string]{Before: content("a")}, content("a"), false},
		"changed, untouched":     {Step[string]{Before: content("old"), After: content("new")}, content("new"), true},
		"changed, more besides":  {Step[string]{Before: content("old"), After: content("new")}, &both, true},
		"changed, changed again": {Step[string]{Before: content("old"), After: content("new")}, content("newer"), false},
	} {
		if got := tt.step.Revertible(itemsynctest.Rules{}, tt.held); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}

func TestAnAccountIsLookedForNowAndThen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		looks, looked, logged := 0, 0, 0
		var fails error
		a := Accounts{After: time.After, Now: time.Now, NeedsSignIn: func(err error) bool { return errors.Is(err, errNoRoute) }, Log: func(error) { logged++ }}
		a.Follow(t.Context(), "work", func(context.Context) error { looks++; return fails }, func() { looked++ })
		synctest.Wait()
		a.Look("work")
		synctest.Wait()
		a.Look("another")
		synctest.Wait()
		if looks != 2 || looked != 2 {
			t.Errorf("looked for %d times and told of %d, want 2", looks, looked)
		}
		if st, _ := a.Standing("work"); st.State != standing.Ready || !st.Synced.Equal(time.Now()) {
			t.Errorf("once looked for it stands %+v", st)
		}
		fails = errNoRoute
		a.LookAll()
		synctest.Wait()
		time.Sleep(firstWait * 10)
		synctest.Wait()
		if looks < 5 || logged != 1 {
			t.Errorf("one that fails is looked for %d times and told of %d times", looks, logged)
		}
		if st, _ := a.Standing("work"); st.State != standing.SignIn || st.Synced.IsZero() {
			t.Errorf("one that is refused stands %+v", st)
		}
		a.Stop()
		was := looks
		time.Sleep(pollLists * 2)
		if looks != was {
			t.Error("it is still looked for")
		}
	})
}

func TestTurnsAreTakenOneAtATime(t *testing.T) {
	turns := NewTurns()
	release, err := turns.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := turns.Begin(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("two at once: %v", err)
	}
	release()
	if _, err := turns.Begin(t.Context()); err != nil {
		t.Error(err)
	}
}
