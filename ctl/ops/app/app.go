// Package app is the operations on the installed applications: finding
// them, starting them, and choosing what opens a type of file.
package app

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
)

// Noun is `lysctl app`.
func Noun(c *dial.Connections) op.Noun { return noun(onDesktopEntries(c)) }

func noun(on op.Service[apps]) op.Noun {
	return op.Noun{
		Name:    "app",
		Area:    op.Apps,
		Summary: "The installed apps, and which of them opens what",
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

func (a App) candidate() op.Candidate { return op.Candidate{Value: a.ID, Help: a.Name} }

// Action is something else an app can be started to do.
type Action struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var appFields = op.Fields[App]{
	{Label: "App", Value: func(a App) op.Value { return op.Text(a.Name) }},
	{Label: "ID", Value: func(a App) op.Value { return op.Text(a.ID).In(op.Muted) }},
	{Label: "Comment", Value: func(a App) op.Value { return op.Text(a.Comment) }},
}

func list(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, bool, []App]{
		Verb: "list", Effect: op.Read,
		Summary: "List the apps",
		Params: func(all *bool) []op.Param {
			return []op.Param{op.Flag("all", all, "List the apps that menus leave out too").Short('a')}
		},
		Run:  listApps,
		View: appFields.Table("There are no apps.", nil),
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
		Summary:  "List the apps that open a type and mark the default",
		Examples: []op.Example{{Args: ".pdf", Does: "list what opens a PDF document"}},
		Params:   func(kind *string) []op.Param { return []op.Param{typeArg(kind)} },
		Run: func(ctx context.Context, on apps, kind string) ([]App, error) {
			handlers, err := on.Handlers(ctx, kind)
			return handlers.Apps, err
		},
		View: appFields.Table("No app opens this type.", App.isDefault),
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
	{Label: "App", Value: func(d Details) op.Value { return op.Text(d.Name) }},
	{Label: "ID", Value: func(d Details) op.Value { return op.Text(d.ID) }},
	{Label: "Comment", Value: func(d Details) op.Value { return op.Text(d.Comment) }},
	{Label: "Command", Value: func(d Details) op.Value { return op.Text(d.Command) }},
	{Label: "Opens", Value: func(d Details) op.Value { return op.Text(strings.Join(d.Opens, " ")) }},
	{Label: "Icon", Value: func(d Details) op.Value { return op.Text(d.Icon).In(op.Muted) }},
	{Label: "File", Value: func(d Details) op.Value { return op.Text(d.File).In(op.Muted) }},
}

var actionFields = op.Fields[Action]{
	{Label: "Action", Value: func(a Action) op.Value { return op.Text(a.ID) }},
	{Label: "Name", Value: func(a Action) op.Value { return op.Text(a.Name) }},
}

func (d Details) view() op.Document {
	document := detailFields.Record(d)
	if len(d.Actions) == 0 {
		return document
	}
	return append(document, actionFields.Table("", nil)(d.Actions)...)
}

func appArg(on op.Service[apps], into *string) op.Param {
	return op.Arg("app", into, "The id or the name of an app, as list shows them").Completing(op.CompletingFrom(on, installed))
}

func installed(ctx context.Context, on apps) ([]op.Candidate, error) {
	installed, err := on.Installed(ctx)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(installed))
	for i, app := range installed {
		candidates[i] = app.candidate()
	}
	return candidates, nil
}

func show(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, string, Details]{
		Verb: "show", Effect: op.Read,
		Summary: "Show an app, its command and its actions",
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
		Summary: "Start an app, on files or links if any are given",
		Help:    "The app outlives the terminal it is started from.",
		Examples: []op.Example{
			{Args: "firefox https://example.org", Does: "open a link in Firefox"},
			{Args: "firefox --action new-private-window", Does: "start it with one of the actions show lists"},
		},
		Params: func(p *startParams) []op.Param {
			targets := op.OptionalArg("target", &p.Targets, "A file or a link to open")
			targets.Files = true
			actions := op.CompletingFrom(on, func(ctx context.Context, on apps) ([]op.Candidate, error) {
				return actionsOf(ctx, on, p.App)
			})
			return []op.Param{
				appArg(on, &p.App), targets,
				op.Flag("action", &p.Action, "One of the actions of the app").Completing(actions),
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
		return App{}, op.Errorf(op.Misused, "an action opens no files: give either TARGET or --action")
	}
	return on.StartAction(ctx, p.App, p.Action)
}

func actionsOf(ctx context.Context, on apps, name string) ([]op.Candidate, error) {
	app, err := on.Show(ctx, name)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(app.Actions))
	for i, action := range app.Actions {
		candidates[i] = op.Candidate{Value: action.ID, Help: action.Name}
	}
	return candidates, nil
}

// Command is a program that was started, and its arguments.
type Command struct {
	Command []string `json:"command"`
}

func run(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, Command, Command]{
		Verb: "run", Effect: op.Destructive,
		Summary: "Run a command that outlives the terminal",
		Help:    "The command runs without a shell and without input or output, in the current directory. Put -- before one that has options of its own.",
		Examples: []op.Example{
			{Args: "-- mpv --loop rain.ogg", Does: "play a file until mpv is closed"},
			{Args: `sh -c "sleep 60; notify-send done"`, Does: "run a line of shell"},
		},
		Params: func(p *Command) []op.Param {
			return []op.Param{op.Arg("command", &p.Command, "The program, then its arguments")}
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
		return op.Answer(op.Text("no app opens " + d.Type).In(op.Warn))
	}
	return d.App.answer()
}

type defaultParams struct {
	Type string
	App  string
}

// typeHelp says how a type is given.
const typeHelp = "A type such as image/png, a file name's ending such as .png, or a link's beginning such as https:"

func typeArg(into *string) op.Param { return op.Arg("type", into, typeHelp) }

func defaultApp(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, defaultParams, Default]{
		Verb: "default", Effect: op.Write,
		Summary: "Print or set the app that opens a type",
		Help:    "Without APP the default is printed.",
		Examples: []op.Example{
			{Args: ".pdf", Does: "print what opens a PDF document"},
			{Args: "https: firefox", Does: "open links in Firefox"},
		},
		Params: func(p *defaultParams) []op.Param {
			candidates := op.CompletingFrom(on, func(ctx context.Context, on apps) ([]op.Candidate, error) {
				return openersOf(ctx, on, p.Type)
			})
			return []op.Param{
				typeArg(&p.Type),
				op.OptionalArg("app", &p.App, "The id or the name of the app to use from now on").Completing(candidates),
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

func openersOf(ctx context.Context, on apps, kind string) ([]op.Candidate, error) {
	handlers, err := on.Handlers(ctx, kind)
	if err != nil {
		return nil, err
	}
	candidates := make([]op.Candidate, len(handlers.Apps))
	for i, app := range handlers.Apps {
		candidates[i] = app.candidate()
	}
	return candidates, nil
}

func resetDefault(on op.Service[apps]) op.Operation {
	return op.New(on, op.Spec[apps, string, Default]{
		Verb: "reset-default", Effect: op.Write,
		Summary: "Let the system choose the app that opens a type again",
		Params:  func(kind *string) []op.Param { return []op.Param{typeArg(kind)} },
		Run:     func(ctx context.Context, on apps, kind string) (Default, error) { return on.ResetDefault(ctx, kind) },
		View:    Default.view,
	})
}
