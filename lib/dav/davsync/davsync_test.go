package davsync_test

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davsync"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// remote is the calendar called work on s, which has the behaviour it has
// when this is called.
func remote(t *testing.T, s *davtest.Server) (*davsync.Remote, *davtest.Collection) {
	t.Helper()
	held := s.Add(dav.Calendars, "work")
	c, err := dav.New(dav.Config{URL: s.URL("/"), HTTP: s.Client(), Limits: dav.DefaultLimits})
	if err != nil {
		t.Fatal(err)
	}
	col, err := c.Collection(t.Context(), dav.Calendars, held.URL())
	if err != nil {
		t.Fatal(err)
	}
	return davsync.New(c, dav.Calendars, col), held
}

// other is another client of a collection.
type other struct{ *davtest.Collection }

func (o other) Contents() map[string]itemsync.Content {
	out := map[string]itemsync.Content{}
	for name, data := range o.Items() {
		out[name] = itemsync.Content{Type: dav.Calendars.ContentType(), Data: data}
	}
	return out
}

func (o other) Put(name string, c itemsync.Content) { o.Collection.Put(name, c.Data) }

func (o other) Remove(name string) { o.Delete(name) }

var servers = map[string]davtest.Behaviour{
	"sync tokens":         {},
	"sync tokens, paged":  {Page: 1},
	"ctags":               {NoSync: true},
	"neither":             {NoSync: true, NoCTag: true},
	"items are rewritten": {Rewrite: rewrite},
}

// rewrite is a server that writes something of its own into an item.
func rewrite(data []byte) []byte {
	return []byte(itemsynctest.ParseFields(itemsync.Content{Data: string(data)}).With(itemsynctest.Stamped, "server").Content().Data)
}

func TestNoChangeIsLostOnAnyKindOfServer(t *testing.T) {
	for name, b := range servers {
		t.Run(name, func(t *testing.T) {
			itemsynctest.OneOrderOfEach(t, func() itemsynctest.World {
				s := davtest.Start(t, b)
				r, held := remote(t, s)
				return itemsynctest.World{Store: itemsynctest.NewStore(), Remote: r, Server: other{held}, Restarted: s.ForgetTokens}
			})
		})
	}
}

func engine(t *testing.T, r itemsync.Remote, store itemsync.Store) *itemsync.Engine {
	t.Helper()
	e, err := itemsync.New(itemsync.Config{
		Remote: r, Store: store, Rules: itemsynctest.Rules{}, Events: itemsynctest.Quiet{}, NewID: itemsynctest.Counter("id"),
		Now: func() time.Time { return time.Unix(0, 0) }, After: time.After, Retry: backoff.Exponential{Initial: 1, Max: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// What was sent when the connection broke is there once, whether the
// server had done it or not.
func TestAnAnswerThatIsLostSendsNothingTwice(t *testing.T) {
	for name, fate := range map[string]davtest.Fate{"after": {Lose: true}, "before": {Drop: true}} {
		t.Run(name, func(t *testing.T) {
			s := davtest.Start(t, davtest.Behaviour{Rewrite: rewrite})
			r, held := remote(t, s)
			store := itemsynctest.NewStore()
			e := engine(t, r, store)
			var cut atomic.Pointer[string]
			s.Decide(func(req *http.Request) davtest.Fate {
				if method := cut.Load(); method != nil && req.Method == *method && cut.CompareAndSwap(method, nil) {
					return fate
				}
				return davtest.Fate{}
			})
			steps := []struct {
				method string
				do     func(itemsync.ID, itemsync.Content) (itemsync.ID, error)
				want   string
			}{
				{http.MethodPut, func(itemsync.ID, itemsync.Content) (itemsync.ID, error) {
					return e.Create(t.Context(), itemsynctest.Fields{"title": "one"}.Content())
				}, "title=one"},
				{http.MethodPut, func(id itemsync.ID, now itemsync.Content) (itemsync.ID, error) {
					return e.Edit(t.Context(), id, now, itemsynctest.ParseFields(now).With("title", "two").Content())
				}, "title=two"},
				{http.MethodDelete, func(id itemsync.ID, now itemsync.Content) (itemsync.ID, error) {
					return id, e.Delete(t.Context(), id, now)
				}, ""},
			}
			var id itemsync.ID
			for _, step := range steps {
				records, err := itemsynctest.Records(t.Context(), store)
				if err != nil {
					t.Fatal(err)
				}
				var now itemsync.Content
				if known, ok := records[id]; ok {
					now = *known.Shown()
				}
				if id, err = step.do(id, now); err != nil {
					t.Fatal(err)
				}
				cut.Store(&step.method)
				if err := e.Sync(t.Context()); err == nil {
					t.Fatal("a sync whose connection broke succeeded")
				}
				if err := errors.Join(e.Retry(t.Context()), e.Sync(t.Context())); err != nil {
					t.Fatal(err)
				}
				items := held.Items()
				if step.want == "" && len(items) == 0 {
					continue
				}
				if len(items) != 1 || !strings.Contains(items[string(id)+".ics"], step.want) {
					t.Fatalf("the server holds %q, want %q once", items, step.want)
				}
			}
		})
	}
}

func TestWhatTheServerSaysTellsWhetherToTryAgain(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{})
	r, held := remote(t, s)
	c := itemsync.Content{Data: "x"}
	created, err := r.Create(t.Context(), "a", c)
	if err != nil || created.Ref != itemsync.Ref(held.Path()+"a.ics") {
		t.Fatalf("%+v, %v", created, err)
	}
	if _, err := r.Create(t.Context(), "a", c); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("made twice: %v", err)
	}
	at := itemsync.Stamp{Ref: created.Ref, ETag: created.ETag}
	held.Put("a.ics", "y")
	if _, err := r.Replace(t.Context(), at, c); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("written over another version: %v", err)
	}
	if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrConflict) {
		t.Errorf("another version deleted: %v", err)
	}
	held.Delete("a.ics")
	if err := r.Delete(t.Context(), at); !errors.Is(err, itemsync.ErrGone) {
		t.Errorf("deleted twice: %v", err)
	}
	if _, err := r.Changes(t.Context(), "ctag:1"); !errors.Is(err, itemsync.ErrToken) {
		t.Errorf("a token of another kind: %v", err)
	}
	held.SetReadOnly(true)
	if _, err := r.Create(t.Context(), "b", c); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("written to a calendar of another: %v", err)
	}
	for code, refused := range map[int]bool{400: true, 403: true, 409: true, 413: true, 507: true, 401: false, 429: false, 500: false, 503: false} {
		for _, wait := range []time.Duration{0, 7 * time.Second} {
			s.Decide(func(*http.Request) davtest.Fate {
				return davtest.Fate{Status: code, Header: http.Header{"Retry-After": {strconv.Itoa(int(wait.Seconds()))}}}
			})
			_, err := r.Create(t.Context(), "c", c)
			if errors.Is(err, itemsync.ErrRefused) != (refused && wait == 0) {
				t.Errorf("%d with a wait of %v: %v", code, wait, err)
			}
			if asked, ok := errors.AsType[itemsync.RetryAfter](err); !ok || asked.RetryAfter() != wait {
				t.Errorf("%d does not say to wait %v: %v", code, wait, err)
			}
		}
	}
	s.Decide(func(*http.Request) davtest.Fate { return davtest.Fate{Status: http.StatusNotFound} })
	if _, err := r.Create(t.Context(), "d", c); !errors.Is(err, itemsync.ErrRefused) {
		t.Errorf("made in a collection that is gone: %v", err)
	}
}

// A calendar whose server tells no changes is not listed again while its
// ctag stays.
func TestAnUnchangedCTagListsNothing(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{NoSync: true})
	r, held := remote(t, s)
	held.Put("a.ics", "title=a\n")
	e := engine(t, r, itemsynctest.NewStore())
	s.Requests()
	for _, want := range []int{3, 1, 1} {
		if err := e.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := s.Requests(); len(got) != want {
			t.Errorf("the requests %v, want %d", got, want)
		}
	}
}

// A listing that is cut short forgets nothing: what was deleted while the
// server knew no token is noticed once the listing is whole.
func TestADeletionIsNoticedAfterAListingThatWasCutShort(t *testing.T) {
	s := davtest.Start(t, davtest.Behaviour{Page: 1})
	r, held := remote(t, s)
	for _, name := range []string{"a", "b", "c"} {
		held.Put(name+".ics", "title="+name+"\n")
	}
	store := itemsynctest.NewStore()
	e := engine(t, r, store)
	if err := e.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	held.Delete("a.ics")
	held.Put("b.ics", "title=b2\n")
	s.ForgetTokens()
	reports := 0
	s.Decide(func(r *http.Request) davtest.Fate {
		if reports++; reports == 4 {
			return davtest.Fate{Status: http.StatusBadGateway}
		}
		return davtest.Fate{}
	})
	if err := e.Sync(t.Context()); err == nil {
		t.Fatal("the listing was not cut short")
	}
	if err := e.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	records, err := itemsynctest.Records(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, record := range records {
		got[record.Shown().Data] = true
	}
	if len(got) != 2 || !got["title=b2\n"] || !got["title=c\n"] {
		t.Fatalf("here are %v", got)
	}
}
