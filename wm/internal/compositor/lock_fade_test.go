package compositor

import (
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func lockAnimations(t *testing.T, in, out time.Duration) anim.Table {
	t.Helper()
	on := true
	table, errs := anim.Resolve(true, map[anim.Event]anim.Setting{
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
	table, errs := anim.Resolve(true, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}})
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

func lockCoverShot(t *testing.T, size image.Point) *snapshot {
	t.Helper()
	target, err := soft.New().NewTextureTarget(size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = target.Destroy() })
	return &snapshot{target: target, size: size}
}

func TestALockWithNoContentDissolvesOverTheSnapshotItCovers(t *testing.T) {
	cover := lockCoverShot(t, image.Pt(8, 8))
	bounds := image.Rectangle{Max: image.Pt(8, 8)}
	c := &Compositor{}
	for _, alpha := range []float64{0, 0.5} {
		var f frame
		from := c.drawLockBase(&f, cover, LockedColour, bounds, false, alpha)
		if len(f.ops) != 2 || f.ops[0].tex != cover.texture() || f.ops[0].alpha != 1 {
			t.Fatalf("at opacity %v a lock with no content draws %+v, not the snapshot it covers", alpha, f.ops)
		}
		if from != 1 || !f.ops[1].fill || f.ops[1].color != LockedColour {
			t.Fatalf("at opacity %v the lock colour starts at op %d: %+v", alpha, from, f.ops[1])
		}
	}
	var f frame
	from := c.drawLockBase(&f, cover, LockedColour, bounds, false, 1)
	if from != 0 || len(f.ops) != 1 || !f.ops[0].fill || !f.ops[0].opaque {
		t.Fatalf("a settled lock with no content draws %+v, not the lock colour", f.ops)
	}
}

func TestALockWithContentKeepsItsSnapshotUnderTheContentUntilItIsOpaque(t *testing.T) {
	cover := lockCoverShot(t, image.Pt(8, 8))
	bounds := image.Rectangle{Max: image.Pt(8, 8)}
	c := &Compositor{}
	var f frame
	if from := c.drawLockBase(&f, cover, LockedColour, bounds, true, 0.5); len(f.ops) != 1 || from != 1 || f.ops[0].tex != cover.texture() {
		t.Fatalf("a lock dissolving in over its snapshot draws %+v", f.ops)
	}
	f = frame{}
	if from := c.drawLockBase(&f, cover, LockedColour, bounds, true, 1); len(f.ops) != 1 || from != 0 || !f.ops[0].fill || !f.ops[0].opaque {
		t.Fatalf("an opaque lock draws %+v under its content", f.ops)
	}
}
