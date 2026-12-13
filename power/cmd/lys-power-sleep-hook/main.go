// Command lys-power-sleep-hook is lys-power's systemd-sleep hook: systemd
// runs it before and after each phase of a sleep, and as the system is
// about to hibernate, and as it suspends again when that failed, it keeps
// a snapshot of the machine, and as the hibernation is over, how long it
// held the kernel suspended, so lys-power judges a suspend-then-hibernate's
// suspend apart from its hibernation and from the suspend after a failed
// one, and a hibernation that failed as none.
package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
	"github.com/stubbedev/lys/power/internal/supply"
)

func main() {
	if err := hook(); err != nil {
		fmt.Fprintln(os.Stderr, "lys-power-sleep-hook:", err)
		os.Exit(1)
	}
}

func hook() error {
	suspended, err := kernelSuspended()
	if err != nil {
		return err
	}
	return run(os.Args[1:], os.Getenv("SYSTEMD_SLEEP_ACTION"), config.LoadPaths(os.Getenv), sleepcheck.Moment{At: time.Now(), Suspended: suspended})
}

func kernelSuspended() (time.Duration, error) {
	var mono, boot unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &mono); err != nil {
		return 0, fmt.Errorf("reading CLOCK_MONOTONIC: %w", err)
	}
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &boot); err != nil {
		return 0, fmt.Errorf("reading CLOCK_BOOTTIME: %w", err)
	}
	return time.Duration(boot.Nano() - mono.Nano()), nil
}

func run(args []string, action string, paths config.Paths, at sleepcheck.Moment) error {
	step, err := sleepcheck.ParseHook(args, action)
	if err != nil {
		return err
	}
	probe := sleepcheck.Probe{Sys: paths.SysDir, Kmsg: paths.KmsgPath(), Supply: supply.Supply{Dir: paths.SupplyDir}}
	return sleepcheck.Hook(step, probe, paths.HibernatingPath(), at)
}
