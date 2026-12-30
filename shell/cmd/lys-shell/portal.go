package main

import (
	"context"
	"fmt"
	"io"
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
	"github.com/stubbedev/lys/shell/portal"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// servePortal serves the portal backend until SIGTERM, SIGINT or the end of the
// session bus, then clears the live sessions.
func servePortal(_, stderr io.Writer) error {
	gcpolicy.Apply(gcpolicy.Resident)
	cfg, err := config.Open(os.Getenv)
	if cfg == nil {
		return fmt.Errorf("portal: cannot load configuration: %w", err)
	}
	if err != nil {
		// Hot reload failed to start; the loaded config still serves.
		_, _ = fmt.Fprintf(stderr, "portal: config hot reload unavailable: %v\n", err)
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("portal: cannot connect to session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	defer context.AfterFunc(conn.Context(), cancel)()
	wm := wmclient.Session(os.Getenv)
	if stopFollow, err := lyswm.FollowReducedMotion(ctx, wm, cfg.SetSessionReducedMotion, cfg.ClearSessionReducedMotion); err != nil {
		_, _ = fmt.Fprintf(stderr, "portal: lys-wm reduced motion unavailable: %v\n", err)
	} else {
		defer stopFollow()
	}
	apps := opener.NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	stop, err := portal.New(portal.Deps{Conn: conn, Config: cfg, Spawner: spawn.New(), Now: time.Now, Getenv: os.Getenv, Resolve: apps.Wait, WM: wm}).Serve()
	if err != nil {
		return fmt.Errorf("portal: %w", err)
	}
	<-ctx.Done()
	stop()
	return nil
}

// sharePicker is the custom picker of xdg-desktop-portal-hyprland: it hands
// XDPH_WINDOW_SHARING_LIST to the shell's picker, with the restore token
// allowed beforehand or not, and prints the `[SELECTION]` line alone, which
// xdph parses. A cancelled one prints nothing.
type sharePicker struct{ allowToken bool }

func (p sharePicker) run(stdout, _ io.Writer) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("portal share-picker: cannot connect to session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	selection, err := sharepickeripc.NewClient(conn).Pick(context.Background(), portaldialogs.Caller{}, sharepickeripc.Request{
		WindowList: os.Getenv("XDPH_WINDOW_SHARING_LIST"), Sources: sharepickeripc.AllSources, AllowToken: p.allowToken,
	})
	if err != nil {
		return fmt.Errorf("portal share-picker: %w", err)
	}
	if selection != "" {
		_, err = fmt.Fprintf(stdout, "[SELECTION]%s\n", selection)
	}
	return err
}
