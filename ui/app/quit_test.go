package app

import (
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

func TestASignalToStopEndsRun(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			a := NewTestApplication(t, wlsession.Unconnected())
			a.Hold()
			defer a.QuitOnSignal()()
			if a.done() {
				t.Fatal("done before it was told to stop")
			}
			if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			waittest.Until(t, func() bool {
				for _, fn := range a.queues.drain() {
					fn()
				}
				return a.done()
			}, "the application to be done")
		})
	}
}
