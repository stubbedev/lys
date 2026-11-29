package launcher

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/fdtest"
)

// firstOpenBudget is what a first-frame gate of #492 allows: file-system
// syscalls (openat, getdents64, the stat family, readlink, access) and
// files opened, 1.5 times what was measured.
type firstOpenBudget struct{ files, opened int }

// Budgets of the panel's first open over 240 applications, which reads
// each desktop entry once (509 file-system syscalls and 247 opens; twice
// before, 994 and 488, as the links were looked for in a second walk),
// and of the first Quick Look of a text file (9 and 3).
var (
	firstOpen      = firstOpenBudget{files: 764, opened: 371}
	firstQuickLook = firstOpenBudget{files: 14, opened: 5}
)

// within checks the counts of the traced runs of what against b; the
// totals of all syscalls are logged, never gated: they swing with the
// Go runtime.
func (b firstOpenBudget) within(t *testing.T, what string, runs []treetest.SyscallCount) {
	t.Helper()
	for i, c := range runs {
		t.Logf("%s, run %d: %d syscalls, %d on files, %d files opened", what, i, c.Total, c.Files, c.Opened)
	}
	c := runs[len(runs)-1]
	if c.Files > b.files {
		t.Errorf("%s made %d file-system syscalls, budget %d", what, c.Files, b.files)
	}
	if c.Opened > b.opened {
		t.Errorf("%s opened %d files, budget %d: %v", what, c.Opened, b.opened, slices.Compact(c.Paths))
	}
}

// TestFirstOpenReadsWithinBudget is the launcher's first-open gate of
// #492: from the shell's first request to open the panel over 240
// installed applications to its settled first frame, and the first key
// typed into it to the frame listing the applications it matched. It
// counts work, never time.
func TestFirstOpenReadsWithinBudget(t *testing.T) {
	runs, traced := treetest.Syscalls(t, []string{"PATH=" + programsDir(t)}, 2, func(t *testing.T) func() {
		size := treetest.ReportSizes[1]
		h, d := frameApps240(t, treetest.DrawRaster, size)
		return func() {
			p, _ := h.openPanel()
			p.v.list.setScale(size.Num, 120)
			settleFrames(t, h, p, d)
			h.typed(p, "e")
			h.until("the applications", func() bool { return len(p.frame.Rows) >= 8 })
			settleFrames(t, h, p, d)
		}
	})
	if traced {
		firstOpen.within(t, "the panel's first open", runs)
	}
}

// programsDir is a $PATH of one directory holding the program the
// installed applications run, so the count does not follow the
// machine's $PATH.
func programsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "true"), []byte("#!/bin/sh\n"))
	return dir
}

// TestFirstQuickLookReadsWithinBudget is Quick Look's first-open gate of
// #492: from Shift+Space on a selected text file to the frame that shows
// its text. It counts work, never time.
func TestFirstQuickLookReadsWithinBudget(t *testing.T) {
	runs, traced := treetest.Syscalls(t, []string{"XDG_DATA_DIRS=" + t.TempDir()}, 2, func(t *testing.T) func() {
		h, p, d, path := quickLookFrames(t, treetest.DrawRaster, treetest.ReportSizes[1])
		return func() {
			if open, _, _ := lookFrames(t, h, p, d, path); len(open.Frames) == 0 {
				t.Fatal("Quick Look drew no frame")
			}
		}
	})
	if traced {
		firstQuickLook.within(t, "the first Quick Look", runs)
	}
}
