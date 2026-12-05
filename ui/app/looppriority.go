package app

import (
	"os"
	"runtime"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/threadprio"
)

const loopThread threadprio.Thread = "the event loop thread"

func raiseLoopThread() (lower func()) {
	runtime.LockOSThread()
	raised, err := loopThread.Nice(dbusx.SystemBusAddress(os.Getenv))
	if err != nil {
		logutil.L().Warn("app: raise the event loop thread", "err", err)
	}
	logutil.L().Debug("app: the event loop thread runs", "at", raised.Level.String())
	return func() {
		if err := raised.Restore(); err != nil {
			logutil.L().Warn("app: give the event loop thread back its scheduling", "err", err)
			return
		}
		runtime.UnlockOSThread()
	}
}
