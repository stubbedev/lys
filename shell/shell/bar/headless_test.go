package bar

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

// onHeadlessLoop reads widget state the way the loop would: on loop,
// which every headless Invoke holds while it mutates, and returns what
// read returned once it ran.
func onHeadlessLoop[T any](loop eventLoop, read func() T) T {
	done := make(chan T, 1)
	loop.Invoke(func() { done <- read() })
	return <-done
}

func firstIn[T widget.Widget](root widget.Widget) (T, error) {
	all := treetest.All[T](root)
	if len(all) == 0 {
		var zero T
		return zero, fmt.Errorf("no %T in the tree", zero)
	}
	return all[0], nil
}

func createOnHeadlessLoop(name config.BarModule, ctx ModuleContext) (Module, error) {
	return onHeadlessLoop(ctx.loop, func() moduleResult { return createResult(name, ctx) }).unpack()
}

func buildRootOnHeadlessLoop(ctx ModuleContext, layout config.BarLayout, connector string) *widget.Bar {
	return onHeadlessLoop(ctx.loop, func() *widget.Bar { return buildRoot(ctx, layout, connector) })
}

func newCwsModuleOnHeadlessLoop(ctx ModuleContext, spec cwsSpec, backend cwsBackend) *cwsModule {
	return onHeadlessLoop(ctx.loop, func() *cwsModule { return newCwsModule(ctx, spec, backend) })
}

// holdLoop keeps loop busy, as one long piece of loop work would,
// until the returned release runs or the test ends.
func holdLoop(t testing.TB, loop eventLoop) (release func()) {
	held, done := make(chan struct{}), make(chan struct{})
	go loop.Invoke(func() { close(held); <-done })
	<-held
	release = sync.OnceFunc(func() { close(done) })
	t.Cleanup(release)
	return release
}

// waitHeadless polls cond on the headless loop until it holds
// (followers deliver from their own goroutines).
func waitHeadless(t testing.TB, loop eventLoop, what string, cond func() bool) {
	t.Helper()
	waittest.Until(t, func() bool { return onHeadlessLoop(loop, cond) }, what)
}

func untilNil(t testing.TB, what string, cond func() error) {
	t.Helper()
	var last error
	defer func() {
		if last != nil {
			t.Logf("%s: %v", what, last)
		}
	}()
	waittest.Until(t, func() bool { last = cond(); return last == nil }, what)
}

// waitForText waits until the label carries want.
func waitForText(t *testing.T, loop eventLoop, label *widget.Label, want string) {
	t.Helper()
	waitHeadless(t, loop, "label "+want, func() bool { return label.Text() == want })
}

// queueingLoop is a loop that says when work was handed to it.
type queueingLoop struct {
	eventLoop
	queued chan struct{}
}

func (l queueingLoop) Invoke(fn func()) {
	select {
	case l.queued <- struct{}{}:
	default:
	}
	l.eventLoop.Invoke(fn)
}

// Work waiting for the loop when its generation retires is dropped:
// the retirement is read under the loop lock, as the application loop
// reads it inside the loop.
func TestHeadlessInvokeDropsWorkRetiredWhileQueued(t *testing.T) {
	held := newHeadlessLoop()
	release := holdLoop(t, held)
	loop := queueingLoop{eventLoop: held, queued: make(chan struct{}, 1)}
	ctx := ModuleContext{gen: newMountGen(), loop: loop}
	var ran atomic.Bool
	done := make(chan struct{})
	go func() {
		ctx.Invoke(func() { ran.Store(true) })
		close(done)
	}()
	waittest.For(t, loop.queued, "the call to queue on the held loop")
	ctx.gen.retire()
	release()
	<-done
	if ran.Load() {
		t.Fatal("work queued before the retirement ran after it")
	}
}

// Headless Invoke runs the work inline and serialized; a retired
// generation's work is dropped.
func TestHeadlessInvokeRunsInlineUntilRetired(t *testing.T) {
	ctx := ModuleContext{gen: newMountGen(), loop: newHeadlessLoop()}
	ran := false
	ctx.Invoke(func() { ran = true })
	if !ran {
		t.Fatal("headless Invoke did not run the work")
	}
	ctx.gen.retire()
	ran = false
	ctx.Invoke(func() { ran = true })
	if ran {
		t.Fatal("headless Invoke ran work for a retired generation")
	}
}

// findByClass walks a tree for the first widget carrying class.
func findByClass(w widget.Widget, class string) widget.Widget {
	if c, ok := w.(interface{ HasClass(string) bool }); ok && c.HasClass(class) {
		return w
	}
	if box, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, kid := range box.Children() {
			if hit := findByClass(kid, class); hit != nil {
				return hit
			}
		}
	}
	return nil
}

// routeClick presses and releases at the center of w through a router
// over root, which must already be arranged.
func routeClick(root widget.Widget, w widget.Widget) {
	b := w.(interface{ Bounds() render.Rect }).Bounds()
	p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	r := &widget.Router{Root: root}
	r.Move(p)
	r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, p, widget.NoInputTime)
}

func readAndApply[T any](read func(context.Context) (T, error), apply func(T)) error {
	v, err := read(context.Background())
	if err != nil {
		return err
	}
	apply(v)
	return nil
}
