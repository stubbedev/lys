package ipc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type fake struct {
	snap       Snapshot
	dispatched []wm.Action
	icons      map[wm.WindowID]*image.RGBA
	server     *Server
	snapshots  int
	created    []OutputSpec
	removed    []string
	captures   []*fakeCapture
	pick       func(*wm.WindowID, error)
	cancelled  int
	layouts    []wm.WorkspaceLayout
	refusal    error
}

func (f *fake) WorkspaceLayouts() []wm.WorkspaceLayout { return f.layouts }

func (f *fake) CreateOutput(spec OutputSpec) (wmipc.CreatedOutput, error) {
	f.created = append(f.created, spec)
	return wmipc.CreatedOutput{Name: spec.Name}, nil
}

func (f *fake) RemoveOutput(name string) error {
	if name != "VIRT-1" {
		return fmt.Errorf("no virtual output %s", name)
	}
	f.removed = append(f.removed, name)
	return nil
}

func (f *fake) Icon(id wm.WindowID, _ int) (*image.RGBA, int, error) {
	img, ok := f.icons[id]
	if !ok {
		return nil, 0, fmt.Errorf("no icon for window %d", id)
	}
	return img, 1, nil
}

func (f *fake) Snapshot() Snapshot {
	f.snapshots++
	snap := f.snap
	snap.Windows = append([]wmipc.WindowDetails(nil), f.snap.Windows...)
	return snap
}

func (f *fake) PickWindow(answer func(*wm.WindowID, error)) (func(), error) {
	if f.pick != nil {
		return nil, errors.New("a pick is running")
	}
	f.pick = answer
	return func() { f.cancelled++; f.pick = nil }, nil
}

func (f *fake) PrepareDispatch(wm.Action) func() error { return nil }

func (f *fake) DispatchPrepared(a wm.Action, _ func() error) error { return f.Dispatch(a) }

func (f *fake) Dispatch(a wm.Action) error {
	if _, ok := a.(wm.KillAction); ok {
		return errors.New("nothing to kill")
	}
	if f.refusal != nil {
		return f.refusal
	}
	f.dispatched = append(f.dispatched, a)
	f.server.Dispatched(a)
	return nil
}

type rig struct {
	t      *testing.T
	loop   *loop.Loop
	server *Server
	fake   *fake
	path   string
	errs   chan error
}

func start(t *testing.T) *rig {
	t.Helper()
	return startReading(t, ioTimeout)
}

func startReading(t *testing.T, readTimeout time.Duration) *rig {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, loop: l, fake: &fake{}, path: filepath.Join(testenv.SocketDir(t), "lys-wm", "wayland-9.sock"), errs: make(chan error, 16)}
	if r.server, err = listen(r.path, &Server{loop: l, handler: r.fake, report: func(err error) { r.errs <- err }, readTimeout: readTimeout}); err != nil {
		t.Fatal(err)
	}
	r.fake.server = r.server
	done := make(chan error, 1)
	go func() { done <- l.Run() }()
	t.Cleanup(func() {
		if err := l.Post(func() error {
			l.Stop()
			return nil
		}); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
		if err := r.server.Close(); err != nil {
			t.Error(err)
		}
		if err := l.Close(); err != nil {
			t.Error(err)
		}
		select {
		case err := <-r.errs:
			t.Errorf("reported: %v", err)
		default:
		}
	})
	return r
}

func (r *rig) do(f func(*fake)) {
	r.t.Helper()
	ran := make(chan struct{})
	if err := r.loop.Post(func() error {
		f(r.fake)
		r.server.Changed()
		close(ran)
		return nil
	}); err != nil {
		r.t.Fatal(err)
	}
	<-ran
}

func (r *rig) until(what string, cond func(*fake) bool) {
	r.t.Helper()
	waittest.Until(r.t, func() bool {
		var ok bool
		r.do(func(f *fake) { ok = cond(f) })
		return ok
	}, what)
}

type answer struct {
	Version int
	Error   *wmipc.Error
	Result  json.RawMessage
}

func (r *rig) raw(line string) answer {
	r.t.Helper()
	c, err := net.Dial("unix", r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte(line)); err != nil {
		r.t.Fatal(err)
	}
	if err := c.(*net.UnixConn).CloseWrite(); err != nil {
		r.t.Fatal(err)
	}
	var resp answer
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		r.t.Fatal(err)
	}
	if resp.Version != wmipc.Version {
		r.t.Fatalf("%.80s was answered with version %d, want %d", line, resp.Version, wmipc.Version)
	}
	return resp
}

func (r *rig) answers(kind wmipc.Kind, want string) {
	r.t.Helper()
	if resp := r.raw(`{"request":"` + string(kind) + `"}`); resp.Error != nil || string(resp.Result) != want {
		r.t.Errorf("%s answered %s, %v; want %s", kind, resp.Result, resp.Error, want)
	}
}

func (r *rig) refuses(line string, code wmipc.ErrorCode, message string) {
	r.t.Helper()
	if resp := r.raw(line); resp.Error == nil || resp.Error.Code != code || !strings.Contains(resp.Error.Message, message) || resp.Result != nil {
		r.t.Errorf("%.80s answered %s, %+v; want %s: %s", line, resp.Result, resp.Error, code, message)
	}
}

func (r *rig) client() *wmclient.Client { return wmclient.New(r.path) }

func TestQueriesAndDispatch(t *testing.T) {
	r := start(t)
	r.answers(wmipc.KindVersion, "2")
	r.answers(wmipc.KindWindows, "[]")
	r.refuses(`{"request":"active_window"}`, wmipc.CodeNotFound, "no window has the focus")
	r.do(func(f *fake) { f.snap.Windows = []wmipc.WindowDetails{{ID: 7, Title: "seven", Focused: true}} })
	if w, err := r.client().ActiveWindow(t.Context()); err != nil || w.ID != 7 || w.Title != "seven" {
		t.Fatalf("active window %+v, %v", w, err)
	}
	if resp := r.raw(`{"request":"dispatch","params":{"actions":["workspace 2"]}}`); resp.Error != nil || resp.Result != nil {
		t.Fatalf("a dispatch answered %+v", resp)
	}
	r.refuses(`{"request":"dispatch","params":{"actions":["kill"]}}`, wmipc.CodeRefused, "nothing to kill")
	r.do(func(f *fake) {
		if len(f.dispatched) != 1 || f.dispatched[0] != (wm.WorkspaceAction{Target: wm.WorkspaceID(2)}) {
			t.Errorf("dispatched %v", f.dispatched)
		}
	})
	r.refuses(`{"request":"teleport"}`, wmipc.CodeUnknownRequest, `unknown request "teleport"`)
	r.refuses(`{"request":"dispatch","action":"workspace 2"}`, wmipc.CodeInvalid, `unknown field "action"`)
	r.refuses(strings.Repeat("x", maxRequest+10), wmipc.CodeInvalid, "longer than")
}

func TestAFailureKeepsTheCodeItsErrorCarries(t *testing.T) {
	r := start(t)
	for err, want := range map[error]wmipc.ErrorCode{
		errors.New("no reason given"):                               wmipc.CodeRefused,
		fmt.Errorf("closewindow 9: %w", wmipc.NotFound("window 9")): wmipc.CodeNotFound,
		fmt.Errorf("mirror DP-1 DP-2: %w", wmipc.ErrNoOutputLit):    wmipc.CodeNoOutputLit,
		wmipc.ErrLayoutStale:                                        wmipc.CodeLayoutStale,
		wmipc.ErrLayoutImpossible:                                   wmipc.CodeLayoutImpossible,
	} {
		r.do(func(f *fake) { f.refusal = err })
		r.refuses(`{"request":"dispatch","params":{"actions":["workspace 2"]}}`, want, err.Error())
	}
}

func TestARequestIsCappedAtItsLengthNotByItsBuffer(t *testing.T) {
	r := start(t)
	version := `{"request":"version"}`
	padded := func(n int) string { return strings.Repeat(" ", n-len(version)-1) + version + "\n" }
	for _, n := range []int{requestBuffer + 1, 3 * requestBuffer, maxRequest} {
		if resp := r.raw(padded(n)); resp.Error != nil || string(resp.Result) != "2" {
			t.Errorf("a request of %d bytes: %+v", n, resp)
		}
	}
	r.refuses(padded(maxRequest+1), wmipc.CodeInvalid, "bad request: longer than 65536 bytes")
}

func TestAnsweringARequestAllocatesNoMoreThanProtocol1Did(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	r := start(t)
	r.do(func(f *fake) {
		f.snap.Workspaces = []wmipc.Workspace{{ID: 1}, {ID: 2}}
		for i := range 20 {
			f.snap.Windows = append(f.snap.Windows, wmipc.WindowDetails{
				ID: wmipc.WindowID(i + 1), AppID: "foot", Title: fmt.Sprint("title", i), Focused: i == 3,
				Icon: &wmipc.Icon{Serial: 4, Name: "foot", Sizes: []int{16, 32}}, Group: &wmipc.Group{ID: 3, Layout: "h"},
			})
		}
	})
	reply := make([]byte, 64<<10)
	for _, c := range []struct {
		request        string
		objects, bytes uint64
	}{
		{`{"request":"version"}`, 39, 7168},
		{`{"request":"workspaces"}`, 39, 7432},
		{`{"request":"windows"}`, 79, 26912},
		{`{"request":"active_window"}`, 41, 8480},
		{`{"request":"dispatch","params":{"actions":["workspace 2"]}}`, 40, 3136},
		{`{"request":"teleport"}`, 36, 4400},
		{`{"request":"watch"}`, 41, 10592},
	} {
		request := []byte(c.request + "\n")
		ask := func() {
			conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: r.path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.Write(request); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Read(reply); err != nil {
				t.Fatal(err)
			}
		}
		const asks = 200
		allocated := testbuild.AllocatedAfter(ask, func() {
			for range asks {
				ask()
			}
		})
		if objects, bytes := allocated.Mallocs/asks, allocated.Bytes/asks; objects > c.objects || bytes > c.bytes {
			t.Errorf("answering %s allocated %d objects and %d bytes, want at most %d and %d", c.request, objects, bytes, c.objects, c.bytes)
		}
	}
}

func TestBinaryAnswersTheFileThisProcessRuns(t *testing.T) {
	r := start(t)
	path, err := r.client().Binary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	answered, err := os.Stat(path)
	if err != nil {
		t.Fatalf("binary answered %q: %v", path, err)
	}
	self, err := os.Stat("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(path) || !os.SameFile(answered, self) {
		t.Fatalf("binary answered %q, not the file this process runs", path)
	}
}

func TestSubmapLayoutsAndLocksAreQueries(t *testing.T) {
	r := start(t)
	for kind, want := range map[wmipc.Kind]string{wmipc.KindSubmap: `""`, wmipc.KindLayout: `{"index":0,"name":""}`, wmipc.KindKeyboardLayouts: `{"names":[],"active":0}`, wmipc.KindLocks: `{"caps":false,"num":false,"scroll":false}`, wmipc.KindReducedMotion: `false`, wmipc.KindOverview: `false`} {
		r.answers(kind, want)
	}
	r.do(func(f *fake) {
		f.snap.Submap = "resize"
		f.snap.KeyboardLayouts = wmipc.KeyboardLayouts{Names: []string{"English (US)", "Danish"}, Active: 1}
		f.snap.Locks = wmipc.Locks{Num: true}
		f.snap.ReducedMotion = true
		f.snap.Overview = true
	})
	for kind, want := range map[wmipc.Kind]string{wmipc.KindSubmap: `"resize"`, wmipc.KindLayout: `{"index":1,"name":"Danish"}`, wmipc.KindKeyboardLayouts: `{"names":["English (US)","Danish"],"active":1}`, wmipc.KindLocks: `{"caps":false,"num":true,"scroll":false}`, wmipc.KindReducedMotion: `true`, wmipc.KindOverview: `true`} {
		r.answers(kind, want)
	}
}

func (r *rig) follow(kind wmipc.Kind) (net.Conn, <-chan string) {
	r.t.Helper()
	c, err := net.Dial("unix", r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := c.Write([]byte(`{"request":"` + string(kind) + `"}` + "\n")); err != nil {
		r.t.Fatal(err)
	}
	in := bufio.NewReader(c)
	first, err := in.ReadString('\n')
	if err != nil || first != `{"version":2}`+"\n" {
		r.t.Fatalf("%s answered %q, %v", kind, first, err)
	}
	lines := make(chan string, 1024)
	go func() {
		defer close(lines)
		for {
			line, err := in.ReadString('\n')
			if err != nil {
				return
			}
			lines <- strings.TrimSpace(line)
		}
	}()
	return c, lines
}

func (r *rig) watch() (<-chan string, func()) {
	r.t.Helper()
	c, lines := r.follow(wmipc.KindWatch)
	return lines, func() { _ = c.Close() }
}

func next(t *testing.T, lines <-chan string) string {
	t.Helper()
	l := waittest.For(t, lines, "the next event")
	if l == "" {
		t.Fatal("the event stream ended or sent a blank line")
	}
	return l
}

func TestIconsArePNGs(t *testing.T) {
	r := start(t)
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(1, 0, color.RGBA{R: 0x80, A: 0x80})
	r.do(func(f *fake) { f.icons = map[wm.WindowID]*image.RGBA{7: img} })
	icon, err := r.client().Icon(t.Context(), 7, 64)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(icon.PNG))
	if err != nil {
		t.Fatal(err)
	}
	if icon.Size != 2 || icon.Scale != 1 || decoded.Bounds() != img.Bounds() {
		t.Fatalf("icon of size %d at scale %d decoded to %v", icon.Size, icon.Scale, decoded.Bounds())
	}
	if r, _, _, a := decoded.At(1, 0).RGBA(); r != 0x8080 || a != 0x8080 {
		t.Fatalf("the half-transparent red pixel came back as %v", decoded.At(1, 0))
	}
	r.refuses(`{"request":"icon","params":{"window":8,"size":64}}`, wmipc.CodeRefused, "no icon for window 8")
}

func TestWatchStreamsDiffsAndDispatches(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) { f.snap.Submap = "resize" })
	lines, stop := r.watch()
	defer stop()
	if err := r.client().Dispatch(t.Context(), "submap reset"); err != nil {
		t.Fatal(err)
	}
	r.do(func(f *fake) {
		f.snap.Submap = ""
		f.snap.Windows = []wmipc.WindowDetails{{ID: 1, Title: "one"}}
	})
	for _, want := range []string{
		`{"event":"dispatch","action":"submap reset"}`,
		`{"event":"open","window":{"id":1,"app_id":"","title":"one","pid":0,"workspace":0,"output":"","rect":{"x":0,"y":0,"width":0,"height":0},"floating":false,"fullscreen":false,"minimized":false,"asleep":false,"urgent":false,"focused":false,"maximized":false,"client_fullscreen":false,"pinned":false,"unresponsive":false,"inhibits_shortcuts":false,"content_type":"none","content_source":"client","icon":null,"focus_timestamp":0,"group":null}}`,
		`{"event":"submap","submap":""}`,
	} {
		if got := next(t, lines); got != want {
			t.Fatalf("event %s, want %s", got, want)
		}
	}
}

func TestSlowWatchersAreDropped(t *testing.T) {
	r := start(t)
	c, err := net.Dial("unix", r.path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte(`{"request":"watch"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	fast, stop := r.watch()
	defer stop()
	for i := range watchBacklog * 4 {
		r.do(func(f *fake) { f.snap.Submap = strings.Repeat("s", i%2+1) + strings.Repeat("x", 4096) })
		next(t, fast)
	}
	r.do(func(f *fake) {
		if n := len(r.server.watchers); n != 1 {
			t.Errorf("%d watchers left, want only the fast one", n)
		}
	})
}

func TestCloseWithClientsConnected(t *testing.T) {
	r := startReading(t, 2*testenv.HangLimit)
	lines, stop := r.watch()
	defer stop()
	before := r.server.connected()
	idle, err := net.Dial("unix", r.path)
	if err != nil {
		t.Fatal(err)
	}
	defer idle.Close()
	waittest.Until(t, func() bool { return r.server.connected() != before }, "the server to take the idle client")
	closed := make(chan error, 1)
	go func() { closed <- r.server.Close() }()
	if err := waittest.For(t, closed, "Close to return with a client connected, well before the server gives up on its request"); err != nil {
		t.Fatal(err)
	}
	if _, ok := <-lines; ok {
		t.Fatal("the event stream outlived the server")
	}
}

func (s *Server) connected() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

type stopping struct {
	fake
	loop *loop.Loop
}

func (s *stopping) DispatchPrepared(a wm.Action, _ func() error) error { return s.Dispatch(a) }

func (s *stopping) Dispatch(wm.Action) error {
	s.loop.Stop()
	return nil
}

func TestADispatchThatStopsLysWMIsAnswered(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	for range 50 {
		l, err := loop.New()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(testenv.SocketDir(t), "lys-wm.sock")
		s, err := Listen(l, path, &stopping{loop: l}, func(err error) { t.Error(err) })
		if err != nil {
			t.Fatal(err)
		}
		answered := make(chan error, 1)
		go func() {
			answered <- wmclient.New(path).Dispatch(context.Background(), "exit")
		}()
		if err := errors.Join(l.Run(), s.Close(), l.Close()); err != nil {
			t.Fatal(err)
		}
		if err := <-answered; err != nil {
			t.Fatalf("the exit that stopped lys-wm was answered with %v", err)
		}
	}
}

func TestAWakeupWithoutAChangeBuildsNoSnapshot(t *testing.T) {
	r := start(t)
	_, stop := r.watch()
	defer stop()
	count := func() int {
		n := make(chan int, 1)
		if err := r.loop.Post(func() error {
			n <- r.fake.snapshots
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return <-n
	}
	before := count()
	for range 10 {
		count()
	}
	if got := count() - before; got != 0 {
		t.Fatalf("%d snapshots across wakeups that changed nothing", got)
	}
	r.do(func(*fake) {})
	count()
	if got := count() - before; got != 1 {
		t.Fatalf("%d snapshots after one change, want 1", got)
	}
}

func TestOutputsAreCreatedAndRemovedOnTheLoop(t *testing.T) {
	r := start(t)
	name, err := r.client().CreateOutput(t.Context(), wmipc.CreateOutputParams{Name: "VIRT-1", Mode: wmipc.Mode{Width: 1920, Height: 1080, RefreshMHz: 60000}, Scale: 1.5})
	if err != nil || name != "VIRT-1" {
		t.Fatalf("create_output gave %q, %v", name, err)
	}
	if err := r.client().RemoveOutput(t.Context(), "VIRT-1"); err != nil {
		t.Fatal(err)
	}
	r.refuses(`{"request":"remove_output","params":{"name":"DP-1"}}`, wmipc.CodeRefused, "no virtual output DP-1")
	r.do(func(f *fake) {
		want := OutputSpec{Name: "VIRT-1", Size: image.Pt(1920, 1080), RefreshMHz: 60000, Scale: 1.5}
		if len(f.created) != 1 || f.created[0] != want || len(f.removed) != 1 {
			t.Errorf("created %+v, removed %v", f.created, f.removed)
		}
	})
}

func TestABatchRunsInOrderAndStopsAtTheFirstFailure(t *testing.T) {
	r := start(t)
	if err := r.client().Dispatch(t.Context(), "submap a", "submap b"); err != nil {
		t.Fatal(err)
	}
	err := r.client().Dispatch(t.Context(), "submap c", "kill", "submap d")
	if err == nil || !strings.Contains(err.Error(), "action 1 (kill): nothing to kill") {
		t.Fatalf("a batch failing at its second action: %v", err)
	}
	err = r.client().Dispatch(t.Context(), "submap e", "fly up")
	if err == nil || !strings.Contains(err.Error(), `action 1 (fly up)`) {
		t.Fatalf("a batch with an unknown action: %v", err)
	}
	r.do(func(f *fake) {
		var got []string
		for _, a := range f.dispatched {
			got = append(got, a.String())
		}
		if want := []string{"submap a", "submap b", "submap c"}; !slices.Equal(got, want) {
			t.Errorf("dispatched %v, want %v", got, want)
		}
	})
}

func TestAWatchWithASnapshotStartsWithTheState(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) {
		f.snap.Outputs = []wmipc.Output{{Name: "DP-1", Workspace: 1, Focused: true}}
		f.snap.Windows = []wmipc.WindowDetails{{ID: 1, Title: "one", Focused: true}}
		f.snap.Layers = []wmipc.Layer{{ID: 4, Namespace: "bar", Layer: wmipc.LayerTop, Output: "DP-1"}}
	})
	stream, err := r.client().WatchSnapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	r.do(func(f *fake) { f.snap.Windows = append(f.snap.Windows, wmipc.WindowDetails{ID: 2, Title: "two"}) })
	var got []wmipc.EventKind
	for len(got) < 7 {
		e, err := stream.Next()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, wmipc.KindOf(e))
	}
	if want := []wmipc.EventKind{wmipc.EventOutput, wmipc.EventWorkspace, wmipc.EventFocusedOutput, wmipc.EventOpen, wmipc.EventFocus, wmipc.EventLayer, wmipc.EventOpen}; !slices.Equal(got, want) {
		t.Fatalf("events %v, want %v", got, want)
	}
	r.refuses(`{"request":"windows","params":{"snapshot":true}}`, wmipc.CodeInvalid, `unknown field "snapshot"`)
}

func TestLayersAndDevicesAreQueries(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) {
		f.snap.Layers = []wmipc.Layer{{ID: 4, Namespace: "bar", Layer: wmipc.LayerTop, Output: "DP-1", Rect: wmipc.Rect{Width: 100, Height: 30}, Keyboard: wmipc.KeyboardOnDemand}}
		f.snap.Devices = []wmipc.DeviceDetails{{Name: "kbd", Capabilities: []wmipc.Capability{wmipc.CapKeyboard}, Class: wmipc.ClassNone, Layout: &wmipc.Layout{Name: "Danish"}}}
	})
	for kind, want := range map[wmipc.Kind]string{
		wmipc.KindLayers:  `[{"id":4,"namespace":"bar","layer":"top","output":"DP-1","rect":{"x":0,"y":0,"width":100,"height":30},"keyboard_interactivity":"on_demand"}]`,
		wmipc.KindDevices: `[{"name":"kbd","capabilities":["keyboard"],"class":"none","layout":{"index":0,"name":"Danish"}}]`,
	} {
		r.answers(kind, want)
	}
}

func TestPickWindowAnswersWithThePickAndCancelsWhenTheClientLeaves(t *testing.T) {
	r := start(t)
	awaitPick := func() {
		t.Helper()
		r.until("the pick to start", func(f *fake) bool { return f.pick != nil })
	}
	answered := make(chan string, 1)
	go func() {
		answered <- fmt.Sprint(r.client().PickWindow(context.Background()))
	}()
	awaitPick()
	r.refuses(`{"request":"pick_window"}`, wmipc.CodeRefused, "a pick is running")
	r.do(func(f *fake) {
		id := wm.WindowID(6)
		f.pick(&id, nil)
		f.pick = nil
	})
	if got := <-answered; got != "6 <nil>" {
		t.Fatalf("pick answered %s", got)
	}
	c, err := net.Dial("unix", r.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte(`{"request":"pick_window"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	awaitPick()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	r.until("the pick of a client that left to be cancelled", func(f *fake) bool { return f.cancelled == 1 })
}
