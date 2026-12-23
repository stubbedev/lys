package main

import "github.com/stubbedev/lys/shell/internal/cli"

// portalCommand's subcommand is optional: a bare `lys-shell portal` runs the backend, so the installed
// D-Bus/systemd units can keep execing it.
func portalCommand() *cli.Command {
	return &cli.Command{
		Name:               "portal",
		About:              "xdg-desktop-portal backend and screencast picker stub",
		SubcommandOptional: true,
		Run:                runPortal,
		Subcommands: []*cli.Command{
			{
				Name:  "run",
				About: "Run the xdg-desktop-portal backend (the default when no subcommand is given, so the installed D-Bus/systemd units can keep execing `lys-shell portal`)",
				Run:   runPortal,
			},
			{
				Name:  "share-picker",
				About: "xdg-desktop-portal-hyprland screencast picker stub (invoked by the portal, not by hand)",
				Args:  []*cli.Arg{{ID: "allow_token", Long: "allow-token", Help: `Pre-check the "allow restore token" box`}},
				Run:   runSharePicker,
			},
		},
	}
}
