package shelf

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mediatype"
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
		strings.Repeat("é", 300): strings.Repeat("é", MaxFileName/2),
	} {
		if got := FileName(name, "1.2", ""); got != want {
			t.Errorf("FileName(%q) = %q, want %q", name, got, want)
		}
	}
	long := FileName(strings.Repeat("x", 500)+".pdf", "3", mediatype.PDF)
	if len(long) > MaxFileName || !strings.HasSuffix(long, ".pdf") || !utf8.ValidString(long) {
		t.Errorf("a long name became %q (%d bytes)", long, len(long))
	}
}

func TestANamelessFileIsNamedAfterItsType(t *testing.T) {
	for media, want := range map[string]string{
		mediatype.PNG: "attachment-2.png", mediatype.Mail: "attachment-2.eml", mediatype.Bytes: "attachment-2", "": "attachment-2",
	} {
		if got := FileName("", "2", media); got != want {
			t.Errorf("a nameless %q is called %q, want %q", media, got, want)
		}
	}
	if got := FileName("scan", "2", mediatype.PNG); got != "scan" {
		t.Errorf("a file called scan became %q", got)
	}
}

func TestTheShelfKeepsCopiesInAFolderOfItsOwnUntilItCloses(t *testing.T) {
	root := filepath.Join(t.TempDir(), "run")
	s, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	other, err := Open(root)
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
	if _, err := Open("relative"); err == nil {
		t.Fatal("a relative shelf opened")
	}
}

func TestTheShelfDiscardsOnlyWhatIsOnIt(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "run"))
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
	if _, err := os.Stat(filepath.Dir(msg)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the discarded copy's folder stays: %v", err)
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
	s, err := Open(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.Message(1, "x", failing{}); err == nil {
		t.Fatal("a failed read shelved a message")
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil || len(entries) != 0 {
		t.Fatalf("a failed shelving left %v (%v)", entries, err)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("the bus went away") }

func TestTheShelfKeepsEachFileItIsHandedApartEvenUnderOneName(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	first, err := s.File("../report.pdf", strings.NewReader("one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.File("report.pdf", strings.NewReader("two"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second || filepath.Base(first) != "report.pdf" || filepath.Base(second) != "report.pdf" {
		t.Fatalf("files shelved at %s and %s", first, second)
	}
	for path, want := range map[string]string{first: "one", second: "two"} {
		if rel, err := filepath.Rel(s.Dir(), path); err != nil || !filepath.IsLocal(rel) {
			t.Fatalf("%s is off the shelf %s", path, s.Dir())
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != want {
			t.Fatalf("%s holds %q (%v), want %q", path, data, err, want)
		}
	}
	if _, err := s.File("broken", failing{}); err == nil {
		t.Fatal("a failed read shelved a file")
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil || len(entries) != 2 {
		t.Fatalf("a failed shelving left %v (%v), want the two folders of the files that came", entries, err)
	}
}

func TestAMessageShelvedAgainKeepsTheCopyStillShown(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "run"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	blocked, err := s.Message(7, "Digest", strings.NewReader("blocked"))
	if err != nil {
		t.Fatal(err)
	}
	pictured, err := s.Message(7, "Digest", strings.NewReader("pictured"))
	if err != nil {
		t.Fatal(err)
	}
	if blocked == pictured || filepath.Base(blocked) != "Digest.eml" || filepath.Base(pictured) != "Digest.eml" {
		t.Fatalf("one message shelved twice at %s and %s", blocked, pictured)
	}
	if data, err := os.ReadFile(blocked); err != nil || string(data) != "blocked" {
		t.Fatalf("shelving the message again changed the first copy to %q (%v)", data, err)
	}
	if err := s.Discard(blocked); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(pictured); err != nil || string(data) != "pictured" {
		t.Fatalf("discarding the first copy took the second, %q (%v)", data, err)
	}
	for _, kind := range []func() (string, error){
		func() (string, error) { return s.Attachment(7, "2", "a.txt", strings.NewReader("a")) },
		func() (string, error) { return s.Attachment(7, "2", "a.txt", strings.NewReader("a")) },
	} {
		if _, err := kind(); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil || len(entries) != 3 {
		t.Errorf("the shelf holds %d folders (%v), want the message's and each attachment's own", len(entries), err)
	}
}
