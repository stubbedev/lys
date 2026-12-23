package modes

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/wmipc"
)

func (b lysWMBackend) Workspaces(ctx context.Context) ([]WorkspaceInfo, error) {
	list, err := b.wm.Workspaces(ctx)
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

func (b lysWMBackend) FocusWorkspace(ctx context.Context, ws WorkspaceInfo) error {
	return b.wm.Dispatch(ctx, "workspace "+lysWMWorkspace(ws))
}

func lysWMFocus(window string) string { return "focuswindow " + window }

// keepingFocus runs action, which acts on the focused window, on window,
// and gives the focus back to the window that had it, in one batch.
func (b lysWMBackend) keepingFocus(ctx context.Context, window, action string) error {
	active, err := b.wm.ActiveWindow(ctx)
	if err != nil && !errors.Is(err, wmipc.ErrNotFound) {
		return err
	}
	return b.wm.Dispatch(ctx, keptFocus(window, action, active, err == nil)...)
}

// keptFocus is the batch running action on window and focusing active
// again, when there is one and it is another window.
func keptFocus(window, action string, active wmipc.Window, ok bool) []string {
	batch := []string{lysWMFocus(window), action}
	if back := strconv.FormatUint(uint64(active.ID), 10); ok && back != window {
		batch = append(batch, lysWMFocus(back))
	}
	return batch
}

func (b lysWMBackend) MoveToWorkspace(ctx context.Context, window string, ws WorkspaceInfo) error {
	return b.keepingFocus(ctx, window, "movetoworkspace "+lysWMWorkspace(ws))
}

func (b lysWMBackend) Outputs(ctx context.Context) ([]string, error) {
	list, err := b.wm.Outputs(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(list))
	for i, o := range list {
		names[i] = o.Name
	}
	return names, nil
}

func (b lysWMBackend) MoveToOutput(ctx context.Context, window, output string) error {
	return b.keepingFocus(ctx, window, "movetooutput "+output)
}

func (b lysWMBackend) ToggleFloating(ctx context.Context, window string) error {
	return b.wm.Dispatch(ctx, lysWMFocus(window), "togglefloating")
}

func (b lysWMBackend) ToggleFullscreen(ctx context.Context, window string) error {
	return b.wm.Dispatch(ctx, lysWMFocus(window), "fullscreen toggle")
}

func (b lysWMBackend) Minimize(ctx context.Context, window string) error {
	return b.wm.Dispatch(ctx, "minimize "+window)
}

func (b lysWMBackend) Restore(ctx context.Context, window string) error {
	return b.wm.Dispatch(ctx, "restore "+window)
}

func (b lysWMBackend) Keybindings(ctx context.Context) ([]Keybinding, error) {
	list, err := b.wm.Binds(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Keybinding, len(list))
	for i, bind := range list {
		out[i] = Keybinding{Submap: bind.Submap, Chord: bind.Chord, Action: bind.Action, Description: bind.Description}
	}
	return out, nil
}

func (b lysWMBackend) RunKeybinding(ctx context.Context, bind Keybinding) error {
	return b.wm.Dispatch(ctx, bind.Action)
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

func (b lysWMBackend) RunCommand(ctx context.Context, c CompositorCommand) error {
	for _, known := range lysWMCommands {
		if known.command == c {
			return b.wm.Dispatch(ctx, known.action)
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

func (b lysWMBackend) PlaceFocused(ctx context.Context, p WindowPosition) error {
	i := slices.IndexFunc(lysWMPositions, func(known lysWMPosition) bool { return known.position == p })
	if i < 0 {
		return fmt.Errorf("lys-wm: no position %d", p)
	}
	active, err := b.wm.ActiveWindow(ctx)
	if errors.Is(err, wmipc.ErrNotFound) {
		return ErrNoFocusedWindow
	}
	if err != nil {
		return err
	}
	action := lysWMPositions[i].floating
	if tiled := lysWMPositions[i].tiled; !active.Floating && tiled != "" {
		action = tiled
	}
	return b.wm.Dispatch(ctx, action)
}

func (b lysWMBackend) KeyboardLayouts(ctx context.Context) (KeyboardLayouts, error) {
	layouts, err := b.wm.KeyboardLayouts(ctx)
	if err != nil {
		return KeyboardLayouts{}, err
	}
	return KeyboardLayouts{Names: layouts.Names, Current: int(layouts.Active)}, nil
}

func (b lysWMBackend) SwitchKeyboardLayout(ctx context.Context, index int) error {
	if index < 0 || index > math.MaxUint32 {
		return fmt.Errorf("lys-wm: no keyboard layout %d", index)
	}
	return b.wm.Dispatch(ctx, "switchlayout "+strconv.Itoa(index))
}
