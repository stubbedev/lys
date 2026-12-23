package layouts

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

// ErrNothingToSave is a snapshot of workspaces holding no window that
// names its app.
var ErrNothingToSave = errors.New("no workspace holds a window with an app to save")

// Saved is what a snapshot recorded: the workspaces and windows, and
// the windows left out for naming no app, which nothing could relaunch
// or find again.
type Saved struct {
	Workspaces int
	Windows    int
	Unnamed    int
}

// Snapshot records the workspaces' layouts as lys-wm reports them, with
// each window's app from windows and each workspace's output from
// outputs. A window without an app id is left out and counted in
// Saved.Unnamed, as is one windows does not list.
func Snapshot(layouts []wmipc.WorkspaceLayout, windows []wmipc.Window, outputs []wmipc.Output) (Layout, Saved, error) {
	apps := make(map[wmipc.WindowID]string, len(windows))
	for _, w := range windows {
		if w.AppID != "" {
			apps[w.ID] = w.AppID
		}
	}
	var doc document
	saved := Saved{}
	keep := func(id wmipc.WindowID) (wmipc.WindowID, bool) {
		_, ok := apps[id]
		return id, ok
	}
	for _, l := range layouts {
		named, ok := mapLayout(l, keep)
		saved.Unnamed += len(l.Windows()) - len(named.Windows())
		if !ok {
			continue
		}
		if err := doc.recordOutput(named.Output, outputs); err != nil {
			return Layout{}, Saved{}, fmt.Errorf("record workspace %d: %w", l.Workspace, err)
		}
		doc.Workspaces = append(doc.Workspaces, named)
		for _, id := range named.Windows() {
			doc.Windows = append(doc.Windows, RecordedWindow{Window: id, AppID: apps[id]})
		}
	}
	if len(doc.Workspaces) == 0 {
		return Layout{}, Saved{}, ErrNothingToSave
	}
	doc.Version = DocumentVersion
	if err := doc.validate(); err != nil {
		return Layout{}, Saved{}, fmt.Errorf("lys-wm reported a layout that cannot be saved: %w", err)
	}
	saved.Workspaces, saved.Windows = len(doc.Workspaces), len(doc.Windows)
	return Layout{doc: doc}, saved, nil
}

func (d *document) recordOutput(name string, outputs []wmipc.Output) error {
	if slices.ContainsFunc(d.Outputs, func(o RecordedOutput) bool { return o.Name == name }) {
		return nil
	}
	i := slices.IndexFunc(outputs, func(o wmipc.Output) bool { return o.Name == name })
	if i < 0 {
		return fmt.Errorf("lys-wm lists no output %q", name)
	}
	d.Outputs = append(d.Outputs, RecordedOutput{Name: name, Rect: outputs[i].Rect})
	return nil
}
