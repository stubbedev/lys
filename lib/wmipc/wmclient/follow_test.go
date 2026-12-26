package wmclient

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

const title = `{"event":"title","window":7,"title":"a title"}`

type streams struct {
	opened chan *peer
	hang   chan struct{}
}

func serveStreams(t *testing.T, answer func(stream int) string) (*Client, *streams) {
	t.Helper()
	s := &streams{opened: make(chan *peer, 64), hang: make(chan struct{})}
	t.Cleanup(func() { close(s.hang) })
	var (
		mu    sync.Mutex
		asked int
	)
	answered := func(p *peer) bool {
		mu.Lock()
		defer mu.Unlock()
		reply := answer(asked)
		asked++
		if reply == "" {
			return false
		}
		p.send(reply)
		s.opened <- p
		return true
	}
	c := listen(t, func(p *peer) {
		p.read()
		if !answered(p) {
			return
		}
		select {
		case <-s.hang:
		case <-waitClosed(p):
		}
	})
	c.reopen = slices.Repeat([]time.Duration{time.Millisecond}, 4)
	return c, s
}

func waitClosed(p *peer) <-chan struct{} {
	closed := make(chan struct{})
	go func() {
		p.read()
		close(closed)
	}()
	return closed
}

func always(int) string { return acknowledged }

type heard struct {
	events   chan wmipc.Event
	reopened chan struct{}
	ended    chan error
}

func follow(t *testing.T, c *Client, seed func(context.Context) (func(), error), kinds ...wmipc.EventKind) (*Following, heard) {
	t.Helper()
	h := heard{events: make(chan wmipc.Event, 16), reopened: make(chan struct{}, 16), ended: make(chan error, 2)}
	fl, err := c.Follow(t.Context(), Follower{
		Kinds: kinds, Seed: seed,
		Take: func(a *Arrival) error {
			e, err := a.Event()
			if err == nil {
				h.events <- e
			}
			return err
		},
		Reopened: func() { h.reopened <- struct{}{} },
		Ended:    func(why error) { h.ended <- why },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(fl.Close)
	return fl, h
}

func TestFollowersShareOneStreamThatClosesWithTheLast(t *testing.T) {
	c, s := serveStreams(t, always)
	var (
		all   []*Following
		hears []heard
	)
	for range 10 {
		fl, h := follow(t, c, nil, wmipc.EventTitle)
		all, hears = append(all, fl), append(hears, h)
	}
	p := waittest.For(t, s.opened, "the stream")
	p.send(`{"event":"focus","window":null}`, title)
	for _, h := range hears {
		if got := waittest.For(t, h.events, "the title"); got != (wmipc.TitleEvent{Window: 7, Title: "a title"}) {
			t.Errorf("a follower took %+v", got)
		}
	}
	for i, fl := range all {
		fl.Close()
		if err := waittest.For(t, hears[i].ended, "the end"); !errors.Is(err, net.ErrClosed) {
			t.Errorf("a closed follower ended with %v", err)
		}
	}
	if len(s.opened) != 0 {
		t.Fatalf("ten followers opened %d streams more than one", len(s.opened))
	}
	_, h := follow(t, c, nil, wmipc.EventTitle)
	waittest.For(t, s.opened, "a stream for the follower after the last").send(title)
	waittest.For(t, h.events, "its title")
}

func TestAnEventDuringTheSeedIsTakenAfterIt(t *testing.T) {
	c, s := serveStreams(t, always)
	_, early := follow(t, c, nil, wmipc.EventTitle)
	p := waittest.For(t, s.opened, "the stream")
	var order []string
	took := make(chan struct{}, 1)
	fl, err := c.Follow(t.Context(), Follower{
		Kinds: []wmipc.EventKind{wmipc.EventTitle},
		Seed: func(context.Context) (func(), error) {
			p.send(title)
			waittest.For(t, early.events, "the title, by who follows already")
			return func() { order = append(order, "seed") }, nil
		},
		Take: func(*Arrival) error {
			order = append(order, "event")
			took <- struct{}{}
			return nil
		},
		Reopened: func() { t.Error("the first seed counts as a reopened stream") },
		Ended:    func(error) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	waittest.For(t, took, "the event")
	fl.Close()
	if want := []string{"seed", "event"}; !slices.Equal(order, want) {
		t.Errorf("a late follower had %v, want %v", order, want)
	}
}

func TestABrokenStreamIsOpenedAnewAndItsFollowersSeededAgain(t *testing.T) {
	c, s := serveStreams(t, always)
	seeded := make(chan struct{}, 4)
	_, h := follow(t, c, func(context.Context) (func(), error) { return func() { seeded <- struct{}{} }, nil }, wmipc.EventTitle)
	_, bare := follow(t, c, nil, wmipc.EventTitle)
	waittest.For(t, seeded, "the first seed")
	_ = waittest.For(t, s.opened, "the stream").conn.Close()
	again := waittest.For(t, s.opened, "the second stream")
	waittest.For(t, seeded, "the second seed")
	waittest.For(t, h.reopened, "word of the new stream")
	waittest.For(t, bare.reopened, "word of the new stream without a seed")
	again.send(title)
	waittest.For(t, h.events, "an event of the new stream")
	waittest.For(t, bare.events, "an event of the new stream")
}

func TestAStreamThatDoesNotComeBackEndsItsFollowers(t *testing.T) {
	refused := `{"version":2,"error":{"code":"refused","message":"shutting down"}}`
	other := `{"version":3}`
	for _, tc := range []struct {
		name  string
		after string
		tries int
		want  func(error) bool
	}{
		{"no answer", "", 5, func(err error) bool { return err != nil }},
		{"a refusal", refused, 2, func(err error) bool { _, ok := errors.AsType[*wmipc.Error](err); return ok }},
		{"another version", other, 2, func(err error) bool { _, ok := errors.AsType[*VersionError](err); return ok }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tries := make(chan int, 16)
			c, s := serveStreams(t, func(stream int) string {
				tries <- stream
				if stream == 0 {
					return acknowledged
				}
				return tc.after
			})
			_, one := follow(t, c, nil)
			_, two := follow(t, c, nil)
			_ = waittest.For(t, s.opened, "the stream").conn.Close()
			for _, h := range []heard{one, two} {
				if err := waittest.For(t, h.ended, "the end"); !tc.want(err) {
					t.Errorf("ended with %v", err)
				}
			}
			if len(tries) != tc.tries {
				t.Errorf("asked for %d streams, want %d", len(tries), tc.tries)
			}
		})
	}
}

func TestAStreamThatKeepsBreakingUnheardIsGivenUp(t *testing.T) {
	c, s := serveStreams(t, always)
	_, h := follow(t, c, nil)
	for {
		select {
		case p := <-s.opened:
			_ = p.conn.Close()
			continue
		case err := <-h.ended:
			if !errors.Is(err, errStreamEnded) {
				t.Errorf("ended with %v", err)
			}
		case <-t.Context().Done():
			t.Fatal("the stream was opened for ever")
		}
		return
	}
}

func TestAFailureOfOneFollowerLeavesTheOthers(t *testing.T) {
	c, s := serveStreams(t, always)
	_, sound := follow(t, c, nil, wmipc.EventTitle, wmipc.EventFocus)
	p := waittest.For(t, s.opened, "the stream")
	unseeded := errors.New("no state")
	if _, err := c.Follow(t.Context(), Follower{
		Seed:  func(context.Context) (func(), error) { return nil, unseeded },
		Take:  func(*Arrival) error { t.Error("an unseeded follower took an event"); return nil },
		Ended: func(error) { t.Error("a Follow that failed said it ended") },
	}); !errors.Is(err, unseeded) {
		t.Errorf("a failed seed is %v", err)
	}
	_, odd := follow(t, c, nil, wmipc.EventRect)
	ctx, cancel := context.WithCancelCause(t.Context())
	done := errors.New("done with it")
	ended := make(chan error, 1)
	if _, err := c.Follow(ctx, Follower{Take: func(*Arrival) error { return nil }, Ended: func(why error) { ended <- why }}); err != nil {
		t.Fatal(err)
	}
	cancel(done)
	if err := waittest.For(t, ended, "the end with the context"); !errors.Is(err, done) {
		t.Errorf("ended with %v, want %v", err, done)
	}
	p.send(`{"event":"rect","window":"seven"}`, title)
	if err := waittest.For(t, odd.ended, "the end of who follows the malformed event"); err == nil {
		t.Error("a malformed event ended its follower without a reason")
	}
	waittest.For(t, sound.events, "the title, past what failed the others")
}

func TestALineThatIsNoEventEndsEveryFollower(t *testing.T) {
	c, s := serveStreams(t, always)
	_, h := follow(t, c, nil, wmipc.EventTitle)
	waittest.For(t, s.opened, "the stream").send("not json")
	if err := waittest.For(t, h.ended, "the end"); err == nil || errors.Is(err, errStreamEnded) {
		t.Errorf("ended with %v", err)
	}
	if len(s.opened) != 0 {
		t.Error("a stream that cannot be read was opened again")
	}
}

func TestAFollowerWhoseSeedNeverComesHoldsABoundedNumberOfEvents(t *testing.T) {
	fl := &Following{}
	a := Arrival{kind: wmipc.EventTitle, line: []byte(title)}
	for range followBacklog {
		if err := fl.take(&a); err != nil {
			t.Fatal(err)
		}
	}
	if err := fl.take(&a); !errors.Is(err, errBehind) {
		t.Errorf("one event more is %v", err)
	}
}

func TestAnEventIsDecodedOnceForAllItsFollowersAndNotForOthers(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	kind, line := wmipc.EventTitle, []byte(title+"\n")
	cost := func(followers int, kinds ...wmipc.EventKind) float64 {
		c := New("")
		f := &feed{client: c}
		for range followers {
			f.followers = append(f.followers, &Following{feed: f, settled: true, follower: Follower{Kinds: kinds, Take: func(a *Arrival) error { _, err := a.Event(); return err }}})
		}
		return testbuild.AllocsPerRun(100, func() { f.deliver(kind, line) })
	}
	if one, ten := cost(1, kind), cost(10, kind); one == 0 || one != ten {
		t.Errorf("an event costs one follower %v allocations and ten %v", one, ten)
	}
	if n := cost(10, wmipc.EventRect); n != 0 {
		t.Errorf("an event nobody follows costs %v allocations", n)
	}
}
