package contentindex

import (
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/idleprio"
)

// atLowestPriority locks the calling goroutine to its thread and runs
// the thread at the lowest CPU and I/O priority for good: the goroutine
// never unlocks it, so the thread ends with the goroutine rather than go
// back to the runtime slowed. A program it starts inherits the priority.
func atLowestPriority() error {
	runtime.LockOSThread()
	return idleprio.Lower(unix.Gettid())
}
