package main

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func focusCommand() *cli.Command {
	return &cli.Command{
		Name:  "focus",
		About: "Focus session commands",
		Subcommands: []*cli.Command{
			{Name: "end", About: "End the Focus session running", Run: withShell(focusEnd)},
			{Name: "status", About: "Show the Focus session running and the minutes it has left", Run: withShell(focusStatus)},
		},
	}
}

func withShell(run func(*cli.Matches, *daemonProxy) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "Shell", name: shellipc.ServiceName, path: shellipc.ServicePath, iface: shellipc.ServiceName}, run)
}

func focusEnd(m *cli.Matches, p *daemonProxy) error {
	var ended bool
	if err := p.call("end the Focus session", "FocusEnd", []any{&ended}); err != nil {
		return err
	}
	if !ended {
		fmt.Fprintln(m.Stdout(), "No Focus session was running")
		return nil
	}
	fmt.Fprintln(m.Stdout(), "Focus ended")
	return nil
}

func focusStatus(m *cli.Matches, p *daemonProxy) error {
	var running bool
	var profile string
	var ends, left int64
	if err := p.call("get the Focus session", "FocusStatus", []any{&running, &profile, &ends, &left}); err != nil {
		return err
	}
	if !running {
		fmt.Fprintln(m.Stdout(), "Inactive")
		return nil
	}
	fmt.Fprintln(m.Stdout(), focusStatusLine(profile, time.Unix(ends, 0).Local(), left))
	return nil
}

// focusStatusLine is the status of a session of profile, "" for none,
// ending at ends with left minutes to run.
func focusStatusLine(profile string, ends time.Time, left int64) string {
	name := "Focus"
	if profile != "" {
		name = "Focus: " + profile
	}
	return fmt.Sprintf("%s (%d min left, until %s)", name, left, ends.Format("15:04"))
}
