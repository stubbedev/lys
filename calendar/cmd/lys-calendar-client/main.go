// Command lys-calendar-client is the Calendar window.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/argpaths"
	"github.com/stubbedev/lys/desktop/gcpolicy"
)

const usage = `Show the calendar

Usage: lys-calendar-client [OPTIONS] [FILE]...

Arguments:
  [FILE]...  Calendars (.ics) to bring in, by their paths or file: URIs, or by
             a webcal: address to follow, or the lys:event/ or lys:todo/ link of
             one to show

Options:
      --service  Wait to be asked for a window (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(mode client.Mode, open []string) error) appcli.Status {
	cmd := appcli.New(calendarapi.ClientProgram, usage, stdout, stderr)
	service := cmd.Service()
	if status, done := cmd.Parse(args); done {
		return status
	}
	if *service {
		if cmd.Flags.NArg() > 0 {
			return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(0)))
		}
		return cmd.Report(show(client.Waiting, nil))
	}
	open, err := opened(cmd.Flags.Args())
	if err != nil {
		return cmd.Misuse(err)
	}
	return cmd.Report(show(client.Window, open))
}

// opened has the paths of args absolute, for an instance that runs elsewhere.
func opened(args []string) ([]string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("the working directory: %w", err)
	}
	open := make([]string, 0, len(args))
	for _, arg := range args {
		if client.IsAddress(arg) {
			open = append(open, arg)
			continue
		}
		path, err := argpaths.Parse([]string{arg}, cwd)
		if err != nil {
			return nil, err
		}
		open = append(open, path...)
	}
	return open, nil
}
