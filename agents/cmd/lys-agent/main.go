// lys-agent asks the coding agents from a command line.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/xdg"
)

// The exit statuses.
const (
	exitOK        = 0
	exitFailed    = 1
	exitUsage     = 2
	exitCancelled = 128 + int(syscall.SIGINT)
)

// invocation is where the program was started.
type invocation struct {
	dir     string
	environ []string
	// stdin is what is asked beside the arguments, nil for a terminal.
	stdin          io.Reader
	stdout, stderr io.Writer
	connect        func() (agentsapi.Service, error)
	// service is what connect answered, once there is something to ask.
	service agentsapi.Service
	newRun  func() agentsapi.RunID
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	code, err := start(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.CLIProgram, err)
	}
	stop()
	os.Exit(code)
}

func start(ctx context.Context) (int, error) {
	dir, err := os.Getwd()
	if err != nil {
		return exitFailed, err
	}
	at := invocation{
		dir: dir, environ: os.Environ(), stdout: os.Stdout, stderr: os.Stderr, connect: connect, newRun: newRun,
	}
	if info, err := os.Stdin.Stat(); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeNamedPipe != 0) {
		at.stdin = os.Stdin
	}
	return at.command(ctx, os.Args[1:])
}

func connect() (agentsapi.Service, error) {
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		return nil, err
	}
	return agentsock.NewClient(path), nil
}

const usage = `Usage: ` + agentsapi.CLIProgram + ` run [options] [prompt] | --version | --help

  run    ask once, with what stands on the standard input, and print the answer
`

func (at invocation) command(ctx context.Context, args []string) (int, error) {
	switch {
	case len(args) == 0:
		fmt.Fprint(at.stderr, usage)
		return exitUsage, nil
	case args[0] == "-h" || args[0] == "--help":
		fmt.Fprint(at.stdout, usage)
		return exitOK, nil
	case args[0] == "--version":
		fmt.Fprintln(at.stdout, agentsapi.CLIProgram, buildinfo.Version())
		return exitOK, nil
	case args[0] != "run":
		return exitUsage, fmt.Errorf("unknown command %q", args[0])
	}
	o, err := at.parse(args[1:])
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK, nil
	case err != nil:
		return exitUsage, err
	}
	if at.service, err = at.connect(); err != nil {
		return exitFailed, err
	}
	return at.run(ctx, o)
}
