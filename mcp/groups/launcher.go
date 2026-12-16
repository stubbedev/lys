package groups

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/stubbedev/lys/mcp"
)

type LauncherRow struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Section  string `json:"section,omitempty"`
}

type LauncherRunResult struct {
	Action  string `json:"action"`
	Message string `json:"message,omitempty"`
}

type LauncherService interface {
	Search(context.Context, string, int) ([]LauncherRow, error)
	Run(context.Context, string) (LauncherRunResult, error)
	History(context.Context, string) ([]string, error)
	ClearHistory(context.Context) error
}

type LauncherGroup struct {
	svc LauncherService
}

func NewLauncherGroup(svc LauncherService) *LauncherGroup { return &LauncherGroup{svc: svc} }

func (g *LauncherGroup) Name() string              { return "launcher" }
func (g *LauncherGroup) Resources() []mcp.Resource { return nil }

func (g *LauncherGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "launcher.search", Description: "Search the launcher's configured sources and return rows with their runnable ids.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"query": mcp.Str("Search text"), "limit": mcp.Int("Count"),
			}, "query"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Query string `json:"query"`
					Limit uint32 `json:"limit"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				limit := capped(a.Limit, 20, 100)
				rows, err := g.svc.Search(ctx, a.Query, int(limit))
				if err != nil {
					return mcp.Result{}, err
				}
				if len(rows) > int(limit) {
					rows = rows[:limit]
				}
				return mcp.Result{Data: rows}, nil
			},
		},
		{
			Name: "launcher.run", Description: "Run the default action of a launcher row by its source/row id.",
			Effect:      mcp.EffectWrite,
			InputSchema: mcp.Schema(map[string]any{"row": mcp.Str("Row id as <source>/<row> or a lys-launcher:// link")}, "row"),
			Summary: func(raw json.RawMessage) string {
				var a struct {
					Row string `json:"row"`
				}
				_ = json.Unmarshal(raw, &a)
				return "run launcher row " + a.Row
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Row string `json:"row"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if a.Row == "" {
					return mcp.Result{}, errors.New("row is required")
				}
				result, err := g.svc.Run(ctx, a.Row)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: result}, nil
			},
		},
		{
			Name: "launcher.history", Description: "List the recent launch history of a launcher mode.",
			Effect: mcp.EffectRead,
			InputSchema: mcp.Schema(map[string]any{
				"mode": mcp.Str("Mode name, default drun"), "limit": mcp.Int("Count"), "cursor": mcp.Str("Page cursor"),
			}),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a struct {
					Mode   string `json:"mode"`
					Limit  uint32 `json:"limit"`
					Cursor string `json:"cursor"`
				}
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				mode := a.Mode
				if mode == "" {
					mode = "drun"
				}
				items, err := g.svc.History(ctx, mode)
				if err != nil {
					return mcp.Result{}, err
				}
				page, err := pageSlice(items, capped(a.Limit, 50, 200), a.Cursor)
				if err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: page}, nil
			},
		},
		{
			Name: "launcher.clear_history", Description: "Forget every launch in the launcher history.",
			Effect:      mcp.EffectDestructive,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				if err := g.svc.ClearHistory(ctx); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"cleared": true}}, nil
			},
		},
	}
}
