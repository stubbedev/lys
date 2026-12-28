package gitignore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatterns(t *testing.T) {
	for _, tc := range []struct {
		patterns, ignored, kept string
	}{
		{"*.log", "a.log b/c/a.log", "a.logs log"},
		{"build/", "build/ a/build/", "build builds/"},
		{"/build", "build build/", "a/build"},
		{"a/b", "a/b", "c/a/b"},
		{"a/*", "a/b", "a/b/c a"},
		{"**/x", "x a/x a/b/x", "ax"},
		{"a/**", "a/b a/b/c", "a b/a/c"},
		{"a/**/z", "a/z a/b/z a/b/c/z", "az"},
		{"*.log\n!keep.log", "a.log", "keep.log"},
		{"!a\na", "a", ""},
		{"# a\n\\#b\n\\!c", "#b !c", "a c"},
		{"a \nb\\ ", "a", "b"},
		{"[a-c]x[!0-9]", "axy", "dxy ax1 ax/"},
		{"[]a]", "] a", "b"},
		{"[[:digit:]]", "1", "a"},
		{"[a\\-c]", "a - c", "b"},
		{"[a", "", "a [a"},
		{"a?c", "abc", "a/c ac"},
		{"fo*o**r", "foxobar", "fo/or"},
		{"é.txt", "é.txt", "e.txt"},
		{"a.b\r\n\r\n", "a.b", "axb"},
		{"\xff\n/\n!", "", "a"},
	} {
		patterns := Parse(tc.patterns)
		for want, names := range map[bool]string{true: tc.ignored, false: tc.kept} {
			for name := range strings.FieldsSeq(names) {
				path, dir := strings.CutSuffix(name, "/")
				if got := patterns.Match(path, dir); got != want {
					t.Errorf("%q ignores %q is %v", tc.patterns, name, got)
				}
			}
		}
	}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestATreeHeedsEveryFileAboveIt(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "repository")
	write(t, filepath.Join(base, File), "outside")
	write(t, filepath.Join(root, Dir, "info", "exclude"), "private")
	write(t, filepath.Join(root, File), "*.log\n/sub/top")
	write(t, filepath.Join(root, "sub", File), "!kept.log\n/here")
	tree, err := Open(filepath.Join(root, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"outside": false, "private": true, "a.log": true, "kept.log": false, "top": true, "here": true, "deep/here": false, "deep/a.log": true, "x/.git": true, ".gitignore": false,
	} {
		if got := tree.Ignored(filepath.Join(root, "sub", name), false); got != want {
			t.Errorf("%s ignored is %v", name, got)
		}
	}
}

func TestAWorktreeAndADirectoryWithoutARepository(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, File), "a")
	for range 2 {
		tree, err := Open(root)
		if err != nil || !tree.Ignored(filepath.Join(root, "a"), false) || tree.Ignored(filepath.Join(root, "b"), false) {
			t.Errorf("%+v, %v", tree, err)
		}
		write(t, filepath.Join(root, Dir), "gitdir: elsewhere")
	}
}

func TestPatternsThatCannotBeReadAreAnError(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	write(t, filepath.Join(root, File), "a")
	if err := os.Chmod(filepath.Join(root, File), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(root); err == nil {
		t.Error("opened it")
	}
}

func FuzzParse(f *testing.F) {
	f.Add("[a-\\", "a")
	f.Add("**/a[^[:x:]]**", "b/ax")
	f.Fuzz(func(_ *testing.T, text, name string) { Parse(text).Match(name, false) })
}
