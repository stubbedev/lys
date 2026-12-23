package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// launcherSources are the launcher's sources a client gets every row of.
// The rows of SearchSystem and SearchScripts and the apps of SearchApps
// follow the rules of another tool. The other sources list what a group of its own serves under
// its own rules (mail, files, windows, the vault), which a client must not
// get around here.
var launcherSources = []config.LauncherSearchProvider{
	config.SearchApps, config.SearchCharacters, config.SearchEmoji, config.SearchLinks, config.SearchSettings,
}

// systemRoutes are the session tools that do what the rows of SearchSystem
// do. The launcher asks before it ends the session, which it cannot for a
// client: the tool does it in its place.
var systemRoutes = map[string]mcp.Route{
	rowid.SystemLock:       {Tool: "session_lock"},
	rowid.SystemSwitchUser: {Tool: "session_lock"},
	rowid.SystemSuspend:    {Tool: "session_suspend"},
	rowid.SystemLogout:     {Tool: "session_logout", Replaces: true},
	rowid.SystemReboot:     {Tool: "session_reboot", Replaces: true},
	rowid.SystemShutdown:   {Tool: "session_shutdown", Replaces: true},
}

// appOf is the id of the app that the row id names starts, false for a row
// that starts none.
func appOf(id rowid.ID) (string, bool) {
	source, entry, _ := id.Split()
	desktopID, ok := strings.CutPrefix(entry, rowid.AppEntry)
	return desktopentry.AppIDOf(desktopID), ok && source == config.SearchApps
}

// scriptOf is the user's script that the row id names runs, false for a row
// that runs none.
func scriptOf(id rowid.ID) (string, bool) {
	source, entry, _ := id.Split()
	return entry, source == config.SearchScripts
}

// systemRouteOf is the route of the row of SearchSystem that id names, nil
// for another row.
func systemRouteOf(id rowid.ID) *mcp.Route {
	source, entry, _ := id.Split()
	if route, ok := systemRoutes[entry]; ok && source == config.SearchSystem {
		return &route
	}
	return nil
}

// offered reports whether a client under p gets the row id names.
func offered(p mcp.Policy, id rowid.ID) bool {
	if app, ok := appOf(id); ok {
		return p.Settings.ToolAllowed(launchTool) && p.AppAllowed(app)
	}
	if _, ok := scriptOf(id); ok {
		return p.Settings.ToolAllowed(runTool)
	}
	if route := systemRouteOf(id); route != nil {
		return p.Settings.ToolAllowed(route.Tool)
	}
	source, _, _ := id.Split()
	return slices.Contains(launcherSources, source)
}

// runRoute is the call of another group's tool that running a row amounts
// to.
func runRoute(raw json.RawMessage) (*mcp.Route, error) {
	id, err := targetOf(raw)
	if err != nil {
		return nil, err
	}
	if app, ok := appOf(id); ok {
		return lending(launchTool, launchArgs{App: app})
	}
	if script, ok := scriptOf(id); ok {
		return lending(runTool, commandArgs{Command: script})
	}
	return systemRouteOf(id), nil
}

// lending is the route whose tool only lends its rules for args.
func lending(tool string, args any) (*mcp.Route, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, fmt.Errorf("route to %s: %w", tool, err)
	}
	return &mcp.Route{Tool: tool, Args: raw}, nil
}

type runArgs struct {
	Row string `json:"row"`
}

// targetOf is the row that the arguments of launcher.run name.
func targetOf(raw json.RawMessage) (rowid.ID, error) {
	var a runArgs
	if err := decodeInto(raw, &a); err != nil {
		return "", err
	}
	if a.Row == "" {
		return "", errors.New("row is required")
	}
	return rowid.ParseTarget(a.Row)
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
			Effect: op.Read,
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
				p := mcp.PolicyOf(ctx)
				rows = slices.DeleteFunc(rows, func(r launcherbus.Row) bool { return !offered(p, rowid.ID(r.ID)) })
				return mcp.Result{Data: rows[:min(len(rows), int(capped(a.Limit, 20, 100)))]}, nil
			},
		},
		{
			Name: "launcher.run", Description: "Run the default action of a launcher row by its source/row id. An app follows the rules of apps.launch, a script those of apps.run, a system command those of the session tools.",
			Effect:      op.Destructive,
			InputSchema: mcp.Schema(map[string]any{"row": mcp.Str("Row id as <source>/<row> or a lys-launcher:// link")}, "row"),
			Route:       runRoute,
			Summary: func(raw json.RawMessage) string {
				var a runArgs
				_ = json.Unmarshal(raw, &a)
				return "run launcher row " + a.Row
			},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				id, err := targetOf(raw)
				if err != nil {
					return mcp.Result{}, err
				}
				if !offered(mcp.PolicyOf(ctx), id) {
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
			Effect: op.Read,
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
			Effect:      op.Destructive,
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
