// Package gcpolicy is the garbage collector setting every lys binary that
// draws frames runs with.
package gcpolicy

import (
	"fmt"
	"os"
	"runtime/debug"
)

// Role is what a binary that draws frames is to the session, which sets
// the soft memory limit its collector works within.
type Role uint8

const (
	// Compositor is lys-wm.
	Compositor Role = iota + 1
	// Resident is a surface the session keeps running: the shell, its
	// portal dialogs, the greeter, the lock screen and the splash.
	Resident
	// Application is a window the user opens: settings, files, viewer.
	Application
)

// Percent is the GC percent of every role.
const Percent = 400

const (
	gcPercentVar   = "GOGC"
	memoryLimitVar = "GOMEMLIMIT"
	mebibyte       = 1 << 20
)

// MemoryLimit is the soft memory limit, in bytes, of r.
func (r Role) MemoryLimit() int64 {
	switch r {
	case Compositor:
		return 1024 * mebibyte
	case Resident:
		return 512 * mebibyte
	case Application:
		return 768 * mebibyte
	}
	panic(fmt.Sprintf("gcpolicy: role %d is not Compositor, Resident or Application", r))
}

// Apply sets the process's GC percent and soft memory limit to r's,
// each unless GOGC or GOMEMLIMIT already names it.
func Apply(r Role) {
	limit := r.MemoryLimit()
	if os.Getenv(gcPercentVar) == "" {
		debug.SetGCPercent(Percent)
	}
	if os.Getenv(memoryLimitVar) == "" {
		debug.SetMemoryLimit(limit)
	}
}
