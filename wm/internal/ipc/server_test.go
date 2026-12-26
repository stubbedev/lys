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
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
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
	fills      int
	created    []OutputSpec
	removed    []string
	modes      []wmipc.OutputModes
	changed    []OutputChange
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

func (f *fake) OutputModes() []wmipc.OutputModes { return f.modes }

func (f *fake) SetOutput(change OutputChange) error {
	f.changed = append(f.changed, change)
	return f.refusal
}

func (f *fake) Icon(id wm.WindowID, _ int) (*image.RGBA, int, error) {
	img, ok := f.icons[id]
	if !ok {
		return nil, 0, fmt.Errorf("no icon for window %d", id)
	}
	return img, 1, nil
}

func (f *fake) Snapshot() Snapshot {
	snap := f.snap
	snap.Windows = append([]wmipc.WindowDetails(nil), f.snap.Windows...)
	return snap
}

func (f *fake) FillWatchState(empty *WatchState) {
	f.fills++
	filled := f.snap.WatchState
	filled.Outputs = append(empty.Outputs, f.snap.Outputs...)
	filled.Layers = append(empty.Layers, f.snap.Layers...)
	filled.MRU = append(empty.MRU, f.snap.MRU...)
	filled.Windows, filled.stacks, filled.groups = empty.Windows, empty.stacks, empty.groups
	*empty = filled
	for _, w := range f.snap.Windows {
		empty.AddWindow(w, w.Stack, w.Group)
	}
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

func namedWindow(a wm.Action) (wm.WindowID, bool) {
	switch a := a.(type) {
	case wm.FocusWindowAction:
		return a.ID, true
	case wm.OnWindowAction:
		return a.Window, true
	}
	return 0, false
}

func (f *fake) Dispatch(a wm.Action) error {
	if _, ok := a.(wm.KillAction); ok {
		return errors.New("nothing to kill")
	}
	if id, named := namedWindow(a); named && !slices.ContainsFunc(f.snap.Windows, func(w wmipc.WindowDetails) bool { return w.ID == id }) {
		return fmt.Errorf("window %d: %w", id, wm.ErrUnknownWindow)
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
	return startWithin(t, ioTimeout)
}

func startWithin(t *testing.T, timeout time.Duration) *rig {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, loop: l, fake: &fake{}, path: filepath.Join(testenv.SocketDir(t), wmipc.Program, "wayland-9.sock"), errs: make(chan error, 16)}
	if r.server, err = listen(r.path, &Server{loop: l, handler: r.fake, report: func(err error) { r.errs <- err }, timeout: timeout}); err != nil {
		t.Fatal(err)
	}
	r.fake.server = r.server
	r.server.OnWatch(r.fake)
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
		f.snap.Windows = twentyWindows()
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
	self, err := os.Stat(kernfs.SelfExecutable)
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
	c, _, lines := r.asking(`{"request":"` + string(kind) + `"}`)
	return c, lines
}

func (r *rig) asking(request string) (net.Conn, string, <-chan string) {
	r.t.Helper()
	c, err := net.Dial("unix", r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := c.Write([]byte(request + "\n")); err != nil {
		r.t.Fatal(err)
	}
	in := bufio.NewReader(c)
	first, err := in.ReadString('\n')
	if err != nil || !strings.HasPrefix(first, `{"version":2`) || strings.Contains(first, "error") {
		r.t.Fatalf("%s was answered %q, %v", request, first, err)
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
	return c, strings.TrimSpace(first), lines
}

func (r *rig) watching(params string) (net.Conn, wmipc.StreamID, <-chan string) {
	r.t.Helper()
	c, first, lines := r.asking(`{"request":"watch","params":` + params + `}`)
	var answer wmipc.Response[wmipc.WatchResult]
	if err := json.Unmarshal([]byte(first), &answer); err != nil || answer.Result == nil || answer.Result.Stream == "" {
		r.t.Fatalf("a watch was answered %s, %v; want the ID of its stream", first, err)
	}
	return c, answer.Result.Stream, lines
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

func TestADispatchActsOnTheWindowItNames(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) { f.snap.Windows = []wmipc.WindowDetails{{ID: 1, Focused: true}, {ID: 2}} })
	if resp := r.raw(`{"request":"dispatch","params":{"window":2,"actions":["togglefloating","pin"]}}`); resp.Error != nil || resp.Result != nil {
		t.Fatalf("a dispatch to window 2 answered %+v", resp)
	}
	r.refuses(`{"request":"dispatch","params":{"window":5,"actions":["togglefloating"]}}`, wmipc.CodeNotFound, "window 5: wm: unknown window")
	r.refuses(`{"request":"dispatch","params":{"actions":["focuswindow 5"]}}`, wmipc.CodeNotFound, "window 5: wm: unknown window")
	r.refuses(`{"request":"dispatch","params":{"window":2,"actions":["exec foot"]}}`, wmipc.CodeInvalid, "exec foot acts on no window")
	r.do(func(f *fake) {
		var want []wm.Action
		for _, text := range []string{"togglefloating", "pin"} {
			a, err := wm.ParseAction(text)
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, wm.OnWindowAction{Window: 2, Action: a.(wm.WindowAction)})
		}
		if !reflect.DeepEqual(f.dispatched, want) {
			t.Errorf("dispatched %v, want %v", f.dispatched, want)
		}
	})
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

func TestAnAdoptedWatcherKeepsWhatItFollows(t *testing.T) {
	const submap, overview = `{"event":"submap","submap":"resize"}`, `{"event":"overview","open":true}`
	for _, tc := range []struct {
		watch Watch
		want  string
	}{
		{Watch{}, submap},
		{Watch{Stream: "kept", Kinds: wmipc.Kinds{wmipc.EventOverview}}, overview},
	} {
		adoptedReads(t, tc.watch, tc.want)
	}
}

func adoptedReads(t *testing.T, watch Watch, want string) {
	t.Helper()
	r := start(t)
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := os.NewFile(uintptr(pair[0]), "watcher"), os.NewFile(uintptr(pair[1]), wmipc.Program)
	defer ours.Close()
	r.do(func(f *fake) {
		if err := errors.Join(r.server.AdoptWatcher(theirs, watch), theirs.Close()); err != nil {
			t.Error(err)
		}
		files, err := r.server.WatchFiles()
		if err != nil || len(files) != 1 || files[0].Stream != watch.Stream || !slices.Equal(files[0].Kinds, watch.Kinds) {
			t.Errorf("it is handed over again as %+v, %v, want %+v", files, err, watch)
		}
		for _, w := range files {
			_ = w.File.Close()
		}
		f.snap.Submap, f.snap.Overview = "resize", true
	})
	watcher, err := net.FileConn(ours)
	if err != nil {
		t.Fatal(err)
	}
	defer watcher.Close()
	if err := watcher.SetReadDeadline(time.Now().Add(testenv.HangLimit)); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(watcher).ReadString('\n'); err != nil || line != want+"\n" {
		t.Fatalf("the adopted watcher read %q, %v; want %s", line, err, want)
	}
}

func TestAWatchCarriesTheEventsItNames(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) {
		f.snap.Outputs = []wmipc.Output{{Name: "DP-1", Workspace: 1, Focused: true}}
		f.snap.Windows = []wmipc.WindowDetails{{ID: 1}}
	})
	conn, stream, lines := r.watching(`{"snapshot":true,"kinds":["workspace","open"]}`)
	defer conn.Close()
	other, otherStream, _ := r.watching(`{"kinds":["output"]}`)
	if err := other.Close(); err != nil || otherStream == stream {
		t.Fatalf("two watches are both called %q, %v", stream, err)
	}
	for _, want := range []string{`{"event":"workspace","output":"DP-1","workspace":1}`, `{"event":"open",`} {
		if got := next(t, lines); !strings.HasPrefix(got, want) {
			t.Fatalf("the snapshot has %s, want %s", got, want)
		}
	}
	move := func(x int) {
		r.do(func(f *fake) {
			f.snap.Windows[0].Rect.X, f.snap.Windows[0].Title, f.snap.Outputs[0].Workspace = x, strconv.Itoa(x), x
		})
	}
	move(2)
	if got := next(t, lines); got != `{"event":"workspace","output":"DP-1","workspace":2}` {
		t.Fatalf("a watch of workspaces read %s", got)
	}
	if resp := r.raw(`{"request":"set_watch_kinds","params":{"stream":"` + string(stream) + `","kinds":["rect"]}}`); resp.Error != nil || resp.Result != nil {
		t.Fatalf("set_watch_kinds of the stream a watch answered was answered %+v", resp)
	}
	move(3)
	if got := next(t, lines); !strings.HasPrefix(got, `{"event":"rect","window":1,`) {
		t.Fatalf("the watch changed to rects read %s", got)
	}
	for line, says := range map[string]string{
		`{"request":"watch","params":{"kinds":["output","moonrise"]}}`:               `unknown event "moonrise"`,
		`{"request":"set_watch_kinds","params":{"stream":"a","kinds":["moonrise"]}}`: `unknown event "moonrise"`,
		`{"request":"set_watch_kinds","params":{"kinds":["output"]}}`:                `needs the stream`,
	} {
		r.refuses(line, wmipc.CodeInvalid, says)
	}
	r.refuses(`{"request":"set_watch_kinds","params":{"stream":"a","kinds":["output"]}}`, wmipc.CodeNotFound, `no watch stream is called "a"`)
}

func TestAFollowerOfANewEventMissesNoneOfThem(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) { f.snap.Windows = []wmipc.WindowDetails{{ID: 1, Title: "0"}} })
	client := r.client()
	quiet := wmclient.Follower{
		Kinds: wmipc.Kinds{wmipc.EventSubmap}, Take: func(*wmclient.Arrival) error { return nil },
		Reopened: func() { t.Error("the stream was opened anew") }, Ended: func(error) {},
	}
	submap, err := client.Follow(t.Context(), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer submap.Close()
	retitle := func(title string) { r.do(func(f *fake) { f.snap.Windows[0].Title = title }) }
	titles := make(chan string, 8)
	following, err := client.Follow(t.Context(), wmclient.Follower{
		Kinds: wmipc.Kinds{wmipc.EventTitle},
		Seed: func(context.Context) (func(), error) {
			retitle("during the change")
			return func() { titles <- "seed" }, nil
		},
		Take: func(a *wmclient.Arrival) error {
			e, err := a.Event()
			if err == nil {
				titles <- e.(wmipc.TitleEvent).Title
			}
			return err
		},
		Reopened: quiet.Reopened, Ended: quiet.Ended,
	})
	if err != nil {
		t.Fatal(err)
	}
	retitle("after it")
	for _, want := range []string{"seed", "during the change", "after it"} {
		if got := waittest.For(t, titles, want); got != want {
			t.Errorf("took %q, want %q", got, want)
		}
	}
	following.Close()
	r.until("the stream to carry submaps alone", func(*fake) bool {
		return len(r.server.watchers) == 1 && slices.Equal(r.server.watchers[0].Kinds, quiet.Kinds)
	})
}

func TestAnEventNoWatcherFollowsIsNotEncoded(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	r := start(t)
	r.do(func(f *fake) { f.snap.Windows = stacked(twentyWindows()[:1]) })
	conn, _, lines := r.watching(`{"kinds":["submap"]}`)
	defer conn.Close()
	r.do(func(f *fake) {
		publish := func() {
			f.snap.Windows[0].Rect.X++
			r.server.Changed()
			r.server.Dispatched(wm.KillAction{})
			if err := r.server.publish(); err != nil {
				t.Error(err)
			}
		}
		const boxed = 1
		if got := testbuild.AllocatedAfter(publish, publish); got.Mallocs > boxed || len(r.server.scratch) != 0 {
			t.Errorf("a rect nobody follows allocated %d objects and encoded %q, want at most the event", got.Mallocs, r.server.scratch)
		}
		f.snap.Submap = "resize"
	})
	if got := next(t, lines); got != `{"event":"submap","submap":"resize"}` {
		t.Errorf("read %s, want the submap alone", got)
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

func (r *rig) asksForMoreThanASocketHolds() net.Conn {
	r.t.Helper()
	r.do(func(f *fake) { f.snap.Submap = strings.Repeat("s", 4<<20) })
	c, err := net.Dial("unix", r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := c.Write([]byte(`{"request":"submap"}` + "\n")); err != nil {
		r.t.Fatal(err)
	}
	return c
}

func TestAnAnswerAClientLeavesUnreadIsReported(t *testing.T) {
	r := startWithin(t, 500*time.Millisecond)
	defer r.asksForMoreThanASocketHolds().Close()
	err := waittest.For(t, r.errs, "the unread answer to be reported")
	if !errors.Is(err, os.ErrDeadlineExceeded) || !strings.Contains(err.Error(), "unread") {
		t.Errorf("reported %v, want the answer the client did not read", err)
	}
}

func TestAClientThatLeavesInTheMiddleOfItsAnswerIsNotReported(t *testing.T) {
	r := start(t)
	c := r.asksForMoreThanASocketHolds()
	if _, err := c.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return r.server.connected() == 0 }, "the server to forget the client that left")
}

func TestCloseWithClientsConnected(t *testing.T) {
	r := startWithin(t, 2*testenv.HangLimit)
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

func TestAWakeupWithoutAChangeReadsNoState(t *testing.T) {
	r := start(t)
	_, stop := r.watch()
	defer stop()
	count := func() int {
		n := make(chan int, 1)
		if err := r.loop.Post(func() error {
			n <- r.fake.fills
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
		t.Fatalf("the state was read %d times across wakeups that changed nothing", got)
	}
	r.do(func(*fake) {})
	count()
	if got := count() - before; got != 1 {
		t.Fatalf("the state was read %d times after one change, want once", got)
	}
}

func twentyWindows() []wmipc.WindowDetails {
	windows := make([]wmipc.WindowDetails, 20)
	for i := range windows {
		windows[i] = wmipc.WindowDetails{
			ID: wmipc.WindowID(i + 1), AppID: "foot", Title: fmt.Sprint("title", i), Focused: i == 3,
			Icon: &wmipc.Icon{Serial: 4, Name: "foot", Sizes: []int{16, 32}}, Group: &wmipc.Group{ID: 3, Layout: "h"},
		}
	}
	return windows
}

func stacked(windows []wmipc.WindowDetails) []wmipc.WindowDetails {
	for i := range windows {
		windows[i].Stack = &i
	}
	return windows
}

func TestAPublishAllocatesTheEventAndItsLineHoweverManyWindows(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, windows := range []int{1, 20} {
		r := start(t)
		r.do(func(f *fake) {
			f.snap.Outputs = []wmipc.Output{{Name: "DP-1", Workspace: 1, Focused: true}}
			f.snap.Windows = stacked(twentyWindows()[:windows])
			f.snap.MRU = []wm.WindowID{1}
		})
		lines, stop := r.watch()
		publishing := func(what string, most uint64, change func(w *wmipc.WindowDetails)) {
			t.Helper()
			publish := func() {
				change(&r.fake.snap.Windows[0])
				r.server.Changed()
				if err := r.server.publish(); err != nil {
					t.Error(err)
				}
			}
			var got testbuild.Allocation
			r.do(func(*fake) {
				got = testbuild.AllocatedAfter(func() {
					for range 4 {
						publish()
					}
				}, publish)
			})
			if got.Mallocs > most || got.Bytes > 128*most {
				t.Errorf("publishing %s among %d windows allocated %d objects and %d bytes, want at most %d objects", what, windows, got.Mallocs, got.Bytes, most)
			}
		}
		titles := [2]string{"one title", "another title"}
		publishing("nothing", 0, func(*wmipc.WindowDetails) {})
		publishing("a title", 2, func(w *wmipc.WindowDetails) {
			titles[0], titles[1] = titles[1], titles[0]
			w.Title = titles[0]
		})
		publishing("a rect", 2, func(w *wmipc.WindowDetails) { w.Rect.X++ })
		for range 5 {
			if got := next(t, lines); !strings.HasPrefix(got, `{"event":"title","window":1,"title":"`) {
				t.Fatalf("event %s, want a title of window 1", got)
			}
		}
		for x := range 5 {
			if got, want := next(t, lines), fmt.Sprintf(`{"event":"rect","window":1,"output":"","rect":{"x":%d,"y":0,"width":0,"height":0}}`, x+1); got != want {
				t.Fatalf("event %s, want %s", got, want)
			}
		}
		stop()
	}
}

func TestAWatcherSeesEveryChangeThoughTheStatesAreReused(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) {
		f.snap.Outputs = []wmipc.Output{{Name: "DP-1", Workspace: 1, Focused: true}}
		f.snap.Windows = stacked(twentyWindows())
	})
	lines, stop := r.watch()
	defer stop()
	at := func(n int) *int { return &n }
	stack := func(id int, to string) string { return fmt.Sprintf(`{"event":"stack","window":%d,"stack":%s}`, id, to) }
	group := func(id int, to string) string { return fmt.Sprintf(`{"event":"group","window":%d,"group":%s}`, id, to) }
	for _, step := range []struct {
		what   string
		change func(*fake)
		want   []string
	}{
		{"a window behind another and back out of its group", func(f *fake) {
			f.snap.Windows[4].Stack, f.snap.Windows[5].Stack, f.snap.Windows[6].Group = at(5), at(4), nil
		}, []string{stack(5, "5"), stack(6, "4"), group(7, "null")}},
		{"the same again", func(f *fake) {
			f.snap.Windows[4].Stack, f.snap.Windows[5].Stack, f.snap.Windows[6].Group = at(4), at(5), &wmipc.Group{ID: 3, Layout: "tab", Index: 6}
		}, []string{stack(5, "4"), stack(6, "5"), group(7, `{"id":3,"layout":"tab","index":6}`)}},
		{"a hidden window", func(f *fake) { f.snap.Windows[4].Stack = nil }, []string{stack(5, "null")}},
		{"a window closing before the others", func(f *fake) { f.snap.Windows = f.snap.Windows[1:] }, []string{`{"event":"close","window":1}`}},
		{"the last window closing while the first changes", func(f *fake) {
			f.snap.Windows = f.snap.Windows[:18]
			f.snap.Windows[0].Title = "first"
		}, []string{`{"event":"close","window":20}`, `{"event":"title","window":2,"title":"first"}`}},
		{"the windows in another order", func(f *fake) { slices.Reverse(f.snap.Windows) }, nil},
		{"the focus leaving every window", func(f *fake) { f.snap.Windows[15].Focused = false }, []string{`{"event":"focus","window":null}`}},
		{"the switcher opening", func(f *fake) { f.snap.Switcher = Switcher{Selected: 9, Title: "nine"} }, []string{`{"event":"switcher","open":true,"selected":9,"title":"nine"}`}},
		{"the switcher closing", func(f *fake) { f.snap.Switcher = Switcher{} }, []string{`{"event":"switcher","open":false,"selected":null,"title":""}`}},
		{"windows focused in turn", func(f *fake) { f.snap.MRU = []wm.WindowID{9, 8} }, []string{`{"event":"mru","windows":[9,8]}`}},
		{"the order of focus changed in place", func(f *fake) { f.snap.MRU[0], f.snap.MRU[1] = 8, 9 }, []string{`{"event":"mru","windows":[8,9]}`}},
		{"an output and its layer appearing", func(f *fake) {
			f.snap.Outputs, f.snap.Layers = append(f.snap.Outputs, wmipc.Output{Name: "DP-2", Workspace: 2}), []wmipc.Layer{{ID: 4, Namespace: "bar", Layer: wmipc.LayerTop, Output: "DP-2"}}
		}, []string{
			`{"event":"output","change":"added","output":{"name":"DP-2","description":"","rect":{"x":0,"y":0,"width":0,"height":0},"scale":0,"mode":{"width":0,"height":0,"refresh_mhz":0},"workspace":2,"focused":false,"powered":false,"capabilities":{"hdr":false,"vrr":false,"max_bitdepth":0,"oled":false}}}`,
			`{"event":"workspace","output":"DP-2","workspace":2}`,
			`{"event":"layer","change":"open","id":4,"namespace":"bar","output":"DP-2","layer":"top"}`,
		}},
	} {
		r.do(step.change)
		r.do(func(f *fake) { f.snap.Submap += "." })
		for i := 0; ; i++ {
			got := next(t, lines)
			if strings.HasPrefix(got, `{"event":"submap"`) {
				if i != len(step.want) {
					t.Fatalf("%s sent %d events, want %q", step.what, i, step.want)
				}
				break
			}
			if i >= len(step.want) || got != step.want[i] {
				t.Fatalf("%s sent %s as event %d, want %q", step.what, got, i, step.want)
			}
		}
	}
}

func TestAWatchOfAServerWithoutAStateIsRefused(t *testing.T) {
	r := start(t)
	r.do(func(*fake) { r.server.follower = nil })
	r.refuses(`{"request":"watch"}`, wmipc.CodeRefused, "no state to watch")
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

func TestAnOutputIsAskedForItsModesAndChanged(t *testing.T) {
	r := start(t)
	if modes, err := r.client().OutputModes(t.Context()); err != nil || modes == nil || len(modes) != 0 {
		t.Fatalf("the modes of no output are %+v, %v", modes, err)
	}
	offered := []wmipc.OutputModes{{Output: "DP-1", Enabled: true, Modes: []wmipc.OfferedMode{{Width: 800, Height: 600, RefreshMHz: 60000, Current: true}}}}
	r.do(func(f *fake) { f.modes = offered })
	if modes, err := r.client().OutputModes(t.Context()); err != nil || !reflect.DeepEqual(modes, offered) {
		t.Fatalf("the modes are %+v, %v; want %+v", modes, err, offered)
	}
	if err := r.client().SetOutput(t.Context(), wmipc.SetOutputParams{Name: "DP-1", Scale: 2}); err != nil {
		t.Fatal(err)
	}
	r.do(func(f *fake) {
		if want := []OutputChange{{Name: "DP-1", Scale: 2}}; !slices.Equal(f.changed, want) {
			t.Errorf("changed %+v, want %+v", f.changed, want)
		}
		f.refusal = wmipc.ErrNoOutputLit
	})
	r.refuses(`{"request":"set_output","params":{"name":"DP-1","enabled":false}}`, wmipc.CodeNoOutputLit, wmipc.ErrNoOutputLit.Message)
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
