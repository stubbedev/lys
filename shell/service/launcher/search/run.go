package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// Why a row asked for by its ID does not run.
var (
	// ErrSourceOff is a row of a source the root does not search.
	ErrSourceOff = errors.New("its source is not searched")
	// ErrRowGone is a row its source no longer lists.
	ErrRowGone = errors.New("its source no longer lists it")
	// ErrNothingToRun is a row with no action.
	ErrNothingToRun = errors.New("it has nothing to run")
)

// Live marks a Loader whose Load keeps publishing until its context
// ends: its first publish is its whole list, and each later one replaces
// it as what it lists changes.
type Live interface{ Live() }

// follow runs l's Load to its end, publishing each change of a Live one.
func follow(ctx context.Context, l Loader, publish func([]Entry)) { l.Load(ctx, publish) }

// list runs l's Load until it has listed everything it has: a Live one
// until its first publish.
func list(ctx context.Context, l Loader, publish func([]Entry)) {
	if _, live := providerAs[Live](l); !live {
		l.Load(ctx, publish)
		return
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	listed := false
	l.Load(ctx, func(entries []Entry) {
		if listed {
			return
		}
		listed = true
		publish(entries)
		stop()
	})
}

// RunRow runs the default action of the row id names at root, asking
// only the providers of its source, not searching: the Outcome is what
// the panel does after, nil for an action that gave up once ctx ended.
// A row that cannot run is ErrSourceOff, ErrRowGone or ErrNothingToRun.
func RunRow(ctx context.Context, root *Level, id rowid.ID) (Outcome, error) {
	row, err := FindRow(ctx, root, id)
	if err != nil {
		return nil, err
	}
	actions := row.Actions()
	if len(actions) == 0 {
		return nil, fmt.Errorf("row %s: %w", id, ErrNothingToRun)
	}
	return actions[0].Run(ctx), nil
}

// entryOf is p's row id, among the entries it published or, for a
// Finder, which publishes none, those it finds; nil for none.
func entryOf(p Provider, entries []Entry, id string) *Entry {
	if f, ok := p.(Finder); ok {
		if found, ok := f.Find(id); ok {
			return &found.Entry
		}
		return nil
	}
	if i := slices.IndexFunc(entries, func(e Entry) bool { return e.ID == id }); i >= 0 {
		return &entries[i]
	}
	return nil
}

// FindRow is the row id names among the rows its source's providers at
// root list, each loaded on a goroutine of its own and stopped once the
// row is found or it has listed everything it has.
func FindRow(ctx context.Context, root *Level, id rowid.ID) (Row, error) {
	source, entry, ok := id.Split()
	if !ok {
		return Row{}, fmt.Errorf("row %s: %w", id, ErrRowGone)
	}
	sc := scopeOf(root.Scopes, source)
	if sc == nil {
		return Row{}, fmt.Errorf("row %s: %w", id, ErrSourceOff)
	}
	loading, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu    sync.Mutex
		found Row
		hit   bool
		loads sync.WaitGroup
	)
	for _, p := range sc.Providers {
		l, ok := p.(Loader)
		if !ok {
			continue
		}
		loads.Go(func() {
			list(loading, l, func(entries []Entry) {
				e := entryOf(p, entries, entry)
				if e == nil {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				if !hit {
					found, hit = Row{Entry: e, prov: p}, true
					cancel()
				}
			})
		})
	}
	loads.Wait()
	if hit {
		return found, nil
	}
	if err := ctx.Err(); err != nil {
		return Row{}, fmt.Errorf("row %s: %w", id, err)
	}
	return Row{}, fmt.Errorf("row %s: %w", id, ErrRowGone)
}
