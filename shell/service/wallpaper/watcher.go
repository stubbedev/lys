package wallpaper

import (
	"log"

	"github.com/stubbedev/fsd"
)

// dirWatcher watches one cycling directory for files and
// subdirectories created or deleted, and filesChanged reports whether
// an event changed its files. Subdirectories do not count.
type dirWatcher struct {
	w    *fsd.Watcher
	ev   <-chan fsd.Event
	errc <-chan error
}

// watchDirectory starts a watch on dir; nil (logged) when the watch
// cannot be set up, which leaves cycling running without rescans.
func watchDirectory(dir string) *dirWatcher {
	w, err := fsd.New(fsd.WithBaseDir(dir), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create, fsd.Delete))
	if err != nil {
		log.Printf("wallpaper: cannot create directory watcher: %v", err)
		return nil
	}
	return &dirWatcher{w: w, ev: w.Events(), errc: w.Errors()}
}

// events delivers the watch's events; nil-safe, a nil watcher delivers
// none.
func (d *dirWatcher) events() <-chan fsd.Event {
	if d == nil {
		return nil
	}
	return d.ev
}

// errs delivers the watch's errors; nil-safe.
func (d *dirWatcher) errs() <-chan error {
	if d == nil {
		return nil
	}
	return d.errc
}

// filesChanged reports whether e changes a directory's files: it is of
// a file, not a directory.
func filesChanged(e fsd.Event) bool { return !e.IsDir }

// close stops the watch; nil-safe.
func (d *dirWatcher) close() {
	if d != nil && d.w != nil {
		_ = d.w.Close()
	}
}
