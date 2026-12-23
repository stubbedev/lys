package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/dbuscli"
	"github.com/stubbedev/lys/shell/portal"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// runPortal is `lys-shell portal` / `lys-shell portal run`: the backend serves until SIGTERM or SIGINT, then clears
// the live sessions and exits 0; a failure to start is exit 1.
func runPortal(m *cli.Matches) error {
	gcpolicy.Apply(gcpolicy.Resident)
	fail := func(err error) error {
		_, _ = fmt.Fprintf(m.Stderr(), "portal backend failed: %v\n", err)
		return cli.ExitError{Code: 1}
	}
	cfg, err := config.Open(os.Getenv)
	if cfg == nil {
		return fail(fmt.Errorf("cannot load configuration: %w", err))
	}
	if err != nil {
		// Hot reload failed to start; the loaded config still serves.
		_, _ = fmt.Fprintf(m.Stderr(), "portal: config hot reload unavailable: %v\n", err)
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fail(fmt.Errorf("cannot connect to session bus: %w", err))
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	wm := wmclient.Session(os.Getenv)
	if stopFollow, err := lyswm.FollowReducedMotion(ctx, wm, cfg.SetSessionReducedMotion, cfg.ClearSessionReducedMotion); err != nil {
		_, _ = fmt.Fprintf(m.Stderr(), "portal: lys-wm reduced motion unavailable: %v\n", err)
	} else {
		defer stopFollow()
	}
	apps := opener.NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	stop, err := portal.New(portal.Deps{Conn: conn, Config: cfg, Spawner: spawn.New(), Now: time.Now, Getenv: os.Getenv, Resolve: apps.Wait, WM: wm}).Serve()
	if err != nil {
		return fail(err)
	}
	<-ctx.Done()
	stop()
	return nil
}

// runSharePicker is `lys-shell portal share-picker`, the
// xdg-desktop-portal-hyprland custom picker: it
// forwards XDPH_WINDOW_SHARING_LIST to the shell's picker and prints
// only the `[SELECTION]` line on stdout, which xdph parses; a cancel
// prints nothing.
func runSharePicker(m *cli.Matches) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		_, _ = fmt.Fprintf(m.Stderr(), "Failed to connect to D-Bus session bus: %v\n", err)
		return cli.ExitError{Code: 1}
	}
	defer func() { _ = conn.Close() }()
	// The legacy single-select path: never multi-select.
	selection, err := sharepickeripc.NewClient(conn).Pick(context.Background(), portaldialogs.Caller{}, sharepickeripc.Request{
		WindowList: os.Getenv("XDPH_WINDOW_SHARING_LIST"), Sources: sharepickeripc.AllSources, AllowToken: m.Flag("allow_token"),
	})
	if err != nil {
		_, _ = fmt.Fprintln(m.Stderr(), dbuscli.FormatError("SharePicker", "open share picker", err))
		return cli.ExitError{Code: 1}
	}
	if selection != "" {
		_, _ = fmt.Fprintf(m.Stdout(), "[SELECTION]%s\n", selection)
	}
	return nil
}
