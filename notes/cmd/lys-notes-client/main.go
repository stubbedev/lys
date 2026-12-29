// Command lys-notes-client is the Notes window.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/notes/internal/client"
	"github.com/stubbedev/lys/notes/notesapi"
)

const usage = `Read and write notes

Usage: lys-notes-client [OPTIONS] [NOTE]

Arguments:
  [NOTE]  A note to open, by its path in the folder of the notes or its
          lys:note/ link

Options:
      --new      Begin a note
      --small    Begin a note in a small window that floats over the others
      --service  Wait to be asked for a window (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(client.Start) error) appcli.Status {
	cmd := appcli.New(notesapi.ClientProgram, usage, stdout, stderr)
	option := func(arg string) *bool { return cmd.Flags.Bool(strings.TrimPrefix(arg, "--"), false, "") }
	service, begin, small := cmd.Service(), option(appcli.NewArg), option(client.SmallArg)
	if status, done := cmd.Parse(args); done {
		return status
	}
	note, at, err := noteOf(cmd.Flags.Arg(0))
	if err != nil {
		return cmd.Misuse(err)
	}
	start := client.Start{Wait: *service, New: *begin, Small: *small, Note: note, At: at}
	if cmd.Flags.NArg() > 1 {
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", cmd.Flags.Arg(1)))
	}
	asked := 0
	for _, one := range []bool{start.Wait, start.New, start.Small, start.Note != ""} {
		if one {
			asked++
		}
	}
	if asked > 1 {
		return cmd.Misuse(errors.New("one note or one option at a time"))
	}
	return cmd.Report(show(start))
}

// noteOf is the note an argument names, "" for none, and where in it to go.
func noteOf(arg string) (note notesapi.ID, at string, err error) {
	if _, linked := urischeme.Cut(arg, urischeme.Lys); !linked {
		return notesapi.ID(arg), "", nil
	}
	a, err := link.Parse(arg)
	if err != nil {
		return "", "", err
	}
	if a.Kind != link.Note {
		return "", "", fmt.Errorf("%q links to no note", arg)
	}
	return notesapi.ID(a.ID), a.At, nil
}
