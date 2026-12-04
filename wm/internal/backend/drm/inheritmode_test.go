package drm

import (
	"testing"

	kdrm "github.com/stubbedev/lys/lib/drm"

	"github.com/stubbedev/lys/wm/internal/backend"
)

func (r *rig) activeOff(commits []commit) []commit {
	var off []commit
	for _, c := range commits {
		if v, ok := c.values[[2]uint32{10, propActive}]; ok && v == 0 {
			off = append(off, c)
		}
	}
	return off
}

func TestAnInheritedModeIsCommittedAgainByAPowerCycleBeforeTheFirstFrame(t *testing.T) {
	t.Run("before the first frame", func(t *testing.T) {
		r := bootLit(t, &splash{crtc: 10, plane: 40, mode: modes[0]}, false)
		o := r.b.Outputs()[0]
		if o.inFlight() {
			t.Fatalf("an output that inherited its mode %s before the compositor draws there", o.inflight)
		}
		if err := r.power(o, backend.PoweredOff); err != nil {
			t.Fatal(err)
		}
		if off := r.activeOff(r.dev.commits); len(off) != 1 {
			t.Fatalf("powering off the mode %s inherited committed %d requests that leave the CRTC inactive, want one: %+v", o.Name(), len(off), r.dev.commits)
		}
		if err := r.power(o, backend.PoweredOn); err != nil {
			t.Fatal(err)
		}
		frames := len(r.dev.commits)
		if err := o.ScheduleFrame(); err != nil {
			t.Fatal(err)
		}
		r.committedSince("the first frame", o, frames)
		var modesets []commit
		for _, c := range r.dev.commits[frames:] {
			if c.flags&kdrm.AtomicTestOnly != 0 {
				continue
			}
			if c.flags&kdrm.AtomicAllowModeset == 0 {
				t.Fatalf("the first frame after the power cycle committed %+v, not a modeset", c)
			}
			modesets = append(modesets, c)
		}
		if len(modesets) != 1 {
			t.Fatalf("the first frame after the power cycle committed %d requests, want one: %+v", len(modesets), modesets)
		}
		flip := modesets[0]
		for _, k := range [][2]uint32{{10, propModeID}, {10, propActive}, {20, propConnCRTC}} {
			if v, ok := flip.values[k]; !ok || v == 0 {
				t.Fatalf("the first frame set object %d property %d to %d (%v), want the mode %s inherited committed with it: %+v", k[0], k[1], v, ok, o.Name(), flip)
			}
		}
		if off := r.activeOff(r.dev.commits); len(off) != 1 {
			t.Fatalf("%d requests left the CRTC inactive, want the one power off: %+v", len(off), r.dev.commits)
		}
		if len(r.reports) != 0 {
			t.Fatalf("committing the mode %s inherited reported %v", o.Name(), r.reports)
		}
	})

	t.Run("after the first frame", func(t *testing.T) {
		r := bootLit(t, &splash{crtc: 10, plane: 40, mode: modes[0]}, false)
		o := r.b.Outputs()[0]
		r.firstFrame(o)
		if err := r.power(o, backend.PoweredOff); err != nil {
			t.Fatal(err)
		}
		if err := r.power(o, backend.PoweredOn); err != nil {
			t.Fatal(err)
		}
		r.settle()
		if off := r.activeOff(r.dev.commits); len(off) != 0 {
			t.Fatalf("powering an output off and on again while its flip is on its way committed %d requests that leave the CRTC inactive, so the mode is never committed again: %+v", len(off), r.dev.commits)
		}
	})
}
