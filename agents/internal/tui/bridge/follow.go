package bridge

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/tui/agent/notify"
	"github.com/stubbedev/lys/agents/internal/tui/agent/tools"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/pubsub"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

const (
	// firstRetry and lastRetry are how long it waits before it asks a service
	// again that did not answer, at first and at most.
	firstRetry, lastRetry = time.Second, 15 * time.Second
	// stuckAfter is how many tries in a row fail before it is told as an error.
	stuckAfter = 4
)

// Subscribe tells the client of all that happens until the workspace is shut
// down.
func (w *Workspace) Subscribe(program *tea.Program) { w.Follow(program.Send) }

// Follow has send told all that happens until the workspace is shut down.
func (w *Workspace) Follow(send func(tea.Msg)) {
	w.mu.Lock()
	w.send = send
	viewed := w.viewed
	w.mu.Unlock()
	if viewed != "" {
		w.followSession(viewed)
	}
	w.persist(w.ctx, func(alive func()) error {
		return agentsapi.Watch(w.ctx, w.service, agentsapi.Cursor{}, func(now agentsapi.Activity) error {
			alive()
			w.mu.Lock()
			w.activity = now
			w.mu.Unlock()
			return w.reread(w.ctx)
		}, func(e agentsapi.Event) error {
			alive()
			w.happened(e)
			return nil
		})
	})
}

// persist runs work until ctx ends, and again a while after the service was
// lost, which it tells the client.
func (w *Workspace) persist(ctx context.Context, work func(alive func()) error) {
	wait, failures := firstRetry, 0
	for {
		err := work(func() {
			if failures > 0 {
				w.tell(workspace.ConnectionEvent{State: workspace.ConnectionRecovered})
			}
			wait, failures = firstRetry, 0
		})
		if ctx.Err() != nil {
			return
		}
		failures++
		w.tell(workspace.ConnectionEvent{State: workspace.ConnectionDegraded, Err: err, Stuck: failures >= stuckAfter})
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
			wait = min(2*wait, lastRetry)
		}
	}
}

func (w *Workspace) tell(msg tea.Msg) {
	w.mu.Lock()
	send := w.send
	w.mu.Unlock()
	if send != nil {
		send(msg)
	}
}

func event[T any](kind pubsub.EventType, payload T) pubsub.Event[T] {
	return pubsub.Event[T]{Type: kind, Payload: payload}
}

// happened tells of an event in any session.
func (w *Workspace) happened(e agentsapi.Event) {
	if _, ok := e.What.(agentsapi.ProvidersChanged); ok {
		if err := w.rereadModels(w.ctx); err != nil {
			w.failed("The models were not read", err)
		}
		return
	}
	w.mu.Lock()
	w.activity.Apply(e)
	before, known := w.sessions[e.Session]
	mine := known && before.Workspace == w.in.ID
	kind := pubsub.UpdatedEvent
	var now agentsapi.Session
	switch what := e.What.(type) {
	case agentsapi.SessionChanged:
		now, mine = what.Session, what.Session.Workspace == w.in.ID
		if !known {
			kind = pubsub.CreatedEvent
		}
		w.sessions[e.Session] = now
	case agentsapi.SessionDeleted:
		now, kind = before, pubsub.DeletedEvent
		delete(w.sessions, e.Session)
	default:
		now = before
	}
	w.mu.Unlock()
	if !mine {
		return
	}
	switch what := e.What.(type) {
	case agentsapi.SessionChanged, agentsapi.SessionDeleted:
		if now.Parent != "" {
			w.tellAgents(now, kind == pubsub.DeletedEvent)
		}
		w.tell(event(kind, toldSession(now)))
	case agentsapi.TurnChanged:
		if now.Parent != "" {
			w.tellAgents(now, false)
		}
		if what.Turn.Retry != nil {
			w.tell(event(pubsub.UpdatedEvent, notify.Notification{SessionID: string(now.ID), SessionTitle: now.Title, Type: notify.TypeAgentRetrying, Message: what.Turn.Retry.Reason}))
		}
	case agentsapi.TurnEnded:
		if now.Parent != "" {
			w.tellAgents(now, true)
		}
		w.tell(event(pubsub.UpdatedEvent, ended(now, what.Outcome)))
	case agentsapi.ApprovalAsked:
		w.ask(e.Session, approvalForm(what.Approval), answerApproval(what.Approval))
	case agentsapi.FormAsked:
		w.ask(e.Session, formOf(what.Form), answerForm(what.Form))
	case agentsapi.SecretAsked:
		w.ask(e.Session, secretForm(what.Secret), answerSecret(what.Secret))
	case agentsapi.AskClosed:
		w.closed(what.Ask)
	}
}

func ended(s agentsapi.Session, o agentsapi.Outcome) notify.Notification {
	out := notify.Notification{SessionID: string(s.ID), SessionTitle: s.Title, Type: notify.TypeAgentFinished, RunID: string(o.Run)}
	if o.Error != nil {
		out.Type, out.Message = notify.TypeAgentError, o.Error.Error()
	}
	return out
}

// followed is a session whose conversation the client is told of.
type followed struct {
	view agentsapi.View
	stop context.CancelFunc
}

// followSession tells of each change to the conversation of a session, until it
// is left.
func (w *Workspace) followSession(id agentsapi.SessionID) {
	w.mu.Lock()
	if _, already := w.follows[id]; already || w.send == nil {
		w.mu.Unlock()
		return
	}
	ctx, stop := context.WithCancel(w.ctx)
	f := &followed{stop: stop}
	w.follows[id] = f
	w.mu.Unlock()
	go w.persist(ctx, func(alive func()) error {
		var view agentsapi.View
		return agentsapi.Keep(ctx, w.service, id, &view, func(what agentsapi.What) error {
			alive()
			now := view.Clone()
			w.mu.Lock()
			before := f.view
			f.view = now
			w.mu.Unlock()
			if what == nil {
				w.renew(ctx, id, before, now)
			} else {
				w.changed(ctx, id, before, now, what)
			}
			return nil
		})
	})
}

// leaveAllBut follows no session but keep and those it started.
func (w *Workspace) leaveAllBut(keep agentsapi.SessionID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for id, f := range w.follows {
		if id != keep && (keep == "" || w.sessions[id].Parent != keep) {
			f.stop()
			delete(w.follows, id)
		}
	}
}

// renew has the client show now, which may have changed in any way since
// before.
func (w *Workspace) renew(ctx context.Context, id agentsapi.SessionID, before, now agentsapi.View) {
	had := map[agentsapi.MessageID]bool{}
	for _, m := range before.Messages {
		had[m.ID] = true
	}
	calls := callsIn(now.Messages)
	for _, m := range now.Messages {
		kind := pubsub.UpdatedEvent
		if !had[m.ID] {
			kind = pubsub.CreatedEvent
		}
		delete(had, m.ID)
		w.tell(event(kind, w.show(ctx, id, m, calls)))
	}
	for _, m := range before.Messages {
		if had[m.ID] && (len(now.Messages) == 0 || m.ID > now.Messages[0].ID) {
			w.tell(event(pubsub.DeletedEvent, told(id, m, nil)))
		}
	}
	for _, a := range now.Approvals {
		w.ask(id, approvalForm(a), answerApproval(a))
	}
	for _, form := range now.Forms {
		w.ask(id, formOf(form), answerForm(form))
	}
	for _, s := range now.Secrets {
		w.ask(id, secretForm(s), answerSecret(s))
	}
}

// changed tells of the message that an event changed.
func (w *Workspace) changed(ctx context.Context, id agentsapi.SessionID, before, now agentsapi.View, what agentsapi.What) {
	in, kind := agentsapi.MessageID(0), pubsub.UpdatedEvent
	switch what := what.(type) {
	case agentsapi.MessageAdded:
		in, kind = what.Message.ID, pubsub.CreatedEvent
	case agentsapi.PartSet:
		in = what.Message
	case agentsapi.PartGrown:
		in = what.Message
	case agentsapi.MessageCleared:
		in = what.Message
	case agentsapi.MessageFinished:
		in = what.Message
	case agentsapi.MessagesDropped:
		for _, m := range before.Messages {
			if m.ID >= what.From {
				w.tell(event(pubsub.DeletedEvent, told(id, m, nil)))
			}
		}
		return
	case agentsapi.ToolOutput:
		tools.SetShellStream(string(what.Call), now.Output[what.Call].Text)
		in = callIn(now.Messages, what.Call)
	case agentsapi.ServersChanged:
		w.tellServers(ctx, id)
		return
	default:
		return
	}
	i, found := slices.BinarySearchFunc(now.Messages, in, func(m agentsapi.Message, id agentsapi.MessageID) int { return cmp.Compare(m.ID, id) })
	if !found {
		return
	}
	m := now.Messages[i]
	var calls map[agentsapi.CallID]agentsapi.Call
	if m.Kind == agentsapi.KindResults {
		calls = callsIn(now.Messages)
		for _, p := range m.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				tools.DropShellStream(string(r.Call))
			}
		}
	}
	w.tell(event(kind, w.show(ctx, id, m, calls)))
}

func callIn(messages []agentsapi.Message, call agentsapi.CallID) agentsapi.MessageID {
	for _, m := range slices.Backward(messages) {
		if slices.ContainsFunc(m.Calls(), func(c agentsapi.Call) bool { return c.ID == call }) {
			return m.ID
		}
	}
	return 0
}

// show is a message as the client shows it, with its pictures.
func (w *Workspace) show(ctx context.Context, id agentsapi.SessionID, m agentsapi.Message, calls map[agentsapi.CallID]agentsapi.Call) message.Message {
	out := told(id, w.withPictures(ctx, id, m), calls)
	if m.Kind != agentsapi.KindPrompt && (m.Kind != agentsapi.KindAnswer || m.Finish == nil) {
		return out
	}
	attached := map[string]bool{}
	for _, b := range out.BinaryContent() {
		attached[filepath.Base(b.Path)] = true
	}
	for _, ref := range picturesIn(m.Text(), w.folder(id), w.cfg.Home) {
		if !attached[ref.Name] {
			out.Parts = append(out.Parts, ref)
		}
	}
	return out
}

// folder is where a session works.
func (w *Workspace) folder(id agentsapi.SessionID) string {
	if s, ok := w.known(string(id)); ok && s.Worktree != nil {
		return s.Worktree.Root
	}
	return w.in.Root
}

// withPictures is m with the data of its pictures, which events leave out. One
// that cannot be read is left without.
func (w *Workspace) withPictures(ctx context.Context, id agentsapi.SessionID, m agentsapi.Message) agentsapi.Message {
	read := func(f agentsapi.File, part, nth int) agentsapi.File {
		if !f.IsPicture() || len(f.Data) > 0 {
			return f
		}
		ref := agentsapi.FileRef{Session: id, Message: m.ID, Part: part, Nth: nth}
		w.mu.Lock()
		have, ok := w.pictures[ref]
		w.mu.Unlock()
		if ok {
			return have
		}
		whole, err := w.service.File(ctx, ref)
		if err != nil {
			return f
		}
		w.mu.Lock()
		w.pictures[ref] = whole
		w.mu.Unlock()
		return whole
	}
	parts := m.Parts
	for i, p := range m.Parts {
		var now agentsapi.Part
		switch p := p.(type) {
		case agentsapi.File:
			now = read(p, i, 0)
		case agentsapi.Result:
			if len(p.Files) == 0 {
				continue
			}
			p.Files = slices.Clone(p.Files)
			for nth, f := range p.Files {
				p.Files[nth] = read(f, i, nth)
			}
			now = p
		default:
			continue
		}
		if &parts[0] == &m.Parts[0] {
			parts = slices.Clone(m.Parts)
		}
		parts[i] = now
	}
	m.Parts = parts
	return m
}
