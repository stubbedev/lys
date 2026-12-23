package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
)

type AppAction struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AppInfo struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Comment string      `json:"comment,omitempty"`
	Icon    string      `json:"icon,omitempty"`
	Actions []AppAction `json:"actions,omitempty"`
}

type AppsService interface {
	List(context.Context) ([]AppInfo, error)
	Launch(context.Context, string, string, []string) error
	RunCommand(context.Context, string) error
}

type AppsGroup struct {
	apps AppsService
}

func NewAppsGroup(apps AppsService) *AppsGroup { return &AppsGroup{apps: apps} }

func (g *AppsGroup) Name() string              { return "apps" }
func (g *AppsGroup) Resources() []mcp.Resource { return nil }

func (g *AppsGroup) Tools() []mcp.Tool {
	return []mcp.Tool{
		{
			Name: "apps.list", Description: "List desktop entries and their actions.",
			Effect:      op.Read,
			InputSchema: mcp.Schema(map[string]any{}),
			Call: func(ctx context.Context, _ json.RawMessage) (mcp.Result, error) {
				apps, err := g.apps.List(ctx)
				if err != nil {
					return mcp.Result{}, err
				}
				p := mcp.PolicyOf(ctx)
				out := make([]AppInfo, 0, len(apps))
				for _, a := range apps {
					if p.AppAllowed(a.ID) {
						out = append(out, a)
					}
				}
				return mcp.Result{Data: out}, nil
			},
		},
		{
			Name: launchTool, Description: "Launch an app with files or URLs, or one of its actions.",
			Effect: op.Write,
			InputSchema: mcp.Schema(map[string]any{
				"app": mcp.Str("Desktop app id"), "targets": mcp.Strings("Files or URLs"),
				"action": mcp.Str("Desktop action id"),
			}, "app"),
			ScopeArgs: map[string]op.Scope{"app": "app"},
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a launchArgs
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.apps.Launch(ctx, a.App, a.Action, a.Targets); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"launched": a.App, "action": a.Action}}, nil
			},
		},
		{
			Name: runTool, Description: "Run a command through the user's shell, detached.",
			Effect:      op.Destructive,
			InputSchema: mcp.Schema(map[string]any{"command": mcp.Str("Shell command")}, "command"),
			Call: func(ctx context.Context, raw json.RawMessage) (mcp.Result, error) {
				var a commandArgs
				if err := decodeInto(raw, &a); err != nil {
					return mcp.Result{}, err
				}
				if err := g.apps.RunCommand(ctx, a.Command); err != nil {
					return mcp.Result{}, err
				}
				return mcp.Result{Data: map[string]any{"started": true}}, nil
			},
		},
	}
}

// launchTool is the tool that starts an app.
const launchTool = "apps.launch"

type launchArgs struct {
	App     string   `json:"app"`
	Targets []string `json:"targets,omitempty"`
	Action  string   `json:"action,omitempty"`
}

// runTool is the tool that runs a command.
const runTool = "apps.run"

type commandArgs struct {
	Command string `json:"command"`
}

type RealApps struct {
	resolver func() opener.Resolver
	spawner  *spawn.Spawner
}

func NewRealApps() *RealApps {
	var res opener.Resolver
	var once bool
	r := &RealApps{spawner: spawn.New()}
	r.resolver = func() opener.Resolver {
		if !once {
			res = opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
			once = true
		}
		return res
	}
	return r
}

func (r *RealApps) List(context.Context) ([]AppInfo, error) {
	res := r.resolver()
	apps := res.All()
	out := make([]AppInfo, 0, len(apps))
	for _, a := range apps {
		info := AppInfo{ID: a.AppID(), Name: a.DisplayName(), Comment: a.Comment(), Icon: a.Icon()}
		for _, id := range a.Actions() {
			info.Actions = append(info.Actions, AppAction{ID: id, Name: a.ActionName(id)})
		}
		out = append(out, info)
	}
	return out, nil
}

func (r *RealApps) find(id string) (desktopentry.App, error) {
	res := r.resolver()
	for _, candidate := range desktopentry.FileIDsOf(id) {
		if a, ok := res.App(candidate); ok {
			return a, nil
		}
	}
	return desktopentry.App{}, mcp.Unknown("app", id)
}

func (r *RealApps) launchContext() desktopentry.LaunchContext {
	return desktopentry.LaunchContext{
		Spawner:  r.spawner,
		Terminal: func() (string, error) { return terminal.Detect("", os.Getenv) },
	}
}

func (r *RealApps) Launch(ctx context.Context, id, action string, targets []string) error {
	app, err := r.find(id)
	if err != nil {
		return err
	}
	lc := r.launchContext()
	if action != "" {
		return app.LaunchAction(action, lc)
	}
	if len(targets) == 0 {
		return app.Launch(lc)
	}
	uris := make([]string, len(targets))
	for i, target := range targets {
		parsed, err := opener.ParseTarget(target)
		if err != nil {
			return fmt.Errorf("target %q: %w", target, err)
		}
		uris[i] = parsed.URI()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return app.OpenAll(uris, lc)
}

func (r *RealApps) RunCommand(ctx context.Context, command string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if command == "" {
		return errors.New("apps: empty command")
	}
	return r.spawner.Detached(execCommand(command), "sh")
}
