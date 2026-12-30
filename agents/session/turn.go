package session

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
)

// turn is one run of a session, from a prompt until its answer calls no more
// tools.
type turn struct {
	*live
	run     agentsapi.RunID
	started time.Time
	ctx     context.Context
	stop    context.CancelCauseFunc
	ended   chan struct{}
	outcome agentsapi.Outcome

	// kept is closed once the files of the project are kept, or cannot be.
	kept <-chan struct{}

	// The rest is the turn's own goroutine's.

	setup store.Setup
	kitOf tool.Set
	// history is what the model is sent.
	history []store.Message
	// asked is where in history the latest prompt of the turn is, or
	// foldedAway, and words what it says.
	asked int
	words string
	// holds is how often hooks had the model go on.
	holds int
	// touched are the files, by absolute paths, that calls touched since the
	// model was told of those of instructions beside them. It is guarded by mu.
	touched []string
	// taken are the orders of the prompts it took that are no message yet.
	taken []int64
}

// stopped reports a turn that was told to end.
func (t *turn) stopped() bool { return t.ctx.Err() != nil }

// perform runs do and tells how it went, whatever becomes of it.
func (t *turn) perform(do func(context.Context, *turn) error) {
	err := t.contained(func() error { return do(t.ctx, t) })
	if err != nil && t.stopped() {
		err = context.Cause(t.ctx)
	}
	switch {
	case errors.Is(err, errCancelled):
		t.outcome.Cancelled = true
	case err != nil:
		t.outcome.Error = turnError(err)
	}
	t.live.ended(t)
}

// contained keeps a fault of one session from the others.
func (t *turn) contained(do func() error) (err error) {
	defer func() {
		if fault := recover(); fault != nil {
			t.s.deps.Logf("agents: session %s: %v\n%s", t.id, fault, debug.Stack())
			err = agentsapi.Errorf(agentsapi.CodeInternal, "a fault of the service: %v", fault)
		}
	}()
	return do()
}

// turnError is err with the code that says what the user can do about it.
func turnError(err error) *agentsapi.Error {
	code := agentsapi.CodeInternal
	if refused, ok := errors.AsType[*model.Error](err); ok {
		if code = agentsapi.CodeModel; refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden {
			code = agentsapi.CodeSignIn
		}
	}
	switch _, again := model.Retryable(err); {
	case errors.Is(err, model.ErrKeyMissing):
		code = agentsapi.CodeSignIn
	case model.TooLarge(err):
		code = agentsapi.CodeTooLarge
	case again:
		code = agentsapi.CodeModel
	}
	if known, ok := errors.AsType[*agentsapi.Error](err); ok {
		code = known.Code
	}
	return agentsapi.Errorf(code, "%v", err)
}

func (t *turn) phase(phase agentsapi.Phase, retry *agentsapi.Retry) {
	t.tell(agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: t.run, Started: t.started, Phase: phase, Retry: retry}})
}

// add stores a message at the end of the session and of what the model is
// sent, and tells of it. It is stored though the turn was cancelled. The
// orders said are those of the prompts it is made of.
func (t *turn) add(m store.Message, said ...int64) (store.Message, error) {
	m.Created = t.s.now()
	m, err := t.s.deps.Store.AddMessage(context.WithoutCancel(t.ctx), t.id, m, said...)
	if err != nil {
		return m, err
	}
	t.history = append(t.history, m)
	t.tell(agentsapi.MessageAdded{Message: m.Message})
	return m, nil
}

func message(kind agentsapi.Kind, parts ...agentsapi.Part) store.Message {
	return store.Message{Kind: kind, Parts: parts}
}

func (t *turn) say(w agentsapi.Waiting) error {
	var parts agentsapi.Parts
	for _, f := range w.Files {
		parts = append(parts, f)
	}
	kind := agentsapi.KindPrompt
	switch {
	case w.From != nil:
		kind = agentsapi.KindPeer
		parts = append(parts, agentsapi.Said{By: *w.From, Text: w.Text})
	case w.Text != "":
		parts = append(parts, agentsapi.Text{Text: w.Text})
	}
	t.asked, t.words = len(t.history), w.Text
	if _, err := t.add(message(kind, parts...), t.taken...); err != nil {
		return err
	}
	t.taken = nil
	return nil
}

func (t *turn) note(text string, instructions ...agentsapi.Part) error {
	_, err := t.add(message(agentsapi.KindNote, append(instructions, agentsapi.Text{Text: text})...))
	return err
}

// deeper is what the project says of the folders that were touched, which the
// model is told once. What was told is forgotten with the messages it was in, so
// that it is told again.
func (t *turn) deeper(touched []string) ([]agentsapi.Part, error) {
	if len(touched) == 0 {
		return nil, nil
	}
	var told []prompt.Instruction
	for _, m := range t.history {
		for _, p := range m.Parts {
			if text, ok := p.(agentsapi.Text); ok && text.Instructions != "" {
				told = append(told, prompt.Instruction{Path: text.Instructions, Text: text.Text})
			}
		}
	}
	found, err := prompt.Deeper(t.root(), touched, told)
	parts := make([]agentsapi.Part, len(found))
	for i, f := range found {
		parts[i] = agentsapi.Text{Text: f.Text, Instructions: f.Path}
	}
	return parts, err
}

// takeNotes gives the model what the tools had to tell it, and what the
// project says of the folders they were in.
func (t *turn) takeNotes() error {
	t.mu.Lock()
	notes, touched := t.notes, t.touched
	t.notes, t.touched = nil, nil
	t.mu.Unlock()
	instructions, err := t.deeper(touched)
	if err != nil {
		notes = append(notes, upper(err.Error()))
	}
	if len(instructions) > 0 {
		notes = append(notes, "The instructions above hold for what is below their folder, beside those of the project. Check what you already did there against them.")
	}
	if len(notes) == 0 {
		return nil
	}
	return t.note(strings.Join(notes, "\n\n"), instructions...)
}

// ready makes the tools of the session and reads its history.
func (t *turn) ready(ctx context.Context) error {
	var err error
	if t.kitOf, t.setup, err = t.kit(ctx); err != nil {
		return err
	}
	t.history, err = t.s.deps.Store.History(ctx, t.id)
	return err
}

// maxLengths is how often an answer that reached its length is gone on with.
const maxLengths = 3

func (t *turn) converse(ctx context.Context, w agentsapi.Waiting) error {
	if err := t.ready(ctx); err != nil {
		return err
	}
	if err := t.goOn(ctx); err != nil {
		return err
	}
	if err := t.hear(ctx, w); err != nil {
		return err
	}
	t.keep(ctx, t.history[t.asked].ID)
	defer func() { <-t.kept }()
	if w.From == nil {
		t.entitle(w.Text)
	}
	if err := t.fitBetween(ctx); err != nil {
		return err
	}
	var repeats repeats
	lengths, text := 0, ""
	for {
		answer, err := t.answer(ctx)
		if answer.ID != 0 {
			t.outcome.Message, t.outcome.Text = answer.ID, text+answer.Text()
		}
		if err != nil {
			return err
		}
		text = ""
		switch answer.Finish.Reason {
		case agentsapi.StopTools:
			lengths = 0
			results, err := t.runCalls(ctx, answer)
			if err != nil {
				return err
			}
			if err := repeats.add(answer, results); err != nil {
				return err
			}
		case agentsapi.StopLength:
			if lengths++; lengths > maxLengths {
				return agentsapi.Errorf(agentsapi.CodeLength, "the answer reached the greatest length it may have %d times in a row", lengths)
			}
			text = t.outcome.Text
			if err := t.note(prompt.Continue); err != nil {
				return err
			}
		case agentsapi.StopDeclined:
			return agentsapi.Errorf(agentsapi.CodeDeclined, "the provider declined to answer")
		case agentsapi.StopDone:
			if next := t.joining(); next != nil {
				if err := t.hear(ctx, *next); err != nil {
					return err
				}
			} else if more, err := t.hasMore(ctx); err != nil || !more {
				return err
			}
			if err := t.fitWithin(ctx); err != nil {
				return err
			}
			continue
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if next := t.joining(); next != nil {
			if err := t.hear(ctx, *next); err != nil {
				return err
			}
		} else if err := t.takeNotes(); err != nil {
			return err
		}
		if err := t.fitWithin(ctx); err != nil {
			return err
		}
	}
}

const (
	// repeatSteps is how many steps are looked back on for calls that repeat
	// themselves, and maxRepeats how often one may have.
	repeatSteps = 10
	maxRepeats  = 5
)

// repeats notices a model that makes the same call for the same result over
// and over.
type repeats struct{ steps []map[[sha256.Size]byte]int }

func (r *repeats) add(answer, results store.Message) error {
	calls := map[agentsapi.CallID]agentsapi.Call{}
	for _, c := range answer.Calls() {
		calls[c.ID] = c
	}
	step := map[[sha256.Size]byte]int{}
	r.steps = append(r.steps, step)
	r.steps = r.steps[max(0, len(r.steps)-repeatSteps):]
	for _, p := range results.Parts {
		result, ok := p.(agentsapi.Result)
		if !ok {
			continue
		}
		call := calls[result.Call]
		key := sha256.Sum256(fmt.Appendf(nil, "%q %q %q %q", call.Tool, call.Args, result.Status, result.Text))
		step[key]++
		seen := 0
		for _, s := range r.steps {
			seen += s[key]
		}
		if seen > maxRepeats {
			return agentsapi.Errorf(agentsapi.CodeLoop, "the model called %s %d times with the same arguments and the same result", call.Tool, seen)
		}
	}
	return nil
}
