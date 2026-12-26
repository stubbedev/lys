package settings

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/service/workspaces/workspacestest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmstate/wmstatetest"
	"github.com/stubbedev/lys/ui/widget"
)

func workspaceKeysShown(t *testing.T, on compositor.Kind) []string {
	t.Helper()
	var keys []string
	for _, s := range workspacesPage(on).sections {
		for _, r := range s.rows {
			keys = append(keys, strings.TrimPrefix(r.path, workspacesModule+"."))
		}
	}
	return keys
}

func TestTheWorkspacesPageShowsOnlyWhatTheRunningCompositorReads(t *testing.T) {
	for _, tc := range []struct {
		on         compositor.Kind
		shown, not []string
	}{
		{compositor.Niri, []string{"label-strategy", "hide-trailing-empty", "monitor-specific", "display-mode"}, []string{"show-special", "min-tag-count", "numbering"}},
		{compositor.Hyprland, []string{"show-special", "numbering", "active-on-other-monitor-color", "monitor-specific"}, []string{"label-strategy", "hide-empty"}},
		{compositor.Mango, []string{"hide-empty", "min-tag-count", "display-mode"}, []string{"monitor-specific", "workspace-ignore", "show-special"}},
		{compositor.LysWM, []string{"monitor-specific", "workspace-ignore"}, []string{"label-strategy", "hide-trailing-empty", "min-tag-count"}},
	} {
		keys := workspaceKeysShown(t, tc.on)
		for _, k := range tc.shown {
			if !slices.Contains(keys, k) {
				t.Errorf("%s: %s is not shown", tc.on, k)
			}
		}
		for _, k := range tc.not {
			if slices.Contains(keys, k) {
				t.Errorf("%s: %s is shown though the compositor does not read it", tc.on, k)
			}
		}
	}
}

func TestWithoutACompositorTheWorkspacesPageShowsEveryKey(t *testing.T) {
	keys := workspaceKeysShown(t, compositor.Unknown)
	for _, k := range []string{"label-strategy", "show-special", "min-tag-count", "hide-empty", "monitor-specific"} {
		if !slices.Contains(keys, k) {
			t.Errorf("%s is not shown without a compositor", k)
		}
	}
}

// sessionOn is the compositor the host whose environment sets only the
// variable env (none for "") finds the session under.
func sessionOn(env string) compositor.Kind {
	h := host{
		env:      func(name string) string { return map[string]string{env: "/run/test-socket"}[name] },
		lookPath: func(string) (string, error) { return "", exec.ErrNotFound },
	}
	return h.installedParts().session
}

func TestTheWorkspacesPageNamesTheCompositorItFollows(t *testing.T) {
	k := testKit(t, "")
	if got := strings.Join(treetest.Labels(workspacesCompositorNote(k, sessionOn(compositor.SwaySocketEnv))), " "); !strings.Contains(got, "sway") {
		t.Errorf("under sway the note reads %q", got)
	}
	if got := strings.Join(treetest.Labels(workspacesCompositorNote(k, sessionOn(""))), " "); strings.Contains(got, "sway") || got == "" {
		t.Errorf("without a compositor the note reads %q", got)
	}
}

func workspaceDivider(t *testing.T, k *kit) *choiceControl {
	t.Helper()
	c, ok := partAt[*choiceControl](fieldControl(k, k.store, pageRow(t, "workspaces", workspacesModule+".divider")).widget())
	if !ok {
		t.Fatal("the workspace divider is not picked from a list")
	}
	return c
}

func TestTheWorkspaceDividerIsPickedFromCommonSeparators(t *testing.T) {
	k := testKit(t, "")
	c := workspaceDivider(t, k)
	if len(c.pick.Items()) != 6 || shownValues(c)[c.pick.Selected()] != " " {
		t.Fatalf("offers %q with %q selected", c.pick.Items(), shownValues(c)[c.pick.Selected()])
	}
	pickChoice(c.pick, slices.Index(shownValues(c), " · "))
	if v := k.store.value(workspacesModule + ".divider"); v != " · " {
		t.Fatalf("stored %q", v)
	}
	pickChoice(c.pick, slices.Index(shownValues(c), ""))
	if v := k.store.value(workspacesModule + ".divider"); v != "" {
		t.Fatalf("none stored %q", v)
	}
}

func TestAHandEditedWorkspaceDividerIsKeptUntilAnotherIsPicked(t *testing.T) {
	k := testKit(t, "modules:\n  workspaces:\n    divider: \" » \"\n")
	c := workspaceDivider(t, k)
	if len(c.pick.Items()) != 7 || shownValues(c)[c.pick.Selected()] != " » " {
		t.Fatalf("offers %q with %q selected", c.pick.Items(), shownValues(c)[c.pick.Selected()])
	}
	if v := k.store.value(workspacesModule + ".divider"); v != " » " {
		t.Fatalf("a hand-edited divider was rewritten to %q", v)
	}
	pickChoice(c.pick, slices.Index(shownValues(c), " | "))
	c.refresh()
	if len(c.pick.Items()) != 6 || k.store.value(workspacesModule+".divider") != " | " {
		t.Fatalf("after picking | it offers %q, stored %q", c.pick.Items(), k.store.value(workspacesModule+".divider"))
	}
}

const workspaceIgnorePath = workspacesModule + ".workspace-ignore"

func workspaceIgnoreChips(t *testing.T, k *kit, on compositor.Kind) *nameChips {
	t.Helper()
	return mustPartAt[*nameChips](fieldControl(k, k.store, field(workspaceIgnorePath, workspaceIgnoreRow(on))).widget())
}

func TestUnderLysWMEachWorkspaceItKeepsIsAChipThatHidesIt(t *testing.T) {
	k, _, _, _ := wmKit(t, "")
	k.lysWM = wmstatetest.Results{"workspaces": `[{"id":2,"output":"DP-1"},{"id":1,"output":"DP-1"},{"id":5,"output":"HDMI-A-1"}]`}
	if err := k.store.set(workspaceIgnorePath, []any{"scratch*"}); err != nil {
		t.Fatal(err)
	}
	c := workspaceIgnoreChips(t, k, compositor.LysWM)
	if want := []string{"1", "2", "5", "scratch*"}; !slices.Equal(c.labels, want) || c.unread.root.Visible() {
		t.Fatalf("chips %q (unread %v), want %q", c.labels, c.unread.root.Visible(), want)
	}
	if !slices.Equal(c.chips.Checked(), []int{3}) {
		t.Fatal("the chips do not show what is hidden")
	}
	pressChip(c.chips, 1)
	if got := k.store.value(workspaceIgnorePath); !reflect.DeepEqual(got, []any{"scratch*", "2"}) {
		t.Fatalf("hiding workspace 2 stored %v", got)
	}
}

func TestWithoutARunningLysWMTheWorkspaceChipsSayWhy(t *testing.T) {
	k, _, _, _ := wmKit(t, "")
	c := workspaceIgnoreChips(t, k, compositor.LysWM)
	wantClosedFailure(t, "the workspace chips without lys-wm", c.unread.stateParts, c.unread.Text(), locale.T().Get("settings-names-unread"), wmclient.ErrNotRunning.Error())
	if len(c.labels) != 0 {
		t.Fatalf("chips %q", c.labels)
	}
}

func TestUnderHyprlandNiriAndSwayEachWorkspaceIsAChipThatHidesIt(t *testing.T) {
	for _, tc := range []struct {
		on     compositor.Kind
		fake   func(testing.TB, string)
		reply  string
		labels []string
		hidden string
	}{
		{compositor.Hyprland, workspacestest.Hyprland, `[{"id":2,"name":"2"},{"id":-1337,"name":"web"},{"id":1,"name":"1"}]`, []string{"-1337", "1", "2", "scratch*"}, "-1337"},
		{compositor.Niri, workspacestest.Niri, `[{"id":7,"idx":2,"name":null},{"id":3,"idx":1,"name":"chat"}]`, []string{"2", "chat", "scratch*"}, "chat"},
		{compositor.Sway, workspacestest.Sway, `[{"id":5,"num":10,"name":"10"},{"id":4,"num":-1,"name":"web"},{"id":3,"num":1,"name":"1"}]`, []string{"1", "10", "web", "scratch*"}, "10"},
	} {
		t.Run(tc.on.String(), func(t *testing.T) {
			tc.fake(t, tc.reply)
			k := testKit(t, "")
			if err := k.store.set(workspaceIgnorePath, []any{"scratch*"}); err != nil {
				t.Fatal(err)
			}
			c := workspaceIgnoreChips(t, k, tc.on)
			if !slices.Equal(c.labels, tc.labels) || c.unread.root.Visible() {
				t.Fatalf("chips %q (unread %v %q), want %q", c.labels, c.unread.root.Visible(), c.unread.Text(), tc.labels)
			}
			at := slices.Index(c.labels, tc.hidden)
			if !slices.Equal(c.chips.Checked(), []int{len(c.labels) - 1}) {
				t.Fatal("the chips do not show what is hidden")
			}
			pressChip(c.chips, at)
			if got := k.store.value(workspaceIgnorePath); !reflect.DeepEqual(got, []any{"scratch*", tc.hidden}) {
				t.Fatalf("hiding %s stored %v", tc.hidden, got)
			}
		})
	}
}

func TestWithoutTheCompositorsSocketTheWorkspaceChipsSayWhy(t *testing.T) {
	t.Setenv(compositor.SwaySocketEnv, filepath.Join(t.TempDir(), "gone.sock"))
	k := testKit(t, "")
	c := workspaceIgnoreChips(t, k, compositor.Sway)
	wantClosedFailure(t, "the workspace chips without sway's socket", c.unread.stateParts, c.unread.Text(), locale.T().Get("settings-names-unread"), "sway")
	if len(c.labels) != 0 {
		t.Fatalf("chips %q", c.labels)
	}
}

func TestATypedWorkspacePatternIsHiddenOnce(t *testing.T) {
	k := testKit(t, "")
	c := workspaceIgnoreChips(t, k, compositor.Unknown)
	tr := locale.T()
	if len(c.labels) != 0 || c.unread.root.Visible() {
		t.Fatalf("without a compositor the chips offer %q, unread %v", c.labels, c.unread.root.Visible())
	}
	c.entry.SetText("  ")
	c.add()
	if got := k.store.value(workspaceIgnorePath); c.problem.Text() != tr.Get("settings-workspace-ignore-empty") || !reflect.DeepEqual(got, []any{}) {
		t.Fatalf("an empty pattern shows %q, stored %v", c.problem.Text(), got)
	}
	c.entry.SetText(" 1? ")
	c.add()
	if got := k.store.value(workspaceIgnorePath); !reflect.DeepEqual(got, []any{"1?"}) || c.problem.Visible() || !slices.Equal(c.labels, []string{"1?"}) {
		t.Fatalf("stored %v, problem %v, chips %q", got, c.problem.Visible(), c.labels)
	}
	c.entry.SetText("1?")
	c.add()
	if c.problem.Text() != tr.Get("settings-workspace-ignore-listed") {
		t.Fatalf("a repeat shows %q", c.problem.Text())
	}
}

const windowPreviewsPath = workspacesModule + ".window-previews"

func TestEveryCompositorShowsTheWorkspaceWindowPreviewsRow(t *testing.T) {
	for _, on := range []compositor.Kind{compositor.LysWM, compositor.Hyprland, compositor.Niri, compositor.Mango, compositor.Sway, compositor.Unknown} {
		if !slices.Contains(workspaceKeysShown(t, on), "window-previews") {
			t.Errorf("%s: window-previews is not shown", on)
		}
	}
}

func TestTheWorkspaceWindowPreviewsRowWritesTheKey(t *testing.T) {
	k := testKit(t, "")
	spec := pageRow(t, "workspaces", windowPreviewsPath)
	if label := locale.T().Get(spec.labelKey()); label == "" || label == spec.labelKey() {
		t.Errorf("the row reads %q", label)
	}
	c, ok := partAt[*toggle](fieldControl(k, k.store, spec).widget())
	if !ok {
		t.Fatalf("the row is a %T, want a switch", fieldControl(k, k.store, spec))
	}
	if c.root.On() {
		t.Fatal("window previews are on by default")
	}
	c.root.Toggle()
	if v := k.store.value(windowPreviewsPath); v != true {
		t.Fatalf("turning previews on stored %v, want true", v)
	}
	c.root.Toggle()
	if v := k.store.value(windowPreviewsPath); v != false {
		t.Fatalf("turning previews off stored %v, want false", v)
	}
	k2 := testKit(t, "modules:\n  workspaces:\n    window-previews: true\n")
	if c := mustPartAt[*toggle](fieldControl(k2, k2.store, spec).widget()); !c.root.On() {
		t.Error("with window-previews: true the switch is off")
	}
}

// A Workspace Map entry spaces its key, icon, label and color by the one
// gap: the icon button takes its own width, not a share of the spare.
func TestAWorkspaceMapEntrySpacesItsFieldsEvenly(t *testing.T) {
	k := testKit(t, "")
	const path = "modules.workspaces.workspace-map"
	_ = k.store.set(path, map[string]any{"1": map[string]any{"label": "one"}})
	c := mustPartAt[*listEditor[workspaceStyle]](fieldControl(k, k.store, field(path, workspaceStyleMap)).widget())
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(c.widget(), false)
	styledLayOut(k, root, 700)
	row := mustPartAt[*workspaceStyleItem](c.items[0].widget())
	kids := []widget.Widget{row.key, row.icon.btn, row.label, row.color.widget()}
	var gaps []int
	for i := 1; i < len(kids); i++ {
		prev, next := kids[i-1].(widget.Boundser).Bounds(), kids[i].(widget.Boundser).Bounds()
		gaps = append(gaps, next.X-(prev.X+prev.W))
	}
	for _, g := range gaps {
		if g != gaps[0] {
			t.Fatalf("the entry's gaps are %v, want one", gaps)
		}
	}
}

// The compositor note stands above In your bar as a section stands
// below the one before it, not at the gap within a head.
func TestTheCompositorNoteIsSetApartFromInYourBar(t *testing.T) {
	win := laidOutPage(t, "", "workspaces", 1000)
	head := partsIn[*barItemHead](win.page)
	if len(head) != 1 {
		t.Fatalf("%d heads on the workspaces page", len(head))
	}
	note := head[0].root.Children()[0].(*widget.Label)
	if got := note.Text(); got != locale.T().Get("settings-workspaces-no-compositor") {
		t.Fatalf("the head opens with %q", got)
	}
	if gap := head[0].placement.root.Bounds().Y - (note.Bounds().Y + note.Bounds().H); gap != sectionGap() {
		t.Errorf("the note sits %dpx above In your bar, want the %dpx between sections", gap, sectionGap())
	}
}
