package lockcli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	"github.com/stubbedev/lys/shell/service/shellipc"
)

type lockScreen struct {
	locks dbustest.Var[int]
	err   error
}

func (s *lockScreen) Lock(context.Context) error {
	s.locks.Update(func(n int) int { return n + 1 })
	return s.err
}

func (*lockScreen) Quit() {}

func (*lockScreen) Inspect() {}

func TestLockStartsTheShellsLockScreenAndSaysSo(t *testing.T) {
	bus := dbustest.Start(t)
	screen := &lockScreen{}
	shellbustest.Serve(t, bus.Conn(t), shellipc.NewDaemon(screen).Export)
	var out strings.Builder
	if err := lock(t.Context(), bus.Conn(t), nil, &out); err != nil || out.String() != "Session locked\n" || screen.locks.Load() != 1 {
		t.Errorf("lock: %v, %q, locked %d times", err, out.String(), screen.locks.Load())
	}
}

func TestALockTheShellRefusesFailsAndClaimsNothing(t *testing.T) {
	bus := dbustest.Start(t)
	shellbustest.Serve(t, bus.Conn(t), shellipc.NewDaemon(&lockScreen{err: lockclient.ErrDisabled}).Export)
	var out strings.Builder
	if err := lock(t.Context(), bus.Conn(t), nil, &out); !errors.Is(err, dbusx.ErrRefused) || !strings.Contains(err.Error(), lockclient.ErrDisabled.Error()) {
		t.Errorf("lock: %v, want the shell's refusal", err)
	}
	if out.Len() != 0 {
		t.Errorf("a refused lock printed %q", out.String())
	}
}

func TestLockWithoutABusOrAShellFailsAndClaimsNothing(t *testing.T) {
	var out strings.Builder
	if err := lock(t.Context(), nil, errors.New("no bus"), &out); err == nil || err.Error() != "D-Bus session unavailable: no bus" {
		t.Errorf("no bus: %v", err)
	}
	if err := lock(t.Context(), dbustest.Start(t).Conn(t), nil, &out); err == nil || !strings.HasPrefix(err.Error(), "lock failed: ") {
		t.Errorf("no shell: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("a failed lock printed %q", out.String())
	}
}
