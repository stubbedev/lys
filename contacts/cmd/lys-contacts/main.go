// Command lys-contacts keeps the people the user knows,
// for every program that shows, names or writes to one.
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
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/contactsbus"
	"github.com/stubbedev/lys/contacts/internal/adopt"
	"github.com/stubbedev/lys/contacts/internal/locale"
	"github.com/stubbedev/lys/contacts/internal/online"
	"github.com/stubbedev/lys/contacts/service"
	"github.com/stubbedev/lys/contacts/store"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/msgraph"
	"github.com/stubbedev/lys/lib/undolog"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	busTimeout = 5 * time.Second
	webTimeout = 5 * time.Minute
	maxPicture = 16 << 20
	storeFile  = "contacts.db"
)

const usage = `Usage: lys-contacts [--store FILE] | --version | --help

lys-contacts keeps the people the user knows and syncs them with where their
address books are kept. The session bus starts it as dev.stubbe.lys.Contacts1
when it is first asked for something. Mail, the calendar, the launcher and
lysctl contact are what talks to it.

Options:
  --store FILE
             where they are kept; default $XDG_DATA_HOME/lys-contacts/contacts.db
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
	flags := flag.NewFlagSet(contactsapi.Program, flag.ContinueOnError)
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
		fmt.Fprintf(os.Stderr, "%s: %v\n\n%s", contactsapi.Program, err, usage)
		os.Exit(2)
	}
	switch cmd {
	case printVersion:
		fmt.Println(contactsapi.Program, buildinfo.Version())
	case printHelp:
		fmt.Print(usage)
	case serve:
		if err := run(path); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", contactsapi.Program, err)
			os.Exit(1)
		}
	}
}

func storePath(given string) (string, error) {
	if given != "" {
		return given, nil
	}
	dir, ok := xdg.OS.DataDir(contactsapi.Program)
	if !ok {
		return "", errors.New("neither XDG_DATA_HOME nor HOME is an absolute path")
	}
	return filepath.Join(dir, storeFile), nil
}

// takeOver adds the folder of contacts that the launcher read before.
func takeOver(ctx context.Context, s *service.Service, db *store.Store) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return err
	}
	folder, there, err := config.RemovedValue(dir, config.FormerContactsFolderPath)
	if err != nil || !there {
		return err
	}
	return adopt.Adopter{To: s, Marks: db.Marks(), Home: home}.Folder(ctx, folder)
}

// fetcher reads the pictures that servers name, each whole within its limits.
func fetcher(web *http.Client) func(context.Context, string) ([]byte, error) {
	return func(ctx context.Context, address string) ([]byte, error) {
		at, err := url.Parse(address)
		if err != nil {
			return nil, err
		}
		client, err := dav.New(dav.Config{URL: at, HTTP: web, Limits: dav.Limits{Bytes: maxPicture, Time: webTimeout}})
		if err != nil {
			return nil, err
		}
		file, err := client.Download(ctx, at, dav.Validators{})
		return file.Data, err
	}
}

func run(path string) (err error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	logger := log.New(os.Stderr, "", 0)
	report := func(err error) { logger.Printf("%s: %v", contactsapi.Program, err) }
	path, err = storePath(path)
	if err != nil {
		return err
	}
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	taken, err := dbusx.HasOwner(ctx, conn, contactsapi.ServiceAddress.Name)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("serve %s: %w", contactsapi.ServiceAddress.Name, dbusx.ErrNameTaken)
	}
	db, err := store.Open(ctx, path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	accounts := accountsapi.NewClient(conn)
	web := &http.Client{Timeout: webTimeout}
	s, err := service.New(ctx, service.Config{
		Store: db, Signals: contactsbus.Signals{Conn: conn, Failed: report}, Now: time.Now, After: time.After, NewID: rand.Text, FirstUndo: undolog.AnyStart(),
		NeedsSignIn: davlogin.NeedsSignIn, Decode: helped.Decode, Fetch: fetcher(web), LocalName: locale.T().Get("contacts-mine"), Log: report,
		Stands: func(account string, at keeper.Standing) {
			if err := accounts.Report(ctx, davlogin.Status(accountsapi.ID(account), accountsapi.ServiceContacts, at)); err != nil && ctx.Err() == nil {
				report(err)
			}
		},
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, s.Close()) }()
	if err := takeOver(ctx, s, db); err != nil {
		report(err)
	}
	release, err := contactsbus.Serve(conn, s)
	if err != nil {
		return err
	}
	defer release()
	graph, err := url.Parse(msgraph.Root)
	if err != nil {
		return fmt.Errorf("the address of Microsoft Graph: %w", err)
	}
	known := online.Accounts{
		Login: davlogin.Login{Credentials: accounts, Providers: provider.Known, HTTP: web, Resolver: net.DefaultResolver, Random: rand.Reader}, NewID: rand.Text, Graph: graph, Now: time.Now,
	}
	return accounts.Follow(ctx, accountsapi.Follower{
		Accounts: func(all []accountsapi.Account) {
			if err := s.SetAccounts(ctx, known.Of(all)); err != nil {
				report(err)
			}
		},
		Credentials: func(id accountsapi.ID) { s.SyncAccount(string(id)) },
		Sync:        func(id accountsapi.ID) { s.SyncAccount(string(id)) },
		Failed:      report,
	})
}
