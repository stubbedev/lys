package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/internal/secret"
	"github.com/stubbedev/lys/agents/store"
)

// maxKeeping is how long the files of a project may take to be kept. The tools
// that change anything wait for it.
const maxKeeping = 2 * time.Minute

// errPersonal is a project whose files are not kept.
var errPersonal = errors.New("it holds the home folder, or what lys-agents stores")

// keeper keeps the files of a project, for one that asks at a time.
type keeper struct {
	checkpoint.Store
	s         *Service
	workspace agentsapi.WorkspaceID
	done      func()
}

// keeper waits for its turn to keep the files of a workspace, which it refuses
// for one that holds what is private. The caller calls done.
func (s *Service) keeper(ctx context.Context, w agentsapi.Workspace) (keeper, error) {
	for _, private := range []string{s.deps.Home, s.deps.Checkpoints} {
		within, err := below(private, w.Root)
		if err != nil {
			return keeper{}, err
		}
		if within {
			return keeper{}, fmt.Errorf("the files of %s are not kept: %w", w.Root, errPersonal)
		}
	}
	return s.hold(ctx, w.ID)
}

// hold waits until nobody else reads or changes what is kept of a workspace.
// The caller calls done.
func (s *Service) hold(ctx context.Context, id agentsapi.WorkspaceID) (keeper, error) {
	s.mu.Lock()
	taken, ok := s.keeping[id]
	if !ok {
		taken = make(chan struct{}, 1)
		s.keeping[id] = taken
	}
	s.mu.Unlock()
	select {
	case taken <- struct{}{}:
	case <-ctx.Done():
		return keeper{}, context.Cause(ctx)
	}
	return keeper{Store: s.keptOf(id), s: s, workspace: id, done: func() { <-taken }}, nil
}

// keptOf is where the files of a workspace are kept.
func (s *Service) keptOf(id agentsapi.WorkspaceID) checkpoint.Store {
	return checkpoint.At(filepath.Join(s.deps.Checkpoints, string(id)))
}

func (k keeper) secret() func(content []byte) bool {
	return secret.New(k.s.environOf(k.workspace)).Holds
}

// take keeps the files at root as they are.
func (k keeper) take(ctx context.Context, root string) (checkpoint.ID, error) {
	held, err := k.s.deps.Store.Checkpoints(ctx, k.workspace)
	if err != nil {
		return "", err
	}
	var last checkpoint.ID
	if len(held) > 0 {
		last = held[0].Files
	}
	taken, err := k.Take(ctx, root, last, k.secret())
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if err != nil {
		delete(k.s.kept.bytes, k.workspace)
		return "", err
	}
	if bytes, known := k.s.kept.bytes[k.workspace]; known {
		k.s.kept.bytes[k.workspace] = bytes + taken.Stored
	}
	return taken.ID, nil
}

// below reports a path that is dir or in it, by whatever names.
func below(path, dir string) (bool, error) {
	at, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	for {
		info, err := os.Stat(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
		if err == nil && os.SameFile(info, at) {
			return true, nil
		}
		up := filepath.Dir(path)
		if up == path {
			return false, nil
		}
		path = up
	}
}

// keep keeps the files of the project as they are before the turn of the
// prompt id, beside the turn. An agent works within a turn of the user's,
// before which they are kept.
func (t *turn) keep(ctx context.Context, id agentsapi.MessageID) {
	kept := make(chan struct{})
	t.kept = kept
	if t.parent != nil {
		close(kept)
		return
	}
	go func() {
		defer close(kept)
		err := t.contained(func() error {
			ctx, cancel := context.WithTimeout(ctx, maxKeeping)
			defer cancel()
			return t.s.keepFiles(ctx, t.workspace, id)
		})
		if err != nil && !errors.Is(err, errPersonal) && ctx.Err() == nil {
			t.s.deps.Logf("agents: session %s: %v", t.id, err)
		}
	}()
}

func (s *Service) keepFiles(ctx context.Context, w agentsapi.Workspace, id agentsapi.MessageID) error {
	k, err := s.keeper(ctx, w)
	if err != nil {
		return err
	}
	defer k.done()
	files, err := k.take(ctx, w.Root)
	if err != nil {
		return err
	}
	if err := s.deps.Store.AddCheckpoint(ctx, store.Checkpoint{Workspace: w.ID, Prompt: id, Files: files}); err != nil {
		return err
	}
	s.checkpointed(w.ID)
	return nil
}
