package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/dbuscli"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

// screenshotCommand's subcommands each ask the running shell to capture, then reports where the
// shot landed.
func screenshotCommand() *cli.Command {
	return &cli.Command{
		Name:  "screenshot",
		About: "Screenshot capture commands",
		Subcommands: []*cli.Command{
			{Name: "region", About: "Capture a dragged region or a clicked window", Run: captureScreenshot(config.ScreenshotRegion)},
			{
				Name:  "output",
				About: "Capture a whole output (the focused output when NAME is omitted)",
				Args: []*cli.Arg{
					{ID: "name", Help: "Output connector name (e.g. DP-1)"},
				},
				Run: captureScreenshot(config.ScreenshotOutput),
			},
			{Name: "window", About: "Capture the active window", Run: captureScreenshot(config.ScreenshotWindow)},
			{Name: "text", About: "Copy the text in a dragged region to the clipboard", Run: readScreen(config.ScreenReadText)},
			{Name: "qr", About: "Decode the QR code in a dragged region", Run: readScreen(config.ScreenReadQR)},
		},
	}
}

// captureScreenshot runs one capture mode; output's optional NAME is
// the target.
func captureScreenshot(mode config.ScreenshotMode) func(*cli.Matches) error {
	return func(m *cli.Matches) error {
		target, _ := cli.Value[string](m, "name")
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			return fmt.Errorf("Failed to connect to D-Bus session bus: %w", err) //nolint:staticcheck // the CLI's capitalized message
		}
		defer func() { _ = conn.Close() }()
		// No timeout: a region capture waits for the user's drag.
		path, err := screenshotipc.NewClient(conn).Capture(context.Background(), portaldialogs.Caller{}, screenshotipc.Shot{Mode: mode, Target: target})
		switch {
		case errors.Is(err, dbusx.ErrCancelled):
			_, _ = fmt.Fprintln(m.Stdout(), "Screenshot cancelled")
			return nil
		case err != nil:
			return dbuscli.FormatError("Screenshot", "capture screenshot", err)
		}
		_, _ = fmt.Fprintf(m.Stdout(), "Screenshot saved to %s\n", path)
		return nil
	}
}

// readScreen reads a dragged region for kind and prints what it read;
// nothing is saved.
func readScreen(kind config.ScreenReading) func(*cli.Matches) error {
	return func(m *cli.Matches) error {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			return fmt.Errorf("Failed to connect to D-Bus session bus: %w", err) //nolint:staticcheck // the CLI's capitalized message
		}
		defer func() { _ = conn.Close() }()
		text, err := screenshotipc.NewClient(conn).Read(context.Background(), portaldialogs.Caller{}, kind)
		switch {
		case errors.Is(err, dbusx.ErrCancelled):
			_, _ = fmt.Fprintln(m.Stdout(), "Screen reading cancelled")
			return nil
		case err != nil:
			return dbuscli.FormatError("Screenshot", "read the screen", err)
		}
		_, _ = fmt.Fprintln(m.Stdout(), text)
		return nil
	}
}
