// Command lys-shell is the lys-shell CLI: its command tree (help,
// flags, errors, exit codes) is declared once in
// internal/cli form. Each top-level subcommand lives in its own file as
// a <name>Command constructor.
package main

import (
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/service/launcher/rofi"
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
			launcherCommand(),
			lockCommand(),
			widgetCommand(),
			toastCommand(),
			portalCommand(),
			shellCommand(),
		},
	}
}

func main() {
	os.Exit(run(os.Args, cli.StdOutput(), rootCommand()))
}

// run is main without the process exit. Invoked as `rofi` (a symlink
// or hardlink), the whole argument vector is rofi-style launcher flags.
func run(argv []string, out cli.Output, root *cli.Command) int {
	args := argv[1:]
	if len(argv) > 0 && filepath.Base(argv[0]) == rofi.Program {
		args = append([]string{"launcher"}, args...)
	}
	return cli.Run(withCLIMode(root), args, out)
}
