package bridge

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/tui/history"
	"github.com/stubbedev/lys/agents/internal/tui/message"
	"github.com/stubbedev/lys/agents/internal/tui/proto"
	"github.com/stubbedev/lys/agents/internal/tui/workspace"
)

// pause waits, false when ctx ended before.
func pause(ctx context.Context, wait time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}

func filesOf(attachments []message.Attachment) []agentsapi.File {
	out := make([]agentsapi.File, len(attachments))
	for i, a := range attachments {
		out[i] = agentsapi.File{Name: a.FilePath, MIME: a.MimeType, Data: a.Content}
		if a.FilePath == "" {
			out[i].Name = a.FileName
		}
	}
	return out
}

// AgentRun implements workspace.Workspace.
func (w *Workspace) AgentRun(ctx context.Context, id, prompt string, attachments ...message.Attachment) error {
	in, files := agentsapi.SessionID(id), filesOf(attachments)
	if name, given, ok := message.ParsePromptInvocation(prompt); ok {
		run := agentsapi.RunCommand{Session: in, Command: agentsapi.CommandID(name), Files: files}
		run.Values, run.Arguments = readGiven(given, w.valuesOf(run.Command))
		_, err := w.service.RunCommand(ctx, run)
		return err
	}
	_, err := desk.Send(ctx, w.service, w.in.ID, in, desk.Draft{Text: prompt, Files: files})
	return err
}

// AgentRunShellCommand implements workspace.Workspace.
func (w *Workspace) AgentRunShellCommand(ctx context.Context, id, command string, _ int, onProgress func(string), _ bool) (proto.ShellCommandResponse, error) {
	output, exit, err := w.cfg.Shell.Run(ctx, w.folder(agentsapi.SessionID(id)), w.cfg.Environ(), command, onProgress)
	if err != nil && ctx.Err() == nil {
		return proto.ShellCommandResponse{}, err
	}
	keep, stop := context.WithTimeout(context.WithoutCancel(ctx), lastRetry)
	defer stop()
	_, recorded := w.service.RecordCommand(keep, agentsapi.RanCommand{Session: agentsapi.SessionID(id), Command: command, Output: output, Exit: exit})
	return proto.ShellCommandResponse{Output: output, ExitCode: exit}, errors.Join(err, recorded)
}

// AgentCancel implements workspace.Workspace.
func (w *Workspace) AgentCancel(id string) error {
	_, err := w.service.Cancel(w.ctx, agentsapi.SessionID(id))
	return err
}

func (w *Workspace) works(id agentsapi.SessionID) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.activity.Sessions[id].Works
}

// AgentIsBusy implements workspace.Workspace. Only the session that shows, and
// those it started, keep the client from what it does while nothing works.
func (w *Workspace) AgentIsBusy(context.Context) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.viewed == "" {
		return false, nil
	}
	for id, doing := range w.activity.Sessions {
		if doing.Works && (id == w.viewed || w.sessions[id].Parent == w.viewed) {
			return true, nil
		}
	}
	return false, nil
}

// AgentIsSessionBusy implements workspace.Workspace.
func (w *Workspace) AgentIsSessionBusy(_ context.Context, id string) (bool, error) {
	return w.works(agentsapi.SessionID(id)), nil
}

// AgentIsReady implements workspace.Workspace.
func (w *Workspace) AgentIsReady(ctx context.Context) bool { return w.AgentReadyErr(ctx) == nil }

// AgentReadyErr implements workspace.Workspace.
func (w *Workspace) AgentReadyErr(context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.models) == 0 {
		return workspace.ErrAgentNotInitialized
	}
	return nil
}

// view is what is known of a session that is followed.
func (w *Workspace) view(id string) (agentsapi.View, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f, ok := w.follows[agentsapi.SessionID(id)]
	if !ok {
		return agentsapi.View{}, false
	}
	return f.view, true
}

// Queued is how many prompts wait in a session.
func (w *Workspace) Queued(id agentsapi.SessionID) (int, error) {
	prompts, err := w.AgentQueuedPromptsList(w.ctx, string(id))
	return len(prompts), err
}

// AgentQueuedPromptsList implements workspace.Workspace.
func (w *Workspace) AgentQueuedPromptsList(ctx context.Context, id string) ([]string, error) {
	v, ok := w.view(id)
	if !ok {
		var err error
		if v, err = w.service.Snapshot(ctx, agentsapi.SessionID(id)); err != nil {
			return nil, err
		}
	}
	out := make([]string, len(v.Queue))
	for i, q := range v.Queue {
		out[i] = desk.QueuedLine(q)
		if q.From == nil {
			out[i] = q.Text
		}
	}
	return out, nil
}

// AgentClearQueue implements workspace.Workspace.
func (w *Workspace) AgentClearQueue(id string) error {
	_, err := w.service.ClearQueue(w.ctx, agentsapi.SessionID(id))
	return err
}

// AgentSummarize implements workspace.Workspace.
func (w *Workspace) AgentSummarize(ctx context.Context, id, instructions string) error {
	_, err := w.service.Compact(ctx, agentsapi.Compact{Session: agentsapi.SessionID(id), Instructions: instructions})
	return err
}

// AgentSetGoal implements workspace.Workspace.
func (w *Workspace) AgentSetGoal(ctx context.Context, id, condition string) error {
	if condition == "" {
		_, err := w.service.ClearGoal(ctx, agentsapi.SessionID(id))
		return err
	}
	_, err := w.service.SetGoal(ctx, agentsapi.SetGoal{Session: agentsapi.SessionID(id), Text: condition})
	return err
}

// ListSessionHistory implements workspace.Workspace.
func (w *Workspace) ListSessionHistory(ctx context.Context, id string) ([]history.File, error) {
	files, err := w.service.ChangedFiles(ctx, agentsapi.SessionID(id))
	if err != nil {
		return nil, err
	}
	s, _ := w.known(id)
	out := make([]history.File, len(files))
	for i, f := range files {
		out[i] = history.File{ID: f.Path, SessionID: id, Path: f.Path, Additions: f.Added, Deletions: f.Removed, UpdatedAt: s.Updated.Unix()}
	}
	return slices.Clip(out), nil
}
