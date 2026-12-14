package modes

import (
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/service/niri"
)

// niriSnapshot is what niri's workspaces are read from.
func niriSnapshot() ([]niri.Workspace, []niri.Window, error) {
	c, err := niri.Connect()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = c.Close() }()
	workspaces, err := c.Workspaces()
	if err != nil {
		return nil, nil, err
	}
	windows, err := c.Windows()
	if err != nil {
		return nil, nil, err
	}
	return workspaces, windows, nil
}

func (niriBackend) Workspaces(context.Context) ([]WorkspaceInfo, error) {
	workspaces, windows, err := niriSnapshot()
	if err != nil {
		return nil, err
	}
	return niriWorkspaceInfos(workspaces, windows), nil
}

// niriWorkspaceInfos maps niri's workspaces, counting the windows of
// each; each keeps its id, as its number counts on its output only.
func niriWorkspaceInfos(workspaces []niri.Workspace, windows []niri.Window) []WorkspaceInfo {
	counts := make(map[uint64]int, len(workspaces))
	for _, w := range windows {
		if w.WorkspaceID != nil {
			counts[*w.WorkspaceID]++
		}
	}
	out := make([]WorkspaceInfo, len(workspaces))
	for i, w := range workspaces {
		out[i] = WorkspaceInfo{
			Number: int(w.Idx), Name: deref(w.Name), ID: strconv.FormatUint(w.ID, 10),
			Output: deref(w.Output), Windows: counts[w.ID], Focused: w.IsFocused,
		}
	}
	return out
}

// niriReference is ws as niri's WorkspaceReferenceArg: by id when it has
// one, by its number on the focused output, else by name.
func niriReference(ws WorkspaceInfo) (map[string]any, error) {
	switch {
	case ws.ID != "":
		id, err := niriID(ws.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"Id": id}, nil
	case ws.Number > 0:
		return map[string]any{"Index": ws.Number}, nil
	}
	return map[string]any{"Name": ws.Name}, nil
}

func (b niriBackend) FocusWorkspace(ctx context.Context, ws WorkspaceInfo) error {
	ref, err := niriReference(ws)
	if err != nil {
		return err
	}
	return b.run(ctx, "FocusWorkspace", map[string]any{"reference": ref})
}

func (b niriBackend) MoveToWorkspace(ctx context.Context, window string, ws WorkspaceInfo) error {
	id, err := niriID(window)
	if err != nil {
		return err
	}
	ref, err := niriReference(ws)
	if err != nil {
		return err
	}
	return b.run(ctx, "MoveWindowToWorkspace", map[string]any{"window_id": id, "reference": ref, "focus": false})
}

// Outputs are the outputs niri's workspaces are on: every output has
// one.
func (niriBackend) Outputs(context.Context) ([]string, error) {
	workspaces, _, err := niriSnapshot()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(workspaces))
	for _, w := range workspaces {
		if w.Output != nil {
			names = append(names, *w.Output)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (b niriBackend) MoveToOutput(ctx context.Context, window, output string) error {
	id, err := niriID(window)
	if err != nil {
		return err
	}
	return b.run(ctx, "MoveWindowToMonitor", map[string]any{"id": id, "output": output})
}

func (b niriBackend) ToggleFloating(ctx context.Context, window string) error {
	return b.action(ctx, "ToggleWindowFloating", window)
}

func (b niriBackend) ToggleFullscreen(ctx context.Context, window string) error {
	return b.action(ctx, "FullscreenWindow", window)
}

func (niriBackend) KeyboardLayouts(context.Context) (KeyboardLayouts, error) {
	c, err := niri.Connect()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	defer func() { _ = c.Close() }()
	layouts, err := c.KeyboardLayouts()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	return KeyboardLayouts{Names: layouts.Names, Current: int(layouts.CurrentIdx)}, nil
}

func (b niriBackend) SwitchKeyboardLayout(ctx context.Context, index int) error {
	return b.run(ctx, "SwitchLayout", niriLayoutTarget(index))
}

// niriLayoutTarget is Action::SwitchLayout's payload for the layout at
// index: LayoutSwitchTarget::Index.
func niriLayoutTarget(index int) map[string]any {
	return map[string]any{"layout": map[string]int{"Index": index}}
}
