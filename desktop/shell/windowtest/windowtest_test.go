package windowtest

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestSettlingWaitsForWhatTheLoopQueuesForItself(t *testing.T) {
	h := New(t, &widget.Stylesheet{}, func() {})
	settled := make(chan struct{})
	var ran atomic.Bool
	last := func() {
		select {
		case <-settled:
		case <-time.After(50 * time.Millisecond):
			ran.Store(true)
		}
	}
	h.Do(func() {
		h.Invoke(func() {
			waittest.Until(t, func() bool { return len(h.queue) > 0 }, "the window to look whether it settled")
			h.Invoke(last)
		})
	})
	if !ran.Load() {
		t.Error("settled before the last step ran")
	}
	close(settled)
}
