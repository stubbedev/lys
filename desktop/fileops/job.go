// Package fileops is the file operations of the file manager: copy,
// move, rename, delete, new files and folders, and the freedesktop
// trash. A long operation runs as a cancellable [Job] that reports its
// progress and asks how to resolve conflicts; each is planned over a
// scan of the files before anything is changed, and puts each thing in
// place whole or not at all.
package fileops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/atomicfile"
)

// Progress is how far a job is: files and bytes done of its totals,
// and the path it is working on.
type Progress struct {
	Files, TotalFiles int64
	Bytes, TotalBytes int64
	Current           string
}

// Action answers a conflict.
type Action uint8

const (
	// Skip leaves what is there and the source where it is.
	Skip Action = iota + 1
	// Replace puts the source in place of what is there.
	Replace
	// KeepBoth puts the source beside what is there under a free name.
	KeepBoth
)

// Conflict is a source whose target is already taken.
type Conflict struct {
	Source, Target           string
	SourceIsDir, TargetIsDir bool
}

// Resolution is the answer to a conflict; All answers every later
// conflict of the job the same way without asking.
type Resolution struct {
	Action Action
	All    bool
}

// Observer follows a job: it is told its progress and asked how to
// resolve each conflict, both on the job's goroutine.
type Observer interface {
	Progress(Progress)
	Resolve(Conflict) Resolution
}

// SkipTaken is an Observer that asks nobody: what is in the way stays, and so
// does the source.
type SkipTaken struct{}

// Progress implements Observer.
func (SkipTaken) Progress(Progress) {}

// Resolve implements Observer.
func (SkipTaken) Resolve(Conflict) Resolution { return Resolution{Action: Skip, All: true} }

// Op is an operation a job runs: [Copy], [Move], [Delete], [Trash],
// [EmptyTrash] or an [Undo].
type Op interface {
	run(r *runner) (*Undo, error)
}

// Job is an operation running in the background.
type Job struct {
	cancel context.CancelFunc
	done   chan struct{}
	undo   *Undo
	err    error
}

// Start runs op in the background, telling obs how it goes.
func Start(op Op, obs Observer) *Job {
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(j.done)
		defer cancel()
		j.undo, j.err = op.run(&runner{ctx: ctx, obs: obs})
	}()
	return j
}

// Cancel stops the job before its next file or chunk: what it was
// writing is removed, what it finished stays.
func (j *Job) Cancel() { j.cancel() }

// Wait waits for the job to end and returns how to undo what it did
// (nil when it did nothing undoable) and why it stopped early.
func (j *Job) Wait() (*Undo, error) {
	<-j.done
	return j.undo, j.err
}

// chunk is how much of a file is copied between two progress reports
// and cancellation checks.
const chunk = 1 << 20

type runner struct {
	ctx      context.Context
	obs      Observer
	progress Progress
	all      Action
}

func (r *runner) begin(files, bytes int64) {
	r.progress.TotalFiles += files
	r.progress.TotalBytes += bytes
	r.obs.Progress(r.progress)
}

func (r *runner) advance(path string, files, bytes int64) {
	r.progress.Files += files
	r.progress.Bytes += bytes
	r.progress.Current = path
	r.obs.Progress(r.progress)
}

func (r *runner) decide(c Conflict) (Action, error) {
	if r.all != 0 {
		return r.all, nil
	}
	res := r.obs.Resolve(c)
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if res.All {
		r.all = res.Action
	}
	return res.Action, nil
}

// placed is one item a transfer put in place: from where, to where,
// whether it took the place of what was there, and what a copy built
// there.
type placed[S comparable] struct {
	src, dst string
	replaced bool
	made     made[S]
}

// execute carries out a transfer plan item by item, returning what it
// put in place, even when it stops at an error.
func (r *runner) execute(p plan) ([]placed[stamp], error) {
	r.begin(p.files, p.bytes)
	var done []placed[stamp]
	for _, it := range p.items {
		if err := r.ctx.Err(); err != nil {
			return done, fmt.Errorf("%s %s: %w", p.op.verb(), it.src, err)
		}
		pl, ok, err := r.transfer(p, it)
		if ok {
			done = append(done, pl)
		}
		if err != nil {
			return done, fmt.Errorf("%s %s to %s: %w", p.op.verb(), it.src, it.dst, err)
		}
	}
	return done, nil
}

// transfer carries out one item: false when it was skipped or failed
// before anything was put in place.
func (r *runner) transfer(p plan, it item) (placed[stamp], bool, error) {
	files, bytes := it.node.count()
	if it.rename {
		bytes = 0
	}
	if it.conflict {
		a, err := r.decide(Conflict{Source: it.src, Target: it.dst, SourceIsDir: it.node.isDir(), TargetIsDir: it.targetIsDir})
		if err != nil {
			return placed[stamp]{}, false, err
		}
		taken := p.taken[filepath.Dir(it.dst)]
		resolved, ok, err := resolve(it, a, taken)
		if err != nil {
			return placed[stamp]{}, false, err
		}
		if !ok {
			r.advance(it.src, files, bytes)
			return placed[stamp]{}, false, nil
		}
		it = resolved
		taken[filepath.Base(it.dst)] = it.node.isDir()
	}
	done := placed[stamp]{src: it.src, dst: it.dst, replaced: it.replace}
	if it.rename {
		if err := place(it.src, it.dst, it.placement()); err != nil {
			return placed[stamp]{}, false, err
		}
		r.advance(it.dst, files, 0)
		return done, true, nil
	}
	m, err := r.copyInto(it)
	if err != nil {
		return placed[stamp]{}, false, err
	}
	if p.op == copying {
		if m.stamp, err = stampAt(it.dst); err != nil {
			return placed[stamp]{}, false, err
		}
		done.made = m
	}
	if p.op == moving {
		if err := os.RemoveAll(it.src); err != nil {
			return done, true, fmt.Errorf("remove the source once copied: %w", err)
		}
	}
	return done, true, nil
}

// copyInto builds the item's tree in a private folder beside its
// destination and renames it into place, so the destination holds the
// whole copy or nothing of it, whatever stops the copy. It returns what
// it built, its top as it was before the rename.
func (r *runner) copyInto(it item) (m made[stamp], err error) {
	stage, err := os.MkdirTemp(filepath.Dir(it.dst), ".fileops-")
	if err != nil {
		return made[stamp]{}, err
	}
	defer func() {
		if rmErr := removeStage(stage); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("remove the unfinished copy %s: %w", stage, rmErr))
		}
	}()
	built := filepath.Join(stage, it.node.name)
	if m, err = r.build(it.src, it.node, built); err != nil {
		return made[stamp]{}, err
	}
	if err := place(built, it.dst, it.placement()); err != nil {
		return made[stamp]{}, err
	}
	return m, nil
}

// build copies the tree n at src to at and returns what it built, each
// entry stamped once its last change is made.
func (r *runner) build(src string, n node, at string) (made[stamp], error) {
	if err := r.ctx.Err(); err != nil {
		return made[stamp]{}, err
	}
	m := made[stamp]{name: n.name, kind: n.kind}
	switch n.kind {
	case regular:
		if err := r.copyFile(src, n, at); err != nil {
			return made[stamp]{}, err
		}
	case symlink:
		if err := os.Symlink(n.target, at); err != nil {
			return made[stamp]{}, err
		}
	case directory:
		if err := os.Mkdir(at, 0o700); err != nil {
			return made[stamp]{}, err
		}
		m.children = make([]made[stamp], 0, len(n.children))
		for _, c := range n.children {
			cm, err := r.build(filepath.Join(src, c.name), c, filepath.Join(at, c.name))
			if err != nil {
				return made[stamp]{}, err
			}
			m.children = append(m.children, cm)
		}
		if err := unix.Chmod(at, n.perm); err != nil {
			return made[stamp]{}, &os.PathError{Op: "chmod", Path: at, Err: err}
		}
	}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, at, []unix.Timespec{{Nsec: unix.UTIME_OMIT}, n.mtime}, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return made[stamp]{}, &os.PathError{Op: "set the modification time of", Path: at, Err: err}
	}
	s, err := stampAt(at)
	if err != nil {
		return made[stamp]{}, err
	}
	m.stamp = s
	if n.kind != regular {
		r.advance(src, 1, 0)
	}
	return m, nil
}

func (r *runner) copyFile(src string, n node, at string) (err error) {
	in, err := os.Open(src) //nolint:gosec // a file the user asked to copy
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // inside the job's private folder
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	for {
		if err := r.ctx.Err(); err != nil {
			return err
		}
		copied, err := io.CopyN(out, in, chunk)
		r.progress.Bytes += copied
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		r.advance(src, 0, 0)
	}
	if err := unix.Fchmod(int(out.Fd()), n.perm); err != nil {
		return &os.PathError{Op: "chmod", Path: at, Err: err}
	}
	if err := out.Sync(); err != nil {
		return err
	}
	r.advance(src, 1, 0)
	return nil
}

// placement is how a step lands at its destination: alongside what is
// there (never over it), over a file there, or exchanged with a folder
// there, or for a folder of its own, and what was there removed.
type placement uint8

const (
	placeAlongside placement = iota
	placeOverFile
	placeExchanging
)

// placement is how the item lands: over what is there only when its
// conflict was resolved by replacing, by exchange when either side is a
// folder.
func (it item) placement() placement {
	switch {
	case !it.replace:
		return placeAlongside
	case it.node.isDir() || it.targetIsDir:
		return placeExchanging
	}
	return placeOverFile
}

// place renames from onto to as how says, the exchange atomic and what
// was there removed after it.
func place(from, to string, how placement) error {
	switch how {
	case placeAlongside:
		return atomicfile.RenameNew(from, to)
	case placeOverFile:
		return os.Rename(from, to)
	}
	if err := atomicfile.Exchange(from, to); err != nil {
		return err
	}
	if err := os.RemoveAll(from); err != nil {
		return fmt.Errorf("remove the replaced %s: %w", to, err)
	}
	return nil
}

// removeStage removes a job's private folder whatever the folders
// copied into it forbid: they are the job's own, made writable first.
func removeStage(stage string) error {
	err := filepath.WalkDir(stage, func(path string, de os.DirEntry, err error) error {
		if err != nil || !de.IsDir() {
			return err
		}
		return os.Chmod(path, 0o700) //nolint:gosec // the job's own folder, searchable so it can be emptied
	})
	return errors.Join(err, os.RemoveAll(stage))
}
