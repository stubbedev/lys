package mcp

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/fsd"
)

// WatchSettings calls reload whenever one of paths is made, removed or
// closed after writing, and when it cannot tell whether one was.
func WatchSettings(ctx context.Context, logger Logger, paths []string, every time.Duration, reload func()) {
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
	w, err := fsd.New(fsd.WithPaths(patterns...), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite), fsd.WithDebounce(every))
	if err != nil {
		if logger != nil {
			logger.Logf("settings watch: %v", err)
		}
		return
	}
	defer func() { _ = w.Close() }()
	followSettings(ctx, logger, w.Events(), w.Errors(), reload)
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
