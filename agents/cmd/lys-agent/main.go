// lys-agent is the client of the coding agents in a terminal, and asks them
// from a command line.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/internal/tui"
	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/agent"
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
	// terminal is the client that shows in the terminal, nil without one. The
	// session it begins with has the approvals, the config's for "".
	terminal func(ctx context.Context, service agentsapi.Service, approvals agentsapi.Approvals) error
	// nouns are the commands that lysctl has too, and streams what they read and
	// write.
	nouns   []op.Noun
	streams cli.Streams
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
		nouns: agent.Nouns(), streams: cli.Standard(os.Stdin, os.Stdout, os.Stderr, os.Getenv),
	}
	if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
		at.terminal = func(ctx context.Context, service agentsapi.Service, approvals agentsapi.Approvals) error {
			return inTerminal(ctx, service, dir, approvals)
		}
	}
	if info, err := os.Stdin.Stat(); err == nil && (info.Mode().IsRegular() || info.Mode()&os.ModeNamedPipe != 0) {
		at.stdin = os.Stdin
	}
	return at.command(ctx, os.Args[1:])
}

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

func inTerminal(ctx context.Context, service agentsapi.Service, dir string, approvals agentsapi.Approvals) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return tui.Run(ctx, tui.Config{Service: service, Editor: tui.EditorOf(os.Getenv), Dir: dir, Home: home, Environ: os.Environ, Approvals: approvals, Zone: time.Local, Now: time.Now})
}

func connect() (agentsapi.Service, error) {
	path, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		return nil, err
	}
	return agentsock.NewClient(path), nil
}

const usage = `Usage: ` + agentsapi.CLIProgram + ` [-` + approveAll + ` | run [options] [prompt] |
       ` + agent.SessionsNoun + ` [command] | ` + agent.ModelsNoun + ` | --version | --help]

Without a command it is the client in the terminal, for the project in the
folder it is started in.

  run           ask once, with what stands on the standard input, and print the
                answer
  ` + agent.SessionsNoun + `      list, show or delete the sessions; --json for programs
  ` + agent.ModelsNoun + `        list the models a session may use
  -` + approveAll + `  begin with a session that never asks, whatever the settings say
`

func (at invocation) command(ctx context.Context, args []string) (int, error) {
	var approvals agentsapi.Approvals
	if len(args) == 1 && (args[0] == "-"+approveAll || args[0] == "--"+approveAll) {
		approvals, args = agentsapi.ApproveAll, nil
	}
	switch {
	case len(args) == 0 && at.terminal != nil:
		service, err := at.connect()
		if err == nil {
			err = at.terminal(ctx, service, approvals)
		}
		if err != nil {
			return exitFailed, err
		}
		return exitOK, nil
	case len(args) == 0:
		fmt.Fprint(at.stderr, usage)
		return exitUsage, nil
	case args[0] == "-h" || args[0] == "--help":
		fmt.Fprint(at.stdout, usage)
		return exitOK, nil
	case args[0] == "--version":
		fmt.Fprintln(at.stdout, agentsapi.CLIProgram, buildinfo.Version())
		return exitOK, nil
	}
	if i := slices.IndexFunc(at.nouns, func(n op.Noun) bool { return n.Name == args[0] }); i >= 0 {
		return at.manage(ctx, at.nouns[i], args[1:]), nil
	}
	if args[0] != "run" {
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

// manage runs a command of noun, its first one when args names none.
func (at invocation) manage(ctx context.Context, noun op.Noun, args []string) int {
	command := []string{noun.Name}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		command = append(command, noun.Operations()[0].Verb)
	}
	return cli.Run(ctx, cli.Program{
		Name: agentsapi.CLIProgram, Summary: locale.Key("agent-cli-summary"), Version: buildinfo.Version(), Nouns: at.nouns, Words: locale.Desktop(),
	}, at.streams, append(command, args...))
}
