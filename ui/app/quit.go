package app

import (
	"context"
	"os/signal"
	"syscall"
)

// QuitOnSignal has SIGTERM and SIGINT end Run, so that what its caller does
// after it is done however the program ends, until release. A second signal
// ends the program at once.
func (a *Application) QuitOnSignal() (release func()) {
	stopped, restore := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	stop := context.AfterFunc(stopped, func() {
		restore()
		a.Invoke(a.Quit)
	})
	return func() {
		stop()
		restore()
	}
}
