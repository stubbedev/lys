package main

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"

	"github.com/stubbedev/lys/mail/internal/client"
)

const usage = `Read mail

Usage: lys-mail-client [OPTIONS]

Options:
      --service  Serve dev.stubbe.lys.MailClient1 and open a window once
                 asked to show a message (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(mode client.Mode) error) appcli.Status {
	cmd := appcli.New(client.Program, usage, stdout, stderr)
	service := cmd.Flags.Bool(client.ServiceArg[2:], false, "")
	if status, done := cmd.Parse(args); done {
		return status
	}
	if cmd.Flags.NArg() != 0 {
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(0)))
	}
	mode := client.Window
	if *service {
		mode = client.Service
	}
	return cmd.Report(show(mode))
}
