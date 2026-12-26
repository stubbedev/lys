package fileindex

import (
	"os"

	"github.com/stubbedev/lys/lib/recentfiles"
)

// ReadRecent is the most recent local files of the desktop's
// recently-used list at path (recentfiles.Load), newest first, each once
// and only while it exists, at most limit of them. A missing list is
// none.
func ReadRecent(path string, limit int) ([]string, error) {
	listed, err := listedRecent(path)
	if err != nil {
		return nil, err
	}
	return existing(listed, limit), nil
}

// listedRecent are the files the list at path names, newest first, each
// once, whether they exist or not.
func listedRecent(path string) ([]string, error) {
	entries, err := recentfiles.Load(path)
	if err != nil {
		return nil, err
	}
	listed := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, e := range entries {
		if _, again := seen[e.Path]; !again {
			seen[e.Path] = struct{}{}
			listed = append(listed, e.Path)
		}
	}
	return listed, nil
}

// existing are the first of paths that exist, at most limit of them.
func existing(paths []string, limit int) []string {
	out := make([]string, 0, min(limit, len(paths)))
	for _, p := range paths {
		if len(out) == limit {
			break
		}
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return out
}
