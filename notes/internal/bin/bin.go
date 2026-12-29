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

func run(ctx context.Context, op fileops.Op) (undolog.Step, error) {
	job := fileops.Start(op, quiet{})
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

// quiet skips what is in the way, which a trash and what undoes it never ask
// about: a file whose place was taken stays in the trash, and that is an error.
type quiet struct{}

func (quiet) Progress(fileops.Progress) {}

func (quiet) Resolve(fileops.Conflict) fileops.Resolution {
	return fileops.Resolution{Action: fileops.Skip, All: true}
}
