package modes

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/lib/wmipc"
)

func (lysWMBackend) Workspaces(context.Context) ([]WorkspaceInfo, error) {
	list, err := lyswm.Workspaces()
	if err != nil {
		return nil, err
	}
	return lysWMWorkspaces(list), nil
}

func lysWMWorkspaces(list []wmipc.Workspace) []WorkspaceInfo {
	out := make([]WorkspaceInfo, len(list))
	for i, w := range list {
		out[i] = WorkspaceInfo{Number: w.ID, Name: w.Name, Output: w.Output, Windows: w.Windows, Focused: w.Focused}
	}
	return out
}

// lysWMWorkspace is ws as lys-wm's workspace actions take it: its
// number, else its name.
func lysWMWorkspace(ws WorkspaceInfo) string {
	if ws.Number > 0 {
		return strconv.Itoa(ws.Number)
	}
	return ws.Name
}

func (lysWMBackend) FocusWorkspace(_ context.Context, ws WorkspaceInfo) error {
	return lyswm.Dispatch("workspace " + lysWMWorkspace(ws))
}

func lysWMFocus(window string) string { return "focuswindow " + window }

// keepingFocus runs action, which acts on the focused window, on window,
// and gives the focus back to the window that had it, in one batch.
func (lysWMBackend) keepingFocus(window, action string) error {
	active, ok, err := lyswm.ActiveWindow()
	if err != nil {
		return err
	}
	return lyswm.DispatchBatch(keptFocus(window, action, active, ok)...)
}

// keptFocus is the batch running action on window and focusing active
// again, when there is one and it is another window.
func keptFocus(window, action string, active wmipc.Window, ok bool) []string {
	batch := []string{lysWMFocus(window), action}
	if back := strconv.FormatUint(active.ID, 10); ok && back != window {
		batch = append(batch, lysWMFocus(back))
	}
	return batch
}

func (b lysWMBackend) MoveToWorkspace(_ context.Context, window string, ws WorkspaceInfo) error {
	return b.keepingFocus(window, "movetoworkspace "+lysWMWorkspace(ws))
}

func (lysWMBackend) Outputs(context.Context) ([]string, error) {
	list, err := lyswm.Outputs()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(list))
	for i, o := range list {
		names[i] = o.Name
	}
	return names, nil
}

func (b lysWMBackend) MoveToOutput(_ context.Context, window, output string) error {
	return b.keepingFocus(window, "movetooutput "+output)
}

func (lysWMBackend) ToggleFloating(_ context.Context, window string) error {
	return lyswm.DispatchBatch(lysWMFocus(window), "togglefloating")
}

func (lysWMBackend) ToggleFullscreen(_ context.Context, window string) error {
	return lyswm.DispatchBatch(lysWMFocus(window), "fullscreen toggle")
}

func (lysWMBackend) Minimize(_ context.Context, window string) error {
	return lyswm.Dispatch("minimize " + window)
}

func (lysWMBackend) Restore(_ context.Context, window string) error {
	return lyswm.Dispatch("restore " + window)
}

func (lysWMBackend) Keybindings(context.Context) ([]Keybinding, error) {
	list, err := lyswm.Binds()
	if err != nil {
		return nil, err
	}
	out := make([]Keybinding, len(list))
	for i, b := range list {
		out[i] = Keybinding{Submap: b.Submap, Chord: b.Chord, Action: b.Action, Description: b.Description}
	}
	return out, nil
}

func (lysWMBackend) RunKeybinding(_ context.Context, b Keybinding) error {
	return lyswm.Dispatch(b.Action)
}

// lysWMCommands are lys-wm's own commands and the actions that run them,
// in the order they are offered.
var lysWMCommands = []struct {
	command CompositorCommand
	action  string
}{
	{CommandOverview, "overview show workspace"},
	{CommandOverviewOutput, "overview show output"},
	{CommandOverviewApp, "overview show app"},
	{CommandZoomIn, "zoom in"},
	{CommandZoomOut, "zoom out"},
	{CommandZoomReset, "zoom reset"},
}

func (lysWMBackend) Commands() []CompositorCommand {
	out := make([]CompositorCommand, len(lysWMCommands))
	for i, c := range lysWMCommands {
		out[i] = c.command
	}
	return out
}

func (lysWMBackend) RunCommand(_ context.Context, c CompositorCommand) error {
	for _, known := range lysWMCommands {
		if known.command == c {
			return lyswm.Dispatch(known.action)
		}
	}
	return fmt.Errorf("lys-wm: no command %d", c)
}

// lysWMPosition is a position lys-wm offers and the actions putting the
// focused window there: floating, and tiled where the layout has a move
// of its own ("" places it floating as well).
type lysWMPosition struct {
	position        WindowPosition
	floating, tiled string
}

// lysWMPositions are the positions lys-wm offers, in order.
var lysWMPositions = []lysWMPosition{
	{PositionLeftHalf, "place left", "move left"},
	{PositionRightHalf, "place right", "move right"},
	{PositionTopHalf, "place top", "move up"},
	{PositionBottomHalf, "place bottom", "move down"},
	{PositionTopLeftQuarter, "place topleft", ""},
	{PositionTopRightQuarter, "place topright", ""},
	{PositionBottomLeftQuarter, "place bottomleft", ""},
	{PositionBottomRightQuarter, "place bottomright", ""},
	{PositionLeftThird, "place leftthird", ""},
	{PositionCenterThird, "place centerthird", ""},
	{PositionRightThird, "place rightthird", ""},
	{PositionLeftTwoThirds, "place lefttwothirds", ""},
	{PositionRightTwoThirds, "place righttwothirds", ""},
	{PositionCenter, "place center", "center"},
	{PositionAlmostMaximize, "place almostfill", "maximize on"},
	{PositionMaximize, "place fill", "maximize on"},
	{PositionNextDisplay, "movetooutput next", "movetooutput next"},
	{PositionRestore, "place restore", "place restore"},
}

func (lysWMBackend) Positions() []WindowPosition {
	out := make([]WindowPosition, len(lysWMPositions))
	for i, p := range lysWMPositions {
		out[i] = p.position
	}
	return out
}

func (lysWMBackend) PlaceFocused(_ context.Context, p WindowPosition) error {
	i := slices.IndexFunc(lysWMPositions, func(known lysWMPosition) bool { return known.position == p })
	if i < 0 {
		return fmt.Errorf("lys-wm: no position %d", p)
	}
	active, ok, err := lyswm.ActiveWindow()
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoFocusedWindow
	}
	action := lysWMPositions[i].floating
	if tiled := lysWMPositions[i].tiled; !active.Floating && tiled != "" {
		action = tiled
	}
	return lyswm.Dispatch(action)
}

func (lysWMBackend) KeyboardLayouts(context.Context) (KeyboardLayouts, error) {
	layouts, err := lyswm.KeyboardLayouts()
	if err != nil {
		return KeyboardLayouts{}, err
	}
	return KeyboardLayouts{Names: layouts.Names, Current: int(layouts.Active)}, nil
}

func (lysWMBackend) SwitchKeyboardLayout(_ context.Context, index int) error {
	if index < 0 || index > math.MaxUint32 {
		return fmt.Errorf("lys-wm: no keyboard layout %d", index)
	}
	return lyswm.SwitchLayout(uint32(index))
}
