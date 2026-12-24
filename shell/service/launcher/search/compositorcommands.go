package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// compositorCommandRows are how each compositor command shows: its
// title's message and its icon.
var compositorCommandRows = map[modes.CompositorCommand]struct {
	title string
	icon  string
}{
	modes.CommandOverview:       {"launcher-command-overview", symbolic.LayoutDashboard},
	modes.CommandOverviewOutput: {"launcher-command-overview-output", symbolic.LayoutDashboard},
	modes.CommandOverviewApp:    {"launcher-command-overview-app", symbolic.LayoutDashboard},
	modes.CommandZoomIn:         {"launcher-command-zoom-in", symbolic.Plus},
	modes.CommandZoomOut:        {"launcher-command-zoom-out", symbolic.Minus},
	modes.CommandZoomReset:      {"launcher-command-zoom-reset", symbolic.Search},
}

// CompositorCommands offers the compositor's own commands (lys-wm's
// overview and zoom), from two typed letters.
type CompositorCommands struct {
	backend modes.CommandBackend
}

// NewCompositorCommands uses backend; nil (a compositor without such
// commands) offers nothing.
func NewCompositorCommands(backend modes.CommandBackend) *CompositorCommands {
	return &CompositorCommands{backend: backend}
}

// Spec implements Provider.
func (*CompositorCommands) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// Immediate implements Immediate: the commands are known without asking.
func (*CompositorCommands) Immediate() {}

// Load implements Loader.
func (c *CompositorCommands) Load(_ context.Context, publish func([]Entry)) {
	if c.backend == nil {
		return
	}
	commands := c.backend.Commands()
	entries := make([]Entry, 0, len(commands))
	for _, cmd := range commands {
		row, ok := compositorCommandRows[cmd]
		if !ok {
			continue
		}
		title := shelllocale.T(row.title)
		key := "compositor:" + row.title
		entries = append(entries, Entry{ID: key, Learn: key, Title: title, Subtitle: shelllocale.T("launcher-command-subtitle"), Icon: launcher.IconName(row.icon), Data: cmd})
	}
	publish(entries)
}

// Actions implements Provider.
func (c *CompositorCommands) Actions(e Entry) []Action {
	cmd, ok := e.Data.(modes.CompositorCommand)
	if !ok || c.backend == nil {
		return nil
	}
	return []Action{{Title: shelllocale.T("launcher-action-run"), Icon: compositorCommandRows[cmd].icon, Run: func(ctx context.Context) Outcome {
		if err := c.backend.RunCommand(ctx, cmd); err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}}}
}
