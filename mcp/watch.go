package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/fsd"
)

// WatchSettings calls changed with the newly loaded settings whenever
// one of paths changes. A file that cannot be read or parsed is logged
// and leaves the running settings in place.
func WatchSettings(ctx context.Context, logger Logger, paths []string, every time.Duration, load func() (Settings, error), changed func(Settings)) {
	if len(paths) == 0 {
		return
	}
	if every <= 0 {
		every = 500 * time.Millisecond
	}
	patterns := make([]string, len(paths))
	for i, p := range paths {
		patterns[i] = fsd.Literal(p)
	}
	w, err := fsd.New(fsd.WithPaths(patterns...), fsd.WithDebounce(every))
	if err != nil {
		if logger != nil {
			logger.Logf("settings watch: %v", err)
		}
		return
	}
	defer func() { _ = w.Close() }()
	followSettings(ctx, logger, w.Events(), w.Errors(), func() {
		loaded, err := load()
		if err != nil {
			if logger != nil {
				logger.Logf("settings reload: %v", err)
			}
			return
		}
		changed(loaded)
	})
}

func followSettings(ctx context.Context, logger Logger, events <-chan fsd.Event, errs <-chan error, reload func()) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-events:
			if !ok {
				return
			}
			reload()
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				reload()
			} else if logger != nil {
				logger.Logf("settings watch: %v", err)
			}
		}
	}
}
