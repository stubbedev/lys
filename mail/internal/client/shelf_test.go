package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFileNameKeepsANameAFileCanHaveInsideItsFolder(t *testing.T) {
	for name, want := range map[string]string{
		"report.pdf":             "report.pdf",
		"../../etc/passwd":       "etcpasswd",
		`..\windows\x.exe`:       "windowsx.exe",
		".bashrc":                "bashrc",
		"":                       "attachment-1-2",
		"..":                     "attachment-1-2",
		"a\x00b\nc\x7f":          "abc",
		"  spaced  ":             "spaced",
		"caf\xe9.txt":            "caf.txt",
		strings.Repeat("é", 300): strings.Repeat("é", maxFileName/2),
	} {
		if got := fileName(name, "1.2"); got != want {
			t.Errorf("fileName(%q) = %q, want %q", name, got, want)
		}
	}
	long := fileName(strings.Repeat("x", 500)+".pdf", "3")
	if len(long) > maxFileName || !strings.HasSuffix(long, ".pdf") || !utf8.ValidString(long) {
		t.Errorf("a long name became %q (%d bytes)", long, len(long))
	}
}

func TestTheShelfKeepsCopiesInAFolderOfItsOwnUntilItCloses(t *testing.T) {
	root := filepath.Join(t.TempDir(), "run")
	s, err := OpenShelf(root)
	if err != nil {
		t.Fatal(err)
	}
	other, err := OpenShelf(root)
	if err != nil {
		t.Fatal(err)
	}
	if s.Dir() == other.Dir() || filepath.Dir(s.Dir()) != root {
		t.Fatalf("shelves %s and %s", s.Dir(), other.Dir())
	}
	msg, err := s.Message(7, "Hello / there", strings.NewReader("body"))
	if err != nil || filepath.Base(msg) != "Hello  there.eml" || !strings.HasPrefix(msg, s.Dir()) {
		t.Fatalf("message shelved at %q: %v", msg, err)
	}
	part, err := s.Attachment(7, "1.2", "../notes.txt", strings.NewReader("notes"))
	if err != nil || filepath.Base(part) != "notes.txt" || !strings.HasPrefix(part, s.Dir()) {
		t.Fatalf("attachment shelved at %q: %v", part, err)
	}
	if data, err := os.ReadFile(part); err != nil || string(data) != "notes" {
		t.Fatalf("attachment holds %q: %v", data, err)
	}
	if info, err := os.Stat(s.Dir()); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the shelf %v: %v", info, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the closed shelf stays: %v", err)
	}
	if _, err := os.Stat(other.Dir()); err != nil {
		t.Fatalf("closing one shelf removed another: %v", err)
	}
	if _, err := OpenShelf("relative"); err == nil {
		t.Fatal("a relative shelf opened")
	}
}

func TestTheShelfDiscardsOnlyWhatIsOnIt(t *testing.T) {
	s, err := OpenShelf(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	msg, err := s.Message(3, "x", strings.NewReader("body"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Discard(msg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(msg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the discarded copy stays: %v", err)
	}
	if err := s.Discard(msg); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("discarding it again: %v, want ErrNotExist", err)
	}
	outside := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(outside, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, s.Dir(), filepath.Join(s.Dir(), "..", "x")} {
		if err := s.Discard(path); err == nil || !strings.Contains(err.Error(), "not on the shelf") {
			t.Errorf("discard %s: %v, want a refusal", path, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("a file off the shelf went: %v", err)
	}
}

func TestAShelvingThatFailsLeavesNothingHalfWritten(t *testing.T) {
	s, err := OpenShelf(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Message(1, "x", failing{}); err == nil {
		t.Fatal("a failed read shelved a message")
	}
	entries, err := os.ReadDir(filepath.Join(s.Dir(), "1"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("a failed shelving left %v (%v)", entries, err)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("the bus went away") }
