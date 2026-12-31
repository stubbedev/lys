package fsext

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/gitignore"
)

var errEnough = errors.New("enough entries")

// ListDirectory lists the files below root that git does not ignore and the
// directories they are in, those with a separator at the end, by their paths
// in root. It goes depth directories deep and stops at limit entries, 0 for no
// bound, and tells whether it stopped.
func ListDirectory(ctx context.Context, root string, depth, limit int) (entries []string, truncated bool, err error) {
	known := map[string]bool{}
	add := func(entry string) error {
		if known[entry] {
			return nil
		}
		if limit > 0 && len(entries) == limit {
			return errEnough
		}
		known[entry] = true
		entries = append(entries, entry)
		return nil
	}
	err = gitignore.Walk(ctx, root, gitignore.Tracked, func(path string) error {
		in, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		names := strings.Split(in, string(os.PathSeparator))
		for i := 1; i < len(names) && (depth <= 0 || i <= depth); i++ {
			if err := add(filepath.Join(names[:i]...) + string(os.PathSeparator)); err != nil {
				return err
			}
		}
		if depth > 0 && len(names) > depth {
			return nil
		}
		return add(in)
	}, func(string) {})
	if errors.Is(err, errEnough) {
		return entries, true, nil
	}
	return slices.Clip(entries), false, err
}
