package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/store"
)

const (
	// keptEach is how many of the latest checkpoints of a project are kept,
	// one for each turn and each rewind. They are tidied once there are
	// keptSlack more.
	keptEach  = 100
	keptSlack = 20
	// keptGone is for how long they are kept once the project is gone, and
	// tidiesEach after how long that is looked at again.
	keptGone   = 30 * 24 * time.Hour
	tidiesEach = 24 * time.Hour
)

// MostKept is how many bytes the files that are kept of all projects may take
// together.
const MostKept = 5 << 30

// kept is what is known of the files that are kept, under the service's mu.
type kept struct {
	// bytes are what they take of each workspace. One that is missing was not
	// measured, or holds files that nothing names any more.
	bytes map[agentsapi.WorkspaceID]int64
	// added are the checkpoints of each since they were tidied.
	added  map[agentsapi.WorkspaceID]int
	tidied time.Time
}

func (k kept) total() (sum int64) {
	for _, bytes := range k.bytes {
		sum += bytes
	}
	return sum
}

// checkpointed counts a checkpoint of a workspace, and has them tidied when it
// is time.
func (s *Service) checkpointed(id agentsapi.WorkspaceID) {
	s.mu.Lock()
	s.kept.added[id]++
	_, measured := s.kept.bytes[id]
	due := !measured || s.kept.added[id] >= keptSlack || s.now().Sub(s.kept.tidied) >= tidiesEach || s.kept.total() > s.deps.MostKept
	s.mu.Unlock()
	if due {
		s.tidyLater()
	}
}

// tidyLater tidies beside what goes on, and measures loose anew.
func (s *Service) tidyLater(loose ...agentsapi.WorkspaceID) {
	if !s.starts() {
		return
	}
	go func() {
		defer s.turns.Done()
		if err := s.tidy(s.ctx, loose...); err != nil && s.ctx.Err() == nil {
			s.deps.Logf("agents: %v", err)
		}
	}()
}

// tidy holds what is kept to its bounds: how many of a project, for how long
// without it, and how much of all. The workspaces in loose may hold files that
// nothing names. They are marked only here, as a tidy that was going on would
// mark them as measured again.
func (s *Service) tidy(ctx context.Context, loose ...agentsapi.WorkspaceID) error {
	s.tidying.Lock()
	defer s.tidying.Unlock()
	expired, err := s.expire(ctx)
	if err != nil {
		return err
	}
	loose = append(loose, expired...)
	s.mu.Lock()
	s.kept.tidied = s.now()
	clear(s.kept.added)
	for _, id := range loose {
		delete(s.kept.bytes, id)
	}
	s.mu.Unlock()
	places, err := s.deps.Store.Places(ctx)
	if err != nil {
		return err
	}
	all, err := s.deps.Store.CheckpointsEverywhere(ctx)
	if err != nil {
		return err
	}
	held := map[agentsapi.WorkspaceID][]store.Checkpoint{}
	for _, c := range all {
		held[c.Workspace] = append(held[c.Workspace], c)
	}
	var errs []error
	for _, p := range places {
		old, err := s.outlived(ctx, p, held[p.Workspace])
		if err == nil {
			err = s.drop(ctx, p.Workspace, old)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("tidy the files that are kept of %s: %w", p.Root, err))
			continue
		}
		held[p.Workspace] = slices.DeleteFunc(held[p.Workspace], func(c store.Checkpoint) bool { return slices.Contains(old, c) })
	}
	return errors.Join(append(errs, s.shrink(ctx, held))...)
}

// outlived are those of the checkpoints of a workspace, the oldest first, that
// are past their number or their time.
func (s *Service) outlived(ctx context.Context, p store.Place, held []store.Checkpoint) ([]store.Checkpoint, error) {
	if len(held) == 0 {
		return nil, nil
	}
	_, err := os.Stat(p.Root)
	gone := errors.Is(err, fs.ErrNotExist)
	if err != nil && !gone {
		return nil, err
	}
	switch {
	case gone && p.Gone.IsZero():
		err = s.deps.Store.SetGone(ctx, p.Workspace, s.now())
	case gone && s.now().Sub(p.Gone) >= keptGone:
		return slices.Clone(held), nil
	case !gone && !p.Gone.IsZero():
		err = s.deps.Store.SetGone(ctx, p.Workspace, time.Time{})
	default:
		err = nil
	}
	spare, _ := spared(held)
	return spare[:min(len(spare), max(0, len(held)-keptEach))], err
}

// spared parts checkpoints of a workspace, the oldest first, into those that
// may go to make room and the one that undoes the latest rewind, if there is
// one.
func spared(held []store.Checkpoint) (spare, undo []store.Checkpoint) {
	latest := -1
	for i, c := range held {
		if c.Rewind != 0 {
			latest = i
		}
	}
	if latest < 0 {
		return held, nil
	}
	return slices.Concat(held[:latest], held[latest+1:]), held[latest : latest+1]
}

// drop deletes checkpoints of a workspace, and the files that no other names.
func (s *Service) drop(ctx context.Context, id agentsapi.WorkspaceID, old []store.Checkpoint) error {
	s.mu.Lock()
	_, tight := s.kept.bytes[id]
	s.mu.Unlock()
	if len(old) == 0 && tight {
		return nil
	}
	k, err := s.hold(ctx, id)
	if err != nil {
		return err
	}
	defer k.done()
	if len(old) > 0 {
		ids := make([]store.CheckpointID, len(old))
		for i, c := range old {
			ids[i] = c.ID
		}
		if err := s.deps.Store.DropCheckpoints(ctx, ids); err != nil {
			return err
		}
	}
	held, err := s.deps.Store.Checkpoints(ctx, id)
	if err != nil {
		return err
	}
	bytes, err := k.Sweep(filesOfAll(held))
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		delete(s.kept.bytes, id)
		return err
	}
	s.kept.bytes[id] = bytes
	return nil
}

func filesOfAll(of []store.Checkpoint) []checkpoint.ID {
	out := make([]checkpoint.ID, len(of))
	for i, c := range of {
		out[i] = c.Files
	}
	return out
}

// shrink drops the oldest checkpoints of all projects until what stays is
// within MostKept.
func (s *Service) shrink(ctx context.Context, held map[agentsapi.WorkspaceID][]store.Checkpoint) error {
	s.mu.Lock()
	over := s.kept.total() - s.deps.MostKept
	s.mu.Unlock()
	if over <= 0 {
		return nil
	}
	type candidate struct {
		store.Checkpoint
		frees int64
	}
	var errs []error
	var candidates []candidate
	for _, id := range slices.Sorted(maps.Keys(held)) {
		spare, undo := spared(held[id])
		frees, err := s.keptOf(id).Frees(filesOfAll(slices.Concat(spare, undo)))
		if err != nil {
			errs = append(errs, fmt.Errorf("measure the files that are kept: %w", err))
			continue
		}
		for i, c := range spare {
			candidates = append(candidates, candidate{c, frees[i]})
		}
	}
	slices.SortFunc(candidates, func(a, b candidate) int { return cmp.Compare(a.ID, b.ID) })
	old := map[agentsapi.WorkspaceID][]store.Checkpoint{}
	for _, c := range candidates {
		if over <= 0 {
			break
		}
		old[c.Workspace] = append(old[c.Workspace], c.Checkpoint)
		over -= c.frees
	}
	for _, id := range slices.Sorted(maps.Keys(old)) {
		if err := s.drop(ctx, id, old[id]); err != nil {
			errs = append(errs, fmt.Errorf("make room for the files that are kept: %w", err))
		}
	}
	return errors.Join(errs...)
}
