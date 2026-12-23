package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/outputs"
	"github.com/stubbedev/lys/mcp"
)

type DisplayMode struct {
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	RefreshMHz int  `json:"refresh_mhz"`
	Preferred  bool `json:"preferred,omitempty"`
}

type DisplayRow struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Make        string        `json:"make,omitempty"`
	Model       string        `json:"model,omitempty"`
	Serial      string        `json:"serial,omitempty"`
	Enabled     bool          `json:"enabled"`
	Primary     bool          `json:"primary,omitempty"`
	MirrorOf    string        `json:"mirror_of,omitempty"`
	X           int           `json:"x"`
	Y           int           `json:"y"`
	Scale       float64       `json:"scale"`
	Rotation    string        `json:"rotation"`
	Mode        *DisplayMode  `json:"mode,omitempty"`
	Modes       []DisplayMode `json:"modes,omitempty"`
}

type DisplaysService interface {
	View(context.Context) (outputs.View, error)
	Edit(context.Context, string, outputs.Edit) error
	Mirror(context.Context, string, string) error
	Unmirror(context.Context, string) error
	MakePrimary(context.Context, string) error
	ClearPrimary(context.Context) error
}

type DisplaysGroup struct {
	svc DisplaysService
}

func NewDisplaysGroup(svc DisplaysService) *DisplaysGroup { return &DisplaysGroup{svc: svc} }

func (g *DisplaysGroup) Name() string              { return "displays" }
func (g *DisplaysGroup) Resources() []mcp.Resource { return nil }

func displayModes(modes []outputs.Mode) []DisplayMode {
	out := make([]DisplayMode, len(modes))
	for i, m := range modes {
		out[i] = DisplayMode{Width: m.Width, Height: m.Height, RefreshMHz: m.RefreshMHz, Preferred: m.Preferred}
	}
	return out
}

func transformName(t outputs.Transform) string {
	switch t {
	case outputs.Rotate90:
		return "90"
	case outputs.Rotate180:
		return "180"
	case outputs.Rotate270:
		return "270"
	case outputs.Flipped:
		return "flipped"
	case outputs.Flipped90:
		return "flipped90"
	case outputs.Flipped180:
		return "flipped180"
	case outputs.Flipped270:
		return "flipped270"
	}
	return "normal"
}

func parseTransform(raw string) (outputs.Transform, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "normal", "0", "none":
		return outputs.Normal, nil
	case "90", "rotate90":
		return outputs.Rotate90, nil
	case "180", "rotate180":
		return outputs.Rotate180, nil
	case "270", "rotate270":
		return outputs.Rotate270, nil
	case "flipped":
		return outputs.Flipped, nil
	case "flipped90":
		return outputs.Flipped90, nil
	case "flipped180":
		return outputs.Flipped180, nil
	case "flipped270":
		return outputs.Flipped270, nil
	}
	return 0, fmt.Errorf("unknown rotation %q", raw)
}

func displayRows(v outputs.View) []DisplayRow {
	roles := map[string]struct {
		mirror  string
		primary bool
	}{}
	for _, o := range v.Outputs {
		roles[o.Name] = struct {
			mirror  string
			primary bool
		}{mirror: o.MirrorOf, primary: o.Primary}
	}
	seen := map[string]bool{}
	out := make([]DisplayRow, 0, len(v.Heads)+len(v.Outputs))
	for _, h := range v.Heads {
		seen[h.Name] = true
		r := DisplayRow{
			Name: h.Name, Description: h.Description, Make: h.Make, Model: h.Model, Serial: h.Serial,
			Enabled: h.Enabled, X: h.X, Y: h.Y, Scale: h.Scale, Rotation: transformName(h.Transform),
			Modes: displayModes(h.Modes),
		}
		if role, ok := roles[h.Name]; ok {
			r.Primary = role.primary
			r.MirrorOf = role.mirror
		}
		if m, ok := h.CurrentMode(); ok {
			r.Mode = &DisplayMode{Width: m.Width, Height: m.Height, RefreshMHz: m.RefreshMHz, Preferred: m.Preferred}
		}
		out = append(out, r)
	}
	for _, o := range v.Outputs {
		if seen[o.Name] || o.MirrorOf == "" {
			continue
		}
		out = append(out, DisplayRow{
			Name: o.Name, Description: o.Description, Enabled: true, Primary: o.Primary,
			MirrorOf: o.MirrorOf, Scale: o.Scale,
			Mode: &DisplayMode{Width: o.Mode.Width, Height: o.Mode.Height, RefreshMHz: int(o.Mode.RefreshMHz)},
		})
	}
	return out
}

func findHead(v outputs.View, name string) (outputs.Head, bool) {
	i := slices.IndexFunc(v.Heads, func(h outputs.Head) bool { return h.Name == name })
	if i < 0 {
		return outputs.Head{}, false
	}
	return v.Heads[i], true
}

func (g *DisplaysGroup) Tools() []mcp.Tool {
	editTool := func(name, desc string, extra map[string]any, build func(outputs.View, json.RawMessage) (string, outputs.Edit, error)) mcp.Tool {
		props := map[string]any{"output": mcp.Str("Output connector name")}
		maps.Copy(props, extra)
		return mcp.Tool{
			Name: name, Description: desc, Effect: op.Write, InputSchema: mcp.Schema(props, "output"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				v, err := g.svc.View(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				output, edit, err := build(v, raw)
				if err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.Edit(ctx, output, edit); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"output": output, "updated": true}}, nil
			},
		}
	}
	return []mcp.Tool{
		{
			Name: "displays.list", Description: "List compositor outputs with their modes, scale, rotation and roles.",
			Effect:      op.Read,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				v, err := g.svc.View(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: displayRows(v)}, nil
			},
		},
		editTool("displays.set_mode", "Enable an output and set its mode.", map[string]any{
			"width": mcp.Int("Mode width"), "height": mcp.Int("Mode height"), "refresh": mcp.Int("Refresh rate in millihertz"),
		}, func(v outputs.View, raw json.RawMessage) (string, outputs.Edit, error) {
			var a struct {
				Output  string `json:"output"`
				Width   int    `json:"width"`
				Height  int    `json:"height"`
				Refresh int    `json:"refresh"`
			}
			if err := decodeInto(raw, &a); err != nil {
				return "", nil, err
			}
			if a.Output == "" || a.Width <= 0 || a.Height <= 0 {
				return "", nil, errors.New("output, width and height are required")
			}
			head, ok := findHead(v, a.Output)
			if !ok {
				return "", nil, mcp.Unknown("output", a.Output)
			}
			mode, ok := modeOf(head.Modes, a.Width, a.Height, a.Refresh)
			if !ok {
				return "", nil, fmt.Errorf("output %s has no %dx%d mode", a.Output, a.Width, a.Height)
			}
			return a.Output, func(_ outputs.Head, s outputs.Setting) outputs.Setting {
				s.Enabled = true
				s.Mode = mode
				if s.Scale == 0 {
					s.Scale = 1
				}
				return s
			}, nil
		}),
		editTool("displays.set_scale", "Set an output's scale factor.", map[string]any{
			"scale": map[string]any{"type": "number", "description": "Scale factor"},
		}, func(_ outputs.View, raw json.RawMessage) (string, outputs.Edit, error) {
			var a struct {
				Output string  `json:"output"`
				Scale  float64 `json:"scale"`
			}
			if err := decodeInto(raw, &a); err != nil {
				return "", nil, err
			}
			if a.Output == "" {
				return "", nil, errors.New("output is required")
			}
			if a.Scale <= 0 || a.Scale > 4 {
				return "", nil, errors.New("scale must be greater than 0 and at most 4")
			}
			return a.Output, outputs.Scale(a.Scale), nil
		}),
		editTool("displays.set_rotation", "Set an output's rotation: normal, 90, 180, 270 or a flipped variant.", map[string]any{
			"rotation": mcp.Str("Rotation"),
		}, func(_ outputs.View, raw json.RawMessage) (string, outputs.Edit, error) {
			var a struct {
				Output   string `json:"output"`
				Rotation string `json:"rotation"`
			}
			if err := decodeInto(raw, &a); err != nil {
				return "", nil, err
			}
			if a.Output == "" {
				return "", nil, errors.New("output is required")
			}
			transform, err := parseTransform(a.Rotation)
			if err != nil {
				return "", nil, err
			}
			return a.Output, outputs.Rotate(transform), nil
		}),
		editTool("displays.set_enabled", "Turn an output on or off.", map[string]any{
			"enabled": mcp.Bool("On or off"),
		}, func(_ outputs.View, raw json.RawMessage) (string, outputs.Edit, error) {
			var a struct {
				Output  string `json:"output"`
				Enabled bool   `json:"enabled"`
			}
			if err := decodeInto(raw, &a); err != nil {
				return "", nil, err
			}
			if a.Output == "" {
				return "", nil, errors.New("output is required")
			}
			if a.Enabled {
				return a.Output, outputs.TurnOn(), nil
			}
			return a.Output, outputs.TurnOff(), nil
		}),
		{
			Name: "displays.mirror", Description: "Make one output mirror another on lys-wm.",
			Effect:      op.Write,
			InputSchema: mcp.Schema(map[string]any{"output": mcp.Str("Mirror output"), "source": mcp.Str("Source output")}, "output", "source"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Output string `json:"output"`
					Source string `json:"source"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Output == "" || a.Source == "" {
					return mcp.Result{}, errors.New("output and source are required")
				}
				if err := g.svc.Mirror(ctx, a.Output, a.Source); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"output": a.Output, "mirror_of": a.Source}}, nil
			},
		},
		{
			Name: "displays.unmirror", Description: "Stop an output mirroring another on lys-wm.",
			Effect:      op.Write,
			InputSchema: mcp.Schema(map[string]any{"output": mcp.Str("Output")}, "output"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Output string `json:"output"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Output == "" {
					return mcp.Result{}, errors.New("output is required")
				}
				if err := g.svc.Unmirror(ctx, a.Output); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"output": a.Output, "unmirrored": true}}, nil
			},
		},
		{
			Name: "displays.set_primary", Description: "Make an output primary on lys-wm, or clear the primary output when empty.",
			Effect:      op.Write,
			InputSchema: mcp.Schema(map[string]any{"output": mcp.Str("Output; empty clears primary")}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Output string `json:"output"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Output == "" {
					if err := g.svc.ClearPrimary(ctx); err != nil {
						return mcp.Result{}, err
					}
					return mcp.Result{Data: map[string]any{"primary": ""}}, nil
				}
				if err := g.svc.MakePrimary(ctx, a.Output); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"primary": a.Output}}, nil
			},
		},
	}
}

func modeOf(modes []outputs.Mode, width, height, refresh int) (outputs.Mode, bool) {
	for _, m := range modes {
		if m.Width != width || m.Height != height {
			continue
		}
		if refresh != 0 && m.RefreshMHz != refresh {
			continue
		}
		return m, true
	}
	return outputs.Mode{}, false
}
