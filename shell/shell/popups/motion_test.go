package popups

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/shell/service/notifications"
)

// movedFrames is the least frames shown between hidden and shown that
// make an enter or an exit one the eye sees move.
const movedFrames = 5

func animationsOf(t *testing.T, yaml string) config.AnimationsConfig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("animations: "+yaml+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Animations
}

// A notification card moves in and out by the shell's defaults and with
// only a transition set: arriving, dismissed, expired, pushed out by a
// newer one, and replaced while it leaves. One replaced while it shows
// stays put.
func TestCardsMoveInAndOutWhateverBringsOrTakesThem(t *testing.T) {
	for name, yaml := range map[string]string{"defaults": "{}", "a transition set": "{transition: fade}", "reduced motion": "{reduced-motion: true}"} {
		t.Run(name, func(t *testing.T) {
			s, advance := newMovingSurface(t)
			s.p.cfg.Animations = animationsOf(t, yaml)
			s.p.cfg.Notification.PopupMaxVisible = 2
			receive := func(summary string, replaces uint32, expire int32) uint32 {
				s.clock.Advance(time.Millisecond)
				id := s.svc.Receive(notifications.Request{AppName: "app", Summary: summary, ReplacesID: replaces, ExpireTimeout: expire})
				s.sync()
				return id
			}
			moves := func(what string, c *card) {
				t.Helper()
				moved := 0
				for range motionFrames {
					advance(motionFrame)
					if p := c.rev.Progress(); p > 0 && p < 1 {
						moved++
					} else if moved > 0 {
						break
					}
				}
				if moved < movedFrames {
					t.Errorf("%s: the card showed %d frames of its motion, want at least %d", what, moved, movedFrames)
				}
			}

			dismissed := receive("dismissed", 0, -1)
			moves("arriving", s.p.cards[dismissed])
			c := s.p.cards[dismissed]
			if receive("replaced", dismissed, -1); s.p.cards[dismissed] != c || c.leaving || c.rev.Progress() != 1 {
				t.Errorf("replaced while it shows: leaving %v at %v, want the same card at rest", c.leaving, c.rev.Progress())
			}
			s.svc.DismissPopup(dismissed)
			s.sync()
			advance(motionFrame)
			back := receive("back", dismissed, -1)
			moves("replaced as it leaves, entering", s.p.cards[back])
			c = s.p.cards[back]
			s.svc.DismissPopup(back)
			s.sync()
			moves("dismissed", c)

			expired := receive("expired", 0, 1000)
			c = s.p.cards[expired]
			moves("arriving to expire", c)
			s.clock.Advance(2 * time.Second)
			s.sync()
			if !c.leaving {
				t.Fatal("the card outlived its time")
			}
			moves("expired", c)

			pushed := receive("pushed", 0, -1)
			c = s.p.cards[pushed]
			moves("arriving to be pushed out", c)
			receive("second", 0, -1)
			receive("third", 0, -1)
			if !c.leaving {
				t.Fatal("the oldest card stayed past popup-max-visible")
			}
			moves("pushed out", c)
		})
	}

	t.Run("animations off", func(t *testing.T) {
		s, _ := newMovingSurface(t)
		s.p.cfg.Animations = animationsOf(t, "{enabled: false}")
		id := s.notify("mail", "Hello")
		s.sync()
		if p := s.p.cards[id].rev.Progress(); p != 1 {
			t.Errorf("animations off: the card arrives at %v, want shown at once", p)
		}
		s.svc.DismissPopup(id)
		s.sync()
		if n := len(s.p.stacks); n != 0 {
			t.Errorf("animations off: %d stacks left after the dismissal, want none", n)
		}
	})
}
