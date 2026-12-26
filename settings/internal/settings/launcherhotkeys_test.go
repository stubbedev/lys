package settings

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/ui/widget"
)

// hotkeysKit is a kit whose launcher has hotkeys for Foot and a file,
// Foot's key bound in lys-wm.
func hotkeysKit(t *testing.T) (*kit, *wmBackend, wmFiles) {
	t.Helper()
	k, w, _, files := wmKit(t, "binds:\n  - {chord: SUPER + F, action: global dev.stubbe.lys.shell:apps/foot.desktop}\n  - {chord: SUPER + Q, action: kill}\n")
	if err := k.store.set(config.LauncherHotkeysPath, []any{
		map[string]any{"row": "apps/foot.desktop", "title": "Foot"},
		map[string]any{"row": "files//home/me/a b.txt", "title": "a b.txt"},
		map[string]any{"row": "nosuch/x", "title": "Nothing"},
	}); err != nil {
		t.Fatal(err)
	}
	return k, w, files
}

func TestEachHotkeyRecordsTheBindThatRunsItsRow(t *testing.T) {
	k, _, files := hotkeysKit(t)
	e := mustPartAt[*launcherHotkeysEditor](fieldControl(k, k.store, field(config.LauncherHotkeysPath, launcherHotkeysRow)).widget())
	if len(e.chords) != 2 {
		t.Fatalf("%d hotkeys listed, want Foot and the file, not the row naming none", len(e.chords))
	}
	if got := e.chords[0].recorder.Accel(); got != "Super+F" {
		t.Errorf("Foot's key reads %q, want its lys-wm bind", got)
	}
	rec := e.chords[1].recorder
	rec.StartRecording()
	rec.RecordPress(xkb.Keysym('G'), widget.ModSuper)
	got := fileText(t, files.runtime)
	if !strings.Contains(got, "action: global dev.stubbe.lys.shell:"+rowid.New(config.SearchFiles, "/home/me/a b.txt").Ref()) || !strings.Contains(got, "SUPER + G") {
		t.Fatalf("recording the file's key wrote %q", got)
	}
}

func TestRemovingAHotkeyUnbindsItAndDropsItsRow(t *testing.T) {
	k, _, files := hotkeysKit(t)
	e := mustPartAt[*launcherHotkeysEditor](fieldControl(k, k.store, field(config.LauncherHotkeysPath, launcherHotkeysRow)).widget())
	e.remove(rowid.New(config.SearchApps, "foot.desktop"))
	if got := fileText(t, files.runtime); strings.Contains(got, "apps/foot.desktop") || !strings.Contains(got, "kill") {
		t.Fatalf("removing Foot's hotkey left lys-wm with %q", got)
	}
	left := launcherHotkeysOf(slotAt[[]map[string]any](k.store, config.LauncherHotkeysPath).shown())
	if len(left) != 1 || left[0].title != "a b.txt" {
		t.Fatalf("the hotkeys left are %v", left)
	}
	e.refresh()
	if len(e.chords) != 1 {
		t.Errorf("%d hotkeys listed after a removal, want 1", len(e.chords))
	}
}

func TestNoHotkeyListsNothing(t *testing.T) {
	k, _, _, _ := wmKit(t, "")
	e := mustPartAt[*launcherHotkeysEditor](fieldControl(k, k.store, field(config.LauncherHotkeysPath, launcherHotkeysRow)).widget())
	if recorders := treetest.All[*widget.ShortcutRecorder](e.widget()); len(e.chords) != 0 || len(recorders) != 0 {
		t.Errorf("no hotkey lists %d hotkeys and %d recorders", len(e.chords), len(recorders))
	}
}

func TestTheSearchPanelPageShowsTheHotkeysOnceOneIsSet(t *testing.T) {
	var spec rowSpec
	for _, s := range launcherModesPage(config.Defaults()).sections {
		for _, r := range s.rows {
			if r.path == config.LauncherHotkeysPath {
				spec = r
			}
		}
	}
	if spec.shownWhen.path != config.LauncherHotkeysPath {
		t.Fatalf("the search panel page has no hotkeys row shown by its hotkeys: %+v", spec.shownWhen)
	}
	if spec.shownWhen.holds(placeHolding([]any{})) || spec.shownWhen.holds(placeHolding(nil)) {
		t.Error("the hotkeys row shows with no hotkey")
	}
	if !spec.shownWhen.holds(placeHolding([]any{map[string]any{"row": "apps/foot.desktop"}})) {
		t.Error("the hotkeys row hides with a hotkey")
	}
}
