package main

import (
	"context"
	"errors"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

func toastCommand() *cli.Command {
	return &cli.Command{
		Name:  "toast",
		About: "Show a custom on-screen toast",
		Args: []*cli.Arg{
			{ID: "label", Help: "Toast text. Optional when `--preset` supplies one"},
			{ID: "icon", Long: "icon", Value: cli.String, Help: "Icon name shown beside the text"},
			{ID: "percentage", Long: "percentage", Value: cli.F64, Help: "Progress percentage (0-100); shows a progress bar when set"},
			{ID: "duration", Long: "duration", Value: cli.U32, Help: "Auto-dismiss duration in milliseconds (toast config default when unset)"},
			{ID: "preset", Long: "preset", Value: cli.String, Help: "Preset id from `osd.presets` to base this toast on"},
			{ID: "class", Long: "class", Value: cli.String, Help: "Extra CSS class applied to the toast for custom styling"},
		},
		Run: runToast,
	}
}

// runToast sends one custom toast. Either a
// label or --preset must be given.
func runToast(m *cli.Matches) error {
	label, labelled := cli.Value[string](m, "label")
	preset, based := cli.Value[string](m, "preset")
	if !labelled && !based {
		return errors.New("a toast needs a label or --preset")
	}
	toast := widgetipc.Toast{Label: label, Preset: preset}
	toast.Icon, _ = cli.Value[string](m, "icon")
	toast.Class, _ = cli.Value[string](m, "class")
	toast.DurationMS, _ = cli.Value[uint32](m, "duration")
	if percentage, ok := cli.Value[float64](m, "percentage"); ok {
		toast.Percentage = &percentage
	}
	return shellService.run("show the toast", callTimeout, func(ctx context.Context, conn *dbus.Conn) error {
		return widgetipc.NewClient(conn).ShowToast(ctx, toast)
	})
}
