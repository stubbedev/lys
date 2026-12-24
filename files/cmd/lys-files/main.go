// Command lys-files is the lys desktop's file manager.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/files/internal/files"
)

const usage = `Browse and manage files

Usage: lys-files [OPTIONS] [PATH]...

Arguments:
  [PATH]...  Folders, files, file://, trash:/// or mtp:// URIs to show, each in
             a tab: a file shows selected in its folder; none shows the home
             folder

Options:
      --service  Serve org.freedesktop.FileManager1 and open a window once
                 asked to show something (D-Bus activation)
  -h, --help     Print help
  -V, --version  Print version
`

func main() {
	gcpolicy.Apply(gcpolicy.Application)
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, files.Run)))
}

func run(args []string, stdout, stderr io.Writer, show func(paths []string, mode files.Mode) error) appcli.Status {
	cmd := appcli.New(files.Program, usage, stdout, stderr)
	service := cmd.Flags.Bool(files.ServiceArg[2:], false, "")
	if status, done := cmd.Parse(args); done {
		return status
	}
	cwd, err := os.Getwd()
	if err != nil {
		return cmd.Report(fmt.Errorf("find the working directory: %w", err))
	}
	paths, err := files.ParsePaths(cmd.Flags.Args(), cwd)
	if err != nil {
		return cmd.Misuse(err)
	}
	mode := files.Window
	if *service {
		mode = files.Service
	}
	return cmd.Report(show(paths, mode))
}
