package gitignore

import (
	"context"
	"os"
	"path/filepath"
)

// Which are the files that Walk goes through.
type Which uint8

const (
	// Tracked are those that git does not ignore.
	Tracked Which = iota
	// All are the ignored ones too. What the repository keeps for itself is
	// never among them.
	All
)

// Walk calls file with each regular file in dir and below it, directory by
// directory in the order of their names, until file fails or ctx ends. A
// directory that cannot be read is told to unread and passed over.
func Walk(ctx context.Context, dir string, which Which, file func(path string) error, unread func(dir string)) error {
	tree, err := Open(dir)
	if err != nil {
		return err
	}
	return walk(ctx, tree, dir, which, file, unread)
}

func walk(ctx context.Context, tree *Tree, dir string, which Which, file func(path string) error, unread func(dir string)) error {
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		unread(dir)
		return nil //nolint:nilerr // It was told.
	}
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if e.Name() == Dir || which == Tracked && tree.Ignored(path, e.IsDir()) {
			continue
		}
		switch {
		case e.IsDir():
			below, err := tree.Below(path)
			if err != nil {
				return err
			}
			if err := walk(ctx, below, path, which, file, unread); err != nil {
				return err
			}
		case e.Type().IsRegular():
			if err := file(path); err != nil {
				return err
			}
		}
	}
	return nil
}
