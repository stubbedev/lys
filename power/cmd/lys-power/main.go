// Command lys-power applies power-source policy on Linux laptops: it
// sets the power profile (the platform profile and the CPUs' energy
// preference) on AC edges and adaptively moves
// the battery charge thresholds so the machine leaves the desk with a full
// battery without spending its life plugged in at 100%. As a user service
// it also sets the backlight from the room's light, and answers the idle
// dim's camera check for a face turned to the screen.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/sdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/attend"
	"github.com/stubbedev/lys/power/internal/autobright"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/daemon"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/powerbus"
)

const usage = `lys-power: power profile swapping and adaptive battery charging

Usage:
  lys-power run       Evaluate continuously (the daemon mode); lysctl power
                      shows and changes what it holds
  lys-power once      Evaluate once (for timer/udev-driven setups)
  lys-power brightness
                      Set the backlight from the room's light (a user service)
  lys-power attention Answer the idle dim's camera check for a face turned to
                      the screen (a user service the check starts)
  lys-power version   Print the version

Paths can be overridden with LYS_POWER_SUPPLY_DIR, LYS_POWER_STATE_DIR and
LYS_POWER_RUNTIME_DIR; where brightness looks for a light sensor and a
camera with LYS_POWER_IIO_DIR and LYS_POWER_DEV_DIR, which attention
reads for its cameras too; where the energy per app is read from
the cgroups, processes, RAPL counters and panel self refresh with
LYS_POWER_CGROUP_DIR, LYS_POWER_PROC_DIR, LYS_POWER_POWERCAP_DIR and
LYS_POWER_DRI_DEBUG_DIR; the sysfs root of the
device power policy with LYS_POWER_SYS_DIR.

LYS_POWER_DEVICE_POLICY is battery (idle devices power down on battery),
always (PCI and USB devices also sleep on AC) or off. LYS_POWER_DEVICE_DENY
lists devices it never touches, as pci:vendor:device or usb:vendor:product.
LYS_POWER_USB_WAKE is keep (the default: every device keeps its wakeup) or
battery (removable USB devices cannot wake the machine on battery).
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	err := dispatch(os.Args[1:], os.Getenv, log)
	switch {
	case err == nil:
	case errors.Is(err, errUnknownCommand):
		fmt.Fprint(os.Stderr, err)
		os.Exit(2)
	case errors.Is(err, errConfiguration):
		log.Error("lys-power configuration", "err", err)
		os.Exit(2)
	default:
		log.Error("lys-power failed", "err", err)
		os.Exit(1)
	}
}

var (
	// errUnknownCommand marks dispatch failures that are usage problems and
	// exit non-zero after printing the rendered message.
	errUnknownCommand = errors.New("unknown command")
	// errConfiguration is a LYS_POWER_* policy setting that does not
	// parse, which fails only the commands that manage devices.
	errConfiguration = errors.New("configuration")
)

func loadConfig(paths config.Paths, getenv config.Getenv) (config.Config, error) {
	cfg, err := config.Load(paths, getenv)
	if err != nil {
		return config.Config{}, fmt.Errorf("%w: %w", errConfiguration, err)
	}
	return cfg, nil
}

func dispatch(args []string, getenv config.Getenv, log *slog.Logger) error {
	paths := config.LoadPaths(getenv)
	command := args[0]
	switch command {
	case "version", "--version":
		fmt.Println(powerbus.Program, buildinfo.Version())
		return nil
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	case "run":
		cfg, err := loadConfig(paths, getenv)
		if err != nil {
			return err
		}
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return daemon.Run(ctx, cfg, daemon.Host{Log: log, Now: time.Now, Ready: func() error { return sdnotify.Notify(getenv(sdnotify.Env), "READY=1") }})
	case "brightness":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return autobright.Run(ctx, paths, log)
	case "attention":
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return attend.Run(ctx, paths, log)
	case "once":
		cfg, err := loadConfig(paths, getenv)
		if err != nil {
			return err
		}
		supplies, err := supply.Supply{Dir: cfg.SupplyDir}.Read()
		if err != nil {
			return err
		}
		return withBus(log, func(conn *dbus.Conn) error {
			pp, err := daemon.OpenProfile(context.Background(), cfg, log, conn, supplies.Mains)
			if err != nil {
				return err
			}
			policy := daemon.Policy{Cfg: cfg, Log: log}
			if pp != nil {
				policy.Profile = pp
			}
			source := supplies.Source()
			result, err := policy.Eval(time.Now(), supplies)
			log.Info("evaluated", "source", source, "result", result)
			if conn == nil {
				log.Warn("device power left alone", "err", daemon.ErrNoBus)
				return err
			}
			return errors.Join(err, daemon.NewDevicePower(cfg, conn, log).Apply(context.Background(), source))
		})
	default:
		return fmt.Errorf("%w: %q\n\n%s", errUnknownCommand, command, usage)
	}
}

// withBus runs fn with a fresh system bus connection, or with nil when
// there is no bus: one-shot commands must not fail on a machine without
// D-Bus.
func withBus(log *slog.Logger, fn func(*dbus.Conn) error) error {
	conn, err := dbusx.DialSystem(context.Background(), config.BusTimeout)
	if err != nil {
		log.Info("system bus unavailable, skipping power profiles and device power", "err", err)
		return fn(nil)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			log.Warn("closing system bus", "err", err)
		}
	}()
	return fn(conn)
}
