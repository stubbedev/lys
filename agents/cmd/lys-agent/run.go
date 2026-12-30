package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
)

// maxInput is how much of the standard input a prompt may hold.
const maxInput = 4 << 20

// approveAll is the option that has a session never ask, approveAllUsage what
// it does.
const (
	approveAll      = "approve-all"
	approveAllUsage = "allow every tool call without asking, whatever the settings say; what your rules deny stays denied"
)

// cancelTimeout is how long the service may take to hear of a cancel.
const cancelTimeout = 5 * time.Second

type options struct {
	prompt     string
	dir        string
	session    string
	model      agentsapi.ModelRef
	small      agentsapi.ModelRef
	effort     agentsapi.Effort
	json       bool
	quiet      bool
	approveAll bool
}

func newRun() agentsapi.RunID { return agentsapi.RunID(strings.ToLower(rand.Text())) }

func (at invocation) parse(args []string) (options, error) {
	o := options{dir: at.dir}
	fs := flag.NewFlagSet(agentsapi.CLIProgram+" run", flag.ContinueOnError)
	fs.SetOutput(at.stderr)
	reference := func(to *agentsapi.ModelRef) func(string) error {
		return func(text string) error {
			provider, model, ok := config.SplitAIModelRef(text)
			if !ok {
				return errors.New("write it as provider/model")
			}
			*to = agentsapi.ModelRef{Provider: provider, Model: model}
			return nil
		}
	}
	fs.BoolVar(&o.json, "json", false, "print one JSON object a line: the session, text, tool calls, their results, usage and the outcome")
	fs.BoolVar(&o.quiet, "q", false, "print only the last answer")
	fs.StringVar(&o.session, "s", "", "go on with the session of this `id`, or the beginning of one")
	fs.StringVar(&o.dir, "C", at.dir, "work in this `directory`")
	fs.Func("m", "the `model`, as provider/model", reference(&o.model))
	fs.Func("small-model", "the `model` that writes titles and summaries, as provider/model", reference(&o.small))
	fs.Func("reasoning-effort", fmt.Sprintf("how much the model thinks: one of %v", agentsapi.Efforts()), func(text string) error {
		if o.effort = agentsapi.Effort(text); !slices.Contains(agentsapi.Efforts(), o.effort) {
			return errors.New("there is no such effort")
		}
		return nil
	})
	fs.BoolVar(&o.approveAll, approveAll, false, approveAllUsage+"; a call that still needs an approval is denied")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if !filepath.IsAbs(o.dir) {
		o.dir = filepath.Join(at.dir, o.dir)
	}
	o.prompt = strings.Join(fs.Args(), " ")
	if at.stdin != nil {
		data, err := io.ReadAll(io.LimitReader(at.stdin, maxInput+1))
		if err != nil {
			return options{}, fmt.Errorf("read the standard input: %w", err)
		}
		if len(data) > maxInput {
			return options{}, fmt.Errorf("the standard input holds more than %d bytes", maxInput)
		}
		o.prompt = strings.TrimSpace(o.prompt + "\n\n" + string(data))
	}
	if strings.TrimSpace(o.prompt) == "" {
		return options{}, errors.New("there is no prompt")
	}
	return o, nil
}

// begin is the session that is asked: a new one, or the one named, changed
// as the options say.
func (at invocation) begin(ctx context.Context, o options) (agentsapi.Session, error) {
	var approvals agentsapi.Approvals
	if o.approveAll {
		approvals = agentsapi.ApproveAll
	}
	if o.session == "" {
		workspace, err := at.service.OpenWorkspace(ctx, agentsapi.OpenWorkspace{Root: o.dir, Env: at.environ})
		if err != nil {
			return agentsapi.Session{}, err
		}
		return at.service.CreateSession(ctx, agentsapi.NewSession{
			Workspace: workspace.ID, Model: o.model, Small: o.small, Effort: o.effort, Approvals: approvals, Unattended: true,
		})
	}
	session, err := at.service.FindSession(ctx, agentsapi.FindSession{Prefix: o.session})
	if err != nil {
		return agentsapi.Session{}, err
	}
	change := agentsapi.ChangeSession{Session: session.ID}
	if o.model != (agentsapi.ModelRef{}) {
		change.Model = &o.model
	}
	if o.small != (agentsapi.ModelRef{}) {
		change.Small = &o.small
	}
	if o.effort != agentsapi.EffortDefault {
		change.Effort = &o.effort
	}
	if o.approveAll {
		change.Approvals = &approvals
	}
	if change == (agentsapi.ChangeSession{Session: session.ID}) {
		return session, nil
	}
	return at.service.ChangeSession(ctx, change)
}

// errDone ends the watch over a turn that has ended.
var errDone = errors.New("the turn has ended")

func (at invocation) run(ctx context.Context, o options) (int, error) {
	session, err := at.begin(ctx, o)
	if err != nil {
		return exitFailed, err
	}
	var out printer = &textPrinter{stdout: at.stdout, stderr: at.stderr, quiet: o.quiet}
	if o.json {
		out = jsonPrinter{json.NewEncoder(at.stdout)}
	}
	if err := out.session(session); err != nil {
		return exitFailed, err
	}
	w := watch{run: at.newRun(), out: out, told: map[string]bool{}}
	asked := false
	err = agentsapi.Keep(ctx, at.service, session.ID, &w.view, func(what agentsapi.What) error {
		if !asked {
			asked = true
			w.after = w.last()
			_, err := at.service.Prompt(ctx, agentsapi.Prompt{Session: session.ID, Text: o.prompt, Run: w.run})
			return err
		}
		return w.changed(what)
	})
	switch {
	case errors.Is(err, errDone):
	case ctx.Err() != nil:
		telling, cancel := context.WithTimeout(context.WithoutCancel(ctx), cancelTimeout)
		defer cancel()
		_, err := at.service.Cancel(telling, session.ID)
		return exitCancelled, err
	default:
		return exitFailed, err
	}
	outcome, _ := w.view.Outcome(w.run)
	switch {
	case outcome.Cancelled:
		return exitCancelled, errors.New("the turn was cancelled")
	case outcome.Error != nil:
		return exitFailed, outcome.Error
	}
	return exitOK, nil
}

// watch prints what happens in one turn.
type watch struct {
	view agentsapi.View
	run  agentsapi.RunID
	out  printer
	// after is the last message before the turn.
	after agentsapi.MessageID
	began bool
	// told are the parts that were printed.
	told map[string]bool
}

func (w *watch) last() agentsapi.MessageID {
	if n := len(w.view.Messages); n > 0 {
		return w.view.Messages[n-1].ID
	}
	return 0
}

func (w *watch) changed(what agentsapi.What) error {
	if turn, ok := what.(agentsapi.TurnChanged); ok && turn.Turn.Run == w.run && !w.began {
		w.began, w.after = true, w.last()
	}
	outcome, ended := w.view.Outcome(w.run)
	if !ended && (w.view.Turn == nil || w.view.Turn.Run != w.run) {
		return nil
	}
	switch what := what.(type) {
	case nil, agentsapi.MessageFinished, agentsapi.PartSet, agentsapi.TurnEnded:
		if err := w.print(); err != nil {
			return err
		}
	case agentsapi.ApprovalAsked:
		if err := w.out.waits(what.Approval); err != nil {
			return err
		}
	}
	if !ended {
		return nil
	}
	return errors.Join(w.out.outcome(outcome), errDone)
}

// print prints the answers and results of the turn that are whole and were
// not printed yet.
func (w *watch) print() error {
	from := len(w.view.Messages)
	for from > 0 && w.view.Messages[from-1].ID > w.after {
		from--
	}
	for _, m := range w.view.Messages[from:] {
		switch {
		case m.Kind == agentsapi.KindAnswer && m.Finish != nil:
			if err := w.once(fmt.Sprint(m.ID), func() error { return w.out.answer(m) }); err != nil {
				return err
			}
		case m.Kind == agentsapi.KindResults:
			for i, p := range m.Parts {
				if r, ok := p.(agentsapi.Result); ok {
					if err := w.once(fmt.Sprint(m.ID, "/", i), func() error { return w.out.result(r) }); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (w *watch) once(key string, do func() error) error {
	if w.told[key] {
		return nil
	}
	w.told[key] = true
	return do()
}
