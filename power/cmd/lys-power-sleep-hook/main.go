// Command lys-power-sleep-hook is lys-power's systemd-sleep hook: systemd
// runs it before and after each phase of a sleep, and as the system is
// about to hibernate it keeps a snapshot of the machine, so lys-power
// judges a suspend-then-hibernate's suspend apart from its hibernation.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/sleepcheck"
	"github.com/stubbedev/lys/power/internal/supply"
)

func main() {
	if err := run(os.Args[1:], os.Getenv("SYSTEMD_SLEEP_ACTION"), config.LoadPaths(), time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, "lys-power-sleep-hook:", err)
		os.Exit(1)
	}
}

func run(args []string, action string, paths config.Paths, now time.Time) error {
	step, err := sleepcheck.ParseHook(args, action)
	if err != nil {
		return err
	}
	probe := sleepcheck.Probe{Sys: paths.SysDir, Supply: supply.Supply{Dir: paths.SupplyDir}}
	return sleepcheck.Hook(step, probe, paths.HibernatingPath(), now)
}
