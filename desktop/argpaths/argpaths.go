// Package argpaths reads the files a desktop app's command line names:
// paths, relative to the working directory or not, and file:// URIs,
// the forms a file manager and a desktop entry's %f and %u hand over.
package argpaths

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/ui/transfer"
)

// Parse is the absolute paths args name, in their order, relative ones
// joined to cwd; an empty argument or a URI naming no local file is an
// error.
func Parse(args []string, cwd string) ([]string, error) {
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		path, err := pathOf(arg, cwd)
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func pathOf(arg, cwd string) (string, error) {
	if arg == "" {
		return "", errors.New("an empty argument names no file")
	}
	if strings.Contains(arg, "://") || strings.HasPrefix(arg, urischeme.AnyFile) {
		path, ok := transfer.URIPath(arg)
		if !ok {
			return "", fmt.Errorf("%q is not a local file", arg)
		}
		return filepath.Clean(path), nil
	}
	if filepath.IsAbs(arg) {
		return filepath.Clean(arg), nil
	}
	return filepath.Join(cwd, arg), nil
}

// ErrNotAbsolute is a path an app is asked to open that is relative or
// not clean: Parse, and FileManager1's URIs, hand over only absolute,
// clean paths, so one that is not came from a bug.
var ErrNotAbsolute = errors.New("not an absolute, clean path")

// Checked is path when it is absolute and clean, the form Parse returns:
// a file the request means, never one a relative name or a dot segment
// reaches from the working directory.
func Checked(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", fmt.Errorf("open %q: %w", path, ErrNotAbsolute)
	}
	return path, nil
}
