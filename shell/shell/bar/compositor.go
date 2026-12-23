package bar

import (
	"fmt"

	"github.com/stubbedev/lys/desktop/compositor"
)

// compositorBackend is what the bar reads a compositor through: its
// workspace module and, for a compositor the bar reaches over an IPC
// client of its own, the keyboard layout and the focused window.
// Hyprland's layout and window come over the shell's Hyprland connection
// instead.
type compositorBackend struct {
	workspaces     Factory
	keyboardLayout func(ModuleContext) (layoutSource, error)
	windowTitle    func(ModuleContext) (focusSource, error)
}

// compositorBackends is every compositor the bar has modules for.
var compositorBackends = map[compositor.Kind]compositorBackend{
	compositor.LysWM: {
		workspaces:     newLysWMWorkspaces,
		keyboardLayout: func(ctx ModuleContext) (layoutSource, error) { return lysWMLayoutSource(ctx.WM) },
		windowTitle:    func(ctx ModuleContext) (focusSource, error) { return lysWMFocusSource(ctx.WM), nil },
	},
	compositor.Hyprland: {workspaces: newHyprlandWorkspaces},
	compositor.Niri:     {workspaces: newNiriWorkspaces, keyboardLayout: niriLayoutSource, windowTitle: niriFocusSource},
	compositor.Mango:    {workspaces: newMangoWorkspaces, keyboardLayout: mangoLayoutSource, windowTitle: mangoFocusSource},
	compositor.Sway:     {workspaces: newSwayWorkspaces, keyboardLayout: swayLayoutSource, windowTitle: swayFocusSource},
}

// newWorkspaces is the running compositor's workspace module, so that a
// layout works on any of them.
func newWorkspaces(ctx ModuleContext) (Module, error) {
	backend, ok := compositorBackends[ctx.Compositor]
	if !ok {
		return nil, fmt.Errorf("workspaces: no workspace module for the compositor, which is %s", ctx.Compositor)
	}
	return backend.workspaces(ctx)
}
