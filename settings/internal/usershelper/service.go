// Package usershelper is lys-users, the accounts service: run as root
// and activated on the system bus as accounts.Address.Name, it takes one
// change to the user accounts per call, asks polkit whether the caller
// may make it, and makes it in the account files itself, answering a
// refusal or a failure with an accounts.Error.
package usershelper

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/polkit"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/accounts"
)

const (
	// callTimeout bounds one call, the caller's authentication included.
	callTimeout = 10 * time.Minute
	maxRequest  = 2*accounts.MaxPictureBytes + 64<<10
	busTimeout  = 10 * time.Second
)

// service is the exported object; Change is its one method.
type service struct {
	conn *dbus.Conn
	sys  system
	log  *log.Logger
}

// Change makes the encoded accounts.Request for the caller polkit
// authorises for its class.
func (s service) Change(sender dbus.Sender, request []byte) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if aerr := s.change(ctx, sender, request); aerr != nil {
		s.log.Printf("refused a request of %s: %v", sender, aerr)
		return aerr.BusError()
	}
	return nil
}

func (s service) change(ctx context.Context, sender dbus.Sender, request []byte) *accounts.Error {
	if len(request) > maxRequest {
		return accounts.Errorf(accounts.ErrInvalid, "the request is over %d bytes", maxRequest)
	}
	r, err := accounts.Decode(request)
	if err != nil {
		return accounts.Errorf(accounts.ErrInvalid, "%v", err)
	}
	authorize := busauth.Polkit(s.conn, polkit.Action(r.Class().Action()))
	return accountsError(busauth.Run(ctx, s.conn, sender, func(ctx context.Context, c busauth.Caller) error {
		if err := authorize(ctx, c); err != nil {
			return err
		}
		if aerr := s.sys.change(ctx, c.UID, r); aerr != nil {
			return aerr
		}
		return nil
	}))
}

func accountsError(err error) *accounts.Error {
	if err == nil {
		return nil
	}
	if r, ok := errors.AsType[busauth.Refusal](err); ok {
		return accounts.Errorf(accounts.ErrNotAuthorized, "%s", r.Reason)
	}
	if aerr, ok := errors.AsType[*accounts.Error](err); ok {
		return aerr
	}
	return accounts.Errorf(accounts.ErrFailed, "%v", err)
}

// serve exports the service on conn and takes its name.
func serve(conn *dbus.Conn, sys system, logger *log.Logger) (func(), error) {
	release, err := dbusx.Serve(conn, dbusx.Service{Name: accounts.Address.Name, Path: accounts.Address.Path, Interface: accounts.Interface, Methods: service{conn: conn, sys: sys, log: logger}})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", accounts.Address.Name, err)
	}
	return release, nil
}

var errUsage = errors.New("usage")

func parseArgs(args []string, stderr io.Writer) (nixosFile string, err error) {
	fs := flag.NewFlagSet("lys-users", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&nixosFile, "nixos", "", "the `file` in which the lys-settings NixOS module says what the configuration declares")
	if err := fs.Parse(args); err != nil {
		return "", errUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(stderr, "lys-users takes no arguments, only flags: %q\n", fs.Args())
		return "", errUsage
	}
	return nixosFile, nil
}

// Main is lys-users with args after the program name: it serves the
// system bus until SIGTERM or SIGINT. It exits 0 once stopped, 1 when
// it cannot serve, and 2 on a malformed command line.
func Main(args []string, stderr io.Writer) int {
	logger := log.New(stderr, "lys-users: ", 0)
	nixosFile, err := parseArgs(args, stderr)
	if err != nil {
		return 2
	}
	sys := liveSystem(nil)
	if sys.nixos, err = readNixOS(sys.etc, nixosFile); err != nil {
		logger.Print(err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, sys, logger); err != nil {
		logger.Print(err)
		return 1
	}
	return 0
}

func run(ctx context.Context, sys system, logger *log.Logger) error {
	conn, err := dbusx.DialSystem(ctx, busTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	release, err := serve(conn, sys, logger)
	if err != nil {
		return err
	}
	defer release()
	<-ctx.Done()
	return nil
}
