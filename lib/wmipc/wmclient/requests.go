package wmclient

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/lib/wmipc"
)

// Version is the protocol version the running lys-wm speaks; another one
// than this package's is a *VersionError.
func (c *Client) Version(ctx context.Context) (int, error) {
	return state[int](ctx, c, wmipc.KindVersion)
}

// Binary is the file the running lys-wm was started from.
func (c *Client) Binary(ctx context.Context) (string, error) {
	return state[string](ctx, c, wmipc.KindBinary)
}

// Outputs lists the outputs.
func (c *Client) Outputs(ctx context.Context) ([]wmipc.Output, error) {
	return state[[]wmipc.Output](ctx, c, wmipc.KindOutputs)
}

// Flips counts the frames each output has shown.
func (c *Client) Flips(ctx context.Context) ([]wmipc.OutputFlips, error) {
	return state[[]wmipc.OutputFlips](ctx, c, wmipc.KindFlips)
}

// Workspaces lists the open workspaces in ID order.
func (c *Client) Workspaces(ctx context.Context) ([]wmipc.Workspace, error) {
	return state[[]wmipc.Workspace](ctx, c, wmipc.KindWorkspaces)
}

// Scratchpads lists the scratchpads that hold a window or are shown.
func (c *Client) Scratchpads(ctx context.Context) ([]wmipc.Scratchpad, error) {
	return state[[]wmipc.Scratchpad](ctx, c, wmipc.KindScratchpads)
}

// Windows lists the mapped windows, oldest first.
func (c *Client) Windows(ctx context.Context) ([]wmipc.Window, error) {
	return state[[]wmipc.Window](ctx, c, wmipc.KindWindows)
}

// WindowDetails is Windows with all that lys-wm answers of each.
func (c *Client) WindowDetails(ctx context.Context) ([]wmipc.WindowDetails, error) {
	return state[[]wmipc.WindowDetails](ctx, c, wmipc.KindWindows)
}

// ActiveWindow is the focused window, and wmipc.ErrNotFound when none
// has focus.
func (c *Client) ActiveWindow(ctx context.Context) (wmipc.Window, error) {
	return state[wmipc.Window](ctx, c, wmipc.KindActiveWindow)
}

// ActiveWindowDetails is ActiveWindow with all that lys-wm answers of it.
func (c *Client) ActiveWindowDetails(ctx context.Context) (wmipc.WindowDetails, error) {
	return state[wmipc.WindowDetails](ctx, c, wmipc.KindActiveWindow)
}

// Icon is the image of a window's icon at or above size pixels, or its
// largest; it is wmipc.ErrNotFound when the window or its image is not
// there.
func (c *Client) Icon(ctx context.Context, window wmipc.WindowID, size int) (wmipc.IconImage, error) {
	return query[wmipc.IconImage](ctx, c, wmipc.KindIcon, wmipc.IconParams{Window: window, Size: size}, (*conn).answerWhileWorking)
}

// PickWindow waits up to two minutes for the next click and is the
// window under it, wmipc.ErrNotFound when none is.
func (c *Client) PickWindow(ctx context.Context) (wmipc.WindowID, error) {
	return query[wmipc.WindowID](ctx, c, wmipc.KindPickWindow, wmipc.None{}, within(pickTimeout))
}

// Layers lists the mapped layer surfaces in creation order.
func (c *Client) Layers(ctx context.Context) ([]wmipc.Layer, error) {
	return state[[]wmipc.Layer](ctx, c, wmipc.KindLayers)
}

// Devices lists the input devices.
func (c *Client) Devices(ctx context.Context) ([]wmipc.Device, error) {
	return state[[]wmipc.Device](ctx, c, wmipc.KindDevices)
}

// DeviceDetails is Devices with all that lys-wm answers of each.
func (c *Client) DeviceDetails(ctx context.Context) ([]wmipc.DeviceDetails, error) {
	return state[[]wmipc.DeviceDetails](ctx, c, wmipc.KindDevices)
}

// Binds lists every bind of the loaded config, in config order.
func (c *Client) Binds(ctx context.Context) ([]wmipc.Bind, error) {
	return state[[]wmipc.Bind](ctx, c, wmipc.KindBinds)
}

// BindDetails is Binds with all that lys-wm answers of each.
func (c *Client) BindDetails(ctx context.Context) ([]wmipc.BindDetails, error) {
	return state[[]wmipc.BindDetails](ctx, c, wmipc.KindBinds)
}

// Submap is the submap in force, "" for the default binds.
func (c *Client) Submap(ctx context.Context) (string, error) {
	return state[string](ctx, c, wmipc.KindSubmap)
}

// Layout is the active keyboard layout.
func (c *Client) Layout(ctx context.Context) (wmipc.Layout, error) {
	return state[wmipc.Layout](ctx, c, wmipc.KindLayout)
}

// KeyboardLayouts are the keyboard's layouts in keymap order and the
// index of the active one.
func (c *Client) KeyboardLayouts(ctx context.Context) (wmipc.KeyboardLayouts, error) {
	return state[wmipc.KeyboardLayouts](ctx, c, wmipc.KindKeyboardLayouts)
}

// Locks is the state of the lock keys.
func (c *Client) Locks(ctx context.Context) (wmipc.Locks, error) {
	return state[wmipc.Locks](ctx, c, wmipc.KindLocks)
}

// ReducedMotion is whether animations.reduced_motion is in force.
func (c *Client) ReducedMotion(ctx context.Context) (bool, error) {
	return state[bool](ctx, c, wmipc.KindReducedMotion)
}

// Overview is whether the overview has input.
func (c *Client) Overview(ctx context.Context) (bool, error) {
	return state[bool](ctx, c, wmipc.KindOverview)
}

// ConfigProblems is what is wrong with the config file.
func (c *Client) ConfigProblems(ctx context.Context) (wmipc.ConfigProblems, error) {
	return state[wmipc.ConfigProblems](ctx, c, wmipc.KindConfigProblems)
}

// CastTarget is what the dynamic cast source shows.
func (c *Client) CastTarget(ctx context.Context) (wmipc.CastTarget, error) {
	return state[wmipc.CastTarget](ctx, c, wmipc.KindCastTarget)
}

// WorkspaceLayouts are the layouts of the numbered workspaces that hold
// a tiled or floating window, in workspace order.
func (c *Client) WorkspaceLayouts(ctx context.Context) ([]wmipc.WorkspaceLayout, error) {
	return state[[]wmipc.WorkspaceLayout](ctx, c, wmipc.KindWorkspaceLayouts)
}

// SetWorkspaceLayout builds l: its windows move to its workspace, on its
// output, the workspace's tree is rebuilt as l's and its floating
// windows take their rects. lys-wm refuses it, changing nothing, with
// wmipc.ErrLayoutStale when a window or the output l names is gone and
// with wmipc.ErrLayoutImpossible when l cannot be built.
func (c *Client) SetWorkspaceLayout(ctx context.Context, l wmipc.WorkspaceLayout) error {
	return command(ctx, c, wmipc.KindSetWorkspaceLayout, l)
}

// Dispatch runs the actions as binds would, in order in one pass of
// lys-wm's event loop; it stops at the first that fails, the ones before
// it applied.
func (c *Client) Dispatch(ctx context.Context, actions ...string) error {
	return c.dispatch(ctx, wmipc.DispatchParams{Actions: actions})
}

// DispatchOn is Dispatch on the window in place of the focused one, which
// keeps the focus. It fails with wmipc.ErrNotFound when the window is gone.
func (c *Client) DispatchOn(ctx context.Context, window wmipc.WindowID, actions ...string) error {
	return c.dispatch(ctx, wmipc.DispatchParams{Window: &window, Actions: actions})
}

func (c *Client) dispatch(ctx context.Context, params wmipc.DispatchParams) error {
	if len(params.Actions) == 0 {
		return about(wmipc.KindDispatch, errors.New("no action to run"))
	}
	return command(ctx, c, wmipc.KindDispatch, params)
}

// Reload has lys-wm read its config again and answers what of it was not
// applied. A config that lys-wm refuses is an error saying why, and the
// running one stays.
func (c *Client) Reload(ctx context.Context) (wmipc.ConfigProblems, error) {
	if err := c.Dispatch(ctx, wmipc.ActionReload); err != nil {
		return wmipc.ConfigProblems{}, err
	}
	return c.ConfigProblems(ctx)
}

// CreateOutput adds a virtual output and returns its name.
func (c *Client) CreateOutput(ctx context.Context, o wmipc.CreateOutputParams) (string, error) {
	created, err := query[wmipc.CreatedOutput](ctx, c, wmipc.KindCreateOutput, o, (*conn).answerWhileWorking)
	if err != nil {
		return "", err
	}
	if created.Name == "" {
		return "", about(wmipc.KindCreateOutput, errors.New("the answer names no output"))
	}
	return created.Name, nil
}

// RemoveOutput removes the virtual output name; its workspaces move as
// on an unplug.
func (c *Client) RemoveOutput(ctx context.Context, name string) error {
	return command(ctx, c, wmipc.KindRemoveOutput, wmipc.RemoveOutputParams{Name: name})
}

// OutputModes is what every connected output can show, one that is off too.
func (c *Client) OutputModes(ctx context.Context) ([]wmipc.OutputModes, error) {
	return state[[]wmipc.OutputModes](ctx, c, wmipc.KindOutputModes)
}

// SetOutput changes an output until lys-wm reads its config again. lys-wm
// refuses a change that no output would show the desktop after with
// wmipc.ErrNoOutputLit.
func (c *Client) SetOutput(ctx context.Context, change wmipc.SetOutputParams) error {
	return command(ctx, c, wmipc.KindSetOutput, change)
}

// OffersVirtualOutputs reports whether the running lys-wm makes virtual
// outputs: it asks for one without a mode, which a lys-wm that knows the
// request refuses.
func (c *Client) OffersVirtualOutputs(ctx context.Context) (bool, error) {
	err := command(ctx, c, wmipc.KindCreateOutput, wmipc.None{})
	switch {
	case err == nil:
		return false, about(wmipc.KindCreateOutput, errors.New("lys-wm made an output of no mode"))
	case errors.Is(err, wmipc.ErrUnknownRequest):
		return false, nil
	case errors.Is(err, wmipc.ErrInvalid):
		return true, nil
	}
	return false, err
}
