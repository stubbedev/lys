package bar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

func TestShell1AnswersHowTheLockWent(t *testing.T) {
	bin := t.TempDir()
	command := filepath.Join(bin, program.Login)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	locks := "echo " + lockclient.LockedLine
	for _, tc := range []struct {
		name    string
		enabled bool
		script  string
		want    error
	}{
		{"enabled", true, locks, nil},
		{"held by another lys-login", true, fmt.Sprintf("exit %d", lockclient.ExitHeld), nil},
		{"refused by the compositor", true, fmt.Sprintf("exit %d", lockclient.ExitRefused), dbusx.ErrRefused},
		{"disabled", false, locks, dbusx.ErrRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fdtest.WriteExecutable(t, command, []byte("#!/bin/sh\n"+tc.script+"\n"))
			cfg := config.Defaults()
			cfg.Login.Lock.Enabled = tc.enabled
			cfg.Login.Lock.LockOnStart = false
			locked := make(chan struct{}, 1)
			locker, stop := lockclient.Start(nil, spawn.New(), func() *config.Config { return cfg }, lockclient.Events{
				Locked:   func() { locked <- struct{}{} },
				Unlocked: func() {},
			})
			t.Cleanup(stop)
			bus := dbustest.Start(t)
			shellbustest.Serve(t, bus.Conn(t), shellipc.NewDaemon(shellControl{locker: locker}).Export)
			if err := shellipc.NewClient(bus.Conn(t)).Lock(t.Context()); !errors.Is(err, tc.want) {
				t.Fatalf("lock: %v, want %v", err, tc.want)
			}
			if tc.enabled && tc.script == locks {
				waittest.For(t, locked, "the lock screen to start")
			}
		})
	}
}
