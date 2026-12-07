//go:build !goexperiment.greenteagc

package dochelper

import (
	"errors"
	"runtime/debug"
	"testing"
)

// In a program built without the Green Tea collector, Limit caps the
// data the process maps past what it maps already and has the collector
// work within the soft limit; memory that is not positive with soft
// within hard fails and limits nothing.
func TestLimitInABuildWithoutGreenTeaLimitsTheProcess(t *testing.T) {
	before := currentLimits(t)
	for _, m := range []Memory{{Hard: 0, Soft: 1}, {Hard: 1 << 20, Soft: 2 << 20}, {Hard: 1 << 20, Soft: -1}} {
		if err := m.Limit(); err == nil || errors.Is(err, ErrGreenTea) {
			t.Errorf("%+v.Limit() = %v, want a refusal of the memory", m, err)
		}
	}
	if after := currentLimits(t); after != before {
		t.Fatalf("limits after refused Limits = %+v, want them as they were, %+v", after, before)
	}
	t.Cleanup(func() { debug.SetMemoryLimit(before.soft) })
	const hard, soft = 1 << 44, 1 << 43
	m := Memory{Hard: hard, Soft: soft}
	if err := m.Limit(); err != nil {
		t.Fatalf("%+v.Limit() = %v", m, err)
	}
	after := currentLimits(t)
	if after.data.Cur != after.data.Max || after.data.Cur < hard {
		t.Errorf("RLIMIT_DATA after %+v.Limit() = %+v, want %d bytes past what the process maps, soft and hard", m, after.data, m.Hard)
	}
	if after.soft != m.Soft {
		t.Errorf("the collector's limit after %+v.Limit() = %d, want %d", m, after.soft, m.Soft)
	}
}

// A program built without the Green Tea collector, as this test binary
// is, is built as Program is.
func TestABuildWithoutGreenTeaPassesCheckBuild(t *testing.T) {
	if err := CheckBuild(testExecutable(t)); err != nil {
		t.Error(err)
	}
}
