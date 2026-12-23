package ipc

import (
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestTheWorkspaceLayoutsQueryAnswersEachTreeAndItsFloatingWindows(t *testing.T) {
	r := start(t)
	r.do(func(f *fake) {
		f.layouts = []wm.WorkspaceLayout{{
			Workspace: 2, Output: "DP-1",
			Tiled: &wm.Group{Layout: wm.SplitH, Children: []wm.Child{
				{Node: wm.Window{ID: 4}, Ratio: 1.5},
				{Node: &wm.Group{Layout: wm.Tabbed, Children: []wm.Child{{Node: wm.Window{ID: 5}, Ratio: 1}}}, Ratio: 0.5},
			}},
			Floating: []wm.Floating{{ID: 6, Rect: image.Rect(10, 20, 110, 220)}},
		}}
	})
	got, err := r.client().WorkspaceLayouts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []wmipc.WorkspaceLayout{{
		Workspace: 2, Output: "DP-1",
		Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{
			{Ratio: 1.5, Window: 4},
			{Ratio: 0.5, Group: &wmipc.TreeGroup{Layout: "tab", Children: []wmipc.TreeChild{{Ratio: 1, Window: 5}}}},
		}},
		Floating: []wmipc.FloatingWindow{{Window: 6, Rect: wmipc.Rect{X: 10, Y: 20, Width: 100, Height: 200}}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("workspace_layouts answered %+v, want %+v", got, want)
	}
}

func TestNoWorkspaceLayoutIsAnEmptyList(t *testing.T) {
	r := start(t)
	r.answers(wmipc.KindWorkspaceLayouts, "[]")
}

func TestSetWorkspaceLayoutParsesIntoTheAction(t *testing.T) {
	r, err := parseRequest([]byte(`{"request":"set_workspace_layout","params":{"workspace":3,"output":"DP-2","tiled":{"layout":"scroll","children":[{"ratio":0.5,"fixed":300,"window":7},{"ratio":0.5,"group":{"layout":"v","children":[{"ratio":1,"window":8}]}}]},"floating":[{"window":9,"rect":{"x":1,"y":2,"width":3,"height":4}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	d, ok := r.(dispatchRequest)
	if !ok || len(d.actions) != 1 {
		t.Fatalf("parsed to %+v", r)
	}
	want := wm.SetWorkspaceLayoutAction{Layout: wm.WorkspaceLayout{
		Workspace: 3, Output: "DP-2",
		Tiled: &wm.Group{Layout: wm.Scrolled, Children: []wm.Child{
			{Node: wm.Window{ID: 7}, Ratio: 0.5, Fixed: 300},
			{Node: &wm.Group{Layout: wm.SplitV, Children: []wm.Child{{Node: wm.Window{ID: 8}, Ratio: 1}}}, Ratio: 0.5},
		}},
		Floating: []wm.Floating{{ID: 9, Rect: image.Rect(1, 2, 4, 6)}},
	}}
	if !reflect.DeepEqual(d.actions[0], want) {
		t.Fatalf("parsed to %+v, want %+v", d.actions[0], want)
	}
}

func TestAWorkspaceLayoutThatCannotBeBuiltSaysWhy(t *testing.T) {
	for params, want := range map[string]struct {
		code error
		says string
	}{
		``:   {wmipc.ErrInvalid, "needs a workspace"},
		`{}`: {wmipc.ErrInvalid, "needs a workspace"},
		`{"workspace":1,"output":"DP-1","stacked":[]}`:                                                                                    {wmipc.ErrInvalid, `unknown field "stacked"`},
		`{"workspace":1,"output":"DP-1","tiled":{"layout":"diagonal","children":[]}}`:                                                     {wmipc.ErrLayoutImpossible, `unknown group layout "diagonal"`},
		`{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1}]}}`:                                                 {wmipc.ErrLayoutImpossible, "child 0 of a h group is not exactly one of a window and a group"},
		`{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1,"window":2,"group":{"layout":"v","children":[]}}]}}`: {wmipc.ErrLayoutImpossible, "not exactly one"},
		`{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1,"group":{"layout":"x","children":[]}}]}}`:            {wmipc.ErrLayoutImpossible, `unknown group layout "x"`},
	} {
		line := `{"request":"set_workspace_layout"}`
		if params != "" {
			line = `{"request":"set_workspace_layout","params":` + params + `}`
		}
		if _, err := parseRequest([]byte(line)); !errors.Is(err, want.code) || !strings.Contains(err.Error(), want.says) {
			t.Errorf("%s: %v, want %v: %s", line, err, want.code, want.says)
		}
	}
}
