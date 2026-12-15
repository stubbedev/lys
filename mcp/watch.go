package mcp

import (
	"context"
	"os"
	"time"
)

type fileStamp struct {
	exists bool
	size   int64
	mod    time.Time
}

func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{exists: true, size: st.Size(), mod: st.ModTime()}
}

// WatchSettings polls paths and calls changed with the newly loaded
// settings whenever one of them changes. A file that cannot be read or
// parsed is logged and leaves the running settings in place.
func WatchSettings(ctx context.Context, logger Logger, paths []string, every time.Duration, load func() (Settings, error), changed func(Settings)) {
	if len(paths) == 0 {
		return
	}
	if every <= 0 {
		every = 500 * time.Millisecond
	}
	stamps := make(map[string]fileStamp, len(paths))
	for _, path := range paths {
		stamps[path] = stampOf(path)
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		moved := false
		next := make(map[string]fileStamp, len(paths))
		for _, path := range paths {
			st := stampOf(path)
			next[path] = st
			if st != stamps[path] {
				moved = true
			}
		}
		if !moved {
			continue
		}
		stamps = next
		loaded, err := load()
		if err != nil {
			if logger != nil {
				logger.Logf("settings reload: %v", err)
			}
			continue
		}
		changed(loaded)
	}
}
