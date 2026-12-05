package compositor

import (
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func TestFreedTargetsAreTrimmedOnlyAfterASecondWithoutFrames(t *testing.T) {
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var now time.Duration
	r := soft.New()
	c := &Compositor{renderer: r, clock: func() time.Duration { return now }}
	if c.trim.timer, err = l.AddTimer(c.trimDue); err != nil {
		t.Fatal(err)
	}
	pooled := func() bool {
		t.Helper()
		before := r.Counts().Targets
		tt, err := r.NewTextureTarget(image.Pt(8, 8))
		if err != nil {
			t.Fatal(err)
		}
		if err := tt.Destroy(); err != nil {
			t.Fatal(err)
		}
		return r.Counts().Targets == before
	}
	pooled()
	for _, at := range []time.Duration{0, 600 * time.Millisecond} {
		now = at
		if err := c.keepTargets(); err != nil {
			t.Fatal(err)
		}
	}
	now = targetTrimAfter
	if err := c.trimDue(); err != nil {
		t.Fatal(err)
	}
	if !pooled() {
		t.Fatal("a freed target was trimmed 400ms after a frame")
	}
	if !c.trim.armed {
		t.Fatal("the trim was not put off until a second after the last frame")
	}
	now = 600*time.Millisecond + targetTrimAfter
	if err := c.trimDue(); err != nil {
		t.Fatal(err)
	}
	if pooled() {
		t.Fatal("a freed target outlived a second without frames")
	}
}
