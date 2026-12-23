package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// launcherSources are the launcher's sources a client gets rows of. The
// others list what a group of its own serves under its own rules (mail,
// files, windows, the vault), which a client must not get around here.
var launcherSources = []config.LauncherSearchProvider{
	config.SearchApps, config.SearchCharacters, config.SearchEmoji, config.SearchLinks, config.SearchScripts,
	config.SearchSettings, config.SearchSystem,
}

// offered reports whether id names a row of launcherSources.
func offered(id rowid.ID) bool {
	source, _, ok := id.Split()
	return ok && slices.Contains(launcherSources, source)
}

type LauncherGroup struct {
	svc launcherbus.Launcher
}

func NewLauncherGroup(svc launcherbus.Launcher) *LauncherGroup { return &LauncherGroup{svc: svc} }

func (g *LauncherGroup) Name() string              { return "launcher" }
func (g *LauncherGroup) Resources() []mcp.Resource { return nil }

func (g *LauncherGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "launcher.search", Description: "Search the launcher's apps, commands, scripts, links, settings pages and characters and return rows with their runnable ids.",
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
				rows, err := g.svc.Search(ctx, a.Query, launcherbus.All)
				if err != nil {
					return mcp.Result{}, err
				}
				rows = slices.DeleteFunc(rows, func(r launcherbus.Row) bool { return !offered(rowid.ID(r.ID)) })
				return mcp.Result{Data: rows[:min(len(rows), int(capped(a.Limit, 20, 100)))]}, nil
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
				id, err := rowid.ParseTarget(a.Row)
				if err != nil {
					return mcp.Result{}, err
				}
				if !offered(id) {
					return mcp.Result{}, fmt.Errorf("launcher row %s is unknown", id)
				}
				result, err := g.svc.Run(ctx, string(id))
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
				"mode": mcp.Str("Mode name, default drun"), "limit": mcp.Int("Count"), "cursor": cursorArg,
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
