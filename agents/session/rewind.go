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

const (
	// maxKeeping is how long the files of a project may take to be kept. The
	// tools that change anything wait for it.
	maxKeeping = 2 * time.Minute
	// keptTurns is for how many of the latest turns in a project its files
	// are kept. They are tidied once there are keptSlack more.
	keptTurns = 100
	keptSlack = 20
)

// errPersonal is a project whose files are not kept.
var errPersonal = errors.New("it holds the home folder, or what lys-agents stores")

// keeper keeps the files of a project, for one that asks at a time.
type keeper struct {
	checkpoint.Store
	workspace agentsapi.Workspace
	secret    func(content []byte) bool
	done      func()
}

// keeper waits for its turn to keep the files of a workspace. The caller calls
// done.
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
	s.mu.Lock()
	taken, ok := s.keeping[w.ID]
	if !ok {
		taken = make(chan struct{}, 1)
		s.keeping[w.ID] = taken
	}
	s.mu.Unlock()
	select {
	case taken <- struct{}{}:
	case <-ctx.Done():
		return keeper{}, context.Cause(ctx)
	}
	return keeper{
		Store: checkpoint.At(filepath.Join(s.deps.Checkpoints, string(w.ID))), workspace: w,
		secret: secret.New(s.environOf(w.ID)).Holds, done: func() { <-taken },
	}, nil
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
// prompt id, beside the turn.
func (t *turn) keep(ctx context.Context, id agentsapi.MessageID) {
	kept := make(chan struct{})
	t.kept = kept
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
	held, err := s.deps.Store.Checkpoints(ctx, w.ID)
	if err != nil {
		return err
	}
	var last checkpoint.ID
	if len(held) > 0 {
		last = held[0].Files
	}
	files, err := k.Take(ctx, w.Root, last, k.secret)
	if err != nil {
		return err
	}
	if err := s.deps.Store.AddCheckpoint(ctx, w.ID, store.Checkpoint{Prompt: id, Files: files}); err != nil {
		return err
	}
	if len(held) < keptTurns+keptSlack {
		return nil
	}
	if err := s.deps.Store.DropCheckpoints(ctx, w.ID, held[keptTurns-1].Prompt); err != nil {
		return err
	}
	return s.sweep(ctx, k)
}

// sweep deletes the files that no prompt has any more.
func (s *Service) sweep(ctx context.Context, k keeper) error {
	held, err := s.deps.Store.Checkpoints(ctx, k.workspace.ID)
	if err != nil {
		return err
	}
	ids := make([]checkpoint.ID, len(held))
	for i, c := range held {
		ids[i] = c.Files
	}
	return k.Sweep(ids)
}

// tidy sweeps the files of a workspace after prompts of it were deleted.
func (s *Service) tidy(ctx context.Context, w agentsapi.Workspace) error {
	k, err := s.keeper(ctx, w)
	if err != nil {
		return err
	}
	defer k.done()
	return s.sweep(ctx, k)
}

// tidyLater tidies beside what goes on.
func (s *Service) tidyLater(w agentsapi.Workspace) {
	if !s.starts() {
		return
	}
	go func() {
		defer s.turns.Done()
		if err := s.tidy(s.ctx, w); err != nil && !errors.Is(err, errPersonal) && s.ctx.Err() == nil {
			s.deps.Logf("agents: %v", err)
		}
	}()
}

// maxChanges is how many files a client is told of by name.
const maxChanges = 200

func changeOf(c checkpoint.Change) agentsapi.FileChange {
	kind := agentsapi.FileChanged
	switch {
	case c.New:
		kind = agentsapi.FileDeleted
	case c.Gone:
		kind = agentsapi.FileCreated
	}
	return agentsapi.FileChange{Path: c.Path, Change: kind}
}

// LookBack implements agentsapi.Rewinds.
func (s *Service) LookBack(ctx context.Context, req agentsapi.LookBack) (agentsapi.Past, error) {
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.Past{}, err
	}
	if _, err := s.deps.Store.SaidIn(ctx, l.id, req.Prompt); err != nil {
		return agentsapi.Past{}, err
	}
	files, kept, err := s.deps.Store.Checkpoint(ctx, req.Prompt)
	if err != nil || !kept {
		return agentsapi.Past{}, err
	}
	k, err := s.keeper(ctx, l.workspace)
	if err != nil {
		return agentsapi.Past{}, err
	}
	defer k.done()
	changes, err := k.Changes(ctx, l.workspace.Root, files, k.secret)
	if err != nil {
		return agentsapi.Past{}, err
	}
	past := agentsapi.Past{Kept: true, Count: len(changes)}
	for _, c := range changes[:min(len(changes), maxChanges)] {
		past.Changes = append(past.Changes, changeOf(c))
	}
	return past, nil
}

// Rewind implements agentsapi.Rewinds. It is a turn of its own, so that no
// other begins before it ended.
func (s *Service) Rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	if !req.Restore.Known() {
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeInvalid, "unknown choice of what to restore %q", req.Restore)
	}
	l, err := s.load(ctx, req.Session)
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	var out agentsapi.Rewound
	var failed error
	t, err := l.rewinds(func(ctx context.Context, t *turn) error {
		out, failed = t.rewind(context.WithoutCancel(ctx), req)
		return failed
	})
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	select {
	case <-t.ended:
	case <-ctx.Done():
		return agentsapi.Rewound{}, context.Cause(ctx)
	}
	switch {
	case failed != nil:
		return agentsapi.Rewound{}, turnError(failed)
	case t.outcome.Error != nil:
		return agentsapi.Rewound{}, t.outcome.Error
	}
	return out, nil
}

func (l *live) rewinds(do func(ctx context.Context, t *turn) error) (*turn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.turn != nil:
		return nil, agentsapi.Errorf(agentsapi.CodeBusy, "the session is at work; rewind it when the turn has ended")
	case len(l.queue) > 0:
		return nil, agentsapi.Errorf(agentsapi.CodeBusy, "prompts wait in the session; clear them before you rewind it")
	}
	err := l.begin(agentsapi.RunID(l.s.deps.NewID()), do)
	return l.turn, err
}

func (t *turn) rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	t.phase(agentsapi.PhaseRewinding, nil)
	said, err := t.s.deps.Store.SaidIn(ctx, t.id, req.Prompt)
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	out := agentsapi.Rewound{Text: said.Text()}
	for _, p := range said.Parts {
		if f, ok := p.(agentsapi.File); ok {
			out.Files = append(out.Files, f)
		}
	}
	if req.Restore != agentsapi.RestoreConversation {
		if out.Changed, err = t.restore(ctx, req.Prompt); err != nil {
			return agentsapi.Rewound{}, err
		}
	}
	if req.Restore == agentsapi.RestoreFiles {
		t.Note(fmt.Sprintf("The user put the files of the project back as they were before this prompt of theirs; %d changed. Read a file again before you rely on what you know of it.\n\n%s", out.Changed, beginning(out.Text, maxTranscribed)))
		return out, nil
	}
	if err := t.forget(ctx, req.Prompt); err != nil {
		return agentsapi.Rewound{}, err
	}
	if err := t.s.tidy(ctx, t.workspace); err != nil && !errors.Is(err, errPersonal) {
		t.s.deps.Logf("agents: session %s: %v", t.id, err)
	}
	return out, nil
}

// restore puts the files of the project back, and is how many changed.
func (t *turn) restore(ctx context.Context, id agentsapi.MessageID) (int, error) {
	files, kept, err := t.s.deps.Store.Checkpoint(ctx, id)
	if err != nil {
		return 0, err
	}
	if !kept {
		return 0, agentsapi.Errorf(agentsapi.CodeNotFound, "the files of the project were not kept before this prompt")
	}
	if other := t.s.works(t.live); other != "" {
		return 0, agentsapi.Errorf(agentsapi.CodeBusy, "the session %s is at work in the same project; restore the files when its turn has ended", other)
	}
	k, err := t.s.keeper(ctx, t.workspace)
	if err != nil {
		return 0, err
	}
	defer k.done()
	changes, err := k.Restore(ctx, t.workspace.Root, files, k.secret)
	return len(changes), err
}

// works is another session with a turn in the workspace of l, "" for none.
func (s *Service) works(l *live) agentsapi.SessionID {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, other := range s.sessions {
		if other != l && other.workspace.ID == l.workspace.ID && other.busy() {
			return id
		}
	}
	return ""
}

func (l *live) busy() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.turn != nil
}

// forget deletes the messages from the prompt id on, and what the model saw
// of files.
func (l *live) forget(ctx context.Context, id agentsapi.MessageID) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	next.Todos, next.Context, next.Updated = nil, 0, l.s.now()
	if err := l.s.deps.Store.DropMessages(ctx, next, id); err != nil {
		return err
	}
	l.emit(agentsapi.MessagesDropped{From: id})
	l.emit(agentsapi.SessionChanged{Session: next})
	return nil
}
