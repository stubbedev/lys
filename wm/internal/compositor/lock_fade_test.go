package compositor

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
)

func lockAnimations(t *testing.T, in, out time.Duration) anim.Table {
	t.Helper()
	on := true
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{
		anim.FadeIn:  {Enabled: &on, Shape: anim.Linear, Duration: &in},
		anim.FadeOut: {Enabled: &on, Shape: anim.Linear, Duration: &out},
	})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return table
}

func TestTheLockDissolvesInOverWhatItCoversForTheFadeIn(t *testing.T) {
	c := &Compositor{animations: lockAnimations(t, 400*time.Millisecond, time.Second), lockFade: anim.NewTween(0.0, anim.Lerp)}
	c.lockFade.Set(1, 0, c.lockFadeCurve(true))
	if got := c.lockOpacity(0); got != 0 {
		t.Fatalf("the lock's first frame is at opacity %v, not the snapshot it covers", got)
	}
	last := 0.0
	for now := 25 * time.Millisecond; now < 400*time.Millisecond; now += 25 * time.Millisecond {
		got := c.lockOpacity(now)
		if got <= last || got >= 1 {
			t.Fatalf("the lock is at opacity %v at %v, after %v", got, now, last)
		}
		last = got
	}
	if got := c.lockOpacity(400 * time.Millisecond); got != 1 {
		t.Fatalf("fade_in's 400ms puts the lock at opacity %v", got)
	}
	if c.lockFading(400 * time.Millisecond) {
		t.Fatal("the lock still fades past fade_in's duration")
	}
}

func TestTheUnlockDissolvesBackOutForTheFadeOut(t *testing.T) {
	c := &Compositor{animations: lockAnimations(t, 400*time.Millisecond, time.Second), lockFade: anim.NewTween(1.0, anim.Lerp)}
	c.lockFade.Set(0, 0, c.lockFadeCurve(false))
	if got := c.lockOpacity(0); got != 1 {
		t.Fatalf("the first frame of the unlock is at opacity %v", got)
	}
	last := 1.0
	for now := 25 * time.Millisecond; now < time.Second; now += 25 * time.Millisecond {
		got := c.lockOpacity(now)
		if got >= last || got < 0 {
			t.Fatalf("the unlock is at opacity %v at %v, after %v", got, now, last)
		}
		last = got
	}
	if got := c.lockOpacity(400 * time.Millisecond); got == 0 {
		t.Fatal("the unlock finished at fade_in's 400ms, not fade_out's second")
	}
	if got := c.lockOpacity(time.Second); got != 0 {
		t.Fatalf("fade_out's second puts the unlock at opacity %v", got)
	}
	if c.lockFading(time.Second) {
		t.Fatal("the unlock still fades past fade_out's duration")
	}
}

func TestWithAnimationsOffTheLockAndTheUnlockAreInstant(t *testing.T) {
	off := false
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	c := &Compositor{animations: table, lockFade: anim.NewTween(0.0, anim.Lerp)}
	c.lockFade.Set(1, 0, c.lockFadeCurve(true))
	if got := c.lockOpacity(0); got != 1 {
		t.Fatalf("the lock comes in at opacity %v with animations off", got)
	}
	if c.lockFading(0) {
		t.Fatal("the lock fades in with animations off")
	}
	c.lockFade.Set(0, 0, c.lockFadeCurve(false))
	if got := c.lockOpacity(0); got != 0 {
		t.Fatalf("the lock goes out to opacity %v with animations off", got)
	}
	if c.lockFading(0) {
		t.Fatal("the lock fades out with animations off")
	}
}
