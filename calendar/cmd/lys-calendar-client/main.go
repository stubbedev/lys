// Command lys-calendar-client is the Calendar window.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"
)

const usage = `Show the calendar

Usage: lys-calendar-client [OPTIONS]

Options:
      --service  Wait to be asked for a window (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(mode client.Mode) error) appcli.Status {
	cmd := appcli.New(calendarapi.ClientProgram, usage, stdout, stderr)
	service := cmd.Service()
	if status, done := cmd.Parse(args); done {
		return status
	}
	if cmd.Flags.NArg() > 0 {
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(0)))
	}
	mode := client.Window
	if *service {
		mode = client.Waiting
	}
	return cmd.Report(show(mode))
}
