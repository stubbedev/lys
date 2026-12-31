package bar

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/ui/widget"
)

func tickSource(ticks chan struct{}) sourceSubscription {
	return func(context.Context) (<-chan struct{}, func() error, error) {
		return ticks, func() error { return nil }, nil
	}
}

func TestFollowReadsFailedFirstReadStaysHiddenAndNamesTheModule(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	var broken atomic.Bool
	broken.Store(true)
	ticks := make(chan struct{})
	gate := &firstRead{}
	chrome := widget.NewBox(widget.Row, 0, 0)
	gate.hideUntilRead(chrome)
	read := func(context.Context) (int, error) {
		if broken.Load() {
			return 0, errors.New("daemon gone")
		}
		return 1, nil
	}
	followReads(ctx, "probe", gate, readFollow[int]{subscribe: tickSource(ticks), read: read, apply: func(int) {}})
	if chrome.Visible() {
		t.Error("a failed first read showed the module")
	}
	if got := onHeadlessLoop(ctx.loop, buf.String); !strings.Contains(got, "probe: first read: daemon gone") {
		t.Errorf("log = %q, want the failure with its module", got)
	}
	broken.Store(false)
	ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "a later good read shows the module", chrome.Visible)
}

func TestFollowReadsLogsALaterFailure(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	logged := func() string { return onHeadlessLoop(ctx.loop, buf.String) }
	ticks := make(chan struct{})
	var fail atomic.Pointer[error]
	var reads atomic.Int32
	read := func(context.Context) (int32, error) {
		n := reads.Add(1)
		if err := fail.Load(); err != nil {
			return 0, *err
		}
		return n, nil
	}
	renders := 0
	followReads(ctx, "probe", &firstRead{}, readFollow[int32]{subscribe: tickSource(ticks), read: read, apply: func(int32) { renders++ }})
	ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "the healthy tick renders", func() bool { return renders == 2 })
	if got := logged(); got != "" {
		t.Errorf("a healthy render logged %q", got)
	}

	broken := errors.New("daemon gone")
	fail.Store(&broken)
	ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "the failing tick is logged", func() bool {
		return strings.Contains(buf.String(), "probe: refresh: daemon gone")
	})

	fail.Store(nil)
	ticks <- struct{}{}
	waitHeadless(t, ctx.loop, "the module keeps following after a failure", func() bool { return renders == 3 })
}

func TestFollowReadsLogsWhatStoppingMetAndNothingElse(t *testing.T) {
	buf := logtest.Capture(t)
	ctx := newTestContext(t, config.Defaults())
	read := func(context.Context) (int, error) { return 1, nil }
	var stops atomic.Int32
	follow := func(module string, stopErr error) chan struct{} {
		ticks := make(chan struct{})
		subscribe := func(context.Context) (<-chan struct{}, func() error, error) {
			return ticks, func() error {
				stops.Add(1)
				return stopErr
			}, nil
		}
		followReads(ctx, module, &firstRead{}, readFollow[int]{subscribe: subscribe, read: read, apply: func(int) {}})
		return ticks
	}
	close(follow("clean", nil))
	close(follow("probe", errors.New("match rule gone")))
	waitHeadless(t, ctx.loop, "both subscriptions to stop", func() bool { return stops.Load() == 2 })
	waitHeadless(t, ctx.loop, "the failed stop is logged", func() bool {
		return strings.Contains(buf.String(), "probe: stop following: match rule gone")
	})
	if got := onHeadlessLoop(ctx.loop, buf.String); strings.Contains(got, "clean:") {
		t.Errorf("log = %q, want nothing of the clean stop", got)
	}
}
