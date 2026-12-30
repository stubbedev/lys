package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/worktree"
)

// Branches implements agentsapi.Copies.
func (s *Service) Branches(ctx context.Context, id agentsapi.WorkspaceID) (agentsapi.Branches, error) {
	w, err := s.deps.Store.Workspace(ctx, id)
	if err != nil {
		return agentsapi.Branches{}, err
	}
	return worktree.New(s.environOf(id), s.deps.Scratch).Branches(ctx, w.Root)
}

// placed refuses to have a session work somewhere else. The caller holds l.mu.
func (l *live) placed() error {
	if err := l.ledByUser(); err != nil {
		return err
	}
	if !l.blank() {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "where the session %s works is settled, as something was said in it", l.id)
	}
	return nil
}

// blank reports a session in which nothing was said yet. The caller holds l.mu.
func (l *live) blank() bool {
	return l.turn == nil && len(l.queue) == 0 && len(l.view.Messages) == 0 && l.view.Session.Worktree == nil
}

// settle makes the copy that the session is to work in, when it has none yet.
// The tools it may have by now are of the project itself.
func (l *live) settle(ctx context.Context) error {
	l.settling.Lock()
	defer l.settling.Unlock()
	s := l.session()
	if !s.Place.Copy || s.Worktree != nil {
		return nil
	}
	if !l.trusted.Load() {
		if err := l.git().Harmless(ctx, l.workspace.Root); err != nil {
			return err
		}
	}
	made, err := l.git().Copy(ctx, l.workspace.Root, s.Place.From)
	if err != nil {
		return err
	}
	if err := l.moves(ctx, &made); err != nil {
		_, removing := l.git().Finish(context.WithoutCancel(ctx), made)
		return errors.Join(err, removing)
	}
	return nil
}

// moves has the session work in w, nil for the workspace itself, with tools and
// instructions made for that.
func (l *live) moves(ctx context.Context, w *agentsapi.Worktree) error {
	l.equipping.Lock()
	defer l.equipping.Unlock()
	if err := l.change(ctx, func(s *agentsapi.Session) {
		s.Worktree = w
		if w == nil {
			s.Place = agentsapi.Place{}
		}
	}); err != nil {
		return err
	}
	if err := l.setSetup(ctx, nil); err != nil {
		return err
	}
	l.mu.Lock()
	tools := l.tools
	l.tools = nil
	clear(l.consented)
	l.mu.Unlock()
	if tools == nil {
		return nil
	}
	if err := tools.Close(); err != nil {
		l.s.deps.Logf("agents: session %s: %v", l.id, err)
	}
	return nil
}

// copied is the copy that a session of the user works in.
func (l *live) copied() (agentsapi.Worktree, error) {
	if err := l.ledByUser(); err != nil {
		return agentsapi.Worktree{}, err
	}
	own := l.ownWorktree()
	if own == nil {
		return agentsapi.Worktree{}, agentsapi.Errorf(agentsapi.CodeInvalid, "the session %s works in no copy", l.id)
	}
	return *own, nil
}

// LookAtCopy implements agentsapi.Copies.
func (s *Service) LookAtCopy(ctx context.Context, id agentsapi.SessionID) (agentsapi.Copy, error) {
	l, err := s.load(ctx, id)
	if err != nil {
		return agentsapi.Copy{}, err
	}
	own, err := l.copied()
	if err != nil {
		return agentsapi.Copy{}, err
	}
	return l.git().Look(ctx, l.workspace.Root, own)
}

// atRest runs do while no turn of the session can begin.
func atRest[T any](ctx context.Context, s *Service, id agentsapi.SessionID, do func(ctx context.Context, l *live, own agentsapi.Worktree) (T, error)) (out T, err error) {
	return alone(ctx, s, id, func(ctx context.Context, t *turn) (T, error) {
		own, err := t.copied()
		if err != nil {
			var none T
			return none, err
		}
		return do(ctx, t.live, own)
	})
}

// BringOver implements agentsapi.Copies.
func (s *Service) BringOver(ctx context.Context, id agentsapi.SessionID) (agentsapi.BroughtOver, error) {
	return atRest(ctx, s, id, func(ctx context.Context, l *live, own agentsapi.Worktree) (agentsapi.BroughtOver, error) {
		over, brought, err := l.git().Bring(ctx, l.workspace.Root, own)
		if err != nil || len(over.Clashes) > 0 {
			return over, err
		}
		over.Undo.Session = id
		return over, l.remembersBrought(ctx, own, brought)
	})
}

// TakeBack implements agentsapi.Copies. The copy may be gone by now.
func (s *Service) TakeBack(ctx context.Context, req agentsapi.TakeBack) (agentsapi.None, error) {
	return alone(ctx, s, req.Session, func(ctx context.Context, t *turn) (agentsapi.None, error) {
		if err := t.git().TakeBack(ctx, t.workspace.Root, req); err != nil {
			return agentsapi.None{}, err
		}
		if own := t.ownWorktree(); own != nil {
			return agentsapi.None{}, t.remembersBrought(ctx, *own, req.Brought)
		}
		return agentsapi.None{}, nil
	})
}

func (l *live) remembersBrought(ctx context.Context, own agentsapi.Worktree, tree string) error {
	own.Brought = tree
	return l.change(ctx, func(s *agentsapi.Session) { s.Worktree = &own })
}

// DropCopy implements agentsapi.Copies.
func (s *Service) DropCopy(ctx context.Context, req agentsapi.DropCopy) (agentsapi.Session, error) {
	return atRest(ctx, s, req.Session, func(ctx context.Context, l *live, own agentsapi.Worktree) (agentsapi.Session, error) {
		err := l.git().Drop(ctx, l.workspace.Root, own, req.Digest)
		if errors.Is(err, worktree.ErrChanged) {
			err = agentsapi.Errorf(agentsapi.CodeInvalid, "%v", err)
		}
		if err != nil {
			return agentsapi.Session{}, err
		}
		if err := l.moves(ctx, nil); err != nil {
			return agentsapi.Session{}, err
		}
		l.Note(fmt.Sprintf("The user deleted the copy of the project in %s. From now on you work in the project itself, in %s. Read a file again before you rely on what you know of it.", own.Path, l.workspace.Root))
		return l.session(), nil
	})
}

// leaveCopy deletes the copy of a session that is gone for good when nothing is
// only there. Any other stays where it is.
func (s *Service) leaveCopy(ctx context.Context, gone store.Purged) {
	w := gone.Copy
	if w == nil {
		return
	}
	in, err := s.deps.Store.Workspace(ctx, gone.Workspace)
	if err == nil {
		git := worktree.New(s.environOf(gone.Workspace), s.scratchOf(gone.Session))
		var held agentsapi.Copy
		if held, err = git.Look(ctx, in.Root, *w); err == nil && !held.Holds() {
			err = git.Drop(ctx, in.Root, *w, held.Digest)
		}
	}
	if err != nil {
		s.deps.Logf("agents: the copy %s stays: %v", w.Path, err)
	}
}
