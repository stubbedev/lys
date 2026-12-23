package modes

import (
	"context"
	"strconv"

	"github.com/stubbedev/lys/desktop/compositor"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// WorkspaceInfo is one workspace, compositor-agnostic.
type WorkspaceInfo struct {
	// Number is the workspace's number, 0 for one only named.
	Number int
	// Name is the name a rule or the compositor gives it beyond its
	// number, "" for none.
	Name string
	// ID is the compositor's own id of an open workspace where neither
	// its number nor its name reaches it alone (niri's, whose numbers
	// count per output), "" elsewhere and for a workspace typed by
	// number.
	ID      string
	Output  string
	Windows int
	Focused bool
}

// Label names the workspace: its name, else its number.
func (ws WorkspaceInfo) Label() string {
	if ws.Name != "" {
		return ws.Name
	}
	return strconv.Itoa(ws.Number)
}

// Same reports whether ws and o are the same workspace.
func (ws WorkspaceInfo) Same(o WorkspaceInfo) bool {
	if ws.ID != "" || o.ID != "" {
		return ws.ID == o.ID
	}
	return ws.Number == o.Number && ws.Name == o.Name
}

// WorkspaceBackend lists the compositor's open workspaces and shows one.
type WorkspaceBackend interface {
	Workspaces(ctx context.Context) ([]WorkspaceInfo, error)
	// FocusWorkspace shows ws, opening a numbered one that is not open.
	FocusWorkspace(ctx context.Context, ws WorkspaceInfo) error
}

// WindowWorkspaceMover moves a window to a workspace, leaving the focus
// where it is.
type WindowWorkspaceMover interface {
	Workspaces(ctx context.Context) ([]WorkspaceInfo, error)
	MoveToWorkspace(ctx context.Context, window string, ws WorkspaceInfo) error
}

// WindowOutputMover moves a window to an output, leaving the focus where
// it is.
type WindowOutputMover interface {
	// Outputs are the outputs' names.
	Outputs(ctx context.Context) ([]string, error)
	MoveToOutput(ctx context.Context, window, output string) error
}

// WindowFloatToggler floats a window, or tiles it again.
type WindowFloatToggler interface {
	ToggleFloating(ctx context.Context, window string) error
}

// WindowFullscreenToggler makes a window cover its output, or ends that.
type WindowFullscreenToggler interface {
	ToggleFullscreen(ctx context.Context, window string) error
}

// WindowMinimizer hides a window and brings it back.
type WindowMinimizer interface {
	Minimize(ctx context.Context, window string) error
	Restore(ctx context.Context, window string) error
}

// Keybinding is one of the compositor's binds: its chord, the action it
// runs in the compositor's words, the description the config gives it
// ("" for none), and the submap it belongs to ("" for the default binds).
type Keybinding struct {
	Submap      string
	Chord       string
	Action      string
	Description string
}

// KeybindingBackend lists the compositor's binds and runs one's action.
type KeybindingBackend interface {
	Keybindings(ctx context.Context) ([]Keybinding, error)
	RunKeybinding(ctx context.Context, b Keybinding) error
}

// CompositorCommand is one of the compositor's own commands.
type CompositorCommand uint8

// The compositor commands.
const (
	// CommandOverview shows the windows of the workspace each output
	// shows.
	CommandOverview CompositorCommand = iota
	// CommandOverviewOutput shows every window of each output, grouped by
	// workspace.
	CommandOverviewOutput
	// CommandOverviewApp shows the focused window's app across every
	// workspace and output.
	CommandOverviewApp
	CommandZoomIn
	CommandZoomOut
	CommandZoomReset
)

// CommandBackend runs the compositor's own commands.
type CommandBackend interface {
	// Commands are the commands it runs, in the order they are offered.
	Commands() []CompositorCommand
	RunCommand(ctx context.Context, c CompositorCommand) error
}

// KeyboardLayouts are the keyboard layouts the compositor is configured
// with, in its order, and the index of the active one; Current is -1
// where the compositor does not tell.
type KeyboardLayouts struct {
	Names   []string
	Current int
}

// LayoutBackend lists the compositor's keyboard layouts and switches to
// one by its index.
type LayoutBackend interface {
	KeyboardLayouts(ctx context.Context) (KeyboardLayouts, error)
	SwitchKeyboardLayout(ctx context.Context, index int) error
}

// Compositor is what the launcher asks of the compositor it runs on,
// each part nil where the compositor cannot do it or is not known.
type Compositor struct {
	Windows     WindowBackend
	Workspaces  WorkspaceBackend
	Keybindings KeybindingBackend
	Commands    CommandBackend
	Layouts     LayoutBackend
	Positions   WindowPlacer
}

// CompositorOn is what the launcher asks of the compositor k, lys-wm
// through wm.
func CompositorOn(k compositor.Kind, wm *wmclient.Client) Compositor {
	w := WindowsOn(k, wm)
	c := Compositor{Windows: w}
	c.Workspaces, _ = w.(WorkspaceBackend)
	c.Keybindings, _ = w.(KeybindingBackend)
	c.Commands, _ = w.(CommandBackend)
	c.Layouts, _ = w.(LayoutBackend)
	c.Positions, _ = w.(WindowPlacer)
	return c
}
