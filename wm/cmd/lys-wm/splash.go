package main

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
)

func greeterFrame(path string, started time.Time, report func(error)) *splashframe.GreeterFrame {
	f, err := splashframe.LoadGreeterFrame(path, started)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		report(fmt.Errorf("%w; the desktop shows at once", err))
		return nil
	}
	return &f
}
