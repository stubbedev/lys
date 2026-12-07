//go:build goexperiment.greenteagc

package dochelper

import "fmt"

// Limit fails with ErrGreenTea and limits nothing: the program is built
// with the Green Tea collector, which past the cap the build without it
// sets on the data it maps can die of a segmentation fault rather than
// of the runtime's out of memory error ErrTooLarge is told by.
func (m Memory) Limit() error {
	return fmt.Errorf("%s: limiting its memory to %d bytes: %w", Program, m.Hard, ErrGreenTea)
}
