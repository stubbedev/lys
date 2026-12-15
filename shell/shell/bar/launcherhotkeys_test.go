package bar

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/app"

	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

// heldShortcuts answers each registration only when told to.
type heldShortcuts struct {
	presses map[string]func(bool, uint64)
	answers map[string]func(*app.GlobalShortcut, error)
}

func (f *heldShortcuts) register(id, _, _, _ string, on func(bool, uint64), done func(*app.GlobalShortcut, error)) {
	f.presses[id], f.answers[id] = on, done
}

func TestAHotkeyRunsItsRowAndLeavesWithIt(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}}
	var ran []rowid.ID
	h := newLauncherHotkeys(f.register, func(id rowid.ID) { ran = append(ran, id) })
	foot, file := rowid.New(config.SearchApps, "foot.desktop"), rowid.New(config.SearchFiles, "/home/me/a b.txt")
	h.configure([]config.LauncherHotkey{{Row: string(foot), Title: "Foot"}, {Row: string(file), Title: "a b.txt"}, {Row: "nosuch/x"}})
	want := []string{shellipc.AppID + ":apps/foot.desktop@", shellipc.AppID + ":files/%2Fhome%2Fme%2Fa%20b.txt@"}
	if !slices.Equal(f.registered, want) {
		t.Fatalf("registered %v, want %v", f.registered, want)
	}
	f.presses[file.Ref()](true, 1)
	f.presses[file.Ref()](false, 1)
	if !slices.Equal(ran, []rowid.ID{file}) {
		t.Errorf("a press and its release ran %v, want the file once", ran)
	}
	h.configure([]config.LauncherHotkey{{Row: string(foot), Title: "Foot"}})
	if len(f.registered) != 2 {
		t.Errorf("a reload registered again: %v", f.registered)
	}
	if _, ok := h.live[file]; ok {
		t.Error("a hotkey the config dropped is still registered")
	}
	h.stop()
	if len(h.live) != 0 {
		t.Errorf("stop left %d hotkeys registered", len(h.live))
	}
}

func TestAHotkeyDroppedWhileRegisteringIsNeverKept(t *testing.T) {
	f := &heldShortcuts{presses: map[string]func(bool, uint64){}, answers: map[string]func(*app.GlobalShortcut, error){}}
	h := newLauncherHotkeys(f.register, func(rowid.ID) { t.Error("a dropped hotkey ran") })
	foot := rowid.New(config.SearchApps, "foot.desktop")
	h.configure([]config.LauncherHotkey{{Row: string(foot)}})
	h.configure(nil)
	f.answers[foot.Ref()](&app.GlobalShortcut{}, nil)
	if len(h.live) != 0 {
		t.Errorf("a hotkey dropped before its registration answered is kept: %v", h.live)
	}
}

func TestARefusedHotkeyIsTriedAgainOnTheNextReload(t *testing.T) {
	f := &fakeShortcuts{presses: map[string]func(bool, uint64){}, refuse: "apps/foot.desktop"}
	h := newLauncherHotkeys(f.register, func(rowid.ID) {})
	hotkeys := []config.LauncherHotkey{{Row: "apps/foot.desktop"}}
	h.configure(hotkeys)
	h.configure(hotkeys)
	if len(f.registered) != 2 || len(h.live) != 0 {
		t.Errorf("registered %v, live %v: want a refused hotkey asked again and not kept", f.registered, h.live)
	}
}
