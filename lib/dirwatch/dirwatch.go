// Package dirwatch tells a program that keeps up with a folder of files when
// to look at it again.
package dirwatch

import (
	"context"
	"errors"
	"fmt"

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
// went or was written, once for what did together, until ctx ends.
func Watch(ctx context.Context, f Folder, changed func()) error {
	w, err := fsd.New(fsd.WithBaseDir(f.Dir), fsd.WithPaths(f.Patterns...), fsd.WithExclude(f.Excluded...), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return fmt.Errorf("watch %s: %w", f.Dir, err)
	}
	defer func() { _ = w.Close() }()
	changed()
	events, errs := w.Events(), w.Errors()
	for {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-events:
			if !ok {
				return fmt.Errorf("watch %s: it ended", f.Dir)
			}
			if f.concerned(e, events) {
				changed()
			}
		case err, ok := <-errs:
			switch {
			case !ok:
				errs = nil
			case errors.Is(err, fsd.ErrOverflow):
				changed()
			default:
				return fmt.Errorf("watch %s: %w", f.Dir, err)
			}
		}
	}
}

// concerned takes the events that wait after e, and reports one among them
// that concerns the folder.
func (f Folder) concerned(e fsd.Event, more <-chan fsd.Event) bool {
	is := f.Concerns(e)
	for {
		select {
		case e, ok := <-more:
			if !ok {
				return is
			}
			is = is || f.Concerns(e)
		default:
			return is
		}
	}
}
