package prompt

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/posixsh"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheInstructionsAreThoseOfTheUserAndTheProject(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	facts := Facts{Root: root, Home: home, Now: time.Date(2026, 3, 4, 5, 0, 0, 0, time.UTC), OS: "Linux", Shell: posixsh.Path}
	bare, err := System(facts)
	if err != nil || len(bare) != 2 || !strings.Contains(bare[1], root) || !strings.Contains(bare[1], "Wednesday, 4 March 2026") {
		t.Fatalf("without any files %q, %v", bare, err)
	}
	write(t, filepath.Join(home, ".claude/CLAUDE.md"), "of the user")
	write(t, filepath.Join(root, "AGENTS.md"), "of the project")
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	got, err := System(facts)
	if err != nil || len(got) != 3 || got[0] != bare[0] || got[2] != bare[1] {
		t.Fatalf("with files %d blocks, %v", len(got), err)
	}
	user, project := strings.Index(got[1], "of the user"), strings.Index(got[1], "of the project")
	if user < 0 || project < user || strings.Count(got[1], "of the project") != 1 {
		t.Errorf("instructions %q", got[1])
	}
}

func TestLongInstructionsAreCutAndSaySo(t *testing.T) {
	root := t.TempDir()
	for _, name := range projectFiles {
		write(t, filepath.Join(root, name), strings.Repeat("ø", 20<<10))
	}
	got, err := System(Facts{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got[1], "ø"); n != maxAllInstructions/2 {
		t.Errorf("%d characters, want all that fit in %d bytes", n, maxAllInstructions)
	}
	if n := strings.Count(got[1], "goes on"); n != len(projectFiles) {
		t.Errorf("%d files say that they were cut", n)
	}
}

func TestInstructionsThatCannotBeReadAreAnError(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	root := t.TempDir()
	write(t, filepath.Join(root, "AGENTS.md"), "x")
	if err := os.Chmod(filepath.Join(root, "AGENTS.md"), 0); err != nil {
		t.Fatal(err)
	}
	if got, err := System(Facts{Root: root}); err == nil {
		t.Errorf("read %q", got)
	}
}

func TestFoldersHaveInstructionsOfTheirOwn(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "AGENTS.md"), "of the project")
	write(t, filepath.Join(root, ".gitignore"), "/deps\n")
	write(t, filepath.Join(root, "a/AGENTS.md"), "of a")
	write(t, filepath.Join(root, "a/b/CLAUDE.md"), "of b")
	write(t, filepath.Join(root, "a/b/c/x.go"), "")
	write(t, filepath.Join(root, "other/AGENTS.md"), "of another")
	write(t, filepath.Join(root, "deps/AGENTS.md"), "of a stranger")
	for link, to := range map[string]string{"a/CLAUDE.md": "AGENTS.md", "other/CLAUDE.md": "../AGENTS.md"} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Fatal(err)
		}
	}
	a := Instruction{Path: filepath.Join(root, "a/AGENTS.md"), Text: "of a"}
	for name, tc := range map[string]struct {
		touched []string
		told    []Instruction
		want    []string
	}{
		"nothing":                        {},
		"the top":                        {touched: []string{"x.go", "."}},
		"a file, the outer folder first": {touched: []string{"a/b/c/x.go", "a/b/y.go"}, want: []string{"a/AGENTS.md", "a/b/CLAUDE.md"}},
		"a folder":                       {touched: []string{"other"}, want: []string{"other/AGENTS.md"}},
		"a file there is not yet":        {touched: []string{"a/new/deeper/x.go"}, want: []string{"a/AGENTS.md"}},
		"what was told":                  {touched: []string{"a/b/x.go"}, told: []Instruction{a}, want: []string{"a/b/CLAUDE.md"}},
		"what git ignores":               {touched: []string{"deps/lib/x.go"}},
		"outside the project":            {touched: []string{"../elsewhere/x.go"}},
	} {
		t.Run(name, func(t *testing.T) {
			var touched, got []string
			for _, path := range tc.touched {
				touched = append(touched, filepath.Join(root, path))
			}
			found, err := Deeper(root, touched, tc.told)
			for _, i := range found {
				path, _ := filepath.Rel(root, i.Path)
				got = append(got, path)
				if data, _ := os.ReadFile(i.Path); !strings.Contains(i.Text, i.Path) || !strings.Contains(i.Text, string(data)) {
					t.Errorf("%s is told as %q", path, i.Text)
				}
			}
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestInstructionsOfFoldersAreBoundedInAll(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a/AGENTS.md"), "word")
	got, err := Deeper(root, []string{filepath.Join(root, "a")}, []Instruction{{Text: strings.Repeat("x", maxAllInstructions)}})
	if err != nil || len(got) != 1 || strings.Contains(got[0].Text, "word") || !strings.Contains(got[0].Text, "0 of its 4 bytes") {
		t.Errorf("%q, %v", got, err)
	}
}
