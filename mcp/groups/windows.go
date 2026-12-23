package groups

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/mcp"
)

type WMSource interface {
	Workspaces(ctx context.Context) ([]wmipc.Workspace, error)
	Windows(ctx context.Context) ([]wmipc.Window, error)
	ActiveWindow(ctx context.Context) (wmipc.Window, error)
	Dispatch(ctx context.Context, actions ...string) error
	Binds(ctx context.Context) ([]wmipc.Bind, error)
}

type WindowsGroup struct {
	wm WMSource
}

func NewWindowsGroup(wm WMSource) *WindowsGroup { return &WindowsGroup{wm: wm} }

func (g *WindowsGroup) Name() string              { return "windows" }
func (g *WindowsGroup) Resources() []mcp.Resource { return nil }

func (g *WindowsGroup) Tools() []mcp.Tool {
	dispatchTool := func(name, desc string, effect mcp.Effect, build func(json.RawMessage) (string, error)) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: effect,
			InputSchema: mcp.Schema(map[string]any{
				"id": mcp.Int("Window id"), "direction": mcp.Str("Direction: left, right, up, down"),
				"mode": mcp.Str("Mode"), "scope": mcp.Str("Scope"), "workspace": mcp.Str("Workspace target"),
				"factor": mcp.Str("Factor or mode"), "action": mcp.Str("Raw lys-wm action"),
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				action, err := build(raw)
				if err != nil {
					return mcp.Result{}, err
				}
				if err := g.wm.Dispatch(ctx, action); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"dispatched": action}}, nil
			},
		}
	}
	argString := func(raw json.RawMessage, key string) string {
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if v, ok := m[key].(string); ok {
			return v
		}
		if v, ok := m[key].(float64); ok {
			return strconv.FormatInt(int64(v), 10)
		}
		return ""
	}
	return []mcp.Tool{
		{
			Name: "windows.list", Description: "List mapped windows.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				ws, err := g.wm.Windows(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: ws}, nil
			},
		},
		{
			Name: "windows.workspaces", Description: "List workspaces.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				ws, err := g.wm.Workspaces(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: ws}, nil
			},
		},
		{
			Name: "windows.active", Description: "Read the focused window.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				w, err := g.wm.ActiveWindow(ctx)
				if errors.Is(err, wmipc.ErrNotFound) {
					return mcp.Result{Data: nil}, nil
				}
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: w}, nil
			},
		},
		dispatchTool("windows.focus", "Focus a window by id.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			id := argString(raw, "id")
			if id == "" {
				return "", errors.New("id is required")
			}
			return "focuswindow " + id, nil
		}),
		dispatchTool("windows.close", "Ask a window to close by id.", mcp.EffectDestructive, func(raw json.RawMessage) (string, error) {
			id := argString(raw, "id")
			if id == "" {
				return "", errors.New("id is required")
			}
			return "closewindow " + id, nil
		}),
		dispatchTool("windows.move", "Move the focused window in a direction.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			d := argString(raw, "direction")
			if d == "" {
				d = "right"
			}
			return "move " + d, nil
		}),
		dispatchTool("windows.float", "Toggle floating for the focused window.", mcp.EffectWrite, func(json.RawMessage) (string, error) {
			return "togglefloating", nil
		}),
		dispatchTool("windows.fullscreen", "Set fullscreen on, off or toggle.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			mode := argString(raw, "mode")
			if mode == "" {
				mode = "toggle"
			}
			return "fullscreen " + mode, nil
		}),
		dispatchTool("windows.minimize", "Minimize the focused window or one by id.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			id := argString(raw, "id")
			if id == "" {
				return "minimize", nil
			}
			return "minimize " + id, nil
		}),
		dispatchTool("windows.restore", "Restore a minimized window or the last minimized one.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			id := argString(raw, "id")
			if id == "" {
				return "restore", nil
			}
			return "restore " + id, nil
		}),
		dispatchTool("windows.switch_workspace", "Switch to a workspace.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			w := argString(raw, "workspace")
			if w == "" {
				return "", errors.New("workspace is required")
			}
			return "workspace " + w, nil
		}),
		dispatchTool("windows.overview", "Open, close or toggle the overview.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			mode := argString(raw, "mode")
			scope := argString(raw, "scope")
			action := "overview"
			if mode != "" {
				action += " " + mode
			}
			if scope != "" {
				if mode == "" {
					action += " toggle"
				}
				action += " " + scope
			}
			return action, nil
		}),
		dispatchTool("windows.zoom", "Zoom the output under the pointer.", mcp.EffectWrite, func(raw json.RawMessage) (string, error) {
			mode := argString(raw, "mode")
			if mode == "" {
				mode = "reset"
			}
			factor := argString(raw, "factor")
			if factor != "" {
				return "zoom " + mode + " " + factor, nil
			}
			return "zoom " + mode, nil
		}),
		dispatchTool("windows.dispatch", "Run any lys-wm dispatch action.", mcp.EffectDestructive, func(raw json.RawMessage) (string, error) {
			a := argString(raw, "action")
			if a == "" {
				return "", errors.New("action is required")
			}
			return a, nil
		}),
		{
			Name: "windows.keybindings", Description: "List configured keybindings.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				binds, err := g.wm.Binds(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: binds}, nil
			},
		},
	}
}
