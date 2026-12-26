package wmclient

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
)

func streaming(t *testing.T, lines ...string) (*Client, <-chan string) {
	t.Helper()
	asked := make(chan string, 1)
	return listen(t, func(p *peer) {
		asked <- p.read()
		p.send(append([]string{acknowledged}, lines...)...)
	}), asked
}

func readAll(t *testing.T, s *Stream) []wmipc.Event {
	t.Helper()
	var got []wmipc.Event
	for {
		e, err := s.Next()
		if errors.Is(err, io.EOF) {
			return got
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, e)
	}
}

func TestAWatchDeliversTheEventsItWasAskedFor(t *testing.T) {
	long := strings.Repeat("t", 2*4096)
	lines := []string{
		`{"event":"title","window":7,"title":"` + long + `"}`,
		`{"event":"moonrise","phase":3}`,
		`{"event":"focus","window":null}`,
		`{"event":"title","window":8,"title":"b"}`,
	}
	first, focus, last := wmipc.TitleEvent{Window: 7, Title: long}, wmipc.FocusEvent{}, wmipc.TitleEvent{Window: 8, Title: "b"}
	for _, c := range []struct {
		kinds []wmipc.EventKind
		asks  string
		want  []wmipc.Event
	}{
		{nil, `{"request":"watch"}`, []wmipc.Event{first, focus, last}},
		{[]wmipc.EventKind{wmipc.EventTitle}, `{"request":"watch","params":{"kinds":["title"]}}`, []wmipc.Event{first, last}},
		{[]wmipc.EventKind{wmipc.EventFocus, wmipc.EventMRU}, `{"request":"watch","params":{"kinds":["focus","mru"]}}`, []wmipc.Event{focus}},
	} {
		client, asked := streaming(t, lines...)
		s, err := client.Watch(t.Context(), c.kinds...)
		if err != nil {
			t.Fatal(err)
		}
		if got := readAll(t, s); !reflect.DeepEqual(got, c.want) {
			t.Errorf("following %v: %v, want %v", c.kinds, got, c.want)
		}
		if got := <-asked; got != c.asks {
			t.Errorf("asked %s, want %s", got, c.asks)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestAWatchWithASnapshotAsksForIt(t *testing.T) {
	c, asked := streaming(t)
	s, err := c.WatchSnapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if got := <-asked; got != `{"request":"watch","params":{"snapshot":true}}` {
		t.Errorf("asked %s", got)
	}
}

func TestAnLysWMThatRefusesTheKindsIsAskedForEveryEvent(t *testing.T) {
	client, requests := answering(t, noKinds, acknowledged+"\n"+`{"event":"rect"}`+"\n"+title)
	s, err := client.Watch(t.Context(), wmipc.EventTitle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if e, err := s.Next(); err != nil || e != (wmipc.TitleEvent{Window: 7, Title: "a title"}) {
		t.Errorf("read %+v, %v, want the title alone", e, err)
	}
	if got, want := requests(), []string{`{"request":"watch","params":{"kinds":["title"]}}`, `{"request":"watch"}`}; !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	for _, answers := range [][]string{{noKinds}, {`{"version":2,"error":{"code":"refused","message":"no"}}`}} {
		client, requests := answering(t, answers...)
		if _, err := client.Watch(t.Context()); err == nil || len(requests()) != 1 {
			t.Errorf("a refused watch of every event: %v after %q, want one request", err, requests())
		}
	}
}

func TestAWatchPassesItsLinesOnAsTheyCame(t *testing.T) {
	want := []string{`{"event":"moonrise","phase":3}`, `{"event":"focus","window":4}`}
	c, _ := streaming(t, want...)
	s, err := c.Watch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var got []string
	for range want {
		line, err := s.NextLine()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, strings.TrimSuffix(string(line), "\n"))
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines %q, want %q", got, want)
	}
}

func TestAWatchEndsOnALineItCannotRead(t *testing.T) {
	for _, line := range []string{"not json", `{"event":"title","window":"seven"}`} {
		c, _ := streaming(t, line)
		s, err := c.Watch(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if e, err := s.Next(); err == nil || !strings.Contains(err.Error(), "seven") && !strings.Contains(err.Error(), "not json") {
			t.Errorf("%s read as %v, %v", line, e, err)
		}
		_ = s.Close()
	}
}

func TestAWatchEndsWithItsContextOrItsClose(t *testing.T) {
	why := errors.New("done with it")
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	c := listen(t, func(p *peer) {
		p.read()
		p.send(acknowledged)
		<-hold
	})
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	for _, end := range []struct {
		by   func(*Stream)
		want error
	}{
		{func(s *Stream) { _ = s.Close() }, net.ErrClosed},
		{func(*Stream) { cancel(why) }, why},
	} {
		s, err := c.Watch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- discard(s.Next()) }()
		end.by(s)
		if err := waittest.For(t, ended, "the watch to end"); !errors.Is(err, end.want) {
			t.Errorf("the watch ended with %v, want %v", err, end.want)
		}
	}
}

type repeating struct{ line []byte }

func (r *repeating) Read(p []byte) (int, error) { return copy(p, r.line), nil }

func TestAnEventTheWatchDoesNotFollowAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, c := range []struct {
		line string
		most float64
	}{
		{`{"event":"title","window":7,"title":"a title"}`, 4},
		{`{"event":"rect","window":7,"output":"DP-1","rect":{"x":1,"y":2,"width":3,"height":4}}`, 5},
		{`{"event":"mode","window":7,"floating":true,"fullscreen":false,"maximized":false,"client_fullscreen":false}`, 3},
	} {
		line := []byte(c.line + "\n")
		kind, err := wmipc.EventKindOf(line)
		if err != nil {
			t.Fatal(err)
		}
		feed := &repeating{line: line}
		followed := &Stream{cn: &conn{ctx: t.Context(), r: bufio.NewReader(feed)}, kinds: []wmipc.EventKind{kind}}
		if n := testbuild.AllocsPerRun(100, func() {
			if _, err := followed.Next(); err != nil {
				t.Fatal(err)
			}
		}); n > c.most {
			t.Errorf("reading a followed %s event allocates %v times, want at most the %v of before", kind, n, c.most)
		}
		raw := &Stream{cn: &conn{ctx: t.Context(), r: bufio.NewReader(feed)}}
		if n := testbuild.AllocsPerRun(100, func() {
			if _, err := raw.NextLine(); err != nil {
				t.Fatal(err)
			}
		}); n != 0 {
			t.Errorf("passing a %s line on allocates %v times", kind, n)
		}
	}
	mixed := &repeating{line: []byte(`{"event":"title","window":7,"title":"a title"}` + "\n" + `{"event":"mode","window":7}` + "\n")}
	s := &Stream{cn: &conn{ctx: t.Context(), r: bufio.NewReader(mixed)}, kinds: []wmipc.EventKind{wmipc.EventMode}}
	alone := &Stream{cn: &conn{ctx: t.Context(), r: bufio.NewReader(&repeating{line: []byte(`{"event":"mode","window":7}` + "\n")})}, kinds: s.kinds}
	count := func(s *Stream) float64 {
		return testbuild.AllocsPerRun(100, func() {
			if _, err := s.Next(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if with, without := count(s), count(alone); with != without {
		t.Errorf("an event left out costs %v allocations", with-without)
	}
}
