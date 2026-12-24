package clipboard

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
)

// history is what the shell remembers: an entry that can be pinned, and
// one there is no room to pin.
type history struct {
	changes feed.Tick
	entries dbustest.Var[[]clipboardipc.Entry]
	calls   dbustest.Var[[]string]
}

const bigID = "2"

func newHistory() *history {
	h := &history{}
	h.entries.Store([]clipboardipc.Entry{
		{ID: "3", Mime: mediatype.Text, Kind: clipboardipc.Text, Size: 2, Preview: "hi"},
		{ID: bigID, Mime: mediatype.PNG, Kind: clipboardipc.Image, Size: 1 << 20},
	})
	return h
}

func (h *history) Newest(limit uint32) []clipboardipc.Entry {
	entries := h.entries.Load()
	return slices.Clone(entries[:min(len(entries), int(limit))])
}

func (h *history) Count() uint32                      { return intconv.Must[uint32](len(h.entries.Load())) }
func (h *history) Changes() (<-chan struct{}, func()) { return h.changes.Subscribe() }

func (h *history) on(call, id string) error {
	if !slices.ContainsFunc(h.entries.Load(), func(e clipboardipc.Entry) bool { return e.ID == id }) {
		return dbusx.ErrNotFound.Errorf("no clipboard entry is called %q", id)
	}
	h.calls.Store(append(h.calls.Load(), call+" "+id))
	return nil
}

func (h *history) Open(id string) (func(io.Writer) error, error) {
	return func(w io.Writer) error {
		_, err := io.WriteString(w, "hi")
		return err
	}, h.on("read", id)
}

func (h *history) Copy(_ context.Context, id string) error { return h.on("restore", id) }
func (h *history) Unpin(id string) error                   { return h.on("unpin", id) }
func (h *history) Remove(id string) error                  { return h.on("remove", id) }

func (h *history) Pin(id string) error {
	if id == bigID {
		return dbusx.ErrRefused.Errorf("there is no room for it")
	}
	return h.on("pin", id)
}

func (h *history) Clear() {
	h.entries.Store(nil)
	feed.Notify(&h.changes)
}

// serve is the shell with a clipboard that remembers h, by its connection.
func serve(t *testing.T, h clipboardipc.History) (shell *dbus.Conn, copied <-chan string) {
	t.Helper()
	texts := make(chan string, 1)
	conn := dbustest.SessionConn(t)
	shellbustest.Serve(t, conn, func(conn *dbus.Conn) (func(), error) {
		return clipboardipc.Export(conn, func(text string) error { texts <- text; return nil }, h)
	})
	return conn, texts
}

func connect(t *testing.T) *dial.Connections {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	return connections
}

func run(on *dial.Connections, args string) clitest.Outcome {
	return clitest.Run(Noun(on), append([]string{"clipboard"}, strings.Fields(args)...)...)
}

func TestTheServiceOverClipboard1(t *testing.T) {
	dbustest.Session(t)
	h := newHistory()
	_, copied := serve(t, h)
	connections := connect(t)
	const gone = `the clipboard service: `
	for _, tc := range []struct {
		args string
		want clitest.Outcome
	}{
		{"list", done("3\ttext\t2 B\tno\ttext/plain\thi\n2\timage\t1.0 MiB\tno\timage/png\t\n")},
		{"list -k image", done("2\timage\t1.0 MiB\tno\timage/png\t\n")},
		{"status", done("2\n")},
		{"get 3", done("hi")},
		{"get 7", failed(1, "get", gone+`read the clipboard entry: no clipboard entry is called "7"`)},
		{"copy hello", done("")},
		{"restore 2", done("")},
		{"restore 7", failed(1, "restore", gone+`copy the clipboard entry: no clipboard entry is called "7"`)},
		{"pin 3", done("")},
		{"pin 2", failed(4, "pin", gone+"pin the clipboard entry: there is no room for it")},
		{"unpin 3", done("")},
		{"remove 3 --yes", done("")},
		{"clear --yes", done("")},
		{"status", done("0\n")},
	} {
		if got := run(connections, tc.args); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.args, got, tc.want)
		}
	}
	if text := <-copied; text != "hello" {
		t.Errorf("copied %q", text)
	}
	if got, want := h.calls.Load(), []string{"read 3", "restore 2", "pin 3", "unpin 3", "remove 3"}; !slices.Equal(got, want) {
		t.Errorf("the history was asked %q, want %q", got, want)
	}
	if got := clitest.Run(Noun(connections), "clipboard", "copy", ""); got.Status != 2 {
		t.Errorf("copying nothing: %+v, want status 2", got)
	}
}

func TestAWatchFollowsTheCountUntilTheShellLeaves(t *testing.T) {
	dbustest.Session(t)
	h := newHistory()
	shell, _ := serve(t, h)
	c, err := onClipboard1(connect(t)).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var counts []uint32
	for n, err := range c.Follow(t.Context()) {
		if err != nil {
			if !errors.Is(err, dbusx.ErrNotRunning) {
				t.Errorf("the watch ended with %v, want ErrNotRunning", err)
			}
			break
		}
		counts = append(counts, n)
		if len(counts) == 1 {
			h.Clear()
			continue
		}
		_ = shell.Close()
	}
	if want := []uint32{2, 0}; !slices.Equal(counts, want) {
		t.Errorf("watched %v, want %v", counts, want)
	}
}

func TestAShellWithoutAHistoryOnlyCopies(t *testing.T) {
	dbustest.Session(t)
	_, copied := serve(t, nil)
	connections := connect(t)
	if got := run(connections, "copy hello"); got != done("") || <-copied != "hello" {
		t.Errorf("copy: %+v", got)
	}
	for _, args := range []string{"list", "status", "get 3", "restore 3", "pin 3", "unpin 3", "remove 3 --yes", "clear --yes", "watch"} {
		if got := run(connections, args); got.Status != 1 || got.Out != "" {
			t.Errorf("%s: %+v, want status 1", args, got)
		}
	}
}

func TestWithoutTheShell(t *testing.T) {
	dbustest.Session(t)
	connections := connect(t)
	for _, args := range []string{"list", "status", "get 3", "copy hello", "restore 3", "pin 3", "unpin 3", "remove 3 --yes", "clear --yes", "watch"} {
		got := run(connections, args)
		if got.Status != 3 || got.Out != "" || !strings.Contains(got.Err, "the clipboard service is not running") {
			t.Errorf("%s: %+v, want status 3", args, got)
		}
	}
}
