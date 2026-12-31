package osd

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// The OSD moves in and out by the shell's defaults and with only a
// transition set, and one asked for while it leaves comes back in motion
// from where it was, staying on its surface.
func TestTheOsdMovesInAndOutAndBack(t *testing.T) {
	const frame = 16 * time.Millisecond
	for name, yaml := range map[string]string{"defaults": "{}", "a transition set": "{transition: fade}", "reduced motion": "{reduced-motion: true}"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte("animations: "+yaml+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.LoadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			h := readyHarness(t, cfg)
			dismiss := time.Duration(cfg.Osd.DurationMS) * time.Millisecond
			now := time.Unix(1750000000, 0)
			clock := anim.NewClock(func() time.Time { return now })
			h.osd.Show(osdview.Slider("a", "", 1, false))
			rev := h.osd.face.view.Root()
			t.Cleanup(widget.Host(rev, clock))
			// step runs up to frames frames and counts those between
			// hidden and shown.
			step := func(frames int) (moved int) {
				for range frames {
					widget.AttachAnimations(clock)
					now = now.Add(frame)
					clock.Tick(now)
					if p := rev.Progress(); p <= 0 || p >= 1 {
						return moved
					}
					moved++
				}
				return moved
			}
			if moved := step(100); moved < 5 || rev.Progress() != 1 {
				t.Errorf("showing: %d frames of motion to %v, want it to move to shown", moved, rev.Progress())
			}
			h.fire(t, dismiss)
			if moved := step(3); moved != 3 {
				t.Fatalf("leaving: %d of 3 frames in motion", moved)
			}
			at := rev.Progress()
			h.osd.Show(osdview.Slider("b", "", 2, false))
			if got := rev.Progress(); got != at || len(h.opened) != 1 || h.opened[0].closed {
				t.Errorf("shown again at %v while leaving at %v on %d surfaces, want it to turn where it was", got, at, len(h.opened))
			}
			if moved := step(100); moved < 5 || rev.Progress() != 1 || h.opened[0].closed {
				t.Errorf("back: %d frames of motion to %v, closed %v, want it to move to shown and stay", moved, rev.Progress(), h.opened[0].closed)
			}
			h.fire(t, dismiss)
			if moved := step(100); moved < 5 || !h.opened[0].closed {
				t.Errorf("leaving: %d frames of motion, closed %v, want it to move out and close", moved, h.opened[0].closed)
			}
		})
	}
}
