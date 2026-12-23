package dbus

import (
	"runtime"
	"testing"
)

func TestSignalsAFullChannelMissedArriveInOrder(t *testing.T) {
	const signals = 1000
	handler := NewDefaultSignalHandler()
	ch := make(chan *Signal, 1)
	handler.AddSignal(ch)
	before := runtime.NumGoroutine()
	for i := range signals {
		handler.DeliverSignal("", "", &Signal{Sequence: Sequence(i)})
	}
	if started := runtime.NumGoroutine() - before; started > 1 {
		t.Errorf("%d goroutines hold what the channel has no room for, want one", started)
	}
	for i := range signals {
		if got := (<-ch).Sequence; got != Sequence(i) {
			t.Fatalf("signal %d arrived in place of signal %d", got, i)
		}
	}
	handler.DeliverSignal("", "", &Signal{Sequence: signals})
	if got := (<-ch).Sequence; got != signals {
		t.Fatalf("signal %d arrived after the queue was read, want %d", got, signals)
	}
	handler.RemoveSignal(ch)
}

func TestAChannelRemovedWhileSignalsWaitGetsNoMore(t *testing.T) {
	handler := NewDefaultSignalHandler()
	ch := make(chan *Signal, 1)
	handler.AddSignal(ch)
	for i := range 100 {
		handler.DeliverSignal("", "", &Signal{Sequence: Sequence(i)})
	}
	handler.RemoveSignal(ch)
	<-ch
	handler.DeliverSignal("", "", &Signal{})
	select {
	case got := <-ch:
		t.Errorf("signal %d was sent on a channel that was removed", got.Sequence)
	default:
	}
}
