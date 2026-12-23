package wm

import (
	"errors"
	"image"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"
)

func leaf(id WindowID, ratio float64) Child { return Child{Node: Window{ID: id}, Ratio: ratio} }

func group(l Layout, ratio float64, children ...Child) Child {
	return Child{Node: &Group{Layout: l, Children: children}, Ratio: ratio}
}

func shape(l Layout, children ...Child) *Group { return &Group{Layout: l, Children: children} }

func mapped(t *testing.T, s State, ids ...WindowID) State {
	t.Helper()
	for _, id := range ids {
		s = ok(t)(s.MapWindow(id, Autotile{}))
	}
	return s
}

func TestASetLayoutRebuildsTheTreeAndFloatsWhereTold(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2, 3, 4)
	rect := image.Rect(100, 100, 600, 500)
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{
		Workspace: 1, Output: "DP-1",
		Tiled:    shape(SplitH, leaf(3, 2), group(SplitV, 1, leaf(1, 1), leaf(2, 3))),
		Floating: []Floating{{ID: 4, Rect: rect}},
	}))
	if got := treeOf(t, s, 1); got != "h[3 *v[*1 2]]" && got != "h[*3 v[*1 2]]" {
		t.Fatalf("the tree is %s", got)
	}
	w, _ := s.Workspace(1)
	checkInvariants(t, w.Tree, []WindowID{1, 2, 3})
	if r := ratios(w.Tree.root); !slices.Equal(r, []float64{4.0 / 3, 2.0 / 3}) {
		t.Fatalf("the root's ratios are %v, want 2:1 summing to 2", r)
	}
	if r := ratios(w.Tree.root.Children[1].Node.(*Group)); !slices.Equal(r, []float64{0.5, 1.5}) {
		t.Fatalf("the nested ratios are %v, want 1:3 summing to 2", r)
	}
	if got, floats := s.FloatingRect(4); !floats || got != rect {
		t.Fatalf("window 4 floats %v at %v, want %v", floats, got, rect)
	}
	layouts := s.WorkspaceLayouts()
	if len(layouts) != 1 || layouts[0].Workspace != 1 || describe(layouts[0].Tiled) != describe(w.Tree.root) || !slices.Equal(layouts[0].Floating, []Floating{{ID: 4, Rect: rect}}) {
		t.Fatalf("the layouts read back %+v", layouts)
	}
}

func scrollingOutput(t *testing.T) State {
	t.Helper()
	return ok(t)(State{}.WithLayoutDefault(ScrollLayout).AddOutput("DP-1", left, left))
}

func TestASetLayoutKeepsTheFocusedWindowFocused(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2, 3)
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: shape(SplitV, leaf(3, 1), leaf(2, 1), leaf(1, 1))}))
	if got := treeOf(t, s, 1); got != "v[*3 2 1]" {
		t.Fatalf("the tree is %s, want 3 focused as before", got)
	}
}

func TestASetLayoutMovesWindowsAcrossWorkspacesAndOutputs(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2)
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 5, Output: "DP-2", Tiled: shape(SplitH, leaf(2, 1))}))
	if got := treeOf(t, s, 5); got != "h[*2]" {
		t.Fatalf("workspace 5 is %s", got)
	}
	if w, _ := s.Workspace(5); w.Output != "DP-2" {
		t.Fatalf("workspace 5 is on %s, want DP-2", w.Output)
	}
	if got := treeOf(t, s, 1); got != "h[*1]" {
		t.Fatalf("workspace 1 kept %s", got)
	}
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 5, Output: "DP-1", Tiled: shape(SplitH, leaf(2, 1), leaf(1, 1))}))
	if _, open := s.Workspace(1); open && treeOf(t, s, 1) != "empty" {
		t.Fatalf("workspace 1 still holds %s", treeOf(t, s, 1))
	}
	if w, _ := s.Workspace(5); w.Output != "DP-1" {
		t.Fatalf("workspace 5 is on %s, want it moved to DP-1", w.Output)
	}
	if id, _ := s.ActiveOn("DP-2"); id == 5 {
		t.Fatal("DP-2 still shows workspace 5, which moved away")
	}
}

func TestASetLayoutKeepsTheWorkspacesOtherTiledWindowsAfterTheShape(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2, 3)
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: shape(SplitV, leaf(2, 1))}))
	w, _ := s.Workspace(1)
	if got := appendWindows(nil, w.Tree.root); !slices.Equal(got, []WindowID{2, 1, 3}) || w.Tree.root.Layout != SplitV {
		t.Fatalf("the tree is %s", w.Tree)
	}
	checkInvariants(t, w.Tree, []WindowID{1, 2, 3})
}

func TestASetLayoutOfAScrollingWorkspaceTakesColumns(t *testing.T) {
	s := mapped(t, scrollingOutput(t), 1, 2, 3)
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: &Group{Layout: Scrolled, Children: []Child{
		{Node: Window{ID: 3}, Ratio: 0.25, Fixed: 400}, group(Tabbed, 0.75, leaf(1, 1), leaf(2, 1)),
	}}}))
	w, _ := s.Workspace(1)
	if got := describe(w.Tree.root); got != "scroll[3 *tab[*1 2]]" && got != "scroll[*3 tab[*1 2]]" {
		t.Fatalf("the strip is %s", got)
	}
	if c := w.Tree.root.Children[0]; c.Ratio != 0.25 || c.Fixed != 400 {
		t.Fatalf("the first column is %+v, want its share and width kept", c)
	}
}

func TestAnImpossibleLayoutIsRefusedAndChangesNothing(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2)
	for name, l := range map[string]WorkspaceLayout{
		"workspace 0":       {Workspace: 0, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 1))},
		"no window":         {Workspace: 1, Output: "DP-1"},
		"an empty group":    {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 1), group(SplitV, 1))},
		"a zero ratio":      {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 0))},
		"a window twice":    {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 1)), Floating: []Floating{{ID: 1, Rect: image.Rect(0, 0, 10, 10)}}},
		"a strip on a tree": {Workspace: 1, Output: "DP-1", Tiled: shape(Scrolled, leaf(1, 1))},
		"a nested strip":    {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, group(Scrolled, 1, leaf(1, 1)))},
		"a fixed tile":      {Workspace: 1, Output: "DP-1", Tiled: &Group{Layout: SplitH, Children: []Child{{Node: Window{ID: 1}, Ratio: 1, Fixed: 10}}}},
		"an unknown layout": {Workspace: 1, Output: "DP-1", Tiled: shape(Layout(9), leaf(1, 1))},
		"a nil group":       {Workspace: 1, Output: "DP-1", Tiled: &Group{Layout: SplitH, Children: []Child{{Node: (*Group)(nil), Ratio: 1}}}},
		"an empty rect":     {Workspace: 1, Output: "DP-1", Floating: []Floating{{ID: 1, Rect: image.Rect(5, 5, 5, 50)}}},
		"a rect off output": {Workspace: 1, Output: "DP-1", Floating: []Floating{{ID: 1, Rect: image.Rect(2000, 0, 2100, 100)}}},
		"the reserved id":   {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(0, 1))},
	} {
		if _, err := s.SetWorkspaceLayout(l); !errors.Is(err, wmipc.ErrLayoutImpossible) {
			t.Errorf("%s: err = %v, want ErrLayoutImpossible", name, err)
		}
	}
	scrolling := mapped(t, scrollingOutput(t), 1)
	for name, l := range map[string]WorkspaceLayout{
		"a tree on a strip":     {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 1))},
		"a split column":        {Workspace: 1, Output: "DP-1", Tiled: shape(Scrolled, group(SplitH, 1, leaf(1, 1)))},
		"a column with a group": {Workspace: 1, Output: "DP-1", Tiled: shape(Scrolled, group(SplitV, 1, group(Tabbed, 1, leaf(1, 1))))},
	} {
		if _, err := scrolling.SetWorkspaceLayout(l); !errors.Is(err, wmipc.ErrLayoutImpossible) {
			t.Errorf("%s: err = %v, want ErrLayoutImpossible", name, err)
		}
	}
	if got := treeOf(t, s, 1); got != "h[1 *2]" {
		t.Fatalf("refused layouts changed the tree to %s", got)
	}
}

func TestAStaleLayoutIsRefused(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1)
	for name, l := range map[string]WorkspaceLayout{
		"a closed window": {Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(1, 1), leaf(7, 1))},
		"a gone output":   {Workspace: 1, Output: "HDMI-A-1", Tiled: shape(SplitH, leaf(1, 1))},
	} {
		_, err := s.SetWorkspaceLayout(l)
		if !errors.Is(err, wmipc.ErrLayoutStale) || errors.Is(err, wmipc.ErrLayoutImpossible) {
			t.Errorf("%s: err = %v, want ErrLayoutStale", name, err)
		}
	}
	if _, err := s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(7, 1))}); !errors.Is(err, ErrUnknownWindow) {
		t.Errorf("a closed window: err = %v, want it to wrap ErrUnknownWindow", err)
	}
}

func TestASetLayoutUnpinsAWindowItTiles(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2)
	s = run(t, s, "pin on")
	if !s.Pinned(2) {
		t.Fatal("pin on left window 2 unpinned")
	}
	s = ok(t)(s.SetWorkspaceLayout(WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: shape(SplitH, leaf(2, 1), leaf(1, 1))}))
	if s.Pinned(2) || s.Floats(2) {
		t.Fatal("window 2 stays pinned or floating after a layout tiles it")
	}
}

func TestTheSetLayoutActionAppliesThroughDispatch(t *testing.T) {
	s := mapped(t, twoOutputs(t), 1, 2)
	a := SetWorkspaceLayoutAction{Layout: WorkspaceLayout{Workspace: 1, Output: "DP-1", Tiled: shape(SplitV, leaf(2, 1), leaf(1, 1))}}
	next, effects, err := Dispatch(s, a, Settings{})
	if err != nil || len(effects) != 0 {
		t.Fatalf("dispatch: %v, effects %v", err, effects)
	}
	if got := treeOf(t, next, 1); got != "v[2 *1]" && got != "v[*2 1]" {
		t.Fatalf("the tree is %s", got)
	}
	if a.String() != "set_workspace_layout 1" {
		t.Fatalf("the action reads %q", a.String())
	}
}
