package main

import (
	"context"
	"crypto/rand"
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

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/publicnet"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/body"
	"github.com/stubbedev/lys/mail/imapsync"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailbus"
	"github.com/stubbedev/lys/mail/met"
	"github.com/stubbedev/lys/mail/rawcache"
	"github.com/stubbedev/lys/mail/remote"
	"github.com/stubbedev/lys/mail/store"
	"github.com/stubbedev/lys/mail/submit"
)

const busTimeout = 5 * time.Second

type options struct {
	store  string
	cache  string
	parser string
}

func parse(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet(mailapi.Program, flag.ContinueOnError)
	fs.SetOutput(stderr)
	var o options
	fs.StringVar(&o.store, "store", "", "the mail store; default $XDG_DATA_HOME/lys-mail/mail.db")
	fs.StringVar(&o.cache, "cache", "", "the directory fetched messages are cached in; default $XDG_CACHE_HOME/lys-mail/messages")
	fs.StringVar(&o.parser, "body-parser", "", "the absolute path of lys-mail-body; default the one installed beside lys-mail")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.store == "" {
		dir, ok := xdg.OS.DataDir(mailapi.Program)
		if !ok {
			return options{}, errors.New("neither XDG_DATA_HOME nor HOME is an absolute path")
		}
		o.store = filepath.Join(dir, store.FileName)
	}
	if o.cache == "" {
		dir, ok := xdg.OS.CacheDir(mailapi.Program)
		if !ok {
			return options{}, errors.New("neither XDG_CACHE_HOME nor HOME is an absolute path")
		}
		o.cache = filepath.Join(dir, rawcache.DirName)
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

func bodyParser(given string) (string, error) {
	if given != "" {
		return given, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find the running program: %w", err)
	}
	return body.Beside(exe)
}

// stayOff leaves mail to the service that has its name. One that let go of it
// since is an error, as nothing would serve mail then.
func stayOff(ctx context.Context, conn *dbus.Conn, logger *log.Logger) error {
	owner, err := dbusx.NameOwner(ctx, conn, mailapi.ServiceAddress.Name)
	if err != nil {
		return fmt.Errorf("the service that kept lys-mail from its name: %w", err)
	}
	logger.Printf("lys-mail: %s is already served by %s; staying off", mailapi.ServiceAddress.Name, owner)
	return nil
}

func run(o options) error {
	logger := log.New(os.Stderr, "", 0)
	helper, err := bodyParser(o.parser)
	if err != nil {
		return err
	}
	parser, err := body.NewParser(helper, body.DefaultMemory, body.DefaultTimeout)
	if err != nil {
		return err
	}
	defer parser.Close()
	st, err := store.Open(o.store)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	cache, err := rawcache.Open(o.cache, rawcache.DefaultLimit, time.Now)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	accounts := accountsapi.NewClient(conn)
	logins := mailbus.Logins{Credentials: accounts, Providers: provider.Known}

	backoff := imapsync.Backoff{Initial: 2 * time.Second, Max: 5 * time.Minute, Attempts: 20}
	fetcher := remote.New(publicnet.Public)
	defer fetcher.Close()
	svc := mailbus.NewService(conn, mailbus.Config{
		Store: st, Cache: cache, Parser: parser, Remote: fetcher, Log: logger, Now: time.Now, Random: rand.Reader,
		EngineFor: func(ctx context.Context, a accountsapi.Account, events imapsync.Events) (mailbus.Engine, error) {
			e, err := imapsync.New(ctx, imapsync.Config{
				Account:     a,
				Dial:        imapsync.ServerDialer(a.Mail.IMAP),
				Credentials: logins.Reader(a),
				Store:       st,
				Excerpts:    parser,
				Cache:       cache,
				Prefetch:    imapsync.DefaultPrefetch,
				Events:      events,
				Backoff:     backoff,
				IdleRefresh: imapsync.DefaultIdleRefresh,
				Log:         logger,
			})
			if err != nil {
				return nil, err
			}
			return e, nil
		},
		Report:    func(st accountsapi.Status) error { return accounts.Report(context.WithoutCancel(ctx), st) },
		SenderFor: logins.Senders(submit.ServerDialer),
	})
	defer svc.Close()
	release, err := mailbus.Serve(conn, svc)
	if errors.Is(err, dbusx.ErrNameTaken) {
		return stayOff(ctx, conn, logger)
	}
	if err != nil {
		return err
	}
	defer release()

	var telling sync.WaitGroup
	defer telling.Wait()
	defer stop()
	teller := met.Teller{Store: st, Contacts: contactsapi.NewClient(conn), After: time.After, Log: func(err error) { logger.Printf("lys-mail: %v", err) }}
	telling.Go(func() { teller.Run(ctx) })
	return svc.Follow(ctx, accounts)
}
