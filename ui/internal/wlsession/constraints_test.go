package wlsession

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wltest"
)

// relRecorder records relative motion.
type relRecorder struct {
	recordingHandler
	moves [][4]float64
}

func (h *relRecorder) HandleRelativeMotion(dx, dy, rdx, rdy float64) {
	h.moves = append(h.moves, [4]float64{dx, dy, rdx, rdy})
}

// Relative motion goes to the pointer's surface, accelerated and raw.
func TestRelativeMotionRouting(t *testing.T) {
	s := newRoutingSession()
	s1, s2 := &wl.Surface{}, &wl.Surface{}
	h1, h2 := &relRecorder{}, &relRecorder{}
	s.SetSurfaceInput(s1, h1)
	s.SetSurfaceInput(s2, h2)
	s.pointerFocus = s2
	s.HandleZwpRelativePointerV1Motion(wlr.ZwpRelativePointerV1MotionEvent{Dx: 3, Dy: -2, DxUnaccel: 1.5, DyUnaccel: -1})
	if len(h1.moves) != 0 || len(h2.moves) != 1 || h2.moves[0] != [4]float64{3, -2, 1.5, -1} {
		t.Errorf("moves: s1 %v s2 %v", h1.moves, h2.moves)
	}
}

// Without the manager (or a pointer) a constraint is unavailable; a
// constraint reports the compositor's activations, releases cleanly,
// and dies with its surface's input.
func TestPointerConstraintLifecycle(t *testing.T) {
	s := newRoutingSession()
	surf := &wl.Surface{}
	s.SetSurfaceInput(surf, &relRecorder{})
	if _, err := s.LockPointer(surf, ConstraintOneshot); !errors.Is(err, ErrPointerConstraintsUnavailable) {
		t.Errorf("no manager: %v", err)
	}
	c := &PointerConstraint{s: s, surface: surf}
	s.constraints = map[*wl.Surface]*PointerConstraint{surf: c}
	var seen []bool
	c.OnActive = func(on bool) { seen = append(seen, on) }
	c.HandleZwpLockedPointerV1Locked(wlr.ZwpLockedPointerV1LockedEvent{})
	if !c.Active() {
		t.Fatal("locked did not activate")
	}
	if _, err := s.ConfinePointer(surf, nil, ConstraintPersistent); !errors.Is(err, ErrAlreadyConstrained) {
		t.Errorf("second constraint: %v", err)
	}
	s.SetSurfaceInput(surf, nil)
	if c.Active() || s.constraints[surf] != nil || len(seen) != 2 || seen[1] {
		t.Errorf("surface teardown: active %v seen %v", c.Active(), seen)
	}
}

func TestConstraintRequestsBuildTheirOwnKind(t *testing.T) {
	ln, _ := wltest.LoopbackDisplay(t, "wayland-constraint-requests")
	t.Cleanup(func() { _ = ln.Close() })
	d, err := wl.Connect("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Context().Close() })
	lock := &PointerConstraint{}
	if op, proxy := lock.lockRequest(d.Context()); op != 1 || proxy != wl.Proxy(lock.locked) || lock.locked == nil || lock.confined != nil {
		t.Errorf("lock request: opcode %d, proxy %T, locked %v, confined %v", op, proxy, lock.locked, lock.confined)
	}
	confine := &PointerConstraint{}
	if op, proxy := confine.confineRequest(d.Context()); op != 2 || proxy != wl.Proxy(confine.confined) || confine.confined == nil || confine.locked != nil {
		t.Errorf("confine request: opcode %d, proxy %T, locked %v, confined %v", op, proxy, confine.locked, confine.confined)
	}
}

func TestConstraintLifetimesAreTheProtocolValues(t *testing.T) {
	if ConstraintOneshot != 1 || ConstraintPersistent != 2 {
		t.Errorf("lifetimes oneshot %d persistent %d, want the protocol's 1 and 2", ConstraintOneshot, ConstraintPersistent)
	}
}
