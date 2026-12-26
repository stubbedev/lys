package icons

import (
	"io/fs"
	"log/slog"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/logutil"
)

// failingFS fails every listing of below, and under it, with err.
type failingFS struct {
	osFS
	below string
	err   error
}

func (f failingFS) ReadDir(name string) ([]dirEntry, error) {
	if strings.HasPrefix(name, f.below) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: f.err}
	}
	return f.osFS.ReadDir(name)
}

// Directories that fail to read are warned of once an index, naming one; those
// that are not there, as most of a theme's are not, are not.
func TestAnIndexWarnsOfDirectoriesItCouldNotRead(t *testing.T) {
	log := new(logtest.Log)
	logutil.Set(slog.New(slog.NewTextHandler(log, nil)))
	t.Cleanup(func() { logutil.Set(nil) })
	paths := equivTree(t)
	for name, build := range map[string]func(themeFS){
		"theme":     func(fsys themeFS) { buildThemeIndex(fsys, "testtheme", paths) },
		"namespace": func(fsys themeFS) { buildNamespaceIndex(fsys, "app", paths) },
	} {
		for err, warnings := range map[error]int{syscall.EACCES: 1, syscall.EIO: 1, syscall.ENOENT: 0, syscall.ENOTDIR: 0} {
			log.Reset()
			build(failingFS{below: paths[0], err: err})
			if got := strings.Count(log.String(), "were not read whole"); got != warnings {
				t.Errorf("%s: %d warnings of listings failing with %v, want %d:\n%s", name, got, err, warnings, log.String())
			}
			if warnings > 0 && !strings.Contains(log.String(), paths[0]) {
				t.Errorf("%s: the warning names no directory:\n%s", name, log.String())
			}
		}
	}
}
