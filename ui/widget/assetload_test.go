package widget

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

func TestRemovingAnInvokerLeavesALaterOne(t *testing.T) {
	t.Cleanup(func() { SetInvoker(nil) })
	removeFirst := SetInvoker(func(fn func()) { fn() })
	SetInvoker(func(fn func()) { fn() })
	removeFirst()
	if currentLoop() == nil {
		t.Error("removing the first invoker removed the one installed after it")
	}
}

// Ending a loop waits for the load it asked for that is under way, so
// nothing the loop started still reads or writes once it ended, and the
// load's answer goes to the loop's bridge, never run off the loop.
func TestEndingALoopWaitsForItsLoadInFlight(t *testing.T) {
	var queued []func()
	remove := SetInvoker(func(fn func()) { queued = append(queued, fn) })
	t.Cleanup(func() { SetInvoker(nil) })
	loop := currentLoop()
	release := make(chan struct{})
	started := make(chan struct{})
	var finished atomic.Bool
	answered := false
	loadAsset("in-flight", loop, func() {
		close(started)
		<-release
		finished.Store(true)
	}, func() { answered = true })
	waittest.For(t, started, "the load to start")
	ended := make(chan bool)
	go func() {
		remove()
		ended <- finished.Load()
	}()
	waittest.Until(t, func() bool { return !slices.Contains(eventLoops.all(), loop) }, "the loop to end")
	close(release)
	if !waittest.For(t, ended, "ending the loop") {
		t.Fatal("ending the loop returned while its load was still running")
	}
	WaitAssetLoads()
	if answered {
		t.Fatal("the answer ran off the loop after the bridge went")
	}
	if len(queued) != 1 {
		t.Fatalf("%d answers reached the asking loop's bridge, want 1", len(queued))
	}
}
