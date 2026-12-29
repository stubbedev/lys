// Command lys-contacts-client is the Contacts window.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/argpaths"
	"github.com/stubbedev/lys/desktop/gcpolicy"
)

const usage = `Show and edit contacts

Usage: lys-contacts-client [OPTIONS] [FILE]...

Arguments:
  [FILE]...  Contacts (.vcf) to bring in, or pictures of their QR codes, by
             their paths or file: URIs

Options:
      --new      Begin a contact
      --service  Wait to be asked for a window (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, client.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(client.Start) error) appcli.Status {
	cmd := appcli.New(contactsapi.ClientProgram, usage, stdout, stderr)
	service, begin := cmd.Service(), cmd.Flags.Bool(strings.TrimPrefix(appcli.NewArg, "--"), false, "")
	if status, done := cmd.Parse(args); done {
		return status
	}
	files := cmd.Flags.Args()
	if (*service || *begin) && len(files) > 0 {
		return cmd.Misuse(fmt.Errorf("unexpected argument %q", files[0]))
	}
	if *service && *begin {
		return cmd.Misuse(errors.New("one option at a time"))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return cmd.Report(fmt.Errorf("the working directory: %w", err))
	}
	if files, err = argpaths.Parse(files, cwd); err != nil {
		return cmd.Misuse(err)
	}
	return cmd.Report(show(client.Start{Wait: *service, New: *begin, Files: files}))
}
