package groups

import (
	"context"
	"encoding/json"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/sni"
)

type TrayItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Icon     string `json:"icon,omitempty"`
	MenuPath string `json:"menu_path,omitempty"`
}

type TrayMenu struct {
	ID        int32      `json:"id"`
	Label     string     `json:"label"`
	Enabled   bool       `json:"enabled"`
	Separator bool       `json:"separator,omitempty"`
	Children  []TrayMenu `json:"children,omitempty"`
}

type TrayService interface {
	Items(context.Context) ([]TrayItem, error)
	Activate(context.Context, string) error
	Menu(context.Context, string) (TrayMenu, error)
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
			Name: "tray.menus", Description: "Read a tray item's menu.",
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

type RealTray struct {
	conn *dbus.Conn
}

func NewRealTray(conn *dbus.Conn) *RealTray { return &RealTray{conn: conn} }

func (r *RealTray) find(ctx context.Context, id string) (sni.Item, error) {
	items, err := sni.Registered(ctx, r.conn)
	if err != nil && len(items) == 0 {
		return sni.Item{}, err
	}
	for _, it := range items {
		if it.ID == id || it.Key() == id {
			return it, nil
		}
	}
	return sni.Item{}, mcp.Unknown("tray item", id)
}

func (r *RealTray) Items(ctx context.Context) ([]TrayItem, error) {
	items, err := sni.Registered(ctx, r.conn)
	if err != nil && len(items) == 0 {
		return nil, err
	}
	out := make([]TrayItem, len(items))
	for i, it := range items {
		icon := it.IconName
		if icon == "" {
			icon = it.Tooltip.IconName
		}
		out[i] = TrayItem{ID: it.ID, Title: it.Title, Status: string(it.Status), Icon: icon, MenuPath: it.MenuPath}
	}
	return out, nil
}

func (r *RealTray) Activate(ctx context.Context, id string) error {
	it, err := r.find(ctx, id)
	if err != nil {
		return err
	}
	return (&sni.Actions{}).Activate(ctx, it, 0, 0)
}

func convertMenu(m sni.MenuItem) TrayMenu {
	out := TrayMenu{ID: m.ID, Label: m.Text(), Enabled: m.Enabled, Separator: m.Separator}
	for _, c := range m.Children {
		out.Children = append(out.Children, convertMenu(c))
	}
	return out
}

func (r *RealTray) Menu(ctx context.Context, id string) (TrayMenu, error) {
	it, err := r.find(ctx, id)
	if err != nil {
		return TrayMenu{}, err
	}
	a := &sni.Actions{}
	_ = dbusx.PropertiesInterface
	menu, err := actionsMenu(ctx, a, r.conn, it)
	if err != nil {
		return TrayMenu{}, err
	}
	return convertMenu(menu), nil
}

func actionsMenu(ctx context.Context, a *sni.Actions, conn *dbus.Conn, it sni.Item) (sni.MenuItem, error) {
	_ = conn
	return a.MenuLayout(ctx, it)
}

func (r *RealTray) Invoke(ctx context.Context, id string, entry int32) error {
	it, err := r.find(ctx, id)
	if err != nil {
		return err
	}
	return (&sni.Actions{}).MenuClicked(ctx, it, entry)
}
