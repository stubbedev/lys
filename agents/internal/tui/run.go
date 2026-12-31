// Package tui is the client of the coding agents in a terminal.
package tui

import (
	"context"
	"errors"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/bridge"
	"github.com/stubbedev/lys/agents/internal/tui/common"
	"github.com/stubbedev/lys/agents/internal/tui/exitbanner"
	"github.com/stubbedev/lys/agents/internal/tui/model"
	"github.com/stubbedev/lys/agents/internal/tui/styles"
)

// Begin is the session that the client begins with, a new one for neither.
type Begin struct {
	// Session is the start of the ID of a session of the project.
	Session string
	// Last is the session that the project was last talked in.
	Last bool
}

// Terminal is where the client shows.
type Terminal struct {
	In  term.File
	Out term.File
	// Parting is where the session to go on with is told at the end.
	Parting io.Writer
}

// Run shows the client in a terminal until the user leaves it.
func Run(ctx context.Context, cfg bridge.Config, begin Begin, at Terminal) error {
	ws, err := bridge.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer ws.Shutdown()
	session := agentsapi.SessionID("")
	if begin.Session != "" {
		if session, err = ws.Find(begin.Session); err != nil {
			return err
		}
	}
	com := common.DefaultCommon(ws)
	ui := model.New(com, string(session), begin.Last)
	defer ui.Close()
	filter := model.NewFilter()
	program := tea.NewProgram(ui, tea.WithContext(ctx), tea.WithEnvironment(cfg.Environ()), tea.WithFilter(filter.Filter), tea.WithInput(at.In), tea.WithOutput(at.Out))
	go ws.Subscribe(program)
	_, err = program.Run()
	if ctx.Err() != nil && errors.Is(err, tea.ErrProgramKilled) {
		err = nil
	}
	return errors.Join(err, part(ws, ui, err != nil, cfg, at))
}

// part tells how to go on with the session.
func part(ws *bridge.Workspace, ui *model.UI, interrupted bool, cfg bridge.Config, at Terminal) error {
	looks := ws.Config().Options.TUI
	summary := exitbanner.Summary{Session: ui.CurrentSession(), Interrupted: interrupted}
	if summary.Session != nil {
		// One that is gone has none.
		summary.QueuedPrompts, _ = ws.Queued(agentsapi.SessionID(summary.Session.ID))
	}
	width, _, err := term.GetSize(at.Out.Fd())
	if err != nil {
		width = exitbanner.FallbackWidth
	}
	banner := exitbanner.Render(looks.ExitBanner, summary, width, looks.Theme, styles.DisplayFor(looks))
	if banner == "" {
		return nil
	}
	_, err = fmt.Fprintln(colorprofile.NewWriter(at.Parting, cfg.Environ()), banner)
	return err
}
