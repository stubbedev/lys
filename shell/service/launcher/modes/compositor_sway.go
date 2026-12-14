package modes

import (
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/service/sway"
)

// swaySnapshot is what sway's workspaces are read from.
func swaySnapshot() ([]sway.Workspace, []sway.Window, error) {
	c, err := sway.Connect()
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

func (swayBackend) Workspaces(context.Context) ([]WorkspaceInfo, error) {
	workspaces, windows, err := swaySnapshot()
	if err != nil {
		return nil, err
	}
	return swayWorkspaces(workspaces, windows), nil
}

// swayWorkspaces maps sway's workspaces, counting the windows of each: a
// numbered one keeps a name other than its number, one only named has
// no number.
func swayWorkspaces(workspaces []sway.Workspace, windows []sway.Window) []WorkspaceInfo {
	counts := make(map[int64]int, len(workspaces))
	for _, w := range windows {
		if w.HasWorkspace {
			counts[w.WorkspaceID]++
		}
	}
	out := make([]WorkspaceInfo, len(workspaces))
	for i, w := range workspaces {
		info := WorkspaceInfo{Name: w.Name, Output: w.Output, Windows: counts[w.ID], Focused: w.Focused}
		if w.Num >= 0 {
			info.Number = w.Num
			if w.Name == strconv.Itoa(w.Num) {
				info.Name = ""
			}
		}
		out[i] = info
	}
	return out
}

// swayWorkspace is ws as sway's workspace commands take it.
func swayWorkspace(ws WorkspaceInfo) sway.Workspace {
	if ws.Number > 0 {
		return sway.Workspace{Num: ws.Number, Name: ws.Name}
	}
	return sway.Workspace{Num: -1, Name: ws.Name}
}

func (b swayBackend) FocusWorkspace(ctx context.Context, ws WorkspaceInfo) error {
	return b.command(ctx, sway.FocusCommand(swayWorkspace(ws)))
}

// swayOn is cmd run on the window with con_id window.
func swayOn(window, cmd string) string { return "[con_id=" + window + "] " + cmd }

func (b swayBackend) MoveToWorkspace(ctx context.Context, window string, ws WorkspaceInfo) error {
	return b.command(ctx, swayOn(window, "move container to workspace "+sway.Target(swayWorkspace(ws))))
}

// Outputs are the outputs sway's workspaces are on: every active output
// shows one.
func (swayBackend) Outputs(context.Context) ([]string, error) {
	workspaces, _, err := swaySnapshot()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(workspaces))
	for _, w := range workspaces {
		names = append(names, w.Output)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (b swayBackend) MoveToOutput(ctx context.Context, window, output string) error {
	return b.command(ctx, swayOn(window, "move container to output "+sway.Quote(output)))
}

func (b swayBackend) ToggleFloating(ctx context.Context, window string) error {
	return b.command(ctx, swayOn(window, "floating toggle"))
}

func (b swayBackend) ToggleFullscreen(ctx context.Context, window string) error {
	return b.command(ctx, swayOn(window, "fullscreen toggle"))
}

func (swayBackend) KeyboardLayouts(context.Context) (KeyboardLayouts, error) {
	c, err := sway.Connect()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	defer func() { _ = c.Close() }()
	inputs, err := c.Inputs()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	return swayLayouts(inputs), nil
}

// swayLayouts are the layouts of sway's first keyboard listing them,
// none without one.
func swayLayouts(inputs []sway.Input) KeyboardLayouts {
	k, ok := sway.Keyboard(inputs)
	if !ok {
		return KeyboardLayouts{Current: -1}
	}
	current := -1
	if k.XkbActiveLayoutIndex != nil {
		current = *k.XkbActiveLayoutIndex
	}
	return KeyboardLayouts{Names: k.XkbLayoutNames, Current: current}
}

func (b swayBackend) SwitchKeyboardLayout(ctx context.Context, index int) error {
	return b.command(ctx, sway.SwitchKeyboardLayoutCommand(index))
}
