package main

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

func wallpaperCommand() *cli.Command {
	return &cli.Command{
		Name:  "wallpaper",
		About: "Wallpaper control commands",
		Subcommands: []*cli.Command{
			{
				Name:  "set",
				About: "Set wallpaper from an image file",
				Args: []*cli.Arg{
					{ID: "path", Required: true, Value: cli.Path, Help: "Path to wallpaper image"},
					{ID: "fit", Short: 'f', Long: "fit", Help: "Image fit mode", Value: cli.Enum(
						cli.PossibleValue{Name: string(wallpapermode.FitFill), Help: "Scale to cover entire display"},
						cli.PossibleValue{Name: string(wallpapermode.FitFit), Help: "Scale to fit within display"},
						cli.PossibleValue{Name: string(wallpapermode.FitCenter), Help: "Display at original size, centered"},
						cli.PossibleValue{Name: string(wallpapermode.FitStretch), Help: "Stretch to fill"},
					)},
					{ID: "monitor", Long: "monitor", Value: cli.String, Help: "Target monitor (e.g., DP-1, HDMI-A-1). If omitted, applies to all monitors"},
				},
				Run: withWallpaper(wallpaperSet),
			},
			{
				Name:  "cycle",
				About: "Start cycling wallpapers from a directory",
				Args: []*cli.Arg{
					{ID: "directory", Required: true, Value: cli.Path, Help: "Directory containing wallpaper images"},
					{ID: "interval", Short: 'i', Long: "interval", Value: cli.U32, Defaults: []string{"300"}, Help: "Interval in seconds between changes"},
					{ID: "mode", Short: 'm', Long: "mode", Defaults: []string{string(wallpapermode.CyclingSequential)}, Help: "Cycling mode", Value: cli.Enum(
						cli.PossibleValue{Name: string(wallpapermode.CyclingSequential), Help: "Cycle in alphabetical order"},
						cli.PossibleValue{Name: string(wallpapermode.CyclingShuffle), Help: "Cycle in random order"},
					)},
				},
				Run: withWallpaper(wallpaperCycle),
			},
			{Name: "stop", About: "Stop wallpaper cycling", Run: withWallpaper(wallpaperStep("stop cycling", "Wallpaper cycling stopped", (*wallpaperipc.Client).StopCycling))},
			{Name: "next", About: "Skip to next wallpaper", Run: withWallpaper(wallpaperStep("advance wallpaper", "Advanced to next wallpaper", (*wallpaperipc.Client).Next))},
			{Name: "previous", About: "Go back to previous wallpaper", Run: withWallpaper(wallpaperStep("go to previous wallpaper", "Went back to previous wallpaper", (*wallpaperipc.Client).Previous))},
			{
				Name:  "info",
				About: "Display current wallpaper information",
				Args: []*cli.Arg{
					{ID: "monitor", Long: "monitor", Value: cli.String, Help: "Target monitor (e.g., DP-1, HDMI-A-1). If omitted, shows every monitor"},
				},
				Run: withWallpaper(wallpaperInfo),
			},
			{
				Name:  "theming-monitor",
				About: "Set which monitor to use for color extraction",
				Args: []*cli.Arg{
					{ID: "monitor", Required: true, Help: "Monitor connector name (e.g., DP-1). Use empty string for default"},
				},
				Run: withWallpaper(wallpaperThemingMonitor),
			},
		},
	}
}

// wallpapers is the shell's wallpaper service as the CLI asks it.
type wallpapers struct {
	*daemonProxy
	client *wallpaperipc.Client
}

func withWallpaper(run func(*cli.Matches, wallpapers) error) func(*cli.Matches) error {
	return withDaemon(daemon{label: "Wallpaper", address: wallpaperipc.Address}, func(m *cli.Matches, p *daemonProxy) error {
		return run(m, wallpapers{daemonProxy: p, client: wallpaperipc.NewClient(p.conn)})
	})
}

// absolute is the path of the argument id, which the shell, running
// elsewhere, finds too.
func absolute(m *cli.Matches, id string) (given, path string, err error) {
	given, _ = cli.Value[string](m, id)
	path, err = filepath.Abs(given)
	if err != nil {
		return "", "", fmt.Errorf("find %s: %w", given, err)
	}
	return given, path, nil
}

func wallpaperSet(m *cli.Matches, w wallpapers) error {
	given, path, err := absolute(m, "path")
	if err != nil {
		return err
	}
	monitor, hasMonitor := cli.Value[string](m, "monitor")
	if err := w.do("set wallpaper", func(ctx context.Context) error { return w.client.Set(ctx, monitor, path) }); err != nil {
		return err
	}
	if fit, ok := cli.Value[string](m, "fit"); ok {
		if err := w.do("set fit mode", func(ctx context.Context) error {
			return w.client.SetFit(ctx, monitor, wallpapermode.FitMode(fit))
		}); err != nil {
			return err
		}
	}
	if hasMonitor {
		fmt.Fprintf(m.Stdout(), "Wallpaper set to %s on %s\n", given, monitor)
	} else {
		fmt.Fprintf(m.Stdout(), "Wallpaper set to %s\n", given)
	}
	return nil
}

func wallpaperCycle(m *cli.Matches, w wallpapers) error {
	given, dir, err := absolute(m, "directory")
	if err != nil {
		return err
	}
	seconds, _ := cli.Value[uint32](m, "interval")
	mode, _ := cli.Value[string](m, "mode")
	if err := w.do("start cycling", func(ctx context.Context) error {
		return w.client.StartCycling(ctx, dir, time.Duration(seconds)*time.Second, wallpapermode.CyclingMode(mode))
	}); err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Started cycling wallpapers from %s every %d seconds\n", given, seconds)
	return nil
}

// wallpaperStep is a command without arguments: op names it in the error
// text, and done is printed after it.
func wallpaperStep(op, done string, call func(*wallpaperipc.Client, context.Context) error) func(*cli.Matches, wallpapers) error {
	return func(m *cli.Matches, w wallpapers) error {
		if err := w.do(op, func(ctx context.Context) error { return call(w.client, ctx) }); err != nil {
			return err
		}
		fmt.Fprintln(m.Stdout(), done)
		return nil
	}
}

func wallpaperThemingMonitor(m *cli.Matches, w wallpapers) error {
	monitor, _ := cli.Value[string](m, "monitor")
	if err := w.do("set theming monitor", func(ctx context.Context) error { return w.client.SetThemingOutput(ctx, monitor) }); err != nil {
		return err
	}
	fmt.Fprintf(m.Stdout(), "Theming monitor: %s\n", cmp.Or(monitor, "default"))
	return nil
}

func wallpaperInfo(m *cli.Matches, w wallpapers) error {
	const op = "get wallpaper"
	state, err := ask(w.daemonProxy, op, w.client.State)
	if err != nil {
		return err
	}
	shown := state.Outputs
	if monitor, ok := cli.Value[string](m, "monitor"); ok {
		output, err := state.Output(monitor)
		if err != nil {
			return w.failed(op, err)
		}
		shown = []wallpaperipc.OutputState{output}
	}
	cycling := "inactive"
	if state.Cycling != nil {
		cycling = "active"
	}
	for i, output := range shown {
		if i > 0 {
			fmt.Fprintln(m.Stdout())
		}
		fmt.Fprintf(m.Stdout(), "Wallpaper Information (%s)\n-----------------------------\nCurrent:    %s\nFit Mode:   %s\nCycling:    %s\n",
			output.Name, cmp.Or(output.Path, "(none)"), output.Fit, cycling)
	}
	return nil
}
