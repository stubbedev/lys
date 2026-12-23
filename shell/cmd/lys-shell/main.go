// Command lys-shell is the lys-shell CLI: its command tree (help,
// flags, errors, exit codes) is declared once in
// internal/cli form. Each top-level subcommand lives in its own file as
// a <name>Command constructor.
package main

import (
	"os"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/shell/internal/cli"
)

// rootCommand is the CLI: the subcommands in the order help lists them.
func rootCommand() *cli.Command {
	return &cli.Command{
		Name:    "lys-shell",
		About:   "Wayland services CLI",
		Version: buildinfo.Version(),
		Subcommands: []*cli.Command{
			panelCommand(),
			systrayCommand(),
			lockCommand(),
			widgetCommand(),
			toastCommand(),
			portalCommand(),
			shellCommand(),
		},
	}
}

func main() { os.Exit(run(os.Args[1:], cli.StdOutput())) }

// run is main without the process exit.
func run(args []string, out cli.Output) int { return cli.Run(withCLIMode(rootCommand()), args, out) }
