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
	"github.com/stubbedev/lys/agents/daemon"
	"github.com/stubbedev/lys/lib/xdg"
)

func main() {
	if err := parse(os.Args[1:], os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.DaemonProgram, err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := daemon.Run(ctx, xdg.OS, os.Environ(), log.New(os.Stderr, "", 0).Printf); err != nil {
		stop()
		fmt.Fprintf(os.Stderr, "%s: %v\n", agentsapi.DaemonProgram, err)
		os.Exit(1)
	}
}

func parse(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet(agentsapi.DaemonProgram, flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return nil
}
