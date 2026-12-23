package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rofi"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/launcheripc"
)

const launcherName = "lys-shell launcher"

// launcherRun is `lys-shell launcher run <row>`.
const launcherRun = "run"

// launcherClearHistory is `lys-shell launcher -clear-history`.
const launcherClearHistory = "-clear-history"

// runLauncher is `lys-shell launcher`, the search panel without arguments,
// and the whole argv of a `rofi` link. It returns the process exit code.
func runLauncher(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0:
		args = []string{"-show", "search"}
	case args[0] == launcherRun:
		return runLauncherRow(ctx, args[1:], stderr)
	case slices.Equal(args, []string{launcherClearHistory}):
		if err := clearLauncherHistory(ctx); err != nil {
			fmt.Fprintf(stderr, "Error: %v\n", err)
			return 1
		}
		return 0
	}
	return rofi.Command{Name: launcherName}.Run(ctx, args, stdin, stdout, stderr)
}

// clearLauncherHistory has the running shell forget its launches. One that
// does not run, or runs no launcher, holds none in memory: they are cleared
// where they are kept.
func clearLauncherHistory(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	err := clearServedHistory(ctx)
	if errors.Is(err, dbusx.ErrNotRunning) || errors.Is(err, dbusx.ErrUnavailable) {
		err = search.ForgetLaunches(
			func() (*launcher.History, error) { return launcher.OpenHistory(time.Now) },
			func() (*search.Frecency, error) { return search.OpenLearned(xdg.OS, time.Now) })
	}
	if err != nil {
		return fmt.Errorf("clear the launcher history: %w", err)
	}
	return nil
}

func clearServedHistory(ctx context.Context) error {
	conn, err := dbusx.DialSession(ctx, callTimeout)
	if err != nil {
		return fmt.Errorf("%w: %w", dbusx.ErrNotRunning, err)
	}
	defer func() { _ = conn.Close() }()
	return launcherbus.NewClient(conn).ClearHistory(ctx)
}

// runLauncherRow runs the one row args name, as an ID or a link, the
// way a hotkey does: a row that asks for more opens the panel on it.
func runLauncherRow(ctx context.Context, args []string, stderr io.Writer) int {
	id, err := parseRunTarget(args)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 1
	}
	err = launcheripc.RunRow(ctx, string(id))
	switch {
	case err == nil:
		return 0
	case !errors.Is(err, dbusx.ErrCancelled) && ctx.Err() == nil:
		fmt.Fprintf(stderr, "%s: %v\n", launcherName, err)
	}
	return 1
}

// parseRunTarget is the row args name: one `<source>/<row>`, or a
// lys-launcher://run/ link.
func parseRunTarget(args []string) (rowid.ID, error) {
	if len(args) != 1 {
		return "", errors.New("run takes one row: <source>/<row> or " + rowid.Scheme + "://run/<source>/<row>")
	}
	return rowid.ParseTarget(args[0])
}

// launcherCommand passes every argument, flags
// included, passes through raw to the rofi-compatible parser, and the
// session's rofi exit code is the process's.
func launcherCommand() *cli.Command {
	return &cli.Command{
		Name:            "launcher",
		About:           "Application launcher / dmenu with rofi-compatible flags",
		DisableHelpFlag: true,
		Args: []*cli.Arg{
			{ID: "args", Multiple: true, TrailingVarArg: true, Help: "Raw rofi-style args (single-dash long flags, e.g. `-show drun`)"},
		},
		Run: func(m *cli.Matches) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			args := cli.Values[string](m, "args")
			if code := runLauncher(ctx, args, os.Stdin, m.Stdout(), m.Stderr()); code != 0 {
				return cli.ExitError{Code: code}
			}
			return nil
		},
	}
}
