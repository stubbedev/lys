package mcp

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// launcherNoun is the noun whose operations reach what other tools do, by the
// rows that the launcher finds.
const launcherNoun = "launcher"

const (
	rowTool = "launcher_run"
	rowArg  = "row"
	// startTool starts an app, and commandTool runs a command.
	startTool   = "app_start"
	commandTool = "app_run"
	lockTool    = "session_lock"
)

// rowSources are the launcher's sources that a client gets every row of. The
// rows of SearchSystem and SearchScripts and the apps of SearchApps follow the
// rules of another tool. The other sources list what a group of its own serves
// under its own rules (mail, files, windows, the vault), which a client must
// not get around here.
var rowSources = [...]config.LauncherSearchProvider{
	config.SearchApps, config.SearchCharacters, config.SearchEmoji, config.SearchLinks, config.SearchSettings,
}

// systemRoutes are the session tools that do what the rows of SearchSystem
// do. The launcher asks before it ends the session, which it cannot for a
// client: the tool does it in its place.
var systemRoutes = map[string]Route{
	rowid.SystemLock:       {Tool: lockTool},
	rowid.SystemSwitchUser: {Tool: lockTool},
	rowid.SystemSuspend:    {Tool: "session_suspend"},
	rowid.SystemLogout:     {Tool: "session_logout", Replaces: true},
	rowid.SystemReboot:     {Tool: "session_reboot", Replaces: true},
	rowid.SystemShutdown:   {Tool: "session_shutdown", Replaces: true},
}

// appOf is the id of the app that the row starts, false for a row that starts
// none.
func appOf(row rowid.ID) (string, bool) {
	source, entry, _ := row.Split()
	desktopID, ok := strings.CutPrefix(entry, rowid.AppEntry)
	return desktopentry.AppIDOf(desktopID), ok && source == config.SearchApps
}

// rowRoute is the call of another tool that running the row amounts to, nil
// for none.
func rowRoute(row rowid.ID) (*Route, error) {
	if app, ok := appOf(row); ok {
		return lending(startTool, map[string]any{"app": app})
	}
	source, entry, _ := row.Split()
	switch source {
	case config.SearchScripts:
		return lending(commandTool, map[string]any{"command": []string{entry}})
	case config.SearchSystem:
		if route, ok := systemRoutes[entry]; ok {
			return &route, nil
		}
	}
	return nil, nil
}

// lending is the route whose tool only lends its rules for args.
func lending(tool string, args map[string]any) (*Route, error) {
	raw, err := op.JSON(args)
	return &Route{Tool: tool, Args: raw}, err
}

// routeOf is the call of another tool that a call amounts to, nil for none.
func routeOf(tool string, args json.RawMessage) (*Route, error) {
	if tool != rowTool {
		return nil, nil
	}
	var a map[string]string
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	row, err := rowid.ParseTarget(a[rowArg])
	if err != nil {
		return nil, op.Errorf(op.Misused, "%w", err)
	}
	return rowRoute(row)
}

// RowAllowed reports whether a client gets the row of the launcher that name,
// its id or a link to it, is for.
func (p Policy) RowAllowed(name string) bool {
	row, err := rowid.ParseTarget(name)
	if err != nil {
		return false
	}
	if app, ok := appOf(row); ok && !p.AppAllowed(app) {
		return false
	}
	route, err := rowRoute(row)
	if err != nil {
		return false
	}
	if route != nil {
		return p.Settings.ToolAllowed(route.Tool)
	}
	source, _, _ := row.Split()
	return slices.Contains(rowSources[:], source)
}
