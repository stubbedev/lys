// Command lys-lock locks the session with lys-shell's lock screen, as
// `lysctl session lock` does. It takes no arguments, for what starts a single
// token without splitting it: a systemd ExecStart=, an idle daemon, a
// compositor.
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

const name = "lys-lock"

const usage = `Usage: lys-lock [--version | --help]

lys-lock locks the session with the lock screen of lys-shell, which must run.

Options:
  --version  print the version and exit
  --help     print this help and exit
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run is main without the process exit: the status is 2 for an argument it
// does not know and 1 when the session is not locked.
func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0:
		if err := lock(); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", name, err)
			return 1
		}
		fmt.Fprintln(stdout, "Session locked")
	case len(args) == 1 && args[0] == "--version":
		fmt.Fprintln(stdout, name, buildinfo.Version())
	case len(args) == 1 && (args[0] == "--help" || args[0] == "-h"):
		fmt.Fprint(stdout, usage)
	default:
		fmt.Fprintf(stderr, "%s: unexpected arguments %q\n\n%s", name, args, usage)
		return 2
	}
	return 0
}

func lock() error {
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	conn, err := dbusx.DialSession(ctx, dbusx.AnswerTimeout)
	if err != nil {
		return fmt.Errorf("lock the session: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if err := shellipc.NewClient(conn).Lock(ctx); err != nil {
		return fmt.Errorf("lock the session: %w", err)
	}
	return nil
}
