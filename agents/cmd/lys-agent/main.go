// lys-agent is the client of the coding agents in a terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/internal/tui"
	"github.com/stubbedev/lys/agents/internal/tui/bridge"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/xdg"
)

// The exit statuses.
const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
)

const usage = `Usage: ` + agentsapi.CLIProgram + ` [options]

The coding agents in the terminal, for the project in the folder it is started
in. lysctl agent asks them from a script, and lists the sessions and models.

Options:
  -s, --session ID
                 go on with the session whose ID begins so
  -C, --continue
                 go on with the last session of the project
  --approve-all  begin with a session that never asks, whatever the settings
                 say; what your rules deny stays denied
  --version      print the version and exit
  --help         print this help and exit
`

var errNoTerminal = errors.New("it needs a terminal; lysctl agent run asks from a script")

// invocation is where the program was started.
type invocation struct {
	stdout io.Writer
	// terminal is the client that shows in the terminal.
	terminal func(ctx context.Context, start start) error
}

// start is how the client starts.
type start struct {
	tui.Begin
	// approvals are those of the session it begins with, the config's for "".
	approvals agentsapi.Approvals
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	code, err := invocation{stdout: os.Stdout, terminal: inTerminal}.command(ctx, os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.CLIProgram, err)
	}
	stop()
	os.Exit(code)
}

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

func inTerminal(ctx context.Context, start start) error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errNoTerminal
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		return err
	}
	config, ok := xdg.OS.ConfigDir(agentsapi.CLIProgram)
	if !ok {
		return errors.New("neither XDG_CONFIG_HOME nor HOME names a folder for the settings")
	}
	return tui.Run(ctx, bridge.Config{
		Service: agentsock.NewClient(path), Dir: dir, Home: home, Environ: os.Environ, Shell: bridge.POSIXShell{},
		Settings: filepath.Join(config, "terminal.json"), Approvals: start.approvals,
	}, start.Begin, tui.Terminal{In: os.Stdin, Out: os.Stdout, Parting: os.Stderr})
}

func (at invocation) command(ctx context.Context, args []string) (int, error) {
	fs := flag.NewFlagSet(agentsapi.CLIProgram, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	approveAll := fs.Bool("approve-all", false, "")
	version := fs.Bool("version", false, "")
	var start start
	fs.StringVar(&start.Session, "session", "", "")
	fs.StringVar(&start.Session, "s", "", "")
	fs.BoolVar(&start.Last, "continue", false, "")
	fs.BoolVar(&start.Last, "C", false, "")
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(at.stdout, usage)
		return exitOK, nil
	case err != nil:
		return exitUsage, err
	case fs.NArg() > 0:
		if former, gone := formercommand.Find(agentsapi.CLIProgram + " " + strings.Join(fs.Args(), " ")); gone {
			return exitUsage, errors.New(former.String())
		}
		return exitUsage, fmt.Errorf("unknown command %q", fs.Arg(0))
	case *version:
		fmt.Fprintln(at.stdout, agentsapi.CLIProgram, buildinfo.Version())
		return exitOK, nil
	}
	if start.Session != "" && start.Last {
		return exitUsage, errors.New("--session and --continue exclude each other")
	}
	if *approveAll {
		start.approvals = agentsapi.ApproveAll
	}
	switch err := at.terminal(ctx, start); {
	case errors.Is(err, errNoTerminal):
		return exitUsage, err
	case err != nil:
		return exitFailed, err
	}
	return exitOK, nil
}
