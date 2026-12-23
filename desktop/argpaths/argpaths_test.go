package argpaths

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

func TestParseReadsPathsAndFileURIs(t *testing.T) {
	got, err := Parse([]string{"a.png", "./q/../r.png", "../b/c.txt", "/x//y/", "file:///tmp/a%20b.pdf", "file://localhost/srv/d", "file:/e"}, "/home/u/pics")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/home/u/pics/a.png", "/home/u/pics/r.png", "/home/u/b/c.txt", "/x/y", "/tmp/a b.pdf", "/srv/d", "/e"}
	if !slices.Equal(got, want) {
		t.Errorf("Parse = %v, want %v", got, want)
	}
	if got, err := Parse(nil, "/"); err != nil || len(got) != 0 {
		t.Errorf("Parse of no argument = %v, %v", got, err)
	}
}

func TestParseRefusesWhatNamesNoLocalFile(t *testing.T) {
	for _, arg := range []string{"", "https://example.com/a.png", "file://host/a", "sftp://host/a", urischeme.AnyFile} {
		got, err := Parse([]string{"ok.txt", arg}, "/tmp")
		if err == nil {
			t.Errorf("Parse(%q) = %v, want an error", arg, got)
			continue
		}
		if arg != "" && !strings.Contains(err.Error(), arg) {
			t.Errorf("the error for %q does not name it: %v", arg, err)
		}
	}
}

func TestCheckedKeepsOnlyAbsoluteCleanPaths(t *testing.T) {
	for _, p := range []string{"/", "/home/u/a b.png"} {
		if got, err := Checked(p); err != nil || got != p {
			t.Errorf("Checked(%q) = %q, %v, want it kept", p, got, err)
		}
	}
	for _, p := range []string{"", "a.png", "./a.png", "/home/u/../v", "/home/u/", "/x//y"} {
		if _, err := Checked(p); !errors.Is(err, ErrNotAbsolute) {
			t.Errorf("Checked(%q) = %v, want ErrNotAbsolute", p, err)
		}
	}
}
