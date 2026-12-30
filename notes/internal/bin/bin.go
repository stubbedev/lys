// Package bin puts files in the trash that the desktop's file manager shows.
package bin

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/lib/undolog"
)

// Bin is the user's trash.
type Bin struct{ To fileops.Bin }

// Trash puts files in the trash, all of them or none, and gives what brings
// them back.
func (b Bin) Trash(ctx context.Context, paths []string) (undolog.Step, error) {
	return run(ctx, fileops.Trash{Paths: paths, Bin: b.To})
}

// Follow has the files that were deleted from the folder from come back to the
// folder to, where the rest of it is now.
func (b Bin) Follow(from, to string) error { return b.To.Follow(from, to) }

func run(ctx context.Context, op fileops.Op) (undolog.Step, error) {
	job := fileops.Start(op, fileops.SkipTaken{})
	defer context.AfterFunc(ctx, job.Cancel)()
	back, err := job.Wait()
	if err != nil && back != nil {
		_, restoreErr := run(context.WithoutCancel(ctx), back)
		err = errors.Join(err, restoreErr)
	}
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) (undolog.Step, error) { return run(ctx, back) }, nil
}
