// Package launcher is the operations on the shell's launcher, and rofi's
// command line over it.
package launcher

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/launcher/rofi"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// Noun is `lysctl launcher`.
func Noun(c *dial.Connections) op.Noun { return noun(onLauncher1(c)) }

func noun(on op.Service[launcher]) op.Noun {
	on = op.Within(on, func(l launcher, limits op.Limits) launcher { return limited{launcher: l, limits: limits} })
	return op.Noun{
		Name:    "launcher",
		Area:    op.Shell,
		Summary: "The launcher: search, run and pick from a menu",
		Declare: func() []op.Operation {
			return []op.Operation{search(on), run(on), history(on), clearHistory(on)}
		},
		Compat: &op.Compat{
			Program: rofi.Program,
			Help: "It takes the options of rofi too, each with one dash: -show search opens the launcher, -show drun a mode of it, " +
				"-dmenu picks one of the lines of standard input, and -help lists them all. The exit status is then that of rofi. " +
				"A link to lysctl that is called rofi takes them alone.",
			Run: runRofi,
		},
	}
}

func runRofi(ctx context.Context, called op.Invocation) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return rofi.Command{Name: called.Name}.Run(ctx, called.Args, called.In, called.Out, called.Err)
}

var rowFields = op.Fields[launcherbus.Row]{
	{Label: "ID", Value: func(r launcherbus.Row) op.Value { return op.Text(r.ID) }},
	{Label: "Title", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Title) }},
	{Label: "Subtitle", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Subtitle).In(op.Muted) }},
	{Label: "Section", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Section).In(op.Muted) }},
}

type searchParams struct {
	Query string
	Limit uint32
}

const defaultLimit = 20

func search(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, searchParams, []launcherbus.Row]{
		Verb: "search", Effect: op.Read,
		Summary: "List what the launcher finds, the best first",
		Help:    "It lists what the launcher shows for the same text, but for passwords and what the clipboard holds. A row without an ID is an answer, and nothing to run.",
		Examples: []op.Example{
			{Args: "firefox -n 1", Does: "show the best match"},
			{Args: "'12 * 7'", Does: "calculate"},
		},
		Params: func(p *searchParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Arg("text", &p.Query, "What to search for"),
				op.Flag("limit", &p.Limit, "How many rows to list").Short('n'),
			}
		},
		Run: func(ctx context.Context, l launcher, p searchParams) ([]launcherbus.Row, error) {
			return l.Search(ctx, p.Query, p.Limit)
		},
		View: rowFields.Table("Nothing was found.", nil),
	})
}

type runParams struct{ Row string }

func run(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, runParams, op.None]{
		Verb: "run", Effect: op.Destructive,
		Summary: "Do what Enter does to a row of the launcher",
		Help:    "The launcher opens only for a row that asks for more, as shutting down does.",
		Examples: []op.Example{
			{Args: "apps/app:firefox.desktop", Does: "start an app"},
			{Args: "system/system:suspend", Does: "suspend"},
		},
		WaitsForUser: true,
		Params: func(p *runParams) []op.Param {
			return []op.Param{op.Arg("row", &p.Row, "The ID of a row, as search shows it, or a "+rowid.Scheme+": link")}
		},
		Run: func(ctx context.Context, l launcher, p runParams) (op.None, error) {
			id, err := rowid.ParseTarget(p.Row)
			if err != nil {
				return op.None{}, op.Errorf(op.Misused, "%w", err)
			}
			return op.None{}, l.RunRow(ctx, id)
		},
		View: op.Done,
	})
}

type historyParams struct{ Mode string }

// defaultMode is the mode that starts apps.
const defaultMode = config.LauncherModeDrun

var launchFields = op.Fields[string]{{Label: "Launched", Value: op.Text[string]}}

func history(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, historyParams, []string]{
		Verb: "history", Effect: op.Read,
		Summary: "List what was launched in a mode, the last first",
		Params: func(p *historyParams) []op.Param {
			p.Mode = defaultMode
			return []op.Param{op.OptionalArg("mode", &p.Mode, "The mode, as drun for apps, run for commands or ssh for hosts")}
		},
		Run: func(ctx context.Context, l launcher, p historyParams) ([]string, error) {
			return l.History(ctx, p.Mode)
		},
		View: launchFields.Table("Nothing was launched.", nil),
	})
}

func clearHistory(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, op.None, op.None]{
		Verb: "clear", Effect: op.Destructive,
		Summary: "Forget what was launched, and what searches learned from it",
		Confirm: func(op.None) string {
			return "Forget every launch, and the order that the launcher learned from them, for good?"
		},
		Run: func(ctx context.Context, l launcher, _ op.None) (op.None, error) {
			return op.None{}, l.ClearHistory(ctx)
		},
		View: op.Done,
	})
}
