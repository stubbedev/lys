package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"time"

	"github.com/stubbedev/lys/desktop/settingspage"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func panelCommand() *cli.Command {
	monitor := func(verb string) []*cli.Arg {
		return []*cli.Arg{{ID: "monitor", Help: `Monitor connector name (e.g., "DP-1"). Omit to ` + verb + " all"}}
	}
	focusedMonitor := []*cli.Arg{{ID: "monitor", Help: `Monitor connector name (e.g., "DP-1"). Omit for the focused monitor`}}
	return &cli.Command{
		Name:  "panel",
		About: "Panel management commands",
		Subcommands: []*cli.Command{
			{Name: "start", About: "Start the panel daemon", Run: panelStart},
			{Name: "stop", About: "Stop the panel daemon", Run: panelStop},
			{Name: "restart", About: "Restart the panel daemon", Run: panelRestart},
			{Name: "status", About: "Check panel status", Run: panelStatus},
			{Name: "settings", About: "Open panel settings", Run: panelSettings},
			{Name: "inspect", About: "Open the widget inspector for debugging", Run: panelInspect},
			{Name: "hide", About: "Hide the bar on a monitor", Args: monitor("hide"), Run: barVisibility("hide bar", (*baripc.Client).Hide, "All bars hidden", "Bar hidden on ")},
			{Name: "show", About: "Show the bar on a monitor", Args: monitor("show"), Run: barVisibility("show bar", (*baripc.Client).Show, "All bars shown", "Bar shown on ")},
			{Name: "toggle", About: "Toggle bar visibility on a monitor", Args: monitor("toggle"), Run: barVisibility("toggle bar", (*baripc.Client).Toggle, "All bars toggled", "Bar toggled on ")},
			{Name: "reveal", About: "Show an auto-hiding bar on a monitor for a few seconds", Args: monitor("reveal"), Run: barVisibility("reveal bar", (*baripc.Client).Reveal, "All bars revealed", "Bar revealed on ")},
			{Name: "dashboard", About: "Open or close the dashboard dropdown", Args: focusedMonitor, Run: onBar("toggle dashboard", (*baripc.Client).ToggleDashboard)},
			{Name: "focus", About: "Move the keyboard into the bar: arrows walk its modules, Enter opens one, Esc leaves", Args: focusedMonitor, Run: onBar("focus bar", (*baripc.Client).Focus)},
		},
	}
}

func panelRunning() (running bool, err error) {
	err = shellService.run("query D-Bus", callTimeout, func(ctx context.Context, conn *dbus.Conn) (err error) {
		running, err = shellipc.NewClient(conn).Running(ctx)
		return err
	})
	return running, err
}

func panelStart(m *cli.Matches) error {
	if running, _ := panelRunning(); running {
		fmt.Fprintln(m.Stdout(), "Panel is already running")
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return cliMessage("Failed to resolve executable: " + err.Error())
	}
	cmd := exec.Command(exe, "shell") //nolint:gosec // our own binary
	if err := cmd.Start(); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return cliMessage("Permission denied when starting panel")
		}
		return cliMessage("Failed to start panel: " + err.Error())
	}
	_ = cmd.Process.Release()
	fmt.Fprintln(m.Stdout(), "Panel started")
	return nil
}

// shutdownTimeout bounds the wait for the panel to stop.
const shutdownTimeout = 5 * time.Second

func panelStop(m *cli.Matches) error {
	if running, _ := panelRunning(); !running {
		return cliMessage("Panel is not running")
	}
	err := shellService.run("stop panel", shutdownTimeout, func(ctx context.Context, conn *dbus.Conn) error {
		return shellipc.NewClient(conn).Stop(ctx)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), "Panel stopped")
	return nil
}

func panelRestart(m *cli.Matches) error {
	if running, _ := panelRunning(); running {
		if err := panelStop(m); err != nil {
			return err
		}
	}
	return panelStart(m)
}

func panelStatus(m *cli.Matches) error {
	running, err := panelRunning()
	if err != nil {
		return cliMessage("Cannot determine panel status: " + err.Error())
	}
	if running {
		fmt.Fprintln(m.Stdout(), "Panel is running")
	} else {
		fmt.Fprintln(m.Stdout(), "Panel is not running")
	}
	return nil
}

// panelSettings starts lys-settings, a package of its own, from the path.
func panelSettings(*cli.Matches) error {
	cmd := exec.Command(settingspage.Program) //nolint:gosec // a constant program name
	if err := cmd.Start(); err != nil {
		switch {
		case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
			return cliMessage("lys-settings not found. Install it: https://github.com/stubbedev/lys/tree/main/settings")
		case errors.Is(err, fs.ErrPermission):
			return cliMessage("Permission denied when starting lys-settings")
		default:
			return cliMessage("Failed to launch settings: " + err.Error())
		}
	}
	_ = cmd.Process.Release()
	return nil
}

func panelInspect(m *cli.Matches) error {
	if running, _ := panelRunning(); !running {
		return cliMessage("Panel is not running")
	}
	err := shellService.run("open inspector", callTimeout, func(ctx context.Context, conn *dbus.Conn) error {
		return shellipc.NewClient(conn).Inspect(ctx)
	})
	if err != nil {
		return err
	}
	fmt.Fprintln(m.Stdout(), "Inspector opened")
	return nil
}

// barMethod is a method of Bar1 on one output.
type barMethod func(c *baripc.Client, ctx context.Context, output string) error

// onBar calls do with the monitor argument, "" when it is not given.
func onBar(op string, do barMethod) func(*cli.Matches) error {
	return func(m *cli.Matches) error {
		monitor, _ := cli.Value[string](m, "monitor")
		return shellService.run(op, callTimeout, func(ctx context.Context, conn *dbus.Conn) error {
			return do(baripc.NewClient(conn), ctx, monitor)
		})
	}
}

func barVisibility(op string, do barMethod, all, one string) func(*cli.Matches) error {
	run := onBar(op, do)
	return func(m *cli.Matches) error {
		if err := run(m); err != nil {
			return err
		}
		if monitor, _ := cli.Value[string](m, "monitor"); monitor != "" {
			fmt.Fprintln(m.Stdout(), one+monitor)
		} else {
			fmt.Fprintln(m.Stdout(), all)
		}
		return nil
	}
}
