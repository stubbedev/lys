package bar

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/lib/archive"
)

// launcherFileOps changes files for the launcher's file buffer and
// selected files: moves and copies through desktop/fileops, keeping both
// where a name is taken, trashes into bin, and compresses into a zip
// beside the files.
type launcherFileOps struct {
	bin func() (fileops.Bin, error)
}

// keepingBoth runs a job unwatched, keeping both a file and the one it
// would replace.
type keepingBoth struct{}

func (keepingBoth) Progress(fileops.Progress) {}

func (keepingBoth) Resolve(fileops.Conflict) fileops.Resolution {
	return fileops.Resolution{Action: fileops.KeepBoth, All: true}
}

// runFileOp runs op to its end, cancelled with ctx.
func runFileOp(ctx context.Context, op fileops.Op) error {
	job := fileops.Start(op, keepingBoth{})
	defer context.AfterFunc(ctx, job.Cancel)()
	_, err := job.Wait()
	return err
}

// Move implements search.FileOps.
func (l launcherFileOps) Move(ctx context.Context, paths []string, dir string) error {
	if err := runFileOp(ctx, fileops.Move{Sources: paths, Dest: dir}); err != nil {
		return fmt.Errorf("move %d files to %s: %w", len(paths), dir, err)
	}
	return nil
}

// Copy implements search.FileOps.
func (l launcherFileOps) Copy(ctx context.Context, paths []string, dir string) error {
	if err := runFileOp(ctx, fileops.Copy{Sources: paths, Dest: dir}); err != nil {
		return fmt.Errorf("copy %d files to %s: %w", len(paths), dir, err)
	}
	return nil
}

// Trash implements search.FileOps.
func (l launcherFileOps) Trash(ctx context.Context, paths []string) error {
	bin, err := l.bin()
	if err != nil {
		return fmt.Errorf("trash %d files: %w", len(paths), err)
	}
	if err := runFileOp(ctx, fileops.Trash{Bin: bin, Paths: paths}); err != nil {
		return fmt.Errorf("trash %d files: %w", len(paths), err)
	}
	return nil
}

// maxArchiveNames bounds the names tried for a free archive name.
const maxArchiveNames = 1000

// Compress implements search.FileOps: a zip of paths, which share one
// folder, put whole in that folder under the first file's name, or
// Archive for several, numbered past a name taken.
func (l launcherFileOps) Compress(ctx context.Context, paths []string) (string, error) {
	dir := filepath.Dir(paths[0])
	names := make([]string, len(paths))
	for i, p := range paths {
		if filepath.Dir(p) != dir {
			return "", fmt.Errorf("compress: %s and %s are in different folders", paths[0], p)
		}
		names[i] = filepath.Base(p)
	}
	stem := strings.TrimSuffix(names[0], filepath.Ext(names[0]))
	if len(names) > 1 {
		stem = "Archive"
	}
	tmp, err := os.CreateTemp(dir, ".lys-archive-*")
	if err != nil {
		return "", fmt.Errorf("compress into %s: %w", dir, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := writeZip(ctx, tmp, dir, names); err != nil {
		return "", fmt.Errorf("compress into %s: %w", dir, err)
	}
	for n := 1; n <= maxArchiveNames; n++ {
		name := stem
		if n > 1 {
			name += " " + strconv.Itoa(n)
		}
		target := filepath.Join(dir, name+archive.TargetZip.Extension())
		err := os.Link(tmp.Name(), target)
		if err == nil {
			return target, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("compress into %s: %w", target, err)
		}
	}
	return "", fmt.Errorf("compress into %s: %d names taken", dir, maxArchiveNames)
}

// writeZip writes a zip of names in dir to out and closes it.
func writeZip(ctx context.Context, out *os.File, dir string, names []string) (err error) {
	defer func() { err = errors.Join(err, out.Close()) }()
	w := bufio.NewWriterSize(out, 1<<16)
	if err := archive.Create(ctx, w, archive.TargetZip, dir, names, nil); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return out.Sync()
}
