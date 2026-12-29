// Command lys-agents is the Agents window.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"
)

const usage = `Work with coding agents

Usage: lys-agents [OPTIONS] [FOLDER]

Arguments:
  [FOLDER]  A project to show, by its folder

Options:
      --new           Begin a session in the project worked in last
      --session <ID>  Show a session, by its id or the beginning of it
      --service       Wait to be asked for a window (D-Bus activation)
  -h, --help          Print help
  -V, --version       Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(client.Start) error) appcli.Status {
	cmd := appcli.New(agentsapi.Program, usage, stdout, stderr)
	service := cmd.Service()
	begin := cmd.Flags.Bool(strings.TrimPrefix(appcli.NewArg, "--"), false, "")
	session := cmd.Flags.String(strings.TrimPrefix(client.SessionArg, "--"), "", "")
	if status, done := cmd.Parse(args); done {
		return status
	}
	if cmd.Flags.NArg() > 1 {
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(1)))
	}
	start := client.Start{Wait: *service, New: *begin, Session: agentsapi.SessionID(*session)}
	if folder := cmd.Flags.Arg(0); folder != "" {
		root, err := filepath.Abs(folder)
		if err != nil {
			return cmd.Report(fmt.Errorf("find the folder %q: %w", folder, err))
		}
		start.Folder = root
	}
	asked := 0
	for _, one := range []bool{start.Wait, start.New, start.Session != "", start.Folder != ""} {
		if one {
			asked++
		}
	}
	if asked > 1 {
		return cmd.Misuse(errors.New("one folder or one option at a time"))
	}
	return cmd.Report(show(start))
}
