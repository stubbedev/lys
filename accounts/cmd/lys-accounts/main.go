// Command lys-accounts keeps the accounts of the session: their file, their
// passwords and their sign-ins, for every program that uses one.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/accountsbus"
	"github.com/stubbedev/lys/accounts/accountsfile"
	"github.com/stubbedev/lys/accounts/discover"
	"github.com/stubbedev/lys/accounts/internal/access"
	"github.com/stubbedev/lys/accounts/internal/announce"
	"github.com/stubbedev/lys/accounts/internal/locale"
	"github.com/stubbedev/lys/accounts/oauth"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/buspeer"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
)

const (
	busTimeout   = 5 * time.Second
	programsFlag = "programs"
)

const usage = `Usage: lys-accounts [--programs DIR]... | --version | --help

lys-accounts keeps the accounts of the session: the file
~/.config/lys/accounts.yaml, their passwords and their sign-ins, for Mail and
everything else that uses an account. The session bus starts it as
dev.stubbe.lys.Accounts1 when it is first asked for something. lysctl account
and Settings are what talks to it.

Passwords, sign-ins and changes are for the programs of lys alone: those beside
lys-accounts, and those in the directories of --programs.

Options:
  --programs DIR
             a directory that programs of lys are in, as for the ones beside
             lys-accounts; may be given more than once
  --version  print the version and exit
  --help     print this help and exit
`

type command int

const (
	serve command = iota
	printVersion
	printHelp
)

func parseArgs(args []string) (cmd command, programs []string, err error) {
	fs := flag.NewFlagSet(accountsapi.Program, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	version := fs.Bool("version", false, "")
	fs.Func(programsFlag, "", func(dir string) error { programs = append(programs, dir); return nil })
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return printHelp, nil, nil
		}
		return serve, nil, err
	}
	if fs.NArg() > 0 {
		return serve, nil, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *version {
		return printVersion, nil, nil
	}
	return serve, programs, nil
}

func main() {
	cmd, programs, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n\n%s", accountsapi.Program, err, usage)
		os.Exit(2)
	}
	switch cmd {
	case printVersion:
		fmt.Println(accountsapi.Program, buildinfo.Version())
	case printHelp:
		fmt.Print(usage)
	case serve:
		if err := run(programs); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", accountsapi.Program, err)
			os.Exit(1)
		}
	}
}

func run(programs []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stderr, "", 0)
	report := func(err error) { logger.Printf("%s: %v", accountsapi.Program, err) }
	store, err := accountsfile.NewStore(provider.Known, xdg.OS)
	if err != nil {
		return err
	}
	own, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the programs beside this one: %w", err)
	}
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	gate, err := access.New(buspeer.New(buspeer.FromBus(conn), kernfs.Proc, report), append(programs, filepath.Dir(own)), report)
	if err != nil {
		return err
	}
	t := locale.T()
	svc := accountsbus.New(conn, accountsbus.Config{
		Store: store,
		Effects: oauth.Effects{
			Keyring: client.NewKeychain(conn), HTTP: &http.Client{Timeout: oauth.RequestTimeout}, Now: time.Now, Random: rand.Reader,
			Pages: oauth.Pages{Done: t.Get("accounts-page-done"), Refused: t.Get("accounts-page-refused"), Stale: t.Get("accounts-page-stale")},
		},
		Finder: discover.Finder{Table: provider.Known, DNS: net.DefaultResolver, HTTP: http.DefaultTransport},
		Announce: announce.Announcer{
			Table: provider.Known, Ask: desktopnotify.NewSender(conn), Begin: accountsapi.NewClient(conn).SignIn, Open: open, Run: start,
		},
		Gate: gate,
		Log:  logger,
	})
	defer svc.Close()
	watcher, err := store.Watch(accountsfile.DefaultQuiet, report)
	if err != nil {
		return err
	}
	defer func() { _ = watcher.Close() }()
	release, err := svc.Serve()
	if err != nil {
		return err
	}
	defer release()
	svc.Follow(ctx, watcher.Changed())
	return nil
}

func open(uri, token string) error {
	apps := opener.NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	opened, err := opener.Opener(apps.Wait, nil, spawn.New())(uri, token)
	if err == nil && !opened {
		return fmt.Errorf("no program opens %s", uri)
	}
	return err
}

func start(argv []string, token string) error {
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // lys-settings at one of its settings
	cmd.Env = append(os.Environ(), xdg.ActivationTokenEnv+"="+token)
	return spawn.New().Detached(cmd, argv[0])
}
