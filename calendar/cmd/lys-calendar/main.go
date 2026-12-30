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
	"sync"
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
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/tzdb"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/undolog"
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

// settings are what the user chose about the calendar, as they are now.
func settings() (config.CalendarConfig, error) {
	user, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return config.CalendarConfig{}, fmt.Errorf("read the settings of the calendar: %w", err)
	}
	return user.Config().Calendar, nil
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

// followContacts has s read the birthdays now and whenever contacts change,
// until stop or the end of ctx. No contacts have none.
func followContacts(ctx context.Context, contacts contactsapi.Client, s *service.Service, report func(error)) (stop func() error, err error) {
	ctx, cancel := context.WithCancel(ctx)
	changes, unwatch, err := contacts.Changes(ctx)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("follow the contacts: %w", err)
	}
	var following sync.WaitGroup
	following.Go(func() {
		for again := true; again; {
			if err := s.ContactsChanged(ctx); err != nil && ctx.Err() == nil && !errors.Is(err, dbusx.ErrNotRunning) {
				report(err)
			}
			select {
			case <-ctx.Done():
				return
			case _, again = <-changes:
			}
		}
	})
	return func() error {
		cancel()
		following.Wait()
		return unwatch()
	}, nil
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
	accounts, contacts := accountsapi.NewClient(conn), contactsapi.NewClient(conn)
	web, notices := &http.Client{Timeout: webTimeout}, desktopnotify.NewSender(conn)
	signals := &announce.Announcer{
		Signals: calendarbus.Signals{Conn: conn, Failed: report}, Life: ctx, Ask: notices, Tell: notices,
		Does: calendarapi.NewClient(conn), Window: calendarapi.NewApp(conn), Open: opener.OpenOnce, T: locale.T, Now: time.Now, Zone: zone, Failed: report,
	}
	s, err := service.New(ctx, service.Config{
		Store: db, Rules: ical.Rules{}, Signals: signals, Invites: signals, HTTP: web,
		Mailer: letter.Mailer{Mail: mailapi.NewClient(conn), T: locale.T, Zone: zone},
		Clock: func(invoke func(func())) (service.Clock, error) {
			return wallclock.NewSystemClock(invoke, wallclock.LocaltimePath)
		},
		Zone: zone, After: time.After, NewID: rand.Text, FirstUndo: undolog.AnyStart(), NeedsSignIn: davlogin.NeedsSignIn, Settings: settings, LocalName: locale.T().Get("calendar-mine"), Lacks: signals.Lacks, Log: report,
		Stands: func(account string, of service.Use, at keeper.Standing) {
			if err := accounts.Report(ctx, davlogin.Status(accountsapi.ID(account), online.Service(of), at)); err != nil && ctx.Err() == nil {
				report(err)
			}
		},
		Contacts: contacts, ContactsName: locale.T().Get("calendar-birthdays"), DayName: func(d contactsapi.Day) string { return locale.DayName(locale.T(), d) },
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
	unfollow, err := followContacts(ctx, contacts, s, report)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, unfollow()) }()
	roots, err := online.Known()
	if err != nil {
		return err
	}
	known := online.Accounts{
		Login: davlogin.Login{Credentials: accounts, Providers: provider.Known, HTTP: web, Resolver: net.DefaultResolver, Random: rand.Reader}, NewID: rand.Text,
		Roots: roots, Zone: zone, Now: time.Now,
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
		Credentials: func(id accountsapi.ID) { s.SyncAccount(string(id)) },
		Sync:        func(id accountsapi.ID) { s.SyncAccount(string(id)) },
		Failed:      report,
	})
}
