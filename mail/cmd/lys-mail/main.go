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
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"

	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailbus"
	"github.com/stubbedev/lys/mail/store"
)

const busTimeout = 5 * time.Second

type options struct {
	config string
	store  string
	parser string
}

func parse(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet(account.App, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o options
	fs.StringVar(&o.config, "config", "", "the accounts file; default $XDG_CONFIG_HOME/lys-mail/accounts.yaml")
	fs.StringVar(&o.store, "store", "", "the mail store; default $XDG_DATA_HOME/lys-mail/mail.db")
	fs.StringVar(&o.parser, "body-parser", "", "the absolute path of lys-mail-body; default the one installed beside lys-mail")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.config == "" {
		path, err := account.Path(xdg.OS)
		if err != nil {
			return options{}, err
		}
		o.config = path
	}
	if o.store == "" {
		dir, ok := xdg.OS.DataDir(account.App)
		if !ok {
			return options{}, errors.New("neither XDG_DATA_HOME nor HOME is an absolute path")
		}
		o.store = filepath.Join(dir, "mail.db")
	}
	return o, nil
}

func main() {
	o, err := parse(os.Args[1:], os.Stderr)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "lys-mail:", err)
		}
		os.Exit(2)
	}
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "lys-mail:", err)
		os.Exit(1)
	}
}

func run(o options) error {
	cfg, err := account.Load(o.config)
	if err != nil {
		return err
	}
	parser, err := body.NewParser(o.parser, body.DefaultMemory, body.DefaultTimeout)
	if err != nil {
		return err
	}
	st, err := store.Open(o.store)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	if err := dropRemoved(ctx, st, cfg); err != nil {
		return err
	}
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	keyring := client.NewKeychain(conn)
	logger := log.New(os.Stderr, "", 0)

	var engines []*imapsync.Engine
	svc, err := mailbus.NewService(conn, st, parser, logger, cfg.Accounts, func(a account.Account, events imapsync.Events) (mailbus.Engine, error) {
		e, err := imapsync.New(ctx, imapsync.Config{
			Account: a,
			Dial:    imapsync.ServerDialer(a.IMAP),
			Password: func(ctx context.Context) ([]byte, error) {
				return account.Password(ctx, keyring, a.ID, account.IMAP)
			},
			Store:       st,
			Excerpts:    parser,
			Events:      events,
			Backoff:     imapsync.DefaultBackoff,
			IdleRefresh: imapsync.DefaultIdleRefresh,
			Log:         logger,
		})
		if err != nil {
			return nil, err
		}
		engines = append(engines, e)
		return e, nil
	})
	if err != nil {
		return err
	}
	release, err := mailbus.Serve(conn, svc)
	if errors.Is(err, dbusx.ErrNameTaken) {
		owner, _ := dbusx.NameOwner(ctx, conn, mailapi.BusName)
		logger.Printf("lys-mail: %s is already served by %s; staying off", mailapi.BusName, owner)
		return nil
	}
	if err != nil {
		return err
	}
	defer release()

	var wg sync.WaitGroup
	for _, e := range engines {
		wg.Go(func() { e.Run(ctx) })
	}
	logger.Printf("lys-mail: serving %s for %d accounts from %s", mailapi.BusName, len(cfg.Accounts), o.config)
	<-ctx.Done()
	wg.Wait()
	return nil
}

func dropRemoved(ctx context.Context, st *store.Store, cfg account.Config) error {
	stored, err := st.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range stored {
		if slices.ContainsFunc(cfg.Accounts, func(c account.Account) bool { return string(c.ID) == a.Name }) {
			continue
		}
		if err := st.DropAccount(ctx, a.Name); err != nil {
			return err
		}
	}
	return nil
}
