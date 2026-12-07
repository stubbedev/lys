//go:build goexperiment.greenteagc

package dochelper

import (
	"errors"
	"testing"
)

// In a program built with the Green Tea collector, as this test binary
// is, Limit fails with ErrGreenTea whatever the memory, and limits
// neither the data the process maps nor the collector.
func TestLimitInAGreenTeaBuildFailsAndLimitsNothing(t *testing.T) {
	before := currentLimits(t)
	for _, m := range []Memory{{Hard: 256 << 20, Soft: 64 << 20}, {Hard: 0, Soft: 1}} {
		if err := m.Limit(); !errors.Is(err, ErrGreenTea) {
			t.Errorf("%+v.Limit() = %v, want ErrGreenTea", m, err)
		}
	}
	if err := LimitMemory(256 << 20); !errors.Is(err, ErrGreenTea) {
		t.Errorf("LimitMemory = %v, want ErrGreenTea", err)
	}
	if after := currentLimits(t); after != before {
		t.Errorf("limits after a Green Tea Limit = %+v, want them as they were, %+v", after, before)
	}
}

// A program built with the Green Tea collector is not built as Program
// is.
func TestAGreenTeaBuildFailsCheckBuild(t *testing.T) {
	if err := CheckBuild(testExecutable(t)); err == nil {
		t.Error("CheckBuild passes a test binary built with Green Tea")
	}
}
