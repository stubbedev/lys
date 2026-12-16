package groups

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
)

type SettingsService interface {
	Sections(context.Context) ([]string, error)
	Get(context.Context, string) (any, error)
	Default(context.Context, string) (any, error)
	Set(context.Context, string, any) error
	Reset(context.Context, string) (bool, error)
	ResetAll(context.Context) error
}

type SettingsGroup struct {
	svc SettingsService
}

func NewSettingsGroup(svc SettingsService) *SettingsGroup { return &SettingsGroup{svc: svc} }

func (g *SettingsGroup) Name() string              { return "settings" }
func (g *SettingsGroup) Resources() []mcp.Resource { return nil }

func (g *SettingsGroup) Tools() []mcp.Tool {
	pathTool := func(name, desc string, effect mcp.Effect, fn func(ctx context.Context, path string) (mcp.Result, error)) mcp.Tool {
		return mcp.Tool{
			Name: name, Description: desc, Effect: effect,
			InputSchema: mcp.Schema(map[string]any{"path": mcp.Str("Dot-separated config path")}, "path"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path string `json:"path"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Path == "" {
					return mcp.Result{}, errors.New("path is required")
				}
				return fn(ctx, a.Path)
			},
		}
	}
	return []mcp.Tool{
		{
			Name: "settings.sections", Description: "List lys-shell configuration sections.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				sections, err := g.svc.Sections(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: sections}, nil
			},
		},
		pathTool("settings.get", "Read the effective value at a lys-shell config path.", mcp.EffectRead, func(ctx context.Context, path string) (mcp.Result, error) {
			value, err := g.svc.Get(ctx, path)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"path": path, "value": value}}, nil
		}),
		pathTool("settings.default", "Read the built-in default at a lys-shell config path.", mcp.EffectRead, func(ctx context.Context, path string) (mcp.Result, error) {
			value, err := g.svc.Default(ctx, path)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"path": path, "value": value}}, nil
		}),
		{
			Name: "settings.set", Description: "Set a runtime override at a lys-shell config path.",
			Effect: mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{
				"path": mcp.Str("Dot-separated config path"), "value": map[string]any{"description": "Value as YAML or JSON"},
			}, "path", "value"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					Path string `json:"path"`
				}
				_ = json.Unmarshal(raw, &a)
				return "set setting " + a.Path
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Path  string          `json:"path"`
					Value json.RawMessage `json:"value"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Path == "" {
					return mcp.Result{}, errors.New("path is required")
				}
				if len(a.Value) == 0 {
					return mcp.Result{}, errors.New("value is required")
				}
				value := config.ParseCLIValue(string(a.Value))
				if err := g.svc.Set(ctx, a.Path, value); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"path": a.Path, "value": value}}, nil
			},
		},
		pathTool("settings.reset", "Drop the runtime override at a lys-shell config path.", mcp.EffectWrite, func(ctx context.Context, path string) (mcp.Result, error) {
			cleared, err := g.svc.Reset(ctx, path)
			if err != nil {
				return mcp.Result{}, err
			}
			return mcp.Result{Data: map[string]any{"path": path, "cleared": cleared}}, nil
		}),
		{
			Name: "settings.reset_all", Description: "Drop every runtime override and remove runtime.yaml.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.ResetAll(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"reset": true}}, nil
			},
		},
	}
}
