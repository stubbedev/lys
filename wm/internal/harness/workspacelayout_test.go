package harness

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

func setWorkspaceLayout(h *Harness, l wmipc.WorkspaceLayout) error {
	h.t.Helper()
	_, err := ipc.Do(h.IPCSocket(), ipc.Request{Request: wmipc.KindSetWorkspaceLayout, WorkspaceLayout: &l})
	return err
}

func windowIDs(h *Harness) map[string]uint64 {
	h.t.Helper()
	out := map[string]uint64{}
	for _, w := range query[[]ipc.Window](h, wmipc.KindWindows) {
		out[w.Title] = uint64(w.ID)
	}
	return out
}

func TestAWorkspaceLayoutReadsBackAndRebuildsAcrossOutputs(t *testing.T) {
	t.Parallel()
	h := Start(t, small, small)
	c := testclient.Connect(t, h.Socket())
	for _, name := range []string{"a", "b", "c"} {
		c.Window(name, quadrants).AwaitMapped(name + " to map")
	}
	ids := windowIDs(h)
	read := query[[]wmipc.WorkspaceLayout](h, wmipc.KindWorkspaceLayouts)
	if len(read) != 1 || read[0].Workspace != 1 || read[0].Output != "HEADLESS-1" || !slices.Equal(read[0].Windows(), []uint64{ids["a"], ids["b"], ids["c"]}) {
		t.Fatalf("workspacelayouts read %+v", read)
	}

	floating := wmipc.Rect{X: 170, Y: 10, Width: 60, Height: 40}
	set := wmipc.WorkspaceLayout{
		Workspace: 4, Output: "HEADLESS-2",
		Tiled: &wmipc.TreeGroup{Layout: "v", Children: []wmipc.TreeChild{
			{Ratio: 1, Window: ids["c"]},
			{Ratio: 1, Group: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{{Ratio: 1, Window: ids["a"]}}}},
		}},
		Floating: []wmipc.FloatingWindow{{Window: ids["b"], Rect: floating}},
	}
	if err := setWorkspaceLayout(h, set); err != nil {
		t.Fatal(err)
	}
	h.Eventually("the layout built on workspace 4 of the second output", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		byTitle := map[string]ipc.Window{}
		for _, w := range comp.Snapshot().Windows {
			byTitle[w.Title] = w
		}
		a, b, cw := byTitle["a"], byTitle["b"], byTitle["c"]
		return !comp.Holding() && a.Workspace == 4 && cw.Workspace == 4 && b.Workspace == 4 &&
			a.Output == "HEADLESS-2" && b.Floating && b.Rect == floating && !a.Floating &&
			cw.Rect.Y < a.Rect.Y && cw.Rect.X >= 160
	})
	got := query[[]wmipc.WorkspaceLayout](h, wmipc.KindWorkspaceLayouts)
	if len(got) != 1 || got[0].Workspace != 4 || got[0].Output != "HEADLESS-2" || !slices.Equal(got[0].Windows(), []uint64{ids["c"], ids["a"], ids["b"]}) {
		t.Fatalf("after the set, workspacelayouts read %+v", got)
	}
	if line, err := json.Marshal(got[0].Tiled); err != nil || !strings.Contains(string(line), `"layout":"v"`) {
		t.Fatalf("the tree reads back as %s, %v", line, err)
	}
}

func TestAStaleOrImpossibleWorkspaceLayoutIsRefusedWithItsReason(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	c.Window("a", quadrants).AwaitMapped("a to map")
	id := windowIDs(h)["a"]
	for l, want := range map[*wmipc.WorkspaceLayout]error{
		{Workspace: 1, Output: "HEADLESS-1", Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{{Ratio: 1, Window: id + 100}}}}:         wmipc.ErrLayoutStale,
		{Workspace: 1, Output: "HEADLESS-9", Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{{Ratio: 1, Window: id}}}}:               wmipc.ErrLayoutStale,
		{Workspace: 1, Output: "HEADLESS-1", Tiled: &wmipc.TreeGroup{Layout: "h", Children: []wmipc.TreeChild{{Ratio: 0, Window: id}}}}:               wmipc.ErrLayoutImpossible,
		{Workspace: 1, Output: "HEADLESS-1", Floating: []wmipc.FloatingWindow{{Window: id, Rect: wmipc.Rect{X: 900, Y: 900, Width: 10, Height: 10}}}}: wmipc.ErrLayoutImpossible,
	} {
		err := setWorkspaceLayout(h, *l)
		if err == nil || !strings.Contains(err.Error(), want.Error()) {
			t.Errorf("%+v: %v, want %q", *l, err, want)
		}
	}
	if w := query[ipc.Window](h, wmipc.KindActiveWindow); w.Workspace != 1 || w.Floating {
		t.Fatalf("refused layouts moved the window: %+v", w)
	}
}
