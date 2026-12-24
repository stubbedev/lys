// Package launcher is the operations on the shell's launcher, and rofi's
// command line over it.
package launcher

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("launcher-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{search(on), run(on), history(on), clearHistory(on)}
		},
		Compat: &op.Compat{
			Program: rofi.Program,
			Help:    locale.Say("launcher-compat-help", locale.Str("program", rofi.Program)),
			Run:     runRofi,
		},
	}
}

func runRofi(ctx context.Context, called op.Invocation) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	return rofi.Command{Name: called.Name}.Run(ctx, called.Args, called.In, called.Out, called.Err)
}

var rowFields = op.Fields[launcherbus.Row]{
	{Label: "ctl-label-id", Value: func(r launcherbus.Row) op.Value { return op.Text(r.ID) }},
	{Label: "ctl-label-title", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Title) }},
	{Label: "launcher-label-subtitle", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Subtitle).In(op.Muted) }},
	{Label: "launcher-label-section", Value: func(r launcherbus.Row) op.Value { return op.Text(r.Section).In(op.Muted) }},
}

type searchParams struct {
	Query string
	Limit uint32
}

const defaultLimit = 20

func search(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, searchParams, []launcherbus.Row]{
		Verb: "search", Effect: op.Read,
		Summary: locale.Key("launcher-search"),
		Help:    locale.Key("launcher-search-help"),
		Examples: []op.Example{
			{Args: "firefox -n 1", Does: locale.Key("launcher-search-example-1")},
			{Args: "'12 * 7'", Does: locale.Key("launcher-search-example-2")},
		},
		Params: func(p *searchParams) []op.Param {
			p.Limit = defaultLimit
			return []op.Param{
				op.Arg("text", &p.Query, locale.Key("launcher-search-text")),
				op.Flag("limit", &p.Limit, locale.Key("launcher-search-limit")).Short('n'),
			}
		},
		Run: func(ctx context.Context, l launcher, p searchParams) ([]launcherbus.Row, error) {
			return l.Search(ctx, p.Query, p.Limit)
		},
		View: rowFields.Table(locale.Key("launcher-search-empty"), nil),
	})
}

type runParams struct{ Row string }

func run(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, runParams, op.None]{
		Verb: "run", Effect: op.Destructive,
		Summary: locale.Key("launcher-run"),
		Help:    locale.Key("launcher-run-help"),
		Examples: []op.Example{
			{Args: "apps/app:firefox.desktop", Does: locale.Key("launcher-run-example-1")},
			{Args: "system/system:suspend", Does: locale.Key("launcher-run-example-2")},
		},
		WaitsForUser: true,
		Params: func(p *runParams) []op.Param {
			return []op.Param{op.Arg("row", &p.Row, locale.Say("launcher-run-row", locale.Str("scheme", rowid.Scheme)))}
		},
		Run: func(ctx context.Context, l launcher, p runParams) (op.None, error) {
			id, err := rowid.ParseTarget(p.Row)
			if err != nil {
				return op.None{}, op.Kinded(op.Misused, err)
			}
			return op.None{}, l.RunRow(ctx, id)
		},
		View: op.Done,
	})
}

type historyParams struct{ Mode string }

// defaultMode is the mode that starts apps.
const defaultMode = config.LauncherModeDrun

var launchFields = op.Fields[string]{{Label: "launcher-label-launched", Value: op.Text[string]}}

func history(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, historyParams, []string]{
		Verb: "history", Effect: op.Read,
		Summary: locale.Key("launcher-history"),
		Params: func(p *historyParams) []op.Param {
			p.Mode = defaultMode
			return []op.Param{op.OptionalArg("mode", &p.Mode, locale.Key("launcher-history-mode"))}
		},
		Run: func(ctx context.Context, l launcher, p historyParams) ([]string, error) {
			return l.History(ctx, p.Mode)
		},
		View: launchFields.Table(locale.Key("launcher-history-empty"), nil),
	})
}

func clearHistory(on op.Service[launcher]) op.Operation {
	return op.New(on, op.Spec[launcher, op.None, op.None]{
		Verb: "clear", Effect: op.Destructive,
		Summary: locale.Key("launcher-clear"),
		Confirm: func(op.None) locale.Text { return locale.Key("launcher-clear-confirm") },
		Run: func(ctx context.Context, l launcher, _ op.None) (op.None, error) {
			return op.None{}, l.ClearHistory(ctx)
		},
		View: op.Done,
	})
}
