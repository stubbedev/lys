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
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/undolog"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/history"
	"github.com/stubbedev/lys/notes/home"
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
             the folder of the notes, which must be there; default the one
             chosen in Settings, or $XDG_DATA_HOME/lys-shell/notes, which
             is made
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

// chosen is the folder that the user chooses in the settings, the usual one until
// then.
func chosen(settings *config.Service, env xdg.Env) (home.Chosen, error) {
	data, ok := env.DataDir(identity.Name)
	if !ok {
		return home.Chosen{}, errNoHome
	}
	user, _ := env.Home()
	return home.Chosen{Usual: filepath.Join(data, notesDir), User: user, Save: func(choice string) error { return save(settings, choice) }}, nil
}

// save has a choice be in the settings, on the disk, or has them be as they were.
func save(settings *config.Service, choice string) error {
	was := settings.Config().Notes.Folder
	refused, err := settings.SaveChanges([]config.Change{config.Set(settingspage.NotesPath, choice)})
	if err = errors.Join(append(refused, err)...); err == nil {
		err = home.Synced(settings.Dir())
	}
	if err != nil {
		return errors.Join(err, settings.SetByPath(settingspage.NotesPath, was))
	}
	return nil
}

// followChoice has s use the folder that is chosen in the settings until ctx
// ends, beginning with a choice that was made since seen.
func followChoice(ctx context.Context, settings *config.Service, seen *config.Config, s *service.Service, failed func(error)) {
	changed := make(chan struct{}, 1)
	defer settings.Subscribe(seen, func(*config.Config) {
		select {
		case changed <- struct{}{}:
		default:
		}
	})()
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
			if err := s.Use(ctx, func() string { return settings.Config().Notes.Folder }); err != nil {
				failed(err)
			}
		}
	}
}

var errNoHome = errors.New("neither HOME nor the XDG directories are absolute paths")

func run(given string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stderr, "", 0)
	report := func(err error) { logger.Printf("%s: %v", notesapi.Program, err) }
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return dbusx.Unasked(ctx, err)
	}
	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(conn.Context(), stop)()
	taken, err := dbusx.HasOwner(ctx, conn, notesapi.ServiceAddress.Name)
	if err != nil {
		return dbusx.Unasked(ctx, err)
	}
	if taken {
		return fmt.Errorf("serve %s: %w", notesapi.ServiceAddress.Name, dbusx.ErrNameTaken)
	}
	settings, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("read the settings of the notes: %w", err)
	}
	defer settings.Close()
	cfg := service.Config{Homes: home.Given{Dir: given}, Disk: home.SystemDisk(), Signals: notesbus.Signals{Conn: conn, Failed: report}, Now: time.Now, After: time.After, FirstUndo: undolog.AnyStart(), Log: report}
	seen := settings.Config()
	if given == "" {
		if cfg.Homes, err = chosen(settings, xdg.OS); err != nil {
			return err
		}
		cfg.Home = seen.Notes.Folder
	}
	cache, cached := xdg.OS.CacheDir(notesapi.Program)
	data, kept := xdg.OS.DataDir(notesapi.Program)
	if !cached || !kept {
		return errNoHome
	}
	if cfg.Index, err = index.Open(ctx, filepath.Join(cache, indexFile)); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, cfg.Index.Close()) }()
	if cfg.History, err = history.Open(ctx, filepath.Join(data, versionsFile)); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, cfg.History.Close()) }()
	trash, err := fileops.SystemBin()
	if err != nil {
		return err
	}
	cfg.Bin = bin.Bin{To: trash}
	s, err := service.New(ctx, cfg)
	if err != nil {
		return err
	}
	release, err := notesbus.Serve(conn, s)
	if err != nil {
		return err
	}
	defer release()
	var following sync.WaitGroup
	defer following.Wait()
	defer stop()
	if given == "" {
		following.Go(func() { followChoice(ctx, settings, seen, s, report) })
	}
	s.Follow(ctx)
	return nil
}
