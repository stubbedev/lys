package groups

import (
	"context"
	"encoding/json"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

type TrayService interface {
	Items(context.Context) ([]trayipc.Item, error)
	Activate(context.Context, string) error
	Menu(context.Context, string) ([]trayipc.Entry, error)
	Invoke(context.Context, string, int32) error
}

type TrayGroup struct {
	svc TrayService
}

func NewTrayGroup(svc TrayService) *TrayGroup { return &TrayGroup{svc: svc} }

func (g *TrayGroup) Name() string              { return "tray" }
func (g *TrayGroup) Resources() []mcp.Resource { return nil }

func (g *TrayGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "tray.items", Description: "List status notifier tray items.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				items, err := g.svc.Items(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: items}, nil
			},
		},
		{
			Name: "tray.activate", Description: "Activate a tray item by id.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Str("Tray item id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID string `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.Activate(ctx, a.ID); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"activated": a.ID}}, nil
			},
		},
		{
			Name: "tray.menus", Description: "Read a tray item's menu: its entries, each before those whose parent it is.",
			Effect:      mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Str("Tray item id")}, "id"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID string `json:"id"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				menu, err := g.svc.Menu(ctx, a.ID)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: menu}, nil
			},
		},
		{
			Name: "tray.invoke_menu", Description: "Invoke a tray menu entry by item id and menu entry id.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"id": mcp.Str("Tray item id"), "entry": mcp.Int("Menu entry id")}, "id", "entry"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					ID    string `json:"id"`
					Entry int32  `json:"entry"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.svc.Invoke(ctx, a.ID, a.Entry); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"invoked": a.Entry}}, nil
			},
		},
	}
}
