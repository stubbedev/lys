package keeper

import (
	"context"
	"errors"
	"slices"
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
	changed  int
	stands   int
	refused  []itemsync.ID
	conflict []Conflict
}

func (h *heard) Changed(string)                       { h.changed++ }
func (h *heard) Conflicted(_ string, kept []Conflict) { h.conflict = append(h.conflict, kept...) }
func (h *heard) Stands(string)                        { h.stands++ }
func (h *heard) Refused(_ string, changes []itemsync.Record) error {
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
		looks, logged := 0, 0
		var fails error
		a := Accounts{After: time.After, Log: func(error) { logged++ }}
		a.Follow(t.Context(), "work", func(context.Context) error { looks++; return fails })
		synctest.Wait()
		a.Look("work")
		synctest.Wait()
		a.Look("another")
		synctest.Wait()
		if looks != 2 {
			t.Errorf("looked for %d times, want 2", looks)
		}
		fails = errNoRoute
		a.LookAll()
		synctest.Wait()
		time.Sleep(firstWait * 10)
		synctest.Wait()
		if looks < 5 || logged != 1 {
			t.Errorf("one that fails is looked for %d times and told of %d times", looks, logged)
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
