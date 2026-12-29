package main

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/mail/internal/client"
	"github.com/stubbedev/lys/mail/mailapi"
)

const usage = `Read mail

Usage: lys-mail-client [OPTIONS] [URI]

Arguments:
  [URI]  A mailto: address to write a message to, or the lys:message/ link
         of one to show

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

func run(args []string, stdout, stderr io.Writer, show func(mode client.Mode, uri string) error) appcli.Status {
	cmd := appcli.New(mailapi.ClientProgram, usage, stdout, stderr)
	service := cmd.Service()
	if status, done := cmd.Parse(args); done {
		return status
	}
	var uri string
	switch {
	case cmd.Flags.NArg() > 1 || cmd.Flags.NArg() == 1 && *service:
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(cmd.Flags.NArg()-1)))
	case cmd.Flags.NArg() == 1:
		uri = cmd.Flags.Arg(0)
		if err := client.Opens(uri); err != nil {
			return cmd.Misuse(err)
		}
	}
	mode := client.Window
	if *service {
		mode = client.Service
	}
	return cmd.Report(show(mode, uri))
}
