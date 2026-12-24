package file

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/vfs"
)

// limited is the files on this computer that are within the limits, and all
// that are elsewhere.
type limited struct {
	files  files
	limits op.Limits
}

// local is each of the locations that is on this computer.
func local(locations []string) []string {
	return slices.DeleteFunc(slices.Clone(locations), vfs.IsRemote)
}

func (l limited) reach(locations ...string) error {
	for _, location := range local(locations) {
		if err := l.limits.Require(op.Path, location); err != nil {
			return err
		}
	}
	return nil
}

// whole checks that all that is below the locations is within the limits.
func (l limited) whole(locations ...string) error {
	if err := l.reach(locations...); err != nil {
		return err
	}
	for _, location := range local(locations) {
		if !l.limits(op.Tree, location) {
			return op.Fail(op.Refused, "file-error-holds-unreachable", locale.Str("location", location))
		}
	}
	return nil
}

// Search asks for as many as there can be, to have enough once those past
// the limits are out.
func (l limited) Search(ctx context.Context, q Query) ([]Found, error) {
	if err := l.reach(q.In); err != nil {
		return nil, err
	}
	wanted := q.Limit
	q.Limit = longestSearch
	found, err := l.files.Search(ctx, q)
	found = slices.DeleteFunc(found, func(f Found) bool { return !l.limits(op.Path, f.Path) })
	return found[:min(len(found), wanted)], err
}

func (l limited) Openings(ctx context.Context, targets []launch.Target, name string) ([]Opening, error) {
	if err := launch.Reach(l.limits, targets); err != nil {
		return nil, err
	}
	openings, err := l.files.Openings(ctx, targets, name)
	if err != nil {
		return nil, err
	}
	for _, o := range openings {
		if err := l.limits.Require(op.App, o.App.AppID()); err != nil {
			return nil, err
		}
	}
	return openings, nil
}

func (l limited) Open(ctx context.Context, openings []Opening) error {
	return l.files.Open(ctx, openings)
}

func (l limited) Reveal(ctx context.Context, locations []string) error {
	if err := l.reach(locations...); err != nil {
		return err
	}
	return l.files.Reveal(ctx, locations)
}

func (l limited) List(ctx context.Context, location, password string) ([]Entry, error) {
	if err := l.reach(location); err != nil {
		return nil, err
	}
	entries, err := l.files.List(ctx, location, password)
	return slices.DeleteFunc(entries, func(e Entry) bool { return l.reach(e.Location) != nil }), err
}

func (l limited) Read(ctx context.Context, part Part, password string) (Read, error) {
	if err := l.reach(part.Location); err != nil {
		return Read{}, err
	}
	return l.files.Read(ctx, part, password)
}

func (l limited) Write(ctx context.Context, path, text string) error {
	if err := l.reach(path); err != nil {
		return err
	}
	return l.files.Write(ctx, path, text)
}

// transfer checks what the files take with them, where they go, and what
// they may replace there.
func (l limited) transfer(t Transfer) error {
	if err := l.whole(t.Sources...); err != nil {
		return err
	}
	if err := l.reach(t.To); err != nil {
		return err
	}
	return l.whole(t.landing()...)
}

func (l limited) Copy(ctx context.Context, t Transfer) (Transferred, error) {
	if err := l.transfer(t); err != nil {
		return Transferred{}, err
	}
	return l.files.Copy(ctx, t)
}

func (l limited) Move(ctx context.Context, t Transfer) (Transferred, error) {
	if err := l.transfer(t); err != nil {
		return Transferred{}, err
	}
	return l.files.Move(ctx, t)
}

func (l limited) Trash(ctx context.Context, paths []string) error {
	if err := l.whole(paths...); err != nil {
		return err
	}
	return l.files.Trash(ctx, paths)
}

func (l limited) Trashed(ctx context.Context) ([]Trashed, error) {
	all, err := l.files.Trashed(ctx)
	return slices.DeleteFunc(all, func(t Trashed) bool { return !l.limits(op.Path, t.Path) }), err
}

func (l limited) Restore(ctx context.Context, t Trashed) error {
	if err := l.whole(t.Path); err != nil {
		return err
	}
	return l.files.Restore(ctx, t)
}

// EmptyTrash refuses to delete what the limits protect, which the trash
// does not list for them.
func (l limited) EmptyTrash(ctx context.Context) error {
	all, err := l.files.Trashed(ctx)
	if err != nil {
		return err
	}
	for _, t := range all {
		if l.whole(t.Path, t.Trash) != nil {
			return op.Fail(op.Refused, "file-error-trash-unreachable")
		}
	}
	return l.files.EmptyTrash(ctx)
}
