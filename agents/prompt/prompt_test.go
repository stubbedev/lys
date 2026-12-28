package prompt

import (
	"os"
	"path/filepath"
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
