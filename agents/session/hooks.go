package session

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
)

// Hooks are the programs that the user, or a project they trust, has run at
// certain moments of a session.
type Hooks interface {
	Due(ctx context.Context, place hook.Place, in hook.Input) (hook.Due, error)
}

// maxHeldBack is how often in a turn hooks may have the model go on when it
// was done.
const maxHeldBack = 5

// hooked runs the hooks for in.
func (t *turn) hooked(ctx context.Context, in hook.Input) (hook.Answer, error) {
	in.Session, in.Dir = t.id, t.workspace.Root
	due, err := t.due(ctx, in)
	if err != nil || due.None() {
		return hook.Answer{}, err
	}
	if t.kept != nil {
		select {
		case <-t.kept:
		case <-ctx.Done():
			return hook.Answer{}, context.Cause(ctx)
		}
	}
	return due.Run(ctx)
}

// due are the hooks for in, without those of the project when the user does
// not let them start. They are asked once about what the project has as it
// is.
func (t *turn) due(ctx context.Context, in hook.Input) (hook.Due, error) {
	select {
	case t.allowing <- struct{}{}:
	case <-ctx.Done():
		return hook.Due{}, context.Cause(ctx)
	}
	defer func() { <-t.allowing }()
	due, err := t.s.deps.Hooks.Due(ctx, hook.Place{
		Root: t.workspace.Root, Scratch: t.scratch(), Environ: t.s.environOf(t.workspace.ID), Trusted: t.trusted.Load, Consents: consents{t.live},
	}, in)
	if err != nil {
		return due, err
	}
	start, ok := due.Start()
	if !ok {
		return due, nil
	}
	if slices.Contains(t.refused, due.Digest()) {
		return due.Without(), nil
	}
	err = t.s.deps.Judge.Allow(ctx, approval.Call{Session: t.id, Tool: hook.Tool, Plan: start}, t.approve)
	switch {
	case err == nil:
		return due, due.Allowed(ctx)
	case ctx.Err() != nil:
		return due, context.Cause(ctx)
	case errors.Is(err, approval.ErrDenied) || t.unattended:
		t.refused = append(t.refused, due.Digest())
		return due.Without(), nil
	}
	return due, err
}

// aside runs the hooks for what is no call. Their outcomes are those of the
// turn.
func (t *turn) aside(ctx context.Context, in hook.Input) (hook.Answer, error) {
	said, err := t.hooked(ctx, in)
	t.outcome.Hooks = append(t.outcome.Hooks, said.Runs...)
	if err == nil && said.Halted != "" {
		err = halted(said.Halted)
	}
	return said, err
}

// beside is aside, and notes for the model what they tell it, unless they
// refuse.
func (t *turn) beside(ctx context.Context, in hook.Input) (hook.Answer, error) {
	said, err := t.aside(ctx, in)
	if err == nil && said.Refused == "" {
		for _, text := range said.Context {
			t.Note(text)
		}
	}
	return said, err
}

func halted(why string) error {
	return agentsapi.Errorf(agentsapi.CodeHook, "a hook ended the turn: %s", why)
}

// hear takes a prompt that no hook refuses into the session, after what the
// model has to be told.
func (t *turn) hear(ctx context.Context, w store.Waiting) error {
	if len(t.history) == 0 {
		if _, err := t.beside(ctx, hook.Input{Event: hook.SessionStart}); err != nil {
			return err
		}
	}
	said, err := t.beside(ctx, hook.Input{Event: hook.UserPromptSubmit, Prompt: w.Text})
	if err != nil {
		return err
	}
	if said.Refused != "" {
		return agentsapi.Errorf(agentsapi.CodeHook, "a hook refused the prompt: %s", said.Refused)
	}
	return errors.Join(t.takeNotes(), t.say(w))
}

// heldBack reports that a hook has the model go on though it was done.
func (t *turn) heldBack(ctx context.Context, message string) (bool, error) {
	said, err := t.beside(ctx, hook.Input{Event: hook.Stop, Message: message})
	if err != nil || said.Refused == "" || t.holds >= maxHeldBack {
		return false, err
	}
	t.holds++
	return true, t.note(strings.Join(append(said.Context, "You are not done. The hook "+said.Refused), "\n\n"))
}

// overheard is what the hooks around a call did and said.
type overheard struct {
	runs   []agentsapi.HookRun
	texts  []string
	halted string
}

func (o *overheard) add(said hook.Answer) {
	o.runs = append(o.runs, said.Runs...)
	o.texts = append(o.texts, said.Context...)
	if o.halted == "" {
		o.halted = said.Halted
	}
}

// before runs the hooks before a call; its error is why the call may not run.
func (o *overheard) before(ctx context.Context, t *turn, c agentsapi.Call, args []byte) error {
	said, err := t.hooked(ctx, hook.Input{Event: hook.PreToolUse, Tool: c.Tool, Args: args})
	o.add(said)
	switch {
	case err != nil:
		return err
	case said.Halted != "":
		return errors.New("the hook " + said.Halted)
	case said.Refused != "":
		return errors.New("the hook " + said.Refused)
	}
	return nil
}

// maxHeard is how much of a result the hooks after a call are given.
const maxHeard = 64 << 10

// after runs the hooks after a call. One that refuses can only tell the
// model so.
func (o *overheard) after(ctx context.Context, t *turn, c agentsapi.Call, args []byte, out tool.Output, failed error) error {
	gave := &hook.Response{Content: beginning(out.Text, maxHeard), Failed: failed != nil}
	if failed != nil {
		gave.Content = strings.TrimSpace(gave.Content + "\n" + failed.Error())
	}
	said, err := t.hooked(ctx, hook.Input{Event: hook.PostToolUse, Tool: c.Tool, Args: args, Gave: gave})
	o.add(said)
	if said.Refused != "" {
		o.texts = append(o.texts, "The hook "+said.Refused)
	}
	return err
}
