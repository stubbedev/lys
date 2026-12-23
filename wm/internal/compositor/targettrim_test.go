package compositor

import (
	"errors"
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
	now = TargetTrimAfter
	if err := c.trimDue(); err != nil {
		t.Fatal(err)
	}
	if !pooled() {
		t.Fatal("a freed target was trimmed 400ms after a frame")
	}
	if !c.trim.armed {
		t.Fatal("the trim was not put off until a second after the last frame")
	}
	now = 600*time.Millisecond + TargetTrimAfter
	if err := c.trimDue(); err != nil {
		t.Fatal(err)
	}
	if pooled() {
		t.Fatal("a freed target outlived a second without frames")
	}
}

type trimmedDevice struct {
	*soft.Renderer
	trims int
	err   error
}

func (r *trimmedDevice) TrimDevice() error {
	r.trims++
	return r.err
}

func trimmedCompositor(t *testing.T, r *trimmedDevice) (c *Compositor, now *time.Duration, reported *[]error) {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	now, reported = new(time.Duration), new([]error)
	c = &Compositor{renderer: r, clock: func() time.Duration { return *now }, report: func(err error) { *reported = append(*reported, err) }}
	if c.trim.timer, err = l.AddTimer(c.trimDue); err != nil {
		t.Fatal(err)
	}
	return c, now, reported
}

func TestTheDeviceIsTrimmedOnceForEachIdleSpell(t *testing.T) {
	r := &trimmedDevice{Renderer: soft.New()}
	c, now, _ := trimmedCompositor(t, r)
	frame := func(at time.Duration) {
		t.Helper()
		*now = at
		if err := c.keepTargets(); err != nil {
			t.Fatal(err)
		}
	}
	due := func(at time.Duration) {
		t.Helper()
		*now = at
		if err := c.trimDue(); err != nil {
			t.Fatal(err)
		}
	}
	for tick := range 20 {
		at := time.Duration(tick) * time.Second
		frame(at)
		due(at + TargetTrimAfter)
	}
	if r.trims != 0 {
		t.Fatalf("a desktop drawing once a second trimmed its device %d times, want never", r.trims)
	}
	last := 19 * time.Second
	due(last + DeviceTrimAfter - time.Millisecond)
	if r.trims != 0 || !c.trim.armed {
		t.Fatalf("short of %v without a frame the device was trimmed %d times, the timer armed %v; want none and armed", DeviceTrimAfter, r.trims, c.trim.armed)
	}
	due(last + DeviceTrimAfter)
	if r.trims != 1 || c.trim.armed {
		t.Fatalf("after %v without a frame the device was trimmed %d times, the timer armed %v; want once and at rest", DeviceTrimAfter, r.trims, c.trim.armed)
	}
	frame(time.Minute)
	due(time.Minute + DeviceTrimAfter)
	if r.trims != 2 {
		t.Errorf("a second idle spell brought the trims to %d, want 2", r.trims)
	}
}

func TestADeviceThatDoesNotTrimIsReportedAndEndsNothing(t *testing.T) {
	r := &trimmedDevice{Renderer: soft.New(), err: errors.New("the GPU hangs")}
	c, now, reported := trimmedCompositor(t, r)
	if err := c.keepTargets(); err != nil {
		t.Fatal(err)
	}
	*now = DeviceTrimAfter
	if err := c.trimDue(); err != nil {
		t.Errorf("a failed trim ended the loop: %v", err)
	}
	if len(*reported) != 1 || !errors.Is((*reported)[0], r.err) {
		t.Errorf("a failed trim reported %v, want its error once", *reported)
	}
}
