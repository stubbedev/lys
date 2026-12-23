// Command lys-shell is the desktop shell, the xdg-desktop-portal backend
// that runs beside it, and the picker that the portal of Hyprland starts.
// lysctl controls them.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/buildinfo"
)

const usage = `Usage: lys-shell shell
       lys-shell portal [run]
       lys-shell portal share-picker [--allow-token]
       lys-shell --version | --help

lys-shell is the lys desktop's shell. lysctl controls it while it runs.

Commands:
  shell                Run the shell, with its log on standard output too
  portal [run]         Run the backend of xdg-desktop-portal, as its D-Bus and
                       systemd units do
  portal share-picker  Print what the shell's picker chose to share, for
                       xdg-desktop-portal-hyprland, which starts it

Options:
  --allow-token  check "allow restore token" in the picker beforehand
  --version      print the version and exit
  --help         print this help and exit
`

// command is what lys-shell does for a whole list of arguments.
type command struct {
	args []string
	run  func(stdout, stderr io.Writer) error
}

var commands = []command{
	{[]string{"shell"}, serveShell},
	{[]string{"portal"}, servePortal},
	{[]string{"portal", "run"}, servePortal},
	{[]string{"portal", "share-picker"}, sharePicker{}.run},
	{[]string{"portal", "share-picker", "--allow-token"}, sharePicker{allowToken: true}.run},
	{[]string{"--version"}, printVersion},
	{[]string{"--help"}, printUsage},
	{[]string{"-h"}, printUsage},
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run is main without the process exit: the status is 2 for arguments that
// name no command and 1 for a command that failed.
func run(args []string, stdout, stderr io.Writer) int {
	named := slices.IndexFunc(commands, func(c command) bool { return slices.Equal(c.args, args) })
	if named < 0 {
		fmt.Fprintf(stderr, "%s: no command is called %q\n\n%s", identity.Name, args, usage)
		return 2
	}
	if err := commands[named].run(stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", identity.Name, err)
		return 1
	}
	return 0
}

func printVersion(stdout, _ io.Writer) error {
	_, err := fmt.Fprintln(stdout, identity.Name, buildinfo.Version())
	return err
}

func printUsage(stdout, _ io.Writer) error {
	_, err := io.WriteString(stdout, usage)
	return err
}
