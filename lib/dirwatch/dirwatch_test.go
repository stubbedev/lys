package dirwatch

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/fsd"
)

// watched ticks as f changes, the first time once it is watched.
func watched(t *testing.T, f Folder) <-chan struct{} {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	changed, done := make(chan struct{}, 100), make(chan error, 1)
	go func() { done <- Watch(ctx, f, func() { changed <- struct{}{} }) }()
	t.Cleanup(func() {
		stop()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	<-changed
	return changed
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWatchTellsOfWhatConcernsTheFolder(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"in", ".hidden"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	concerned := make(chan string, 100)
	changed := watched(t, Folder{Dir: dir, Patterns: []string{"**"}, Excluded: []string{"**/.*/**"}, Concerns: func(e fsd.Event) bool {
		concerned <- filepath.Base(e.Path)
		return filepath.Ext(e.Path) == ".md"
	}})
	write(t, filepath.Join(dir, ".hidden", "a.md"))
	write(t, filepath.Join(dir, "other"))
	write(t, filepath.Join(dir, "in", "b.md"))
	<-changed
	for {
		name := <-concerned
		if name == "a.md" {
			t.Error("a hidden folder is watched")
		}
		if name == "b.md" {
			return
		}
	}
}

func TestWatchFailsWithoutAFolder(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	if err := Watch(ctx, Folder{Dir: "", Patterns: []string{"["}, Concerns: func(fsd.Event) bool { return true }}, func() {}); err == nil {
		t.Error("a pattern that is none was watched")
	}
}
