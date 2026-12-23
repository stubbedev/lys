package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/focusipc"
)

func focusCommand() *cli.Command {
	return &cli.Command{
		Name:  "focus",
		About: "Focus session commands",
		Subcommands: []*cli.Command{
			{Name: "end", About: "End the Focus session running", Run: focusEnd},
			{Name: "status", About: "Show the Focus session running and the minutes it has left", Run: focusStatus},
		},
	}
}

func focusEnd(m *cli.Matches) error {
	ended := true
	err := focusService.run("end the Focus session", callTimeout, func(ctx context.Context, conn *dbus.Conn) error {
		err := focusipc.NewClient(conn).End(ctx)
		if errors.Is(err, dbusx.ErrNotFound) {
			ended = false
			return nil
		}
		return err
	})
	if err != nil {
		return err
	}
	if !ended {
		fmt.Fprintln(m.Stdout(), "No Focus session was running")
		return nil
	}
	fmt.Fprintln(m.Stdout(), "Focus ended")
	return nil
}

func focusStatus(m *cli.Matches) error {
	var session focusipc.Session
	err := focusService.run("get the Focus session", callTimeout, func(ctx context.Context, conn *dbus.Conn) (err error) {
		session, err = focusipc.NewClient(conn).Session(ctx)
		return err
	})
	if err != nil {
		return err
	}
	if !session.Running {
		fmt.Fprintln(m.Stdout(), "Inactive")
		return nil
	}
	left := int64(clock.Left(session.Ends, time.Now(), time.Minute) / time.Minute)
	fmt.Fprintln(m.Stdout(), focusStatusLine(session.Profile, session.Ends.Local(), left))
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
