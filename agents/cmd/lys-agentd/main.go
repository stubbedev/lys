// lys-agentd is the service that owns the sessions of the coding agents.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/daemon"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/xdg"
)

func main() {
	version, err := parse(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return
	case err != nil:
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.DaemonProgram, err)
		os.Exit(2)
	case version:
		fmt.Println(agentsapi.DaemonProgram, buildinfo.Version())
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := daemon.Run(ctx, xdg.OS, os.Environ, log.New(os.Stderr, "", 0).Printf); err != nil {
		stop()
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.DaemonProgram, err)
		os.Exit(1)
	}
}

const usage = `Usage: ` + agentsapi.DaemonProgram + ` [--version | --help]

` + agentsapi.DaemonProgram + ` owns the sessions of the coding agents: it talks to the models, runs
the tools and keeps what was said. systemd starts it when a client connects to
$XDG_RUNTIME_DIR/` + agentsapi.Program + `/` + agentsock.SocketName + `.
`

func parse(args []string, stdout io.Writer) (version bool, err error) {
	fs := flag.NewFlagSet(agentsapi.DaemonProgram, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&version, "version", false, "")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
		}
		return false, err
	}
	if fs.NArg() > 0 {
		return false, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return version, nil
}
