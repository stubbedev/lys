package v4l2

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
)

func TestNodesAreTheVideoNodesInNumberOrder(t *testing.T) {
	list := t.TempDir()
	for _, name := range []string{"video10", "video2", "media0", "video0", "video+3", "video01", "video", "v4l-subdev0"} {
		if err := os.WriteFile(filepath.Join(list, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Nodes(list, kernfs.Dev)
	want := []string{"/dev/video0", "/dev/video2", "/dev/video10"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("Nodes = %q, %v; want %q", got, err, want)
	}
}

func TestNodesOfAMissingDirectoryIsAnErrorNamingIt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	got, err := Nodes(dir, kernfs.Dev)
	if !errors.Is(err, fs.ErrNotExist) || got != nil {
		t.Errorf("Nodes(%s) = %q, %v; want fs.ErrNotExist", dir, got, err)
	}
}
