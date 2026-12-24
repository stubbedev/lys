package ipc

import (
	"errors"
	"image"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestParseRequest(t *testing.T) {
	r, err := parseRequest([]byte(`{"request":"dispatch","params":{"actions":["workspace 3"]}}`))
	if d, ok := r.(dispatchRequest); err != nil || !ok || !slices.Equal(d.actions, []wm.Action{wm.WorkspaceAction{Target: wm.WorkspaceID(3)}}) {
		t.Fatalf("dispatch parsed to %+v, %v", r, err)
	}
	for _, kind := range []wmipc.Kind{wmipc.KindWindows, wmipc.KindSubmap, wmipc.KindLayout, wmipc.KindKeyboardLayouts, wmipc.KindLocks, wmipc.KindReducedMotion, wmipc.KindOverview, wmipc.KindActiveWindow} {
		for _, params := range []string{``, `,"params":{}`} {
			if r, err := parseRequest([]byte(`{"request":"` + string(kind) + `"` + params + "}\n")); err != nil || r.(queryRequest).kind != kind {
				t.Fatalf("%s parsed to %+v, %v", kind, r, err)
			}
		}
	}
	for text, want := range map[string]request{
		`{"request":"icon","params":{"window":7,"size":32}}`:                                           iconRequest{Window: 7, Size: 32},
		`{"request":"binary"}`:                                                                         binaryRequest{},
		`{"request":"dispatch","params":{"window":2,"actions":["togglefloating"]}}`:                    dispatchRequest{actions: []wm.Action{wm.OnWindowAction{Window: 2, Action: wm.FloatAction{}}}},
		`{"request":"watch"}`:                                                                          watchRequest{},
		`{"request":"watch","params":{"snapshot":true}}`:                                               watchRequest{Snapshot: true},
		`{"request":"watch","params":{"kinds":["output"]}}`:                                            watchRequest{Kinds: wmipc.Kinds{wmipc.EventOutput}},
		`{"request":"set_watch_kinds","params":{"stream":"a"}}`:                                        watchKindsRequest{Stream: "a"},
		`{"request":"create_output","params":{"mode":{"width":800,"height":600,"refresh_mhz":30000}}}`: createOutputRequest{spec: OutputSpec{Size: image.Pt(800, 600), RefreshMHz: 30000}},
		`{"request":"remove_output","params":{"name":"VIRT-2"}}`:                                       removeOutputRequest{Name: "VIRT-2"},
		`{"request":"upgrade","params":{"binary":"/run/lys-wm","notice":true}}`:                        upgradeRequest{Binary: "/run/lys-wm", Notice: true},
		`{"request":"output_modes"}`:                                                                   outputModesRequest{},
		`{"request":"set_output","params":{"name":"DP-1","enabled":false}}`:                            setOutputRequest{OutputChange{Name: "DP-1", Enabled: new(false)}},
		`{"request":"set_output","params":{"name":"DP-1","mode":{"width":800,"height":600},"scale":1.5,"transform":"flipped-90"}}`: setOutputRequest{OutputChange{
			Name: "DP-1", Mode: &OutputMode{Size: image.Pt(800, 600)}, Scale: 1.5, Transform: new(render.Flipped90),
		}},
	} {
		if r, err := parseRequest([]byte(text)); err != nil || !reflect.DeepEqual(r, want) {
			t.Fatalf("%s parsed to %+v, %v; want %+v", text, r, err, want)
		}
	}
}

func TestARequestThatDoesNotParseSaysWhy(t *testing.T) {
	const bad, unknown = "bad request: ", "unknown request "
	for text, want := range map[string]string{
		`not json`: "invalid character",
		`{"request":"dispatch","action":"workspace 3"}`:                                                           bad + `unknown field "action"`,
		`{"request":"teleport"}`:                                                                                  unknown + `"teleport" (known: version, outputs,`,
		`{"request":"activewindow"}`:                                                                              unknown + `"activewindow"`,
		`{"request":"windows","params":{"action":"kill"}}`:                                                        bad + `windows: the params: unknown field "action"`,
		`{"request":"keyboard_layouts","params":{"actions":[]}}`:                                                  bad + `keyboard_layouts: the params: unknown field "actions"`,
		`{"request":"binary","params":{"binary":"/run/lys-wm"}}`:                                                  bad + `binary: the params: unknown field "binary"`,
		`{"request":"dispatch"}`:                                                                                  bad + "dispatch: needs at least one action",
		`{"request":"dispatch","params":{"actions":[]}}`:                                                          bad + "dispatch: needs at least one action",
		`{"request":"dispatch","params":{"actions":["fly up"]}}`:                                                  `unknown action "fly"`,
		`{"request":"dispatch","params":{"window":2,"actions":["workspace 3"]}}`:                                  bad + "dispatch: workspace 3 acts on no window",
		`{"request":"icon","params":{"window":7}}`:                                                                bad + "icon: needs a window and a size above 0",
		`{"request":"icon","params":{"window":7,"size":-1}}`:                                                      bad + "icon: needs a window and a size above 0",
		`{"request":"icon","params":{"size":32}}`:                                                                 bad + "icon: needs a window and a size above 0",
		`{"request":"create_output"}`:                                                                             bad + "create_output: needs a mode",
		`{"request":"create_output","params":{"mode":{"width":800,"height":600}}}`:                                bad + "create_output: needs a mode",
		`{"request":"create_output","params":{"mode":{"width":0,"height":600,"refresh_mhz":60000}}}`:              bad + "create_output: needs a mode",
		`{"request":"create_output","params":{"mode":{"width":16385,"height":600,"refresh_mhz":60000}}}`:          "create_output: mode 16385x600@60000mHz is beyond",
		`{"request":"create_output","params":{"mode":{"width":800,"height":600,"refresh_mhz":1000001}}}`:          "create_output: mode 800x600@1000001mHz is beyond",
		`{"request":"create_output","params":{"mode":{"width":800,"height":600,"refresh_mhz":60000},"scale":-1}}`: "scale -1 is negative",
		`{"request":"remove_output"}`:                                                                             bad + "remove_output: needs the name of the output",
		`{"request":"remove_output","params":{"name":"VIRT-1","scale":2}}`:                                        `unknown field "scale"`,
		`{"request":"set_output","params":{"scale":2}}`:                                                           bad + "set_output: needs the name of the output",
		`{"request":"set_output","params":{"name":"DP-1"}}`:                                                       bad + "set_output: needs an enabled, a mode, a scale or a transform",
		`{"request":"set_output","params":{"name":"DP-1","scale":-1}}`:                                            bad + "set_output: scale -1 is negative",
		`{"request":"set_output","params":{"name":"DP-1","mode":{"width":800}}}`:                                  bad + "set_output: needs a mode with a width and a height",
		`{"request":"set_output","params":{"name":"DP-1","mode":{"width":800,"height":600,"refresh_mhz":-1}}}`:    bad + "set_output: needs a mode with a width and a height",
		`{"request":"set_output","params":{"name":"DP-1","transform":"45"}}`:                                      bad + `set_output: transform "45" is not one of normal, 90, 180, 270, flipped, flipped-90`,
		`{"request":"upgrade","params":{"notice":true}}`:                                                          bad + "upgrade: needs a binary",
	} {
		_, err := parseRequest([]byte(text))
		sentinel := wmipc.ErrInvalid
		if strings.HasPrefix(want, unknown) {
			sentinel = wmipc.ErrUnknownRequest
		}
		if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
}

func names(events []wmipc.Event) []string {
	out := make([]string, len(events))
	for i, e := range events {
		line, err := wmipc.AppendEvent(nil, e)
		if err != nil {
			panic(err)
		}
		out[i] = strings.TrimSpace(string(line))
	}
	return out
}

func diff(prev, next WatchState) []wmipc.Event {
	return appendDiff(nil, &prev, &next)
}

func TestDiff(t *testing.T) {
	dp1 := wmipc.Output{Name: "DP-1", Rect: wmipc.Rect{Width: 100, Height: 50}, Scale: 1, Workspace: 1, Focused: true}
	hdmi := wmipc.Output{Name: "HDMI-A-1", Rect: wmipc.Rect{X: 100, Width: 100, Height: 50}, Scale: 1, Workspace: 2}
	a := wmipc.WindowDetails{ID: 1, AppID: "foot", Title: "a", Workspace: 1, Output: "DP-1", Focused: true}
	b := wmipc.WindowDetails{ID: 2, AppID: "foot", Title: "b", Workspace: 2, Output: "HDMI-A-1"}
	prev := WatchState{Outputs: []wmipc.Output{dp1, hdmi}, Windows: []wmipc.WindowDetails{a, b}, KeyboardLayouts: wmipc.KeyboardLayouts{Names: []string{"English (US)", "Danish"}}}
	if got := diff(prev, prev); len(got) != 0 {
		t.Fatalf("an unchanged state gave %v", names(got))
	}
	added := prev
	added.KeyboardLayouts.Names = append(slices.Clone(prev.KeyboardLayouts.Names), "German")
	if got := diff(prev, added); len(got) != 0 {
		t.Fatalf("a layout added beside the active one gave %v", names(got))
	}

	next := prev
	dp1b, hdmib := dp1, hdmi
	dp1b.Focused, dp1b.Scale = false, 2
	hdmib.Focused, hdmib.Workspace = true, 3
	next.Outputs = []wmipc.Output{dp1b, hdmib}
	a2, b2 := a, b
	a2.Focused, a2.Title, a2.Workspace = false, "a!", 3
	b2.Urgent, b2.Maximized = true, true
	b2.AppID, b2.Rect = "footclient", wmipc.Rect{X: 100, Y: 4, Width: 50, Height: 40}
	b2.Icon = &wmipc.Icon{Serial: 4, Name: "foot", Sizes: []int{16, 32}}
	c := wmipc.WindowDetails{ID: 3, AppID: "mpv", Workspace: 3, Output: "HDMI-A-1", Focused: true}
	next.Windows = []wmipc.WindowDetails{b2, a2, c}
	next.Submap = "resize"
	next.KeyboardLayouts = wmipc.KeyboardLayouts{Names: []string{"English (US)", "Danish"}, Active: 1}
	next.Locks = wmipc.Locks{Caps: true}
	next.ReducedMotion = true
	next.Overview = true
	want := []string{
		`{"event":"output","change":"changed","output":{"name":"DP-1","description":"","rect":{"x":0,"y":0,"width":100,"height":50},"scale":2,"mode":{"width":0,"height":0,"refresh_mhz":0},"workspace":1,"focused":false,"powered":false,"capabilities":{"hdr":false,"vrr":false,"max_bitdepth":0,"oled":false}}}`,
		`{"event":"workspace","output":"HDMI-A-1","workspace":3}`,
		`{"event":"focused_output","output":"HDMI-A-1"}`,
		`{"event":"app_id","window":2,"app_id":"footclient"}`,
		`{"event":"rect","window":2,"output":"HDMI-A-1","rect":{"x":100,"y":4,"width":50,"height":40}}`,
		`{"event":"icon","window":2,"icon":{"serial":4,"name":"foot","sizes":[16,32]}}`,
		`{"event":"urgent","window":2,"urgent":true}`,
		`{"event":"mode","window":2,"floating":false,"fullscreen":false,"maximized":true,"client_fullscreen":false}`,
		`{"event":"move","window":1,"workspace":3}`,
		`{"event":"title","window":1,"title":"a!"}`,
		`{"event":"open","window":{"id":3,"app_id":"mpv","title":"","pid":0,"workspace":3,"output":"HDMI-A-1","rect":{"x":0,"y":0,"width":0,"height":0},"floating":false,"fullscreen":false,"minimized":false,"asleep":false,"urgent":false,"focused":true,"maximized":false,"client_fullscreen":false,"pinned":false,"unresponsive":false,"inhibits_shortcuts":false,"content_type":"none","content_source":"client","icon":null,"focus_timestamp":0,"group":null}}`,
		`{"event":"focus","window":3}`,
		`{"event":"submap","submap":"resize"}`,
		`{"event":"layout","layout":{"index":1,"name":"Danish"}}`,
		`{"event":"locks","locks":{"caps":true,"num":false,"scroll":false}}`,
		`{"event":"reduced_motion","reduced_motion":true}`,
		`{"event":"overview","open":true}`,
	}
	if got := names(diff(prev, next)); !slices.Equal(got, want) {
		t.Fatalf("diff\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}

	gone := WatchState{Outputs: []wmipc.Output{dp1}}
	want = []string{
		`{"event":"output","change":"removed","output":{"name":"HDMI-A-1","description":"","rect":{"x":100,"y":0,"width":100,"height":50},"scale":1,"mode":{"width":0,"height":0,"refresh_mhz":0},"workspace":2,"focused":false,"powered":false,"capabilities":{"hdr":false,"vrr":false,"max_bitdepth":0,"oled":false}}}`,
		`{"event":"close","window":1}`,
		`{"event":"close","window":2}`,
		`{"event":"focus","window":null}`,
		`{"event":"layout","layout":{"index":0,"name":""}}`,
	}
	if got := names(diff(prev, gone)); !slices.Equal(got, want) {
		t.Fatalf("diff\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

func TestEveryOutputFieldButWorkspaceAndFocusCountsAsAChange(t *testing.T) {
	base := wmipc.Output{Name: "DP-1", Description: "d", Rect: wmipc.Rect{Width: 10, Height: 10}, Scale: 1, Mode: wmipc.Mode{Width: 10, Height: 10, RefreshMHz: 60000}, Workspace: 1, Focused: true, Powered: true}
	changed := func(f func(*wmipc.Output)) bool {
		o := base
		f(&o)
		return !sameOutput(base, o)
	}
	for name, f := range map[string]func(*wmipc.Output){
		"description": func(o *wmipc.Output) { o.Description = "e" },
		"rect":        func(o *wmipc.Output) { o.Rect.X = 5 },
		"scale":       func(o *wmipc.Output) { o.Scale = 2 },
		"mode":        func(o *wmipc.Output) { o.Mode.RefreshMHz = 144000 },
		"powered":     func(o *wmipc.Output) { o.Powered = false },
	} {
		if !changed(f) {
			t.Errorf("a different %s was not a change", name)
		}
	}
	if changed(func(o *wmipc.Output) { o.Workspace, o.Focused = 2, false }) {
		t.Error("the workspace and focus, which have their own events, counted as an output change")
	}
}

func TestAWindowsStackChangeIsAnEvent(t *testing.T) {
	top, below := 0, 1
	a := wmipc.WindowDetails{ID: 1, Stack: &top}
	b := wmipc.WindowDetails{ID: 2, Stack: &below}
	c := wmipc.WindowDetails{ID: 3, Stack: &below}
	prev := WatchState{Windows: []wmipc.WindowDetails{a, b, c}}
	b2, c2 := b, c
	b2.Stack = &top
	c2.Stack = nil
	a2 := a
	same := 0
	a2.Stack = &same
	next := WatchState{Windows: []wmipc.WindowDetails{a2, b2, c2}}
	want := []string{`{"event":"stack","window":2,"stack":0}`, `{"event":"stack","window":3,"stack":null}`}
	if got := names(diff(prev, next)); !slices.Equal(got, want) {
		t.Fatalf("diff\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

func TestAWindowChangingOutputAloneSendsItsRect(t *testing.T) {
	w := wmipc.WindowDetails{ID: 4, AppID: "foot", Output: "DP-1", Rect: wmipc.Rect{X: 10, Y: 10, Width: 20, Height: 20}}
	moved := w
	moved.Output = "HDMI-A-1"
	want := []string{`{"event":"rect","window":4,"output":"HDMI-A-1","rect":{"x":10,"y":10,"width":20,"height":20}}`}
	if got := names(diff(WatchState{Windows: []wmipc.WindowDetails{w}}, WatchState{Windows: []wmipc.WindowDetails{moved}})); !slices.Equal(got, want) {
		t.Fatalf("diff\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	focused := w
	focused.Focused = true
	for _, e := range diff(WatchState{Windows: []wmipc.WindowDetails{w}}, WatchState{Windows: []wmipc.WindowDetails{focused}}) {
		if wmipc.KindOf(e) == wmipc.EventRect || wmipc.KindOf(e) == wmipc.EventAppID {
			t.Errorf("a focus change sent %s", wmipc.KindOf(e))
		}
	}
}

func TestARectangleSurvivesTheWireRect(t *testing.T) {
	for _, r := range []image.Rectangle{image.Rect(0, 0, 1920, 1080), image.Rect(-640, 120, 0, 600), {}} {
		if got := RectangleOf(RectOf(r)); got != r {
			t.Errorf("%v came back as %v", r, got)
		}
	}
	if got := RectangleOf(wmipc.Rect{X: 10, Y: 20, Width: 30, Height: 40}); got != image.Rect(10, 20, 40, 60) {
		t.Errorf("the wire rect at (10,20) of 30x40 is %v", got)
	}
}
