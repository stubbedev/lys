package bar

import (
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/lib/xdg"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/ui/widget"
)

// firstOpenBudgets are what each dropdown's first open may cost, from
// building it to its card landed and its opening's work done: file-system
// syscalls (openat, getdents64, the stat family, readlink, access) and
// files opened, 1.5 times what was measured (#492): none of them reads
// anything, the time zone being loaded as the bar's wall clock starts. The
// hardware quick settings reads and lists from /proc and /sys is the
// machine's, logged and not counted.
var firstOpenBudgets = map[config.Dropdown]struct{ files, opened int }{
	config.DropdownCalendar:  {files: 0, opened: 0},
	config.DropdownDashboard: {files: 0, opened: 0},
	config.DropdownAudio:     {files: 0, opened: 0},
}

// firstOpenIcons names, to the traced runs, the icon theme they look
// icons up in: a fixture of firstOpenIconDirs directories, as a
// desktop's theme declares hundreds, so the budget does not follow the
// machine's.
const (
	firstOpenIcons    = "LYS_BAR_FIRST_OPEN_ICONS"
	firstOpenIconDirs = 400
)

// TestDropdownFirstOpenReadsWithinBudget is the first-open gate of #492
// for the calendar, quick settings and audio dropdowns: in a bar already
// styled, its icon theme indexed, the dropdown built, opened and its card landed, under strace,
// in a launch after the first (its icon listings kept).
// The total of all syscalls is logged, never gated: it swings with the
// Go runtime. It counts work, never time.
func TestDropdownFirstOpenReadsWithinBudget(t *testing.T) {
	for _, dd := range frameDropdowns {
		t.Run(string(dd.name), func(t *testing.T) {
			icons := os.Getenv(firstOpenIcons)
			if icons == "" {
				icons = treetest.IconThemeFixture(t, firstOpenIconDirs)
			}
			env := []string{xdg.CacheHomeEnv + "=" + t.TempDir(), firstOpenIcons + "=" + icons}
			runs, traced := treetest.Syscalls(t, env, 2, func(t *testing.T) func() {
				widget.SetIconSearchPaths([]string{icons})
				t.Cleanup(func() { widget.SetIconSearchPaths(nil) })
				ctx := styledContext(t, config.Defaults())
				if err := widget.PreloadThemeIcon("fixture-0", 8, render.FractionalScale(120)); err != nil {
					t.Fatalf("the bar's icons, looked up as it starts: %v", err)
				}
				clk, err := timeclock.NewWall(wallclock.LocaltimePath)
				if err != nil {
					t.Fatalf("the bar's wall clock, started as it starts: %v", err)
				}
				t.Cleanup(func() { _ = clk.Close() })
				return func() {
					buildFrameDropdown(t, ctx, treetest.DrawRaster, 120, dd.name, dd.build).open(t)
				}
			})
			if !traced {
				return
			}
			c, budget := runs[1], firstOpenBudgets[dd.name]
			t.Logf("first open of the shell's first launch: %d syscalls, %d on files, %d files opened; of a later launch: %d, %d, %d, and %d on the kernel's files", runs[0].Total, runs[0].Files, runs[0].Opened, c.Total, c.Files, c.Opened, c.Kernel)
			if c.Files > budget.files {
				t.Errorf("the first open made %d file-system syscalls, budget %d", c.Files, budget.files)
			}
			if c.Opened > budget.opened {
				t.Errorf("the first open opened %d files, budget %d: %v", c.Opened, budget.opened, slices.Compact(c.Paths))
			}
		})
	}
}
