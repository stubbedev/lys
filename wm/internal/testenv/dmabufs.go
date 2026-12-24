package testenv

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/kernfs"
)

func OpenDMABUFs(t testing.TB) int {
	t.Helper()
	entries, err := os.ReadDir(kernfs.SelfDescriptors)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		link, err := os.Readlink(filepath.Join(kernfs.SelfDescriptors, e.Name()))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			t.Fatal(err)
		case strings.HasPrefix(link, "/dmabuf:"):
			n++
		}
	}
	return n
}
