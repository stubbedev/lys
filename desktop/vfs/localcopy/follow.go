package localcopy

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/vfs"
)

// Outcome is what became of a change to a followed copy.
type Outcome uint8

// The outcomes: the copy went back to the server; the file there
// changed since, so it did not, until Overwrite says to replace it; it
// could not go back (the location is not connected, the server
// refused), to be tried again at the next change.
const (
	Uploaded Outcome = iota + 1
	Conflicted
	Failed
)

// Report is one outcome, and for a failure why.
type Report struct {
	Outcome Outcome
	Err     error
}

// Reach is the filesystem a followed copy goes back to and the file's
// path on it, asked for each time (vfs.Mounts.Resolve of its location),
// since the location may be disconnected and connected again meanwhile.
type Reach func() (vfs.FS, string, error)

// uploadTimeout bounds one upload of a followed copy.
const uploadTimeout = 30 * time.Minute

// settling is how long after its last event a copy is read: closed once an
// app is done with the file, which it may open again to go on, and open
// while an app may still be writing it. An app that keeps its file open
// says never that it is done. A file renamed into place was finished
// before it arrived, as one closed was.
type settling struct {
	closed time.Duration
	open   time.Duration
}

var saveSettling = settling{closed: 50 * time.Millisecond, open: 2 * time.Second}

// after is how long the copy has to settle after an event of kind.
func (s settling) after(kind fsd.EventKind) time.Duration {
	switch kind {
	case fsd.CloseWrite, fsd.MoveIn:
		return s.closed
	}
	return s.open
}

// Follower follows a local copy of a file on a network location and
// sends each version saved to it back in its place.
type Follower struct {
	local     string
	reach     Reach
	report    func(Report)
	w         *fsd.Watcher
	settling  settling
	overwrite chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	done      sync.WaitGroup

	// want is what the server must hold for the next upload, sent the
	// local stamp of what went back last; attempted is the last stamp
	// synced, so one save's burst reports once.
	want      Expect
	sent      localStamp
	attempted localStamp
}

// localStamp is a version of the local copy: its size and modification
// time; noCopy while there is none.
type localStamp struct {
	size     int64
	modified int64
}

var noCopy = localStamp{size: -1}

// stampLocal is the version of the copy at path, noCopy for none.
func stampLocal(path string) (localStamp, error) {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return noCopy, nil
	}
	if err != nil {
		return localStamp{}, err
	}
	return localStamp{size: st.Size(), modified: st.ModTime().UnixNano()}, nil
}

// Follow follows the local copy local, the only file in a folder of its
// own, of the file reach reaches, which was what want expects when the
// copy was taken: each time the copy is saved, it is uploaded there
// (Upload), and report is told the outcome, off the caller's goroutine.
// A version saved while the file on the server changed since is
// Conflicted, and every later one too, until Overwrite replaces it.
// The copy as it is now counts as sent; there may be none yet, as for
// a file an app is to save, which then goes when it is first saved.
func Follow(local string, reach Reach, want Expect, report func(Report)) (*Follower, error) {
	return followSettling(local, reach, want, report, saveSettling)
}

func followSettling(local string, reach Reach, want Expect, report func(Report), settling settling) (*Follower, error) {
	sent, err := stampLocal(local)
	if err != nil {
		return nil, fmt.Errorf("follow %s: %w", local, err)
	}
	w, err := fsd.New(fsd.WithPaths(fsd.Literal(local)), fsd.WithKinds(fsd.Create, fsd.MoveIn, fsd.Modify, fsd.CloseWrite))
	if err != nil {
		return nil, fmt.Errorf("follow %s: %w", local, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f := &Follower{
		local: local, reach: reach, report: report, w: w, settling: settling, overwrite: make(chan struct{}, 1),
		ctx: ctx, cancel: cancel, want: want, sent: sent, attempted: noCopy,
	}
	f.done.Go(f.loop)
	return f, nil
}

// Overwrite sends the copy as it is now in place of the file on the
// server, whatever that holds: the answer to a conflict.
func (f *Follower) Overwrite() {
	select {
	case f.overwrite <- struct{}{}:
	default:
	}
}

// Close stops following, waiting for an upload under way to stop.
func (f *Follower) Close() error {
	f.cancel()
	err := f.w.Close()
	f.done.Wait()
	return err
}

// loop uploads the copy once it settled after its events, or when told
// to overwrite, until the follower is closed. Events lost count as the
// app being done with the file; a watch that ends under it is a failure.
func (f *Follower) loop() {
	settled := time.NewTimer(0)
	settled.Stop()
	defer settled.Stop()
	events, errs := f.w.Events(), f.w.Errors()
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			settled.Reset(f.settling.after(ev.Kind))
		case err, ok := <-errs:
			switch {
			case !ok:
				errs = nil
				f.broken(fsd.ErrClosed)
			case errors.Is(err, fsd.ErrOverflow):
				settled.Reset(f.settling.closed)
			default:
				f.broken(err)
			}
		case <-settled.C:
			f.sync(false)
		case <-f.overwrite:
			f.sync(true)
		case <-f.ctx.Done():
			return
		}
	}
}

// broken reports that the copy is not followed as it should be, unless
// the follower is closing.
func (f *Follower) broken(err error) {
	if f.ctx.Err() != nil {
		return
	}
	f.report(Report{Outcome: Failed, Err: fmt.Errorf("follow %s: %w", f.local, err)})
}

// sync uploads the copy when it changed since it was last sent, or
// with force whatever the server holds.
func (f *Follower) sync(force bool) {
	now, err := stampLocal(f.local)
	if err != nil {
		f.report(Report{Outcome: Failed, Err: fmt.Errorf("state the copy %s: %w", f.local, err)})
		return
	}
	if now == noCopy || now == f.sent && !force || now == f.attempted && !force {
		return
	}
	f.attempted = now
	want := f.want
	if force {
		want = Anything()
	}
	fsys, p, err := f.reach()
	if err != nil {
		f.report(Report{Outcome: Failed, Err: fmt.Errorf("send %s back: %w", f.local, err)})
		return
	}
	ctx, cancel := context.WithTimeout(f.ctx, uploadTimeout)
	defer cancel()
	stamp, err := Upload(ctx, Remote{FS: fsys, Path: p}, f.local, want)
	switch {
	case f.ctx.Err() != nil:
	case errors.Is(err, ErrConflict):
		f.report(Report{Outcome: Conflicted, Err: err})
	case err != nil:
		f.report(Report{Outcome: Failed, Err: err})
	default:
		f.want, f.sent = Unchanged(stamp), now
		f.report(Report{Outcome: Uploaded})
	}
}
