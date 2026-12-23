package portal

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/portalrequest"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
)

// openFileAsync calls OpenFile, its reply on the channel.
func openFileAsync(t *testing.T, r *rig) <-chan uint32 {
	t.Helper()
	done := make(chan uint32, 1)
	go func() {
		var code uint32
		var res map[string]dbus.Variant
		if err := r.obj.Call(fileChooserIfaceName+"OpenFile", 0, handle, "org.app", "", "Open", Vardict{}).Store(&code, &res); err != nil {
			t.Error(err)
		}
		done <- code
	}()
	return done
}

// accentWatches is how many watches of the shell's name the backend always
// holds: the one that follows the wallpaper's accent.
const accentWatches = 1

// waiting reports whether the backend watches for the shell to appear.
func (r *rig) waiting(t *testing.T) bool {
	t.Helper()
	watches := 0
	for _, rule := range dbustest.MatchRules(t, r.backend.conn) {
		if strings.Contains(rule, "NameOwnerChanged") && strings.Contains(rule, "'"+shellbus.Name+"'") {
			watches++
		}
	}
	return watches > accentWatches
}

// awaitWaiting waits until the backend waits for the shell to appear.
func (r *rig) awaitWaiting(t *testing.T) {
	t.Helper()
	waittest.Until(t, func() bool { return r.waiting(t) }, "the backend to wait for the shell")
}

// A dialog asked for while no shell runs waits for the
// shell, and the shell's answer goes through once it appears.
func TestADialogWaitsForTheShellToAppear(t *testing.T) {
	r := newRigWaiting(t, time.Minute)
	done := openFileAsync(t, r)
	r.awaitWaiting(t)
	serveChooser(t, r, "file:///late.png")
	if code := waittest.For(t, done, "the call to reply"); code != portalrequest.ResponseSuccess {
		t.Errorf("OpenFile = %d once the shell appeared, want success", code)
	}
	if r.waiting(t) {
		t.Error("the backend still watches for the shell after it appeared")
	}
}

// A shell that never appears fails the dialog with other once the wait
// is over, not before.
func TestADialogWithoutAShellFailsAfterTheBound(t *testing.T) {
	const bound = time.Second
	r := newRigWaiting(t, bound)
	start := time.Now()
	done := openFileAsync(t, r)
	if code := waittest.For(t, done, "the bounded wait for the shell to end"); code != portalrequest.ResponseOther {
		t.Errorf("OpenFile = %d without a shell, want other", code)
	}
	if waited := time.Since(start); waited < bound {
		t.Errorf("OpenFile replied after %v, before the %v wait for the shell was over", waited, bound)
	}
	if r.waiting(t) {
		t.Error("the backend still watches for the shell after giving up")
	}
}

// The app closing its request while the backend waits for the shell
// cancels at once, not at the bound.
func TestClosingARequestEndsTheWaitForTheShell(t *testing.T) {
	r := newRigWaiting(t, time.Minute)
	done := openFileAsync(t, r)
	r.awaitWaiting(t)
	if err := r.client.Object(BusName, handle).Call(RequestIface+".Close", 0).Err; err != nil {
		t.Fatal(err)
	}
	if code := waittest.For(t, done, "the call to reply"); code != portalrequest.ResponseCancelled {
		t.Errorf("OpenFile = %d after Close, want cancelled", code)
	}
	if r.waiting(t) {
		t.Error("the backend still watches for the shell after the Close")
	}
}

// A shell that dies with its dialog open fails the dialog with other
// at once, not after a wait.
func TestAShellDyingMidDialogFailsAtOnce(t *testing.T) {
	r := newRigWaiting(t, time.Minute)
	f := &fakeChooser{}
	f.hold.Store(true)
	shell := r.bus.Conn(t)
	shellbustest.Serve(t, shell, filechooseripc.NewDaemon(f).Export)
	done := openFileAsync(t, r)
	f.waitOpen(t, handle)
	if err := shell.Close(); err != nil {
		t.Fatal(err)
	}
	if code := waittest.For(t, done, "the call to reply"); code != portalrequest.ResponseOther {
		t.Errorf("OpenFile = %d after the shell died, want other", code)
	}
}
