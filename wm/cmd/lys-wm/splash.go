package main

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
)

// takeGreeterFrame is the greeter's frame, which the session draws its
// first frames as and dissolves the desktop in over, or nil when the
// greeter left none. It is read once, and never waited for: a session
// whose hand-over frame is not there yet shows its desktop at once rather
// than hold its first frame back. A frame written longer than
// [splashframe.HandOverMargin] before this session started is an earlier
// login's, and [splashframe.LoadGreeterFrame] says so.
func takeGreeterFrame(path string, started time.Time, report func(error)) *splashframe.GreeterFrame {
	f, err := splashframe.TakeGreeterFrame(path, started)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		report(fmt.Errorf("%w; the desktop shows at once", err))
		return nil
	}
	return &f
}
