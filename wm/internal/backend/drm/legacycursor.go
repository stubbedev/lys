package drm

import (
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/wm/internal/backend"
)

var asyncCursorDrivers = []string{"amdgpu", "i915", "xe"}

const legacyCursorStall = time.Millisecond

func (o *Output) LegacyCursorMoves() uint64 {
	return o.legacyMoves
}

func (b *Backend) movesCursorsAsync() bool {
	return b.legacyCursorOff == nil && slices.Contains(asyncCursorDrivers, b.driver)
}

func (c *cursor) onlyMoves() bool {
	want, was := c.wanted(), c.onPlane
	return c.dirty && c.refused == nil && want.shown && was.shown && want.fb == was.fb && want.hotspot == was.hotspot && want.at != was.at
}

func (o *Output) movesCursorAfterFrame() bool {
	c := o.cursor
	return o.b.movesCursorsAsync() && c != nil && c.onlyMoves() && o.kms == kmsFlip && !o.tearFrame && !o.vrr
}

func (o *Output) legacyCursorMoves() bool {
	b, c := o.b, o.cursor
	if !b.movesCursorsAsync() || c == nil || !c.onlyMoves() {
		return false
	}
	return o.inflight == kernelFlip && !o.flightCursor && !o.torn && o.kms == kmsFlip && o.lit && o.power == powerOn && !b.paused && !o.vrrSent
}

func (o *Output) legacyMoveWait() time.Duration {
	wait := o.planesWait()
	if wait <= 0 && o.legacyMoves > 0 && o.legacyMovedAt >= o.b.now()+wait {
		return wait + modeOf(o.mode).Interval()
	}
	return wait
}

func (o *Output) moveCursorAsync() error {
	b, c := o.b, o.cursor
	want := c.wanted()
	start := b.now()
	err := b.dev.MoveCursor(o.crtc.id, want.at, want.hotspot)
	if backend.Fatal(err) {
		return err
	}
	if err != nil {
		b.legacyCursorOff = err
		b.report(fmt.Errorf("drm: %s refuses legacy cursor moves, so a cursor move during a flip waits for it: %w", b.dev.Path(), err))
		return nil
	}
	c.onPlane.at, c.dirty = want.at, false
	o.legacyMoves++
	o.legacyMovedAt = start
	if took := b.now() - start; took > legacyCursorStall {
		b.legacyCursorOff = fmt.Errorf("a legacy cursor move took %v", took)
		b.report(fmt.Errorf("drm: %s applied a legacy cursor move during a flip synchronously (it took %v), so cursor moves during flips wait for them again", b.dev.Path(), took))
	}
	return nil
}
