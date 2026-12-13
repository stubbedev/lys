package launcher

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/shell/service/fileindex"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/shell/quicklook"
)

// systemEdges gives d the hooks, file index and file manager a test
// surface reaches the system through.
func systemEdges(d Deps) Deps {
	d.FireHook = func(command string, ctx engine.HookContext) { engine.FireHook(d.Spawner, command, ctx) }
	d.OpenFileIndex = fileindex.Open
	d.ShowItem = engine.ShowItem
	return d
}

func TestASurfaceNeedsEveryCollaboratorItReachesTheSystemThrough(t *testing.T) {
	whole := systemEdges(Deps{QuickLook: quicklook.None})
	if err := whole.check(); err != nil {
		t.Fatalf("complete Deps refused: %v", err)
	}
	for name, drop := range map[string]func(*Deps){
		"FireHook":      func(d *Deps) { d.FireHook = nil },
		"OpenFileIndex": func(d *Deps) { d.OpenFileIndex = nil },
		"ShowItem":      func(d *Deps) { d.ShowItem = nil },
	} {
		d := whole
		drop(&d)
		err := d.check()
		if !errors.Is(err, errMissingDep) {
			t.Errorf("Deps without %s: err = %v, want errMissingDep", name, err)
			continue
		}
		if got, want := err.Error(), "launcher: a required Deps field is nil: "+name; got != want {
			t.Errorf("Deps without %s: err = %q, want %q", name, got, want)
		}
	}
}
