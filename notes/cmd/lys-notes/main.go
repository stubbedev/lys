// Command lys-notes keeps the notes of the session, for every program that
// shows or changes one.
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
	"path/filepath"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/undolog"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/folder"
	"github.com/stubbedev/lys/notes/history"
	"github.com/stubbedev/lys/notes/index"
	"github.com/stubbedev/lys/notes/internal/bin"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notesbus"
	"github.com/stubbedev/lys/notes/service"
)

const busTimeout = 5 * time.Second

const (
	// notesDir is the folder of the notes in the data directory of lys, where
	// the launcher has always kept them.
	notesDir     = "notes"
	indexFile    = "index.db"
	versionsFile = "versions.db"
)

const usage = `Usage: lys-notes [--folder DIR] | --version | --help

lys-notes keeps the notes of the session: Markdown files in a folder, which any
other program may read and write too. The session bus starts it as
dev.stubbe.lys.Notes1 when it is first asked for something. The launcher, the
note windows and lysctl note are what talks to it.

Options:
  --folder DIR
             the folder of the notes, which must be there; default
             $XDG_DATA_HOME/lys-shell/notes, which is made
  --version  print the version and exit
  --help     print this help and exit
`

type command int

const (
	serve command = iota
	printVersion
	printHelp
)

func parseArgs(args []string) (cmd command, dir string, err error) {
	flags := flag.NewFlagSet(notesapi.Program, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	version := flags.Bool("version", false, "")
	flags.StringVar(&dir, "folder", "", "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return printHelp, "", nil
		}
		return serve, "", err
	}
	if flags.NArg() > 0 {
		return serve, "", fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if *version {
		return printVersion, "", nil
	}
	return serve, dir, nil
}

func main() {
	cmd, dir, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n\n%s", notesapi.Program, err, usage)
		os.Exit(2)
	}
	switch cmd {
	case printVersion:
		fmt.Println(notesapi.Program, buildinfo.Version())
	case printHelp:
		fmt.Print(usage)
	case serve:
		if err := run(dir); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", notesapi.Program, err)
			os.Exit(1)
		}
	}
}

// openFolder opens the folder that was given, or the usual one, which is made
// where there is none yet.
func openFolder(given string, env xdg.Env) (folder.Folder, error) {
	if given != "" {
		return folder.Open(given)
	}
	data, ok := env.DataDir(identity.Name)
	if !ok {
		return folder.Folder{}, errNoHome
	}
	return folder.Make(filepath.Join(data, notesDir))
}

var errNoHome = errors.New("neither HOME nor the XDG directories are absolute paths")

func run(given string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stderr, "", 0)
	report := func(err error) { logger.Printf("%s: %v", notesapi.Program, err) }
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(conn.Context(), stop)()
	taken, err := dbusx.HasOwner(ctx, conn, notesapi.ServiceAddress.Name)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("serve %s: %w", notesapi.ServiceAddress.Name, dbusx.ErrNameTaken)
	}
	notes, err := openFolder(given, xdg.OS)
	if err != nil {
		return err
	}
	cache, cached := xdg.OS.CacheDir(notesapi.Program)
	data, kept := xdg.OS.DataDir(notesapi.Program)
	if !cached || !kept {
		return errNoHome
	}
	found, err := index.Open(ctx, filepath.Join(cache, indexFile))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, found.Close()) }()
	versions, err := history.Open(ctx, filepath.Join(data, versionsFile))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, versions.Close()) }()
	trash, err := fileops.SystemBin()
	if err != nil {
		return err
	}
	s, err := service.New(ctx, service.Config{
		Folder: notes, Index: found, History: versions, Bin: bin.Bin{To: trash}, Signals: notesbus.Signals{Conn: conn, Failed: report},
		Now: time.Now, After: time.After, FirstUndo: undolog.AnyStart(), Log: report,
	})
	if err != nil {
		return err
	}
	release, err := notesbus.Serve(conn, s)
	if err != nil {
		return err
	}
	defer release()
	s.Follow(ctx)
	return nil
}
