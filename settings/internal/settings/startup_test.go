package settings

import (
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/widget"
)

// startupPage is the page a launch of lys-settings opens on.
const startupPage = "appearance"

// TestStartupToTheFirstFrameReadsWithinBudget is lys-settings'
// first-frame gate of #492: from building the window over the config
// to the settled frame of its first page, a launch after the first
// (its icon listings kept) makes at most startupFiles file-system
// syscalls (openat, getdents64, the stat family, readlink, access) and
// opens at most startupOpened files. The total of all syscalls is
// logged, never gated: it swings with the Go runtime. It counts work,
// never time.
func TestStartupToTheFirstFrameReadsWithinBudget(t *testing.T) {
	icons := os.Getenv(startupIcons)
	if icons == "" {
		icons = treetest.IconThemeFixture(t, startupIconDirs)
	}
	env := []string{xdg.CacheHomeEnv + "=" + t.TempDir(), startupIcons + "=" + icons}
	runs, traced := treetest.Syscalls(t, env, 2, func(t *testing.T) func() {
		noPrograms(t)
		widget.SetIconSearchPaths([]string{icons})
		t.Cleanup(func() { widget.SetIconSearchPaths(nil) })
		return func() {
			frameWindow(t, treetest.DrawRaster, treetest.ReportSize{W: 960, H: 600, Num: 120}, startupPage)
		}
	})
	if !traced {
		return
	}
	first, warm := runs[0], runs[1]
	t.Logf("first launch: %d syscalls, %d on files, %d files opened; a later launch: %d, %d, %d", first.Total, first.Files, first.Opened, warm.Total, warm.Files, warm.Opened)
	if warm.Files > startupFiles {
		t.Errorf("a later launch made %d file-system syscalls to its first frame, budget %d", warm.Files, startupFiles)
	}
	if warm.Opened > startupOpened {
		t.Errorf("a later launch opened %d files to its first frame, budget %d: %v", warm.Opened, startupOpened, slices.Compact(warm.Paths))
	}
}

// startupIcons names, to the traced runs, the icon theme they look
// icons up in: a fixture of startupIconDirs directories, as a desktop's
// theme declares hundreds, so the budget does not follow the machine's.
const (
	startupIcons    = "LYS_SETTINGS_STARTUP_ICONS"
	startupIconDirs = 400
)

// The budgets of a later launch, 1.5 times the 437 file-system
// syscalls and 5 opens it measured (#492), where it listed the theme's
// every directory again before (1,650 and 407, as a first launch does).
// The traced runs' $PATH holds go alone (noPrograms), so the programs
// settings looks for cost a stat per directory of a $PATH every machine
// shares, not of the machine's.
const (
	startupFiles  = 656
	startupOpened = 8
)
