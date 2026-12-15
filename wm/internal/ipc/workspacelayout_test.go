package ipc

import (
	"encoding/json"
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
	resp := r.raw(`{"request":"workspacelayouts"}` + "\n")
	var got []wmipc.WorkspaceLayout
	if err := json.Unmarshal(resp.Result, &got); resp.Error != "" || err != nil {
		t.Fatalf("workspacelayouts: %+v, %v", resp, err)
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
		t.Fatalf("workspacelayouts answered %+v, want %+v", got, want)
	}
}

func TestNoWorkspaceLayoutIsAnEmptyList(t *testing.T) {
	r := start(t)
	if resp := r.raw(`{"request":"workspacelayouts"}` + "\n"); resp.Error != "" || string(resp.Result) != "[]" {
		t.Fatalf("workspacelayouts with none: %+v", resp)
	}
}

func TestSetWorkspaceLayoutParsesIntoTheAction(t *testing.T) {
	r, err := parseRequest([]byte(`{"request":"setworkspacelayout","workspace_layout":{"workspace":3,"output":"DP-2","tiled":{"layout":"scroll","children":[{"ratio":0.5,"fixed":300,"window":7},{"ratio":0.5,"group":{"layout":"v","children":[{"ratio":1,"window":8}]}}]},"floating":[{"window":9,"rect":{"x":1,"y":2,"width":3,"height":4}}]}}`))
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

func TestAMalformedWorkspaceLayoutIsABadRequest(t *testing.T) {
	for text, want := range map[string]string{
		`{"request":"setworkspacelayout"}`:                                         "only setworkspacelayout takes a workspace_layout",
		`{"request":"windows","workspace_layout":{"workspace":1,"output":"DP-1"}}`: "only setworkspacelayout takes a workspace_layout",
		`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","tiled":{"layout":"diagonal","children":[]}}}`:                                                     `unknown group layout "diagonal"`,
		`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1}]}}}`:                                                 "child 0 of a h group is not exactly one of a window and a group",
		`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1,"window":2,"group":{"layout":"v","children":[]}}]}}}`: "not exactly one",
		`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","tiled":{"layout":"h","children":[{"ratio":1,"group":{"layout":"x","children":[]}}]}}}`:            `unknown group layout "x"`,
		`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","stacked":[]}}`:                                                                                    `unknown field "stacked"`,
	} {
		_, err := parseRequest([]byte(text))
		if !errors.Is(err, ErrBadRequest) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
	_, err := parseRequest([]byte(`{"request":"setworkspacelayout","workspace_layout":{"workspace":1,"output":"DP-1","tiled":{"layout":"diagonal","children":[]}}}`))
	if !errors.Is(err, wmipc.ErrLayoutImpossible) {
		t.Errorf("an unknown layout: %v, want ErrLayoutImpossible", err)
	}
}
