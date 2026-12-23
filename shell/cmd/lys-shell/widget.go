package main

import (
	"context"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

func widgetCommand() *cli.Command {
	return &cli.Command{
		Name:  "widget",
		About: "Widget control commands",
		Subcommands: []*cli.Command{
			{
				Name:      "update",
				About:     "Push an output update to a bar widget by its config id",
				LongAbout: "Push an output update to a bar widget by its config id.\n\nThe output is interpreted exactly like the widget's own command output: plain text, or JSON with `text`/`alt`/`percentage`/`class`/`tooltip` fields (driving icon/color cycling).",
				Args: []*cli.Arg{
					{ID: "id", Required: true, Help: "Config id of the target widget (e.g. a custom module's `id`)"},
					{ID: "output", Required: true, Help: "Output payload (plain text, or a JSON object)"},
				},
				Run: runWidgetUpdate,
			},
		},
	}
}

func runWidgetUpdate(m *cli.Matches) error {
	id, _ := cli.Value[string](m, "id")
	output, _ := cli.Value[string](m, "output")
	return shellService.run("update the widget", callTimeout, func(ctx context.Context, conn *dbus.Conn) error {
		return widgetipc.NewClient(conn).Update(ctx, id, output)
	})
}
