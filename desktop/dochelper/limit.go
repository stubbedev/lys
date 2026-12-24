//go:build !goexperiment.greenteagc

package dochelper

import (
	"fmt"
	"math"
	"os"
	"runtime/debug"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/kernfs"
)

// Limit caps the data the calling process maps at m.Hard bytes past
// what it maps already, past which an allocation kills it with the
// runtime's out of memory error (ErrTooLarge to ExitError), and has
// the collector work to stay within m.Soft. What it maps already (its
// binary's data, the runtime's heap index, the stacks of the threads
// it runs) is the program's and differs by build, architecture and
// thread count, so it is left out of what the document may use.
// RLIMIT_AS would count the address space the Go runtime reserves
// without using, which is most of a small limit. In a program built
// with the Green Tea collector it limits nothing and fails with
// ErrGreenTea instead.
func (m Memory) Limit() error {
	if err := m.validate(); err != nil {
		return err
	}
	hard, err := intconv.Exact[uint64](m.Hard)
	if err != nil {
		return fmt.Errorf("%s: a memory limit of %d bytes: %w", Program, m.Hard, err)
	}
	status, err := os.ReadFile(kernfs.SelfStatus)
	if err != nil {
		return fmt.Errorf("%s: reading the data it maps: %w", Program, err)
	}
	mapped, err := mappedData(status)
	if err != nil {
		return err
	}
	if hard > math.MaxUint64-mapped {
		return fmt.Errorf("%s: a memory limit of %d bytes past the %d it maps overflows", Program, m.Hard, mapped)
	}
	lim := mapped + hard
	if err := unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{Cur: lim, Max: lim}); err != nil {
		return fmt.Errorf("%s: limiting its memory to %d bytes past the %d it maps: %w", Program, m.Hard, mapped, err)
	}
	debug.SetMemoryLimit(m.Soft)
	return nil
}
