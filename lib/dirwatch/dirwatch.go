// Package dirwatch tells a program that keeps up with a folder of files when
// to look at it again.
package dirwatch

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/stubbedev/fsd"
)

// Folder is what is watched: the files and folders of Dir that Patterns, as
// fsd has them, match and Excluded do not, as far as Concerns says so.
type Folder struct {
	Dir      string
	Patterns []string
	Excluded []string
	Concerns func(fsd.Event) bool
}

// Watch calls changed once it watches f, and after what concerns it came,
// went or was written, once for what did together, until ctx ends. files are
// the paths in Dir of what was written where nothing else happened, and none where
// all of the folder is to be looked at.
func Watch(ctx context.Context, f Folder, changed func(files []string)) error {
	w, err := fsd.New(fsd.WithBaseDir(f.Dir), fsd.WithPaths(f.Patterns...), fsd.WithExclude(f.Excluded...), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return fmt.Errorf("watch %s: %w", f.Dir, err)
	}
	defer func() { _ = w.Close() }()
	changed(nil)
	events, errs := w.Events(), w.Errors()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return fmt.Errorf("watch %s: it ended", f.Dir)
			}
			if files, concerned := f.concerned(e, events); concerned {
				changed(files)
			}
		case err, ok := <-errs:
			switch {
			case !ok:
				errs = nil
			case errors.Is(err, fsd.ErrOverflow):
				changed(nil)
			default:
				return fmt.Errorf("watch %s: %w", f.Dir, err)
			}
		}
	}
}

// concerned takes the events that wait after e, and reports whether any among
// them concerns the folder. files is as Watch has it.
func (f Folder) concerned(e fsd.Event, more <-chan fsd.Event) (files []string, is bool) {
	all := false
	for {
		if f.Concerns(e) {
			is = true
			name, err := filepath.Rel(f.Dir, e.Path)
			all = all || err != nil || e.IsDir || e.Kind == fsd.Delete
			files = append(files, name)
		}
		select {
		case next, ok := <-more:
			if ok {
				e = next
				continue
			}
		default:
		}
		if all {
			return nil, true
		}
		slices.Sort(files)
		return slices.Compact(files), is
	}
}
