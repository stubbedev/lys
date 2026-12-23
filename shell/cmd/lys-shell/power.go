package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/power/profile"
	"github.com/stubbedev/lys/shell/internal/cli"
)

func powerCommand() *cli.Command {
	return &cli.Command{
		Name:  "power",
		About: "Power profile commands",
		Subcommands: []*cli.Command{
			{Name: "status", About: "Show current power profile", Run: withPower("get active profile", powerStatus)},
			{
				Name:  "set",
				About: "Set power profile",
				Args: []*cli.Arg{
					{ID: "profile", ValueName: "PROFILE", Required: true, Help: "Profile name (power-saver, balanced, performance)"},
				},
				Run: withPower("set profile", powerSet),
			},
			{Name: "cycle", About: "Cycle to next power profile", Run: withPower("cycle profile", powerCycle)},
			{Name: "list", About: "List available power profiles", Run: withPower("list profiles", powerList)},
		},
	}
}

// withPower runs a handler against lys-power's profile; op names the
// operation in the error text ("Failed to <op>: ...").
func withPower(op string, run func(context.Context, *cli.Matches, *profile.Client) error) func(*cli.Matches) error {
	return func(m *cli.Matches) error {
		ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
		defer cancel()
		conn, err := dbusx.DialSystem(ctx, callTimeout)
		if err != nil {
			return cliMessage("Failed to connect to D-Bus system bus: " + err.Error())
		}
		defer func() { _ = conn.Close() }()
		err = run(ctx, m, profile.NewClient(conn))
		switch {
		case errors.Is(err, dbusx.ErrNotRunning):
			return cliMessage("lys-power is not running, so there is no power profile.")
		case errors.Is(err, dbusx.ErrUnavailable):
			return cliMessage("lys-power sets no power profile on this machine.")
		case err != nil:
			return cliMessage("Failed to " + op + ": " + err.Error())
		}
		return nil
	}
}

func powerStatus(ctx context.Context, m *cli.Matches, c *profile.Client) error {
	active, err := c.Active(ctx)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.Stdout(), "Active profile: %s\n", active)
	return err
}

func powerSet(ctx context.Context, m *cli.Matches, c *profile.Client) error {
	name, _ := cli.Value[string](m, "profile")
	p, err := profile.Parse(name)
	if err != nil {
		return err
	}
	if err := c.SetActive(ctx, p); err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.Stdout(), "Profile set to: %s\n", p)
	return err
}

func powerCycle(ctx context.Context, m *cli.Matches, c *profile.Client) error {
	active, err := c.Active(ctx)
	if err != nil {
		return err
	}
	next := active.Next()
	if err := c.SetActive(ctx, next); err != nil {
		return err
	}
	_, err = fmt.Fprintf(m.Stdout(), "Profile: %s\n", next)
	return err
}

func powerList(ctx context.Context, m *cli.Matches, c *profile.Client) error {
	active, err := c.Active(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), "Available profiles:")
	for _, p := range profile.All() {
		marker := ""
		if p == active {
			marker = " *"
		}
		fmt.Fprintf(m.Stdout(), "  %s%s\n", p, marker)
	}
	return nil
}
