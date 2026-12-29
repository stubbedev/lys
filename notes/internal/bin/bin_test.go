package bin

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fileops"
)

func put(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if want == "" && os.IsNotExist(err) {
		return
	}
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v, want %q", filepath.Base(path), got, err, want)
	}
}

func newBin(t *testing.T) (Bin, string) {
	t.Helper()
	home := t.TempDir()
	return Bin{To: fileops.Bin{DataHome: home, UID: os.Getuid(), Volume: fileops.SystemVolume, Now: func() time.Time { return time.Unix(0, 0) }}}, home
}

func TestWhatIsTrashedComesBackAndCanGoAgain(t *testing.T) {
	b, home := newBin(t)
	one, two := put(t, filepath.Join(home, "one.md"), "1"), put(t, filepath.Join(home, "two.md"), "2")
	step, err := b.Trash(t.Context(), []string{one, two})
	if err != nil {
		t.Fatal(err)
	}
	holds(t, one, "")
	holds(t, filepath.Join(home, "Trash", "files", "one.md"), "1")
	for _, want := range []string{"1", ""} {
		if step, err = step(t.Context()); err != nil {
			t.Fatal(err)
		}
		holds(t, one, want)
	}
}

func TestAllAreTrashedOrNone(t *testing.T) {
	b, home := newBin(t)
	one := put(t, filepath.Join(home, "one.md"), "1")
	if _, err := b.Trash(t.Context(), []string{one, filepath.Join(home, "gone.md")}); err == nil {
		t.Fatal("a file that is not there was trashed")
	}
	holds(t, one, "1")
}

func TestWhatTookThePlaceOfAFileIsNotReplacedByIt(t *testing.T) {
	b, home := newBin(t)
	one := put(t, filepath.Join(home, "one.md"), "old")
	back, err := b.Trash(t.Context(), []string{one})
	if err != nil {
		t.Fatal(err)
	}
	put(t, one, "new")
	if _, err := back(t.Context()); err == nil {
		t.Error("the undo that did nothing says that it worked")
	}
	holds(t, one, "new")
	holds(t, filepath.Join(home, "Trash", "files", "one.md"), "old")
}
