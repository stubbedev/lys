package client

import (
	"runtime"
	"sync/atomic"
	"testing"
)

func (hs *harness) awaitFlush() {
	for {
		hs.qmu.Lock()
		waiting, stopped := len(hs.queue) > 0, hs.stopped
		hs.qmu.Unlock()
		if waiting || stopped {
			return
		}
		runtime.Gosched()
	}
}

func (hs *harness) behindFlush(then func()) func() {
	return func() {
		hs.awaitFlush()
		hs.Spawn(func() { hs.Invoke(then) })
		for hs.running.Load() != 0 {
			runtime.Gosched()
		}
	}
}

func TestSettleRunsWhatWorkSpawnedWhileSettlingHandsBack(t *testing.T) {
	hs := newHarness(t, newFakeMail(t))
	var done atomic.Bool
	last := func() {
		hs.awaitFlush()
		done.Store(true)
	}
	hs.do(func() { hs.Invoke(hs.behindFlush(hs.behindFlush(last))) })
	if !done.Load() {
		t.Fatal("settle returned before the work spawned while settling handed its result back")
	}
}
