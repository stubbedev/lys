package bar

import (
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/layouts"
)

func stateEnv(state string) func(string) string {
	return func(name string) string {
		if name == xdg.StateHomeEnv {
			return state
		}
		return ""
	}
}

func TestLayoutsAreKeptInTheStateDirectoryOnLysWMOnly(t *testing.T) {
	state := t.TempDir()
	l := newLauncherLayouts(compositor.LysWM, stateEnv(state), nil)
	if want := filepath.Join(state, identity.Name, layouts.FileName); l == nil || l.path != want {
		t.Fatalf("on lys-wm the layout is kept at %+v, want %s", l, want)
	}
	for _, k := range []compositor.Kind{compositor.Hyprland, compositor.Sway, compositor.Niri, compositor.Mango, compositor.Unknown} {
		if l := newLauncherLayouts(k, stateEnv(state), nil); l != nil {
			t.Errorf("compositor %v offers layouts", k)
		}
	}
	if l := newLauncherLayouts(compositor.LysWM, stateEnv("relative"), nil); l != nil {
		t.Error("without an absolute state directory the layouts are offered")
	}
}
