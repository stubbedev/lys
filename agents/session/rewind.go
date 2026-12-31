package session

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/checkpoint"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/store"
)

// maxChanges is how many files a client is told of by name.
const maxChanges = 200

func changeOf(c checkpoint.Change, by agentsapi.Writer) agentsapi.FileChange {
	kind := agentsapi.FileChanged
	switch {
	case c.New:
		kind = agentsapi.FileDeleted
	case c.Gone:
		kind = agentsapi.FileCreated
	}
	return agentsapi.FileChange{Path: c.Path, Change: kind, By: by}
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
	if _, kept, err := s.deps.Store.Checkpoint(ctx, req.Prompt); err != nil || !kept {
		return agentsapi.Past{}, err
	}
	k, err := s.keeper(ctx, l.place())
	if err != nil {
		return agentsapi.Past{}, err
	}
	defer k.done()
	files, kept, err := s.deps.Store.Checkpoint(ctx, req.Prompt)
	if err != nil || !kept {
		return agentsapi.Past{}, err
	}
	changes, err := k.Changes(ctx, l.root(), files, k.secret())
	if err != nil {
		return agentsapi.Past{}, err
	}
	return l.past(ctx, changes)
}

// past tells of changes, with who made them.
func (l *live) past(ctx context.Context, changes []checkpoint.Change) (agentsapi.Past, error) {
	contents := make([]store.Content, len(changes))
	for i, c := range changes {
		contents[i] = store.Content{Path: filepath.Join(l.root(), c.Path), Digest: c.Holds}
	}
	own, err := l.s.deps.Store.Written(ctx, l.id, contents)
	if err != nil {
		return agentsapi.Past{}, err
	}
	past := agentsapi.Past{Kept: true, Count: len(changes)}
	var others, ours []agentsapi.FileChange
	for i, c := range changes {
		if own[i] {
			ours = append(ours, changeOf(c, agentsapi.WriterSession))
		} else {
			others = append(others, changeOf(c, agentsapi.WriterOther))
		}
	}
	past.Others = len(others)
	past.Changes = append(others, ours...)
	past.Changes = past.Changes[:min(len(changes), maxChanges)]
	return past, nil
}

// Rewind implements agentsapi.Rewinds.
func (s *Service) Rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	if !req.Restore.Known() {
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeInvalid, "unknown choice of what to restore %q", req.Restore)
	}
	return s.rewinds(ctx, req.Session, func(ctx context.Context, t *turn) (agentsapi.Rewound, error) { return t.rewind(ctx, req) })
}

// UndoRewind implements agentsapi.Rewinds.
func (s *Service) UndoRewind(ctx context.Context, req agentsapi.UndoRewind) (agentsapi.Rewound, error) {
	return s.rewinds(ctx, req.Session, func(ctx context.Context, t *turn) (agentsapi.Rewound, error) { return t.undo(ctx, req.Rewind) })
}

// rewinds runs do as a turn that rewinds.
func (s *Service) rewinds(ctx context.Context, id agentsapi.SessionID, do func(ctx context.Context, t *turn) (agentsapi.Rewound, error)) (agentsapi.Rewound, error) {
	return alone(ctx, s, id, func(ctx context.Context, t *turn) (agentsapi.Rewound, error) {
		t.phase(agentsapi.PhaseRewinding, nil)
		return do(ctx, t)
	})
}

// alone runs do as a turn of the session of its own, so that no other begins
// before it ended. It goes on when ctx ends.
func alone[T any](ctx context.Context, s *Service, id agentsapi.SessionID, do func(ctx context.Context, t *turn) (T, error)) (T, error) {
	var none, out T
	l, err := s.load(ctx, id)
	if err != nil {
		return none, err
	}
	var failed error
	t, err := l.beginAlone(func(ctx context.Context, t *turn) error {
		out, failed = do(context.WithoutCancel(ctx), t)
		return nil
	})
	if err != nil {
		return none, err
	}
	select {
	case <-t.ended:
	case <-ctx.Done():
		return none, context.Cause(ctx)
	}
	switch {
	case failed != nil:
		return none, model.Coded(failed)
	case t.outcome.Error != nil:
		return none, t.outcome.Error
	}
	return out, nil
}

func (l *live) beginAlone(do func(ctx context.Context, t *turn) error) (*turn, error) {
	if err := l.ledByUser(); err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case len(l.working()) > 0:
		return nil, agentsapi.Errorf(agentsapi.CodeBusy, "agents of the session are at work; wait until they have ended")
	case l.turn != nil:
		return nil, agentsapi.Errorf(agentsapi.CodeBusy, "the session is at work; wait until the turn has ended")
	case len(l.queue) > 0:
		return nil, agentsapi.Errorf(agentsapi.CodeBusy, "prompts wait in the session; clear them first")
	}
	err := l.begin(agentsapi.RunID(l.s.deps.NewID()), do)
	return l.turn, err
}

func (t *turn) rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	said, err := t.s.deps.Store.SaidIn(ctx, t.id, req.Prompt)
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	var out agentsapi.Rewound
	if req.Restore.Files() {
		out, err = t.restore(ctx, req.Restore, func() (checkpoint.ID, error) {
			files, kept, err := t.s.deps.Store.Checkpoint(ctx, req.Prompt)
			if err == nil && !kept {
				err = agentsapi.Errorf(agentsapi.CodeNotFound, "the files of the project were not kept before this prompt")
			}
			return files, err
		})
	} else {
		out.Undo, err = t.remember(ctx, store.Rewind{Restored: req.Restore})
	}
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	out.Text = said.Text()
	words := out.Text
	for _, p := range said.Parts {
		switch p := p.(type) {
		case agentsapi.File:
			out.Files = append(out.Files, p)
		case agentsapi.Said:
			words = p.Text
		}
	}
	if req.Restore.Conversation() {
		return out, t.forget(ctx, req.Prompt)
	}
	t.Note(fmt.Sprintf("The user put the files of the project back as they were before this was said; %d changed. Read a file again before you rely on what you know of it.\n\n%s", out.Changed, beginning(words, maxTranscribed)))
	return out, nil
}

// undo puts back what the rewind id changed.
func (t *turn) undo(ctx context.Context, id agentsapi.RewindID) (agentsapi.Rewound, error) {
	before, err := t.s.deps.Store.Rewind(ctx, t.id, id)
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	var dropped []store.Message
	if before.Restored.Conversation() {
		if dropped, err = t.s.deps.Store.Dropped(ctx, t.id, id); err != nil {
			return agentsapi.Rewound{}, err
		}
	}
	var out agentsapi.Rewound
	switch {
	case before.Restored.Files():
		out, err = t.restore(ctx, agentsapi.RestoreFiles, func() (checkpoint.ID, error) {
			held, err := t.s.deps.Store.Rewind(ctx, t.id, id)
			if err == nil && held.Files == "" {
				err = agentsapi.Errorf(agentsapi.CodeNotFound, "the files as they were before this rewind are no longer kept")
			}
			return held.Files, err
		})
		if err != nil {
			return agentsapi.Rewound{}, err
		}
	case len(dropped) == 0:
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeNotFound, "the session went on after this rewind, and the messages it dropped are gone")
	}
	if len(dropped) == 0 {
		t.Note(fmt.Sprintf("The user undid that files of the project were put back; %d changed. Read a file again before you rely on what you know of it.", out.Changed))
		return out, nil
	}
	out.Returned = len(dropped)
	return out, t.bringBack(ctx, id, cmp.Or(out.Undo, before.Undo), before, dropped)
}

// restore puts the files of the project back as find says, once they are kept
// as they are for the rewind to be undone.
func (t *turn) restore(ctx context.Context, restored agentsapi.Restores, find func() (checkpoint.ID, error)) (agentsapi.Rewound, error) {
	if other := t.s.works(t.live); other != "" {
		return agentsapi.Rewound{}, agentsapi.Errorf(agentsapi.CodeBusy, "the session %s is at work in the same project; restore the files when its turn has ended", other)
	}
	if _, err := find(); err != nil {
		return agentsapi.Rewound{}, err
	}
	k, err := t.s.keeper(ctx, t.place())
	if err != nil {
		return agentsapi.Rewound{}, fmt.Errorf("no file was put back: %w", err)
	}
	defer k.done()
	// They may have gone while this waited.
	files, err := find()
	if err != nil {
		return agentsapi.Rewound{}, err
	}
	var undo agentsapi.RewindID
	now, err := k.take(ctx, t.root())
	if err == nil {
		undo, err = t.remember(ctx, store.Rewind{Restored: restored, Files: now})
	}
	if err == nil {
		err = k.Sync()
	}
	if err != nil {
		return agentsapi.Rewound{}, fmt.Errorf("no file was put back, as what is there now could not be kept first: %w", err)
	}
	t.s.checkpointed(t.workspace.ID)
	did, err := k.Restore(ctx, t.root(), files, now)
	if err != nil {
		if len(did.Changed) > 0 {
			t.Note(fmt.Sprintf("The user began to put files of the project back to an earlier state, which failed after %d of them. Read a file again before you rely on what you know of it.", len(did.Changed)))
		}
		return agentsapi.Rewound{}, fmt.Errorf("%w; undoing the rewind %d takes back what was done", err, undo)
	}
	return agentsapi.Rewound{Changed: len(did.Changed), Left: did.Left, Undo: undo}, nil
}

// remember stores how the session is, for a rewind to be undone.
func (l *live) remember(ctx context.Context, r store.Rewind) (agentsapi.RewindID, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	r.Undo, r.Todos, r.Context, next.Updated = next.Undo, next.Todos, next.Context, l.s.now()
	next, err := l.s.deps.Store.AddRewind(ctx, next, r)
	if err != nil {
		return 0, err
	}
	l.emit(agentsapi.SessionChanged{Session: next})
	return next.Undo, nil
}

// works is another session with a turn where l works, "" for none.
func (s *Service) works(l *live) agentsapi.SessionID {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, other := range s.sessions {
		if other != l && other.root() == l.root() && other.busy() {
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

// forget drops the messages from the prompt id on for the rewind that was
// remembered last, and what the model saw of files.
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

// bringBack returns the messages that were dropped since the rewind id to the
// session, which then is as before. From now on undo undoes the latest one.
func (l *live) bringBack(ctx context.Context, id, undo agentsapi.RewindID, before store.Rewind, dropped []store.Message) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := l.view.Session
	next.Todos, next.Context, next.Undo, next.Updated = before.Todos, before.Context, undo, l.s.now()
	if err := l.s.deps.Store.ReturnMessages(ctx, next, id); err != nil {
		return err
	}
	for _, m := range dropped {
		l.emit(agentsapi.MessageAdded{Message: m.Message})
	}
	l.emit(agentsapi.SessionChanged{Session: next})
	return nil
}

// goOn deletes what rewinds dropped, as the session goes on without it. Those
// that dropped nothing else can no longer be undone. The caller holds l.mu.
func (l *live) goOn(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	gone, err := l.s.deps.Store.ForgetDropped(ctx, l.id)
	if err != nil || !gone {
		return err
	}
	l.s.tidyLater(l.workspace.ID)
	next := l.view.Session
	for next.Undo != 0 {
		latest, err := l.s.deps.Store.Rewind(ctx, l.id, next.Undo)
		if err != nil {
			return err
		}
		if latest.Restored.Files() {
			break
		}
		next.Undo = latest.Undo
	}
	return l.setSession(ctx, next)
}

// goOn is that of the session.
func (t *turn) goOn(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.live.goOn(ctx)
}
