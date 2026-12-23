package clipboardipc

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
)

type fakeHistory struct {
	changes feed.Tick

	mu       sync.Mutex
	entries  []Entry
	contents map[string]string
	did      []string
	fails    error
	// written is told what writing an entry out ended with.
	written chan error
}

func newFakeHistory() *fakeHistory {
	return &fakeHistory{
		entries: []Entry{
			{ID: "3", Mime: mediatype.PNG, Kind: Image, Size: 1 << 20},
			{ID: "2", Mime: mediatype.URIList, Kind: Files, Pinned: true, Size: 9, Preview: "/a"},
			{ID: "1", Mime: mediatype.Text, Kind: Text, Size: 5, Preview: "hello"},
		},
		contents: map[string]string{"3": strings.Repeat("\x89PNG", 1<<18), "2": "file:///a", "1": "hello"},
		written:  make(chan error, 1),
	}
}

func (f *fakeHistory) Newest(limit uint32) []Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.entries[:min(len(f.entries), int(limit))])
}

func (f *fakeHistory) Count() uint32 { return intconv.Must[uint32](len(f.Newest(All))) }

func (f *fakeHistory) Changes() (<-chan struct{}, func()) { return f.changes.Subscribe() }

func (f *fakeHistory) Open(id string) (func(io.Writer) error, error) {
	if err := f.act("open", id); err != nil {
		return nil, err
	}
	return func(w io.Writer) error {
		_, err := io.WriteString(w, f.contents[id])
		f.written <- err
		return err
	}, nil
}

func (f *fakeHistory) act(what, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fails != nil {
		return f.fails
	}
	if f.contents[id] == "" {
		return dbusx.ErrNotFound
	}
	f.did = append(f.did, what+" "+id)
	return nil
}

// done is what was asked of f since the last call.
func (f *fakeHistory) done() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	did := f.did
	f.did = nil
	return did
}

func (f *fakeHistory) failWith(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fails = err
}

func (f *fakeHistory) Copy(_ context.Context, id string) error { return f.act("copy", id) }
func (f *fakeHistory) Pin(id string) error                     { return f.act("pin", id) }
func (f *fakeHistory) Unpin(id string) error                   { return f.act("unpin", id) }
func (f *fakeHistory) Remove(id string) error                  { return f.act("remove", id) }

func (f *fakeHistory) Clear() {
	f.mu.Lock()
	f.entries = f.entries[1:2]
	f.mu.Unlock()
	feed.Notify(&f.changes)
}

func serve(t *testing.T, bus *dbustest.Bus, m methods) *Client {
	t.Helper()
	shellbustest.Serve(t, bus.Conn(t), func(conn *dbus.Conn) (func(), error) { return export(conn, m) })
	return NewClient(bus.Conn(t))
}

func TestCopyReachesTheShellsClipboard(t *testing.T) {
	copied := make(chan string, 3)
	client := serve(t, dbustest.Start(t), methods{copyText: func(text string) error {
		copied <- text
		if text == "x" {
			return errors.New("no data-control")
		}
		return nil
	}})
	if err := client.Copy(t.Context(), symbolic.Folder); err != nil {
		t.Fatal(err)
	}
	if err := client.Copy(t.Context(), ""); !errors.Is(err, dbusx.ErrInvalidArgs) {
		t.Errorf("an empty copy = %v, want it refused", err)
	}
	if err := client.Copy(t.Context(), "x"); err == nil || !strings.Contains(err.Error(), "no data-control") {
		t.Errorf("a failed copy = %v, want the clipboard's error", err)
	}
	if first, second := <-copied, <-copied; first != symbolic.Folder || second != "x" || len(copied) != 0 {
		t.Errorf("copied %q, %q and %d more", first, second, len(copied))
	}
}

func TestTheHistoryIsServed(t *testing.T) {
	history := newFakeHistory()
	client := serve(t, dbustest.Start(t), methods{history: history, patience: patience})
	ctx := t.Context()

	for limit, want := range map[uint32][]Entry{All: history.entries, 1: history.entries[:1], 0: {}} {
		if got, err := client.List(ctx, limit); err != nil || !slices.Equal(got, want) {
			t.Errorf("the newest %d = %+v, %v, want %+v", limit, got, err, want)
		}
	}
	for id, want := range history.contents {
		if got, err := client.Read(ctx, id); err != nil || string(got) != want {
			t.Errorf("entry %s reads as %d bytes, %v, want %d", id, len(got), err, len(want))
		}
		if err := <-history.written; err != nil {
			t.Errorf("writing entry %s out: %v", id, err)
		}
	}
	history.done()
	acts := map[string]func(context.Context, string) error{"copy": client.CopyEntry, "pin": client.Pin, "unpin": client.Unpin, "remove": client.Remove}
	for what, act := range acts {
		err := act(ctx, "2")
		if did := history.done(); err != nil || !slices.Equal(did, []string{what + " 2"}) {
			t.Errorf("%s did %q, %v", what, did, err)
		}
	}
	acts["read"] = func(ctx context.Context, id string) error { _, err := client.Read(ctx, id); return err }
	for _, want := range []error{dbusx.ErrNotFound, dbusx.ErrRefused, dbusx.ErrUnavailable} {
		history.failWith(want)
		for what, act := range acts {
			if err := act(ctx, "2"); !errors.Is(err, want) {
				t.Errorf("%s = %v, want %v", what, err, want)
			}
		}
	}
}

func TestTheCountIsAnnouncedOncePerChange(t *testing.T) {
	history := newFakeHistory()
	client := serve(t, dbustest.Start(t), methods{history: history})
	counts := make(chan uint32, 8)
	watch, err := client.Follow(t.Context(), func(n uint32) { counts <- n }, func(err error) { t.Errorf("follow: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = watch.Stop() }()
	if got := waittest.For(t, counts, "the count"); got != 3 {
		t.Errorf("the count starts at %d, want 3", got)
	}
	feed.Notify(&history.changes)
	if err := client.Clear(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, counts, "the new count"); got != 1 {
		t.Errorf("the next count is %d, want 1: a change that leaves it the same is not told", got)
	}
	if n, err := client.Count(t.Context()); err != nil || n != 1 || len(counts) != 0 {
		t.Errorf("the count reads %d, %v, and %d more were announced", n, err, len(counts))
	}
}

func TestAShellWithoutAHistoryOnlyCopies(t *testing.T) {
	copied := make(chan string, 1)
	client := serve(t, dbustest.Start(t), methods{copyText: func(text string) error { copied <- text; return nil }})
	ctx := t.Context()
	if err := client.Copy(ctx, "x"); err != nil {
		t.Fatal(err)
	}
	if text := <-copied; text != "x" {
		t.Errorf("copied %q", text)
	}
	for what, err := range map[string]error{
		"list":       second(client.List(ctx, All)),
		"read":       second(client.Read(ctx, "1")),
		"copy entry": client.CopyEntry(ctx, "1"),
		"pin":        client.Pin(ctx, "1"),
		"unpin":      client.Unpin(ctx, "1"),
		"remove":     client.Remove(ctx, "1"),
		"clear":      client.Clear(ctx),
		"count":      second(client.Count(ctx)),
	} {
		if !errors.Is(err, dbusx.ErrUnavailable) {
			t.Errorf("%s = %v, want unavailable", what, err)
		}
	}
}

func second[T any](_ T, err error) error { return err }

// A client that never reads what it asked for is given up on, and one that
// hangs up at once.
func TestAReaderThatStopsHoldsNothing(t *testing.T) {
	for _, tc := range []struct {
		name     string
		patience time.Duration
		hangUp   bool
		want     error
	}{
		{"never reads", time.Millisecond, false, os.ErrDeadlineExceeded},
		{"hangs up", time.Hour, true, syscall.EPIPE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			history := newFakeHistory()
			client := serve(t, dbustest.Start(t), methods{history: history, patience: tc.patience})
			var fd dbus.UnixFD
			if err := client.remote.Call(t.Context(), "Read", []any{&fd}, "3"); err != nil {
				t.Fatal(err)
			}
			content, err := dbusx.File(fd, "entry")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = content.Close() }()
			if tc.hangUp {
				_ = content.Close()
			}
			if err := waittest.For(t, history.written, "the writer to give up"); !errors.Is(err, tc.want) {
				t.Errorf("writing ended with %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAReadEndsWithItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	stuck := make(chan struct{})
	defer close(stuck)
	history := stuckHistory{fakeHistory: newFakeHistory(), writing: cancel, until: stuck}
	client := serve(t, dbustest.Start(t), methods{history: history, patience: patience})
	if _, err := client.Read(ctx, "1"); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled read = %v", err)
	}
}

// stuckHistory tells once an entry is being written, and writes none of it.
type stuckHistory struct {
	*fakeHistory
	writing func()
	until   chan struct{}
}

func (s stuckHistory) Open(string) (func(io.Writer) error, error) {
	return func(io.Writer) error {
		s.writing()
		<-s.until
		return nil
	}, nil
}

func TestAClientLinksNoClipboardOrUI(t *testing.T) {
	for _, pkg := range testbuild.Dependencies(t, ".") {
		if strings.HasPrefix(pkg, "github.com/stubbedev/lys/ui/") || strings.HasPrefix(pkg, "github.com/stubbedev/lys/desktop/") {
			t.Errorf("the contract links %s", pkg)
		}
	}
}
