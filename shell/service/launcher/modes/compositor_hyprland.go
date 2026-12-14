package modes

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/service/hyprland"
)

// hyprlandSpecial starts the name of a special workspace, which no
// number or name switch reaches.
const hyprlandSpecial = "special:"

func (b hyprlandBackend) Workspaces(context.Context) ([]WorkspaceInfo, error) {
	c, err := b.conn()
	if err != nil {
		return nil, err
	}
	list, err := c.Workspaces()
	if err != nil {
		return nil, err
	}
	active, err := c.ActiveWorkspace()
	if err != nil {
		return nil, err
	}
	return hyprlandWorkspaces(list, active.ID), nil
}

// hyprlandWorkspaces maps Hyprland's workspaces, special ones left out:
// a numbered one keeps a name other than its number, a named one has a
// negative id and no number.
func hyprlandWorkspaces(list []hyprland.Workspace, active int) []WorkspaceInfo {
	out := make([]WorkspaceInfo, 0, len(list))
	for _, w := range list {
		if strings.HasPrefix(w.Name, hyprlandSpecial) {
			continue
		}
		info := WorkspaceInfo{Output: w.Monitor, Windows: w.Windows, Focused: w.ID == active, Name: w.Name}
		if w.ID > 0 {
			info.Number = w.ID
			if w.Name == strconv.Itoa(w.ID) {
				info.Name = ""
			}
		}
		out = append(out, info)
	}
	return out
}

func hyprlandWorkspace(ws WorkspaceInfo) hyprland.WorkspaceSelector {
	if ws.Number > 0 {
		return hyprland.WorkspaceNumbered(ws.Number)
	}
	return hyprland.WorkspaceNamed(ws.Name)
}

func (b hyprlandBackend) dispatch(action hyprland.Action) error {
	c, err := b.conn()
	if err != nil {
		return err
	}
	return c.Dispatch(action)
}

func (b hyprlandBackend) FocusWorkspace(_ context.Context, ws WorkspaceInfo) error {
	if ws.Number > 0 {
		return b.dispatch(hyprland.FocusWorkspace(ws.Number))
	}
	return b.dispatch(hyprland.FocusNamedWorkspace(ws.Name))
}

func (b hyprlandBackend) MoveToWorkspace(_ context.Context, window string, ws WorkspaceInfo) error {
	return b.dispatch(hyprland.MoveWindowToWorkspace(window, hyprlandWorkspace(ws)))
}

func (b hyprlandBackend) Outputs(context.Context) ([]string, error) {
	c, err := b.conn()
	if err != nil {
		return nil, err
	}
	monitors, err := c.Monitors()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(monitors))
	for i, m := range monitors {
		names[i] = m.Name
	}
	return names, nil
}

func (b hyprlandBackend) MoveToOutput(_ context.Context, window, output string) error {
	c, err := b.conn()
	if err != nil {
		return err
	}
	monitors, err := c.Monitors()
	if err != nil {
		return err
	}
	action, err := hyprlandMoveToMonitor(monitors, window, output)
	if err != nil {
		return err
	}
	return c.Dispatch(action)
}

// hyprlandMoveToMonitor moves window to the monitor named output, one of
// monitors.
func hyprlandMoveToMonitor(monitors []hyprland.Monitor, window, output string) (hyprland.Action, error) {
	for _, m := range monitors {
		if m.Name != output {
			continue
		}
		shown := hyprland.WorkspaceNumbered(m.ActiveWS.ID)
		if m.ActiveWS.ID < 0 {
			shown = hyprland.WorkspaceNamed(m.ActiveWS.Name)
		}
		return hyprland.MoveWindowToMonitor(window, output, shown), nil
	}
	return hyprland.Action{}, fmt.Errorf("hyprland: no monitor %q", output)
}

func (b hyprlandBackend) ToggleFloating(_ context.Context, window string) error {
	return b.dispatch(hyprland.ToggleFloating(window))
}

func (b hyprlandBackend) ToggleFullscreen(_ context.Context, window string) error {
	return b.dispatch(hyprland.ToggleFullscreen(window))
}

func (b hyprlandBackend) Keybindings(context.Context) ([]Keybinding, error) {
	c, err := b.conn()
	if err != nil {
		return nil, err
	}
	binds, err := c.Binds()
	if err != nil {
		return nil, err
	}
	return hyprlandKeybindings(binds), nil
}

// hyprlandKeybindings are the binds a request can run, each action its
// dispatcher and argument.
func hyprlandKeybindings(binds []hyprland.Bind) []Keybinding {
	out := make([]Keybinding, 0, len(binds))
	for _, bind := range binds {
		if !bind.Dispatchable() {
			continue
		}
		out = append(out, Keybinding{
			Submap: bind.Submap, Chord: bind.Chord(), Description: bind.Description,
			Action: strings.TrimSpace(bind.Dispatcher + " " + bind.Arg),
		})
	}
	return out
}

func (b hyprlandBackend) RunKeybinding(_ context.Context, k Keybinding) error {
	dispatcher, arg, _ := strings.Cut(k.Action, " ")
	return b.dispatch(hyprland.LegacyDispatcher(dispatcher, arg))
}

func (b hyprlandBackend) KeyboardLayouts(context.Context) (KeyboardLayouts, error) {
	c, err := b.conn()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	devices, err := c.Devices()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	return hyprlandLayouts(devices), nil
}

// hyprlandLayouts are the main keyboard's configured layouts. Hyprland
// names the active one only by its keymap's description, which no
// layout code matches, so none is marked current.
func hyprlandLayouts(devices hyprland.Devices) KeyboardLayouts {
	k, ok := devices.MainKeyboard()
	if !ok {
		return KeyboardLayouts{Current: -1}
	}
	return KeyboardLayouts{Names: k.Layouts(), Current: -1}
}

func (b hyprlandBackend) SwitchKeyboardLayout(_ context.Context, index int) error {
	c, err := b.conn()
	if err != nil {
		return err
	}
	return c.SwitchKeyboardLayout(index)
}
