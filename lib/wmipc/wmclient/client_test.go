package wmclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

const acknowledged = `{"version":2}`

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

func TestTheClientLinksOnlyWhatItNeeds(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the go tool is needed to list the import graph: %v", err)
	}
	out, err := exec.Command(gobin, "list", "-deps", "github.com/stubbedev/lys/lib/wmipc/wmclient").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	var linked []string
	for pkg := range strings.FieldsSeq(string(out)) {
		if host, _, _ := strings.Cut(pkg, "/"); strings.Contains(host, ".") {
			linked = append(linked, pkg)
		}
	}
	slices.Sort(linked)
	want := []string{
		"github.com/stubbedev/lys/lib/intconv",
		"github.com/stubbedev/lys/lib/kernfile",
		"github.com/stubbedev/lys/lib/kernfs",
		"github.com/stubbedev/lys/lib/peercred",
		"github.com/stubbedev/lys/lib/procstat",
		"github.com/stubbedev/lys/lib/wmipc",
		"github.com/stubbedev/lys/lib/wmipc/wmclient",
		"github.com/stubbedev/lys/lib/xdg",
		"golang.org/x/sys/unix",
	}
	if !slices.Equal(linked, want) {
		t.Errorf("links %v beside the standard library, want %v: lysctl starts on every key press", linked, want)
	}
}

func getenv(env map[string]string) func(string) string {
	return func(name string) string { return env[name] }
}

func TestFind(t *testing.T) {
	one, two, none := sockdir.Dir(t), sockdir.Dir(t), sockdir.Dir(t)
	socket := func(runtime, name string) string {
		path := filepath.Join(runtime, wmipc.Program, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, nil, 0o600)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	only := socket(one, "wayland-1.sock")
	socket(two, "wayland-1.sock")
	socket(two, "wayland-2.sock")
	for _, c := range []struct {
		name    string
		env     map[string]string
		path    string
		stopped bool
	}{
		{"named", map[string]string{wmipc.SocketEnv: "/elsewhere.sock", xdg.RuntimeDirEnv: one}, "/elsewhere.sock", false},
		{"the only one", map[string]string{xdg.RuntimeDirEnv: one}, only, false},
		{"none", map[string]string{xdg.RuntimeDirEnv: none}, "", true},
		{"no runtime directory", nil, "", true},
		{"two", map[string]string{xdg.RuntimeDirEnv: two}, "", false},
	} {
		got, err := Find(getenv(c.env))
		if got != c.path || (err == nil) != (c.path != "") || errors.Is(err, ErrNotRunning) != c.stopped {
			t.Errorf("%s: %q, %v; want %q, not running %v", c.name, got, err, c.path, c.stopped)
		}
	}
}

func TestSessionIsOnlyTheNamedSocket(t *testing.T) {
	elsewhere := Session(getenv(map[string]string{xdg.RuntimeDirEnv: t.TempDir()}))
	if elsewhere.Found() {
		t.Errorf("without %s a socket is found at %q", wmipc.SocketEnv, elsewhere.addr.Name)
	}
	if _, err := elsewhere.Windows(t.Context()); !errors.Is(err, ErrNotRunning) {
		t.Errorf("a request without %s: %v, want ErrNotRunning", wmipc.SocketEnv, err)
	}
	if c := Session(getenv(map[string]string{wmipc.SocketEnv: "/x.sock"})); !c.Found() || c.addr.Name != "/x.sock" {
		t.Errorf("Session = %+v", c)
	}
}

func TestASocketNobodyListensOnIsNotRunning(t *testing.T) {
	stale := filepath.Join(sockdir.Dir(t), "stale.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{stale, filepath.Join(t.TempDir(), "missing.sock")} {
		if _, err := New(path).Windows(t.Context()); !errors.Is(err, ErrNotRunning) || !strings.HasPrefix(err.Error(), "lys-wm: windows: ") {
			t.Errorf("%s: %v, want ErrNotRunning", path, err)
		}
		if _, err := New(path).Watch(t.Context()); !errors.Is(err, ErrNotRunning) {
			t.Errorf("a watch of %s: %v, want ErrNotRunning", path, err)
		}
	}
}

func discard[T any](_ T, err error) error { return err }

var layout = wmipc.WorkspaceLayout{Workspace: 3, Output: "DP-1"}

var everyRequest = []struct {
	line   string
	result string
	ask    func(context.Context, *Client) (any, error)
	want   any
}{
	{`{"request":"version"}`, `2`, func(ctx context.Context, c *Client) (any, error) { return c.Version(ctx) }, 2},
	{`{"request":"binary"}`, `"/run/lys-wm"`, func(ctx context.Context, c *Client) (any, error) { return c.Binary(ctx) }, "/run/lys-wm"},
	{`{"request":"outputs"}`, `[{"name":"DP-1","zoom":2,"capabilities":{"oled":true}}]`, func(ctx context.Context, c *Client) (any, error) { return c.Outputs(ctx) }, []wmipc.Output{{Name: "DP-1", Zoom: 2, Capabilities: wmipc.OutputCapabilities{OLED: true}}}},
	{`{"request":"flips"}`, `[{"output":"DP-1","flips":9}]`, func(ctx context.Context, c *Client) (any, error) { return c.Flips(ctx) }, []wmipc.OutputFlips{{Output: "DP-1", Flips: 9}}},
	{`{"request":"workspaces"}`, `[{"id":2,"name":"web"}]`, func(ctx context.Context, c *Client) (any, error) { return c.Workspaces(ctx) }, []wmipc.Workspace{{ID: 2, Name: "web"}}},
	{`{"request":"scratchpads"}`, `[{"name":"term","shown":true}]`, func(ctx context.Context, c *Client) (any, error) { return c.Scratchpads(ctx) }, []wmipc.Scratchpad{{Name: "term", Shown: true}}},
	{`{"request":"windows"}`, `[{"id":7,"app_id":"foot","pinned":true}]`, func(ctx context.Context, c *Client) (any, error) { return c.Windows(ctx) }, []wmipc.Window{{ID: 7, AppID: "foot"}}},
	{`{"request":"windows"}`, `[{"id":7,"app_id":"foot","pinned":true}]`, func(ctx context.Context, c *Client) (any, error) { return c.WindowDetails(ctx) }, []wmipc.WindowDetails{{ID: 7, AppID: "foot", Pinned: true}}},
	{`{"request":"active_window"}`, `{"id":7,"pinned":true}`, func(ctx context.Context, c *Client) (any, error) { return c.ActiveWindow(ctx) }, wmipc.Window{ID: 7}},
	{`{"request":"active_window"}`, `{"id":7,"pinned":true}`, func(ctx context.Context, c *Client) (any, error) { return c.ActiveWindowDetails(ctx) }, wmipc.WindowDetails{ID: 7, Pinned: true}},
	{`{"request":"icon","params":{"window":7,"size":32}}`, `{"size":32,"scale":1,"png":"AAE="}`, func(ctx context.Context, c *Client) (any, error) { return c.Icon(ctx, 7, 32) }, wmipc.IconImage{Size: 32, Scale: 1, PNG: []byte{0, 1}}},
	{`{"request":"pick_window"}`, `7`, func(ctx context.Context, c *Client) (any, error) { return c.PickWindow(ctx) }, wmipc.WindowID(7)},
	{`{"request":"layers"}`, `[{"id":3,"layer":"top"}]`, func(ctx context.Context, c *Client) (any, error) { return c.Layers(ctx) }, []wmipc.Layer{{ID: 3, Layer: wmipc.LayerTop}}},
	{`{"request":"devices"}`, `[{"name":"kbd","layout":{"name":"Danish"}}]`, func(ctx context.Context, c *Client) (any, error) { return c.Devices(ctx) }, []wmipc.Device{{Name: "kbd"}}},
	{`{"request":"devices"}`, `[{"name":"kbd","layout":{"name":"Danish"}}]`, func(ctx context.Context, c *Client) (any, error) { return c.DeviceDetails(ctx) }, []wmipc.DeviceDetails{{Name: "kbd", Layout: &wmipc.Layout{Name: "Danish"}}}},
	{`{"request":"binds"}`, `[{"chord":"SUPER","flags":["release"]}]`, func(ctx context.Context, c *Client) (any, error) { return c.Binds(ctx) }, []wmipc.Bind{{Chord: "SUPER"}}},
	{`{"request":"binds"}`, `[{"chord":"SUPER","flags":["release"]}]`, func(ctx context.Context, c *Client) (any, error) { return c.BindDetails(ctx) }, []wmipc.BindDetails{{Chord: "SUPER", Flags: []string{"release"}}}},
	{`{"request":"submap"}`, `"resize"`, func(ctx context.Context, c *Client) (any, error) { return c.Submap(ctx) }, "resize"},
	{`{"request":"layout"}`, `{"index":1,"name":"Danish"}`, func(ctx context.Context, c *Client) (any, error) { return c.Layout(ctx) }, wmipc.Layout{Index: 1, Name: "Danish"}},
	{`{"request":"keyboard_layouts"}`, `{"names":["Danish"],"active":0}`, func(ctx context.Context, c *Client) (any, error) { return c.KeyboardLayouts(ctx) }, wmipc.KeyboardLayouts{Names: []string{"Danish"}}},
	{`{"request":"locks"}`, `{"num":true}`, func(ctx context.Context, c *Client) (any, error) { return c.Locks(ctx) }, wmipc.Locks{Num: true}},
	{`{"request":"reduced_motion"}`, `true`, func(ctx context.Context, c *Client) (any, error) { return c.ReducedMotion(ctx) }, true},
	{`{"request":"overview"}`, `true`, func(ctx context.Context, c *Client) (any, error) { return c.Overview(ctx) }, true},
	{`{"request":"config_problems"}`, `{"rejected":true,"messages":["x"]}`, func(ctx context.Context, c *Client) (any, error) { return c.ConfigProblems(ctx) }, wmipc.ConfigProblems{Rejected: true, Messages: []string{"x"}}},
	{`{"request":"cast_target"}`, `{"kind":"window","window":7}`, func(ctx context.Context, c *Client) (any, error) { return c.CastTarget(ctx) }, wmipc.CastTarget{Kind: wmipc.CastWindow, Window: 7}},
	{`{"request":"workspace_layouts"}`, `[{"workspace":3,"output":"DP-1"}]`, func(ctx context.Context, c *Client) (any, error) { return c.WorkspaceLayouts(ctx) }, []wmipc.WorkspaceLayout{layout}},
	{`{"request":"set_workspace_layout","params":{"workspace":3,"output":"DP-1"}}`, ``, func(ctx context.Context, c *Client) (any, error) { return nil, c.SetWorkspaceLayout(ctx, layout) }, nil},
	{`{"request":"dispatch","params":{"actions":["workspace 2","kill"]}}`, ``, func(ctx context.Context, c *Client) (any, error) { return nil, c.Dispatch(ctx, "workspace 2", "kill") }, nil},
	{`{"request":"dispatch","params":{"window":7,"actions":["togglefloating"]}}`, ``, func(ctx context.Context, c *Client) (any, error) { return nil, c.DispatchOn(ctx, 7, "togglefloating") }, nil},
	{`{"request":"create_output","params":{"mode":{"width":800,"height":600,"refresh_mhz":60000},"scale":1.5}}`, `{"name":"VIRT-1"}`, func(ctx context.Context, c *Client) (any, error) {
		return c.CreateOutput(ctx, wmipc.CreateOutputParams{Mode: wmipc.Mode{Width: 800, Height: 600, RefreshMHz: 60000}, Scale: 1.5})
	}, "VIRT-1"},
	{`{"request":"remove_output","params":{"name":"VIRT-1"}}`, ``, func(ctx context.Context, c *Client) (any, error) { return nil, c.RemoveOutput(ctx, "VIRT-1") }, nil},
	{`{"request":"output_modes"}`, `[{"output":"DP-1","enabled":true,"modes":[{"width":800,"height":600,"refresh_mhz":60000,"current":true}]}]`, func(ctx context.Context, c *Client) (any, error) { return c.OutputModes(ctx) }, []wmipc.OutputModes{
		{Output: "DP-1", Enabled: true, Modes: []wmipc.OfferedMode{{Width: 800, Height: 600, RefreshMHz: 60000, Current: true}}},
	}},
	{`{"request":"set_output","params":{"name":"DP-1","enabled":false,"scale":1.5,"transform":"flipped-90"}}`, ``, func(ctx context.Context, c *Client) (any, error) {
		return nil, c.SetOutput(ctx, wmipc.SetOutputParams{Name: "DP-1", Enabled: new(false), Scale: 1.5, Transform: wmipc.TransformFlipped90})
	}, nil},
	{`{"request":"upgrade","params":{"binary":"/run/lys-wm","notice":true}}`, `{"pid":4,"binary":"/run/lys-wm","clients":2,"windows":3}`, func(ctx context.Context, c *Client) (any, error) {
		return c.Upgrade(ctx, wmipc.UpgradeParams{Binary: "/run/lys-wm", Notice: true})
	}, wmipc.UpgradeResult{PID: 4, Binary: "/run/lys-wm", Clients: 2, Windows: 3}},
}

func TestEveryRequestSendsItsParamsAndDecodesItsResult(t *testing.T) {
	for _, r := range everyRequest {
		answer := acknowledged
		if r.result != "" {
			answer = `{"version":2,"result":` + r.result + `}`
		}
		c, requests := answering(t, answer)
		got, err := r.ask(t.Context(), c)
		if err != nil || !reflect.DeepEqual(got, r.want) {
			t.Errorf("%s: %+v, %v; want %+v", r.line, got, err, r.want)
		}
		if sent := requests(); !slices.Equal(sent, []string{r.line}) {
			t.Errorf("sent %q, want %q", sent, r.line)
		}
	}
}

func TestARefusalMatchesItsCode(t *testing.T) {
	c, _ := answering(t, `{"version":2,"error":{"code":"no_output_lit","message":"mirror eDP-1 DP-1: no output left"}}`)
	for _, r := range everyRequest {
		_, err := r.ask(t.Context(), c)
		refusal, ok := errors.AsType[*wmipc.Error](err)
		if !ok || refusal.Message != "mirror eDP-1 DP-1: no output left" || !errors.Is(err, wmipc.ErrNoOutputLit) || errors.Is(err, wmipc.ErrRefused) {
			t.Errorf("%s: %v, want the refusal", r.line, err)
		}
	}
}

func TestAReloadAnswersWhatWasNotAppliedOrWhyItWasRefused(t *testing.T) {
	const dispatch, problems = `{"request":"dispatch","params":{"actions":["reload"]}}`, `{"request":"config_problems"}`
	refused := &wmipc.Error{Code: wmipc.CodeRefused, Message: "c.yaml:3: colour: unknown key"}
	for name, tc := range map[string]struct {
		answers []string
		want    []string
		err     error
		sent    []string
	}{
		"in full": {[]string{acknowledged, `{"version":2,"result":{"rejected":false,"messages":[]}}`}, []string{}, nil, []string{dispatch, problems}},
		"in part": {[]string{acknowledged, `{"version":2,"result":{"rejected":false,"messages":["c.yaml:9: gpu"]}}`}, []string{"c.yaml:9: gpu"}, nil, []string{dispatch, problems}},
		"refused": {[]string{`{"version":2,"error":{"code":"refused","message":"c.yaml:3: colour: unknown key"}}`}, nil, refused, []string{dispatch}},
	} {
		c, requests := answering(t, tc.answers...)
		got, err := c.Reload(t.Context())
		if !reflect.DeepEqual(got.Messages, tc.want) || (err == nil) != (tc.err == nil) || err != nil && !strings.HasSuffix(err.Error(), tc.err.Error()) {
			t.Errorf("%s: %+v, %v; want %q, %v", name, got, err, tc.want, tc.err)
		}
		if sent := requests(); !slices.Equal(sent, tc.sent) {
			t.Errorf("%s: sent %q, want %q", name, sent, tc.sent)
		}
	}
	if _, err := New("").Reload(t.Context()); !errors.Is(err, ErrNotRunning) {
		t.Errorf("with no lys-wm: %v, want ErrNotRunning", err)
	}
}

func TestAnAnswerWithoutItsResultIsAnError(t *testing.T) {
	for _, answer := range []string{acknowledged, `{"version":2,"result":null}`} {
		c, _ := answering(t, answer)
		for _, r := range everyRequest {
			if _, err := r.ask(t.Context(), c); (err == nil) != (r.result == "") {
				t.Errorf("%s answered %s: %v", r.line, answer, err)
			}
		}
	}
}

func TestAnotherProtocolVersionIsNamedBesideOurs(t *testing.T) {
	for server, answers := range map[int][]string{
		1: {`{"version":1,"error":"ipc: bad request: json: unknown field \"params\""}`, `{"version":1}`, `{"version":1,"result":[]}`, `{"version":1,"result":{"name":"VIRT-1"}}`},
		3: {`{"version":3,"error":{"code":"invalid","message":"no"}}`, `{"version":3}`, `{"version":3,"result":"x"}`, `{"version":3,"error":["later"]}`},
	} {
		want := fmt.Sprintf("the running lys-wm speaks IPC version %d, this program version 2", server)
		for _, answer := range answers {
			c, _ := answering(t, answer)
			asked := map[string]func(context.Context, *Client) error{
				"watch":          func(ctx context.Context, c *Client) error { return discard(c.Watch(ctx)) },
				"capture":        func(ctx context.Context, c *Client) error { return discard(c.Capture(ctx)) },
				"offers outputs": func(ctx context.Context, c *Client) error { return discard(c.OffersVirtualOutputs(ctx)) },
				"offers capture": func(ctx context.Context, c *Client) error { return discard(c.OffersCapture(ctx)) },
			}
			for _, r := range everyRequest {
				if server != flatVersion || !strings.Contains(r.line, string(wmipc.KindUpgrade)) {
					asked[r.line] = func(ctx context.Context, c *Client) error { return discard(r.ask(ctx, c)) }
				}
			}
			for name, ask := range asked {
				err := ask(t.Context(), c)
				version, ok := errors.AsType[*VersionError](err)
				if !ok || version.Server != server || !strings.HasSuffix(err.Error(), want) {
					t.Errorf("%s answered %s: %v, want %q", name, answer, err, want)
				}
			}
		}
	}
}

func TestAnAnswerThatCannotBeReadIsAnError(t *testing.T) {
	for _, answer := range []string{`not json`, `{}`, `{"version":2,"result":{"id":"seven"}}`, `{"version":2,"error":"flat"}`} {
		c, _ := answering(t, answer)
		_, err := c.ActiveWindow(t.Context())
		if _, version := errors.AsType[*VersionError](err); err == nil || version {
			t.Errorf("answered %s: %v", answer, err)
		}
	}
	c := listen(t, func(p *peer) { p.read() })
	if _, err := c.Windows(t.Context()); err == nil {
		t.Error("a connection closed without an answer passed")
	}
}

func TestDispatchWithoutActionsSendsNothing(t *testing.T) {
	c, requests := answering(t, acknowledged)
	if err := c.Dispatch(t.Context()); err == nil {
		t.Error("a dispatch of nothing passed")
	}
	if sent := requests(); len(sent) != 0 {
		t.Errorf("sent %q", sent)
	}
}

func TestVirtualOutputsAreOfferedByALysWMThatKnowsTheRequest(t *testing.T) {
	for _, c := range []struct {
		answer  string
		offered bool
		fails   bool
	}{
		{`{"version":2,"error":{"code":"invalid","message":"create_output needs a mode"}}`, true, false},
		{`{"version":2,"error":{"code":"unknown_request","message":"unknown request"}}`, false, false},
		{`{"version":2,"error":{"code":"refused","message":"shutting down"}}`, false, true},
		{`{"version":2,"result":{"name":"VIRT-1"}}`, false, true},
	} {
		client, requests := answering(t, c.answer)
		offered, err := client.OffersVirtualOutputs(t.Context())
		if offered != c.offered || (err != nil) != c.fails {
			t.Errorf("%s: %v, %v", c.answer, offered, err)
		}
		if sent := requests(); !slices.Equal(sent, []string{`{"request":"create_output"}`}) {
			t.Errorf("sent %q", sent)
		}
	}
}

func TestACancelledContextEndsARequest(t *testing.T) {
	asked := make(chan struct{}, 1)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	c := listen(t, func(p *peer) {
		p.read()
		asked <- struct{}{}
		<-release
	})
	ctx, cancel := context.WithCancelCause(t.Context())
	why := errors.New("the user left")
	failed := make(chan error, 1)
	go func() { failed <- discard(c.Windows(ctx)) }()
	waittest.For(t, asked, "the request")
	cancel(why)
	if err := waittest.For(t, failed, "the request to end"); !errors.Is(err, why) {
		t.Errorf("the cancelled request: %v, want its cause", err)
	}
	if err := discard(c.Windows(ctx)); !errors.Is(err, why) || len(asked) != 0 {
		t.Errorf("a request under a context that is done: %v, sent %d", err, len(asked))
	}
}

const testIdle = 250 * time.Millisecond

func TestARequestWaitsForALysWMThatKeepsWorking(t *testing.T) {
	c := listen(t, func(p *peer) {
		p.read()
		for from := time.Now(); time.Since(from) < 4*testIdle; {
		}
		p.send(acknowledged)
	})
	c.idle = testIdle
	if err := c.Dispatch(t.Context(), "workspace 1"); err != nil {
		t.Fatalf("a dispatch behind %v of work: %v", 4*testIdle, err)
	}
}

func TestARequestFailsWhenLysWMDoesNoWork(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	c := listen(t, func(p *peer) {
		p.read()
		<-release
	})
	c.idle = testIdle
	if err := c.Dispatch(t.Context(), "workspace 1"); !errors.Is(err, os.ErrDeadlineExceeded) || !strings.Contains(err.Error(), "did no work") {
		t.Fatalf("a dispatch to a blocked lys-wm: %v", err)
	}
}

func TestAnAnswerInPiecesIsReadWhole(t *testing.T) {
	title := strings.Repeat("t", 3*4096)
	c := listen(t, func(p *peer) {
		p.read()
		for _, part := range []string{`{"version":2,"result":[{"id":7,"title":"`, title, `"}]}` + "\n"} {
			if _, err := p.conn.Write([]byte(part)); err != nil {
				t.Error(err)
			}
		}
	})
	if got, err := c.Windows(t.Context()); err != nil || len(got) != 1 || got[0].Title != title {
		t.Fatalf("%d windows, %v", len(got), err)
	}
}

func TestUpgradeLeavesProtocolVersion1(t *testing.T) {
	params := wmipc.UpgradeParams{Binary: "/new/lys-wm", Notice: true}
	const (
		typed    = `{"request":"upgrade","params":{"binary":"/new/lys-wm","notice":true}}`
		flat     = `{"request":"upgrade","binary":"/new/lys-wm","notice":true}`
		rejected = `{"version":1,"error":"ipc: bad request: json: unknown field \"params\""}`
		upgraded = `{"version":1,"result":{"pid":9,"binary":"/new/lys-wm","clients":1,"windows":2}}`
	)
	done := wmipc.UpgradeResult{PID: 9, Binary: "/new/lys-wm", Clients: 1, Windows: 2}
	for _, c := range []struct {
		name    string
		answers []string
		sent    []string
		want    wmipc.UpgradeResult
		refusal string
	}{
		{"from version 1", []string{rejected, upgraded}, []string{typed, flat}, done, ""},
		{"from version 1, refused", []string{rejected, `{"version":1,"error":"a window is dragged"}`}, []string{typed, flat}, wmipc.UpgradeResult{}, "a window is dragged"},
		{"back to version 1", []string{upgraded}, []string{typed}, done, ""},
		{"refused by our version", []string{`{"version":2,"error":{"code":"refused","message":"no such file"}}`}, []string{typed}, wmipc.UpgradeResult{}, "no such file"},
	} {
		client, requests := answering(t, c.answers...)
		got, err := client.Upgrade(t.Context(), params)
		if got != c.want || (err == nil) != (c.refusal == "") {
			t.Errorf("%s: %+v, %v; want %+v", c.name, got, err, c.want)
		}
		if refusal, ok := errors.AsType[*wmipc.Error](err); c.refusal != "" && (!ok || refusal.Message != c.refusal) {
			t.Errorf("%s: %v, want the refusal %q", c.name, err, c.refusal)
		}
		if sent := requests(); !slices.Equal(sent, c.sent) {
			t.Errorf("%s: sent %q, want %q", c.name, sent, c.sent)
		}
	}
}

func windowsAnswer(n int) string {
	windows := make([]string, n)
	for i := range windows {
		windows[i] = fmt.Sprintf(`{"id":%d,"app_id":"foot","title":"title %d","pid":4242,"workspace":1,"output":"DP-1","rect":{"x":10,"y":20,"width":300,"height":400},"floating":true,"fullscreen":false,"minimized":true,"asleep":false,"urgent":true,"focused":true,"stack":1,"maximized":false,"client_fullscreen":false,"pinned":false,"unresponsive":false,"inhibits_shortcuts":false,"content_type":"none","content_source":"client","icon":{"serial":4,"name":"foot","sizes":[16,32]},"focus_timestamp":12,"group":{"id":3,"layout":"h","index":0}}`, i+1, i)
	}
	return strings.Join(windows, ",")
}

// The most each allows is what the same request took before there was one
// client: 117 objects and 43298 bytes for the windows, 32 and 7136 for the
// active window, 26 and 5928 for a dispatch.
func TestARequestAllocatesNoMoreThanBeforeThereWasOneClient(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for _, r := range []struct {
		name, answer string
		ask          func(context.Context, *Client) error
		most         testbuild.Allocation
	}{
		{"windows", `{"version":2,"result":[` + windowsAnswer(20) + `]}`, func(ctx context.Context, c *Client) error { return discard(c.Windows(ctx)) }, testbuild.Allocation{Mallocs: 117, Bytes: 43298}},
		{"active_window", `{"version":2,"result":` + windowsAnswer(1) + `}`, func(ctx context.Context, c *Client) error { return discard(c.ActiveWindow(ctx)) }, testbuild.Allocation{Mallocs: 32, Bytes: 7136}},
		{"dispatch", acknowledged, func(ctx context.Context, c *Client) error { return c.Dispatch(ctx, "workspace 2") }, testbuild.Allocation{Mallocs: 26, Bytes: 5928}},
	} {
		request, answer := make([]byte, 4096), []byte(r.answer+"\n")
		c := listenRaw(t, func(conn *net.UnixConn) {
			_, _ = conn.Read(request)
			_, _ = conn.Write(answer)
			_, _ = conn.Read(request)
		})
		const asks = 100
		ask := func() {
			if err := r.ask(t.Context(), c); err != nil {
				t.Fatal(err)
			}
		}
		got := testbuild.AllocatedAfter(ask, func() {
			for range asks {
				ask()
			}
		})
		if got.Mallocs/asks > r.most.Mallocs || got.Bytes/asks > r.most.Bytes {
			t.Errorf("%s allocates %d objects of %d bytes, want at most %+v", r.name, got.Mallocs/asks, got.Bytes/asks, r.most)
		}
	}
}

func listenRaw(t *testing.T, serve func(*net.UnixConn)) *Client {
	t.Helper()
	path := filepath.Join(sockdir.Dir(t), "raw.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.AcceptUnix()
			if err != nil {
				return
			}
			serve(conn)
			_ = conn.Close()
		}
	}()
	return New(path)
}
