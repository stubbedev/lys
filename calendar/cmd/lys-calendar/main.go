// Command lys-calendar keeps the events, todos and reminders of the session,
// for every program that shows or changes one.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendarbus"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/internal/adopt"
	"github.com/stubbedev/lys/calendar/internal/announce"
	"github.com/stubbedev/lys/calendar/internal/letter"
	"github.com/stubbedev/lys/calendar/internal/locale"
	"github.com/stubbedev/lys/calendar/internal/online"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/tzdb"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
)

const (
	busTimeout = 5 * time.Second
	webTimeout = 5 * time.Minute
	storeFile  = "calendar.db"
)

const usage = `Usage: lys-calendar [--store FILE] | --version | --help

lys-calendar keeps the events, todos and reminders of the session and syncs
them with where they are kept. The session bus starts it as
dev.stubbe.lys.Calendar1 when it is first asked for something. The calendar's
window and lysctl calendar and todo are what talks to it.

Options:
  --store FILE
             where they are kept; default $XDG_DATA_HOME/lys-calendar/calendar.db
  --version  print the version and exit
  --help     print this help and exit
`

type command int

const (
	serve command = iota
	printVersion
	printHelp
)

func parseArgs(args []string) (cmd command, path string, err error) {
	flags := flag.NewFlagSet(calendarapi.Program, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	version := flags.Bool("version", false, "")
	flags.StringVar(&path, "store", "", "")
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
	return serve, path, nil
}

func main() {
	cmd, path, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n\n%s", calendarapi.Program, err, usage)
		os.Exit(2)
	}
	switch cmd {
	case printVersion:
		fmt.Println(calendarapi.Program, buildinfo.Version())
	case printHelp:
		fmt.Print(usage)
	case serve:
		if err := run(path); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", calendarapi.Program, err)
			os.Exit(1)
		}
	}
}

func storePath(given string) (string, error) {
	if given != "" {
		return given, nil
	}
	dir, ok := xdg.OS.DataDir(calendarapi.Program)
	if !ok {
		return "", errors.New("neither XDG_DATA_HOME nor HOME is an absolute path")
	}
	return filepath.Join(dir, storeFile), nil
}

// zone is the zone the machine is in, by its name, which files are written
// with. A machine that was given none is in UTC (localtime(5)).
func zone() (*time.Location, error) {
	name, err := tzdb.System.Zone()
	if errors.Is(err, fs.ErrNotExist) {
		return time.UTC, nil
	}
	if err != nil {
		return nil, err
	}
	z, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("the system time zone: %w", err)
	}
	return z, nil
}

// takeOver adds the calendars and reminders the shell kept before.
func takeOver(ctx context.Context, s *service.Service, db *store.Store) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	a := adopt.Adopter{To: s, Marks: db.Marks(), Home: home, Now: time.Now, Untitled: locale.T().Get("calendar-reminder")}
	var errs []error
	if dir, ok := xdg.OS.DataDir(identity.Name); ok {
		errs = append(errs, a.Reminders(ctx, filepath.Join(dir, "reminders.json")))
	}
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	folders, there, err := config.RemovedValue(dir, config.FormerCalendarsPath)
	if there {
		err = a.Folders(ctx, folders)
	}
	return errors.Join(append(errs, err)...)
}

func run(path string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stderr, "", 0)
	report := func(err error) { logger.Printf("%s: %v", calendarapi.Program, err) }
	path, err = storePath(path)
	if err != nil {
		return err
	}
	here, err := zone()
	if err != nil {
		return err
	}
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	taken, err := dbusx.HasOwner(ctx, conn, calendarapi.ServiceAddress.Name)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("serve %s: %w", calendarapi.ServiceAddress.Name, dbusx.ErrNameTaken)
	}
	db, err := store.Open(ctx, path, digest.Reader{Zone: here, Me: func(ical.Person) bool { return false }}, time.Now)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	accounts := accountsapi.NewClient(conn)
	web := &http.Client{Timeout: webTimeout}
	signals := &announce.Announcer{
		Signals: calendarbus.Signals{Conn: conn, Failed: report}, Life: ctx, Ask: desktopnotify.NewSender(conn),
		Does: calendarapi.NewClient(conn), Open: opener.OpenOnce, T: locale.T, Now: time.Now, Zone: zone, Failed: report,
	}
	s, err := service.New(ctx, service.Config{
		Store: db, Rules: ical.Rules{}, Signals: signals, HTTP: web,
		Mailer: letter.Mailer{Mail: mailapi.NewClient(conn), T: locale.T, Zone: zone},
		Clock: func(invoke func(func())) (service.Clock, error) {
			return wallclock.NewSystemClock(invoke, wallclock.LocaltimePath)
		},
		Zone: zone, After: time.After, NewID: rand.Text, NeedsSignIn: davlogin.NeedsSignIn, LocalName: locale.T().Get("calendar-mine"), Log: report,
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	if err := takeOver(ctx, s, db); err != nil {
		report(err)
	}
	release, err := calendarbus.Serve(conn, s)
	if err != nil {
		return err
	}
	defer release()
	known := online.Accounts{
		Login: davlogin.Login{Credentials: accounts, Providers: provider.Known, HTTP: web, Resolver: net.DefaultResolver, Random: rand.Reader}, NewID: rand.Text,
	}
	return accounts.Follow(ctx, accountsapi.Follower{
		Accounts: func(all []accountsapi.Account) {
			of := make([]service.Account, len(all))
			for i, a := range all {
				of[i] = known.Of(a)
			}
			if err := s.SetAccounts(ctx, of); err != nil {
				report(err)
			}
		},
		Credentials: func(id accountsapi.ID) { s.Credentials(string(id)) },
		Failed:      report,
	})
}
