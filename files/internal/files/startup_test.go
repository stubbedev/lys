package files

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mounttable"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/widget"
)

// The startup gate's home holds startupEntries entries. A launch after
// the first may stat each once and make startupFileOverhead more
// file-system syscalls to its first frame, and open startupOpened
// files: 1.5 times the 487 and 24 measured over fixtures alone (#492).
// Before #492 it listed the icon theme's every directory again and read
// every USB interface in sysfs.
const (
	startupEntries      = 2000
	startupFileOverhead = 731
	startupOpened       = 36
)

// The traced runs read only fixtures, named to them by these variables,
// so the count is the same on every machine: the home, a data directory
// holding the MIME database (XDG_DATA_DIRS), and an icon theme of
// startupIconDirs directories, as a desktop's theme declares hundreds.
const (
	startupHomeEnv  = "LYS_FILES_STARTUP_HOME"
	startupDataEnv  = "LYS_FILES_STARTUP_DATA"
	startupIconsEnv = "LYS_FILES_STARTUP_ICONS"
	startupIconDirs = 400
)

// startupData is a data directory whose MIME database names the types
// of startupHome's entries, and their icons.
func startupData(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	dir := filepath.Join(data, "mime")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"globs2":        "50:image/png:*.png\n50:text/plain:*.txt\n",
		"generic-icons": "image/png:image-x-generic\ntext/plain:text-x-generic\n",
		"aliases":       "",
		"subclasses":    "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

// startupHome is a home folder of startupEntries entries, folders and
// files of a few kinds.
func startupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for i := range startupEntries {
		name := filepath.Join(home, fmt.Sprintf("entry %04d", i))
		var err error
		switch i % 4 {
		case 0:
			err = os.Mkdir(name, 0o755)
		case 1:
			err = os.WriteFile(name+".png", nil, 0o600)
		default:
			err = os.WriteFile(name+".txt", []byte("notes\n"), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// startupWork is lys-files starting as Run starts it, over the system's
// MIME database, mount table, USB devices and icon theme, opening home
// and drawing frames until its listing landed and showed: the frame
// that reaches the screen first, before which Run lists no USB device.
func startupWork(home, icons string) func(t *testing.T) func() {
	return func(t *testing.T) func() {
		widget.SetIconSearchPaths([]string{icons})
		t.Cleanup(func() { widget.SetIconSearchPaths(nil) })
		hs := newHost(t)
		return func() {
			hs.start(func(d *filebrowser.Deps) {
				d.MIME = mime.Load(xdg.OS.DataSearchPath())
				d.Home = home
				d.Places = func() []filebrowser.Place { return userPlaces(home) }
				d.Locations = filebrowser.SystemLocations(home, mounttable.CurrentUser())
				d.Devices = devices(make(chan struct{}), mtpfs.USB)
			})
			frames := treetest.NewFrames(treetest.DrawRaster)
			hs.run(func() {
				hs.f.Open([]string{home})
				frames.Start(t, hs.f.Root(), 1100, 720, 120, render.Color(0xff1e1e2e))
			})
			hs.settle()
			hs.run(func() { frames.Frame(t) })
		}
	}
}

// TestStartupToTheFirstFrameReadsWithinBudget is lys-files' first-frame
// gate of #492: from opening a home folder of 2,000 entries to the frame
// that shows its listing, a launch after the first (its icon listings
// kept) makes at most its budget of file-system syscalls (openat,
// getdents64, the stat family, readlink, access) and opens at most its
// budget of files. The total of all syscalls is logged, never gated: it
// swings with the Go runtime. It counts work, never time.
func TestStartupToTheFirstFrameReadsWithinBudget(t *testing.T) {
	home, data, icons := os.Getenv(startupHomeEnv), os.Getenv(startupDataEnv), os.Getenv(startupIconsEnv)
	if home == "" {
		home, data, icons = startupHome(t), startupData(t), treetest.IconThemeFixture(t, startupIconDirs)
	}
	env := []string{
		startupHomeEnv + "=" + home, startupDataEnv + "=" + data, startupIconsEnv + "=" + icons,
		xdg.CacheHomeEnv + "=" + t.TempDir(), xdg.DataDirsEnv + "=" + data, xdg.ConfigDirsEnv + "=" + t.TempDir(),
	}
	runs, traced := treetest.Syscalls(t, env, 2, startupWork(home, icons))
	if !traced {
		return
	}
	first, warm := runs[0], runs[1]
	t.Logf("first launch: %d syscalls, %d on files, %d files opened; a later launch: %d, %d, %d", first.Total, first.Files, first.Opened, warm.Total, warm.Files, warm.Opened)
	if files := startupEntries + startupFileOverhead; warm.Files > files {
		t.Errorf("a later launch made %d file-system syscalls to its first frame, budget %d: a stat per entry and %d more", warm.Files, files, startupFileOverhead)
	}
	if warm.Opened > startupOpened {
		t.Errorf("a later launch opened %d files to its first frame, budget %d: %v", warm.Opened, startupOpened, slices.Compact(warm.Paths))
	}
}
