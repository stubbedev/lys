// Package app is the operations on the installed applications: finding
// them, starting them, and choosing what opens a type of file.
package app

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
)

// Noun is `lysctl app`.
func Noun(c *dial.Connections) op.Noun { return noun(onDesktopEntries(c)) }

func noun(on op.Service[apps]) op.Noun {
	on = op.Within(on, func(a apps, limits op.Limits) apps { return limited{apps: a, limits: limits} })
	return op.Noun{
		Name:    "app",
		Area:    op.Apps,
		Summary: locale.Key("app-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), show(on), start(on), run(on), openers(on), defaultApp(on), resetDefault(on)}
		},
	}
}

// App is an installed app.
type App struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Comment string   `json:"comment,omitempty"`
	Icon    string   `json:"icon,omitempty"`
	Actions []Action `json:"actions,omitempty"`
	// Hidden says that menus leave the app out.
	Hidden bool `json:"hidden"`
	// Default marks the app that opens a type, in a list of those that do.
	Default bool `json:"default,omitzero"`
}

func (a App) isDefault() bool { return a.Default }

func (a App) answer() op.Document { return op.Answer(op.Text(a.Name), op.Text(a.ID).In(op.Muted)) }

func (a App) candidate() op.Candidate {
	return op.Candidate{Value: a.ID, Help: locale.Verbatim(a.Name)}
}

// Action is something else an app can be started to do.
type Action struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a Action) candidate() op.Candidate {
	return op.Candidate{Value: a.ID, Help: locale.Verbatim(a.Name)}
}

var appFields = op.Fields[App]{
	{Label: "ctl-label-app", Value: func(a App) op.Value { return op.Text(a.Name) }},
	{Label: "ctl-label-id", Value: func(a App) op.Value { return op.Text(a.ID).In(op.Muted) }},
	{Label: "app-label-comment", Value: func(a App) op.Value { return op.Text(a.Comment) }},
}

func list(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, bool, []App]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("app-list"),
		Params: func(all *bool) []op.Param {
			return []op.Param{op.Flag("all", all, locale.Key("app-list-all")).Short('a')}
		},
		Run:  listApps,
		View: appFields.Table(locale.Key("app-list-empty"), nil),
	})
}

func listApps(ctx context.Context, on apps, all bool) ([]App, error) {
	installed, err := on.Installed(ctx)
	if err != nil || all {
		return installed, err
	}
	return slices.DeleteFunc(installed, func(a App) bool { return a.Hidden }), nil
}

func openers(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, string, []App]{
		Verb: "openers", Effect: op.Read,
		Summary:  locale.Key("app-openers"),
		Examples: []op.Example{{Args: ".pdf", Does: locale.Key("app-openers-example-1")}},
		Params:   func(kind *string) []op.Param { return []op.Param{typeArg(kind)} },
		Run: func(ctx context.Context, on apps, kind string) ([]App, error) {
			handlers, err := on.Handlers(ctx, kind)
			return handlers.Apps, err
		},
		View: appFields.Table(locale.Key("app-openers-empty"), App.isDefault),
	})
}

// Details is an app and how it is installed.
type Details struct {
	App
	Command string   `json:"command,omitempty"`
	Opens   []string `json:"opens,omitempty"`
	File    string   `json:"file"`
}

var detailFields = op.Fields[Details]{
	{Label: "ctl-label-app", Value: func(d Details) op.Value { return op.Text(d.Name) }},
	{Label: "ctl-label-id", Value: func(d Details) op.Value { return op.Text(d.ID) }},
	{Label: "app-label-comment", Value: func(d Details) op.Value { return op.Text(d.Comment) }},
	{Label: "app-label-command", Value: func(d Details) op.Value { return op.Text(d.Command) }},
	{Label: "app-label-opens", Value: func(d Details) op.Value { return op.Text(strings.Join(d.Opens, " ")) }},
	{Label: "ctl-label-icon", Value: func(d Details) op.Value { return op.Text(d.Icon).In(op.Muted) }},
	{Label: "ctl-label-file", Value: func(d Details) op.Value { return op.Text(d.File).In(op.Muted) }},
}

var actionFields = op.Fields[Action]{
	{Label: "app-label-action", Value: func(a Action) op.Value { return op.Text(a.ID) }},
	{Label: "ctl-label-name", Value: func(a Action) op.Value { return op.Text(a.Name) }},
}

func (d Details) view() op.Document {
	document := detailFields.Record(d)
	if len(d.Actions) == 0 {
		return document
	}
	return append(document, actionFields.Table(nil, nil)(d.Actions)...)
}

func appArg(on op.Service[apps], into *string) op.Param {
	installed := named.Completing(on, func(ctx context.Context, on apps) ([]App, error) { return on.Installed(ctx) }, App.candidate)
	return op.Arg("app", into, locale.Key("app-param-app")).Completing(installed)
}

func show(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, string, Details]{
		Verb: "show", Effect: op.Read,
		Summary: locale.Key("app-show"),
		Params:  func(name *string) []op.Param { return []op.Param{appArg(on, name)} },
		Run:     func(ctx context.Context, on apps, name string) (Details, error) { return on.Show(ctx, name) },
		View:    Details.view,
	})
}

type startParams struct {
	App     string
	Targets []launch.Target
	Action  string
}

func start(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, startParams, App]{
		Verb: "start", Effect: op.Write,
		Summary: locale.Key("app-start"),
		Help:    locale.Key("app-start-help"),
		Examples: []op.Example{
			{Args: "firefox https://example.org", Does: locale.Key("app-start-example-1")},
			{Args: "firefox --action new-private-window", Does: locale.Key("app-start-example-2")},
		},
		Params: func(p *startParams) []op.Param {
			targets := op.OptionalArg("target", &p.Targets, locale.Key("app-start-target"))
			targets.Files = true
			actions := named.Completing(on, func(ctx context.Context, on apps) ([]Action, error) {
				app, err := on.Show(ctx, p.App)
				return app.Actions, err
			}, Action.candidate)
			return []op.Param{
				appArg(on, &p.App), targets,
				op.Flag("action", &p.Action, locale.Key("app-start-action")).Completing(actions),
			}
		},
		Run:  startApp,
		View: App.answer,
	})
}

func startApp(ctx context.Context, on apps, p startParams) (App, error) {
	if p.Action == "" {
		return on.Start(ctx, p.App, p.Targets)
	}
	if len(p.Targets) > 0 {
		return App{}, op.Fail(op.Misused, "app-error-action-and-target")
	}
	return on.StartAction(ctx, p.App, p.Action)
}

// Command is a program that was started, and its arguments.
type Command struct {
	Command []string `json:"command"`
}

func run(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, Command, Command]{
		Verb: "run", Effect: op.Destructive,
		Summary: locale.Key("app-run"),
		Help:    locale.Key("app-run-help"),
		Examples: []op.Example{
			{Args: "-- mpv --loop rain.ogg", Does: locale.Key("app-run-example-1")},
			{Args: `-- sh -c "sleep 60; notify-send done"`, Does: locale.Key("app-run-example-2")},
		},
		Params: func(p *Command) []op.Param {
			return []op.Param{op.Arg("command", &p.Command, locale.Key("app-run-command"))}
		},
		Run:  func(ctx context.Context, on apps, p Command) (Command, error) { return p, on.Run(ctx, p.Command) },
		View: func(Command) op.Document { return nil },
	})
}

// Handlers is the apps that open a type.
type Handlers struct {
	Type string
	Apps []App
}

func (h Handlers) usual() Default {
	usual := Default{Type: h.Type}
	if i := slices.IndexFunc(h.Apps, App.isDefault); i >= 0 {
		usual.App = &h.Apps[i]
	}
	return usual
}

// Default is the app that opens a type unless another is asked for, nil
// for a type that no app opens.
type Default struct {
	Type string `json:"type"`
	App  *App   `json:"app"`
}

func (d Default) view() op.Document {
	if d.App == nil {
		return op.Answer(op.Message(locale.Say("app-no-opener", locale.Str("type", d.Type))).In(op.Warn))
	}
	return d.App.answer()
}

type defaultParams struct {
	Type string
	App  string
}

// typeHelp says how a type is given.
const typeHelp locale.Key = "app-param-type"

func typeArg(into *string) op.Param { return op.Arg("type", into, typeHelp) }

func defaultApp(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, defaultParams, Default]{
		Verb: "default", Effect: op.Write,
		Summary: locale.Key("app-default"),
		Help:    locale.Key("app-default-help"),
		Examples: []op.Example{
			{Args: ".pdf", Does: locale.Key("app-default-example-1")},
			{Args: "https: firefox", Does: locale.Key("app-default-example-2")},
		},
		Params: func(p *defaultParams) []op.Param {
			openers := named.Completing(on, func(ctx context.Context, on apps) ([]App, error) {
				handlers, err := on.Handlers(ctx, p.Type)
				return handlers.Apps, err
			}, App.candidate)
			return []op.Param{
				typeArg(&p.Type),
				op.OptionalArg("app", &p.App, locale.Key("app-default-app")).Completing(openers),
			}
		},
		Run: func(ctx context.Context, on apps, p defaultParams) (Default, error) {
			if p.App != "" {
				return on.SetDefault(ctx, p.Type, p.App)
			}
			return currentDefault(ctx, on, p.Type)
		},
		View: Default.view,
	})
}

func currentDefault(ctx context.Context, on apps, kind string) (Default, error) {
	handlers, err := on.Handlers(ctx, kind)
	return handlers.usual(), err
}

func resetDefault(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, string, Default]{
		Verb: "reset-default", Effect: op.Write,
		Summary: locale.Key("app-reset-default"),
		Params:  func(kind *string) []op.Param { return []op.Param{typeArg(kind)} },
		Run:     func(ctx context.Context, on apps, kind string) (Default, error) { return on.ResetDefault(ctx, kind) },
		View:    Default.view,
	})
}
