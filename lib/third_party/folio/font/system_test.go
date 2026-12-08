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

// A character of Greek, Cyrillic or Hebrew falls back, with none of the
// machine's fonts searched, to a face folio carries that draws it; one
// of a script no carried face covers (CJK) falls back to none.
func TestScriptsTheStandardFontsLackFallBackToABundledFace(t *testing.T) {
	for _, r := range []rune{'Я', 'ж', 'Ω', 'α', 'ά', 'א', 'ש'} {
		f := Fallback(r, false, false)
		if f == nil || f.GIDForRune(r) <= 0 {
			t.Errorf("%U falls back to %v, want a bundled face that draws it", r, f)
		}
	}
	if f := Fallback('一', false, false); f != nil {
		t.Errorf("%U falls back to %s, want none", '一', f.Name)
	}
}
