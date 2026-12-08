package font

import (
	"path/filepath"
	"slices"
	"testing"
)

// A test binary searches no directory of the machine's fonts, however
// the environment points at some, so its drawings hold on every host;
// directories SearchSystemDirs names are searched still.
func TestATestBinarySearchesNoneOfTheMachinesFonts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("HOME", dir)
	if got := systemDirs(); len(got) != 0 {
		t.Errorf("a test binary searches %q for fonts, want none", got)
	}
	searchedMu.Lock()
	before := searched
	searchedMu.Unlock()
	t.Cleanup(func() {
		searchedMu.Lock()
		searched = before
		searchedMu.Unlock()
	})
	want := []string{filepath.Join(dir, "fonts")}
	SearchSystemDirs(want)
	if got := systemDirs(); !slices.Equal(got, want) {
		t.Errorf("after SearchSystemDirs a test binary searches %q, want %q", got, want)
	}
}
