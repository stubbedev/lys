package session

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/lib/atomicfile"
)

const (
	// maxParallel is how many calls run at the same time.
	maxParallel = 16
	// cancelGrace is how long a call may take to end once it is cancelled.
	// One that takes longer is left behind.
	cancelGrace = 10 * time.Second

	// maxResult is how long a result the model gets whole. A longer one is
	// put in a file, and the model gets its beginning, shownOfSpilled long.
	maxResult      = 100_000
	shownOfSpilled = 4_000
)

// callKey is the context key of the id of the call that runs.
type callKey struct{}

// lost is the result of a call whose service ended before it had one.
func lost(c agentsapi.Call, ran, repeatable bool) agentsapi.Result {
	switch {
	case !ran:
		return neverRan(c.ID, agentsapi.StopInterrupted)
	case repeatable:
		return agentsapi.Result{Call: c.ID, Status: agentsapi.StatusUnknown, Text: "The service ended while this ran, so its outcome is unknown. It changes nothing and can be repeated."}
	}
	return agentsapi.Result{Call: c.ID, Status: agentsapi.StatusUnknown, Text: "The service ended while this ran, so its outcome is unknown. It may have taken effect in full, in part or not at all: check before you repeat it."}
}

// neverRan is the result of a call of an answer that ended for reason.
func neverRan(id agentsapi.CallID, reason agentsapi.StopReason) agentsapi.Result {
	why := map[agentsapi.StopReason]string{
		agentsapi.StopLength:      "the answer was cut off at its greatest length",
		agentsapi.StopDeclined:    "the provider declined to go on",
		agentsapi.StopError:       "the answer broke off",
		agentsapi.StopCancelled:   "the user cancelled the turn",
		agentsapi.StopInterrupted: "the service ended",
		agentsapi.StopDone:        "the answer ended without asking for it",
	}[reason]
	return agentsapi.Result{Call: id, Status: agentsapi.StatusCancelled, Text: "This never ran: " + why + "."}
}

// ended is the result of a call with what its output introduces.
type endedCall struct {
	result     agentsapi.Result
	introduces []string
	// halted is why a hook ends the turn after it.
	halted string
}

// runCalls runs the calls of an answer and stores the result of each as it
// comes. Parallel tools run beside each other, the others in order on a
// track of their own.
func (t *turn) runCalls(ctx context.Context, answer store.Message) (store.Message, error) {
	t.phase(agentsapi.PhaseTools, nil)
	results, err := t.add(message(agentsapi.KindResults))
	if err != nil {
		return results, err
	}
	calls := answer.Calls()
	done := make(chan endedCall, len(calls))
	slots := make(chan struct{}, maxParallel)
	var inOrder []agentsapi.Call
	for _, c := range calls {
		if found, err := t.kitOf.Find(c.Tool); err == nil && !found.Spec().Parallel {
			inOrder = append(inOrder, c)
			continue
		}
		go func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			done <- t.call(ctx, c)
		}()
	}
	go func() {
		for _, c := range inOrder {
			done <- t.call(ctx, c)
		}
	}()
	missing := make(map[agentsapi.CallID]bool, len(calls))
	for _, c := range calls {
		missing[c.ID] = true
	}
	introduced := map[agentsapi.CallID][]string{}
	halts := ""
	took := func(e endedCall) error {
		if !missing[e.result.Call] {
			return nil
		}
		delete(missing, e.result.Call)
		halts = cmp.Or(halts, e.halted)
		if len(e.introduces) > 0 {
			introduced[e.result.Call] = e.introduces
		}
		change := agentsapi.PartSet{Message: results.ID, Index: len(results.Parts), Part: e.result}
		results.Parts = append(results.Parts, e.result)
		if err := t.s.deps.Store.Write(context.WithoutCancel(ctx), []agentsapi.What{change}); err != nil {
			return err
		}
		t.tell(change)
		return nil
	}
	cancelled, late := ctx.Done(), (<-chan time.Time)(nil)
	for len(missing) > 0 {
		select {
		case e := <-done:
			if err := took(e); err != nil {
				return results, err
			}
		case <-cancelled:
			cancelled, late = nil, time.After(cancelGrace)
		case <-late:
			for _, c := range calls {
				if err := took(endedCall{result: agentsapi.Result{Call: c.ID, Status: agentsapi.StatusCancelled, Text: "The turn was cancelled, and this did not end in time. It may still go on."}}); err != nil {
					return results, err
				}
			}
		}
	}
	if len(introduced) > 0 {
		results.Introduced = introduced
		if err := t.introduce(ctx, results); err != nil {
			return results, err
		}
	}
	t.history[len(t.history)-1] = results
	if err := t.s.deps.Store.CloseCalls(context.WithoutCancel(ctx), answer.ID); err != nil || halts == "" {
		return results, err
	}
	return results, halted(halts)
}

// introduce offers the deferred tools that results are the first to name.
func (t *turn) introduce(ctx context.Context, results store.Message) error {
	setup := t.setup
	setup.Tools = slices.Clone(setup.Tools)
	for _, c := range results.Parts {
		r, ok := c.(agentsapi.Result)
		if !ok {
			continue
		}
		for _, name := range results.Introduced[r.Call] {
			found, err := t.kitOf.Find(name)
			if err != nil {
				return fmt.Errorf("introduce a tool: %w", err)
			}
			if spec := found.Spec().Tool; !slices.ContainsFunc(setup.Tools, func(o modelTool) bool { return o.Name == name }) {
				setup.Tools = append(setup.Tools, spec)
			}
		}
	}
	t.setup = setup
	ctx = context.WithoutCancel(ctx)
	return errors.Join(t.s.deps.Store.Introduce(ctx, results.ID, results.Introduced), t.setSetup(ctx, &setup))
}

// call runs one call. Whatever happens, it has a result.
func (t *turn) call(ctx context.Context, c agentsapi.Call) (e endedCall) {
	began := t.s.now()
	ctx = context.WithValue(ctx, callKey{}, c.ID)
	defer func() {
		if fault := recover(); fault != nil {
			t.s.deps.Logf("agents: session %s: %s: %v\n%s", t.id, c.Tool, fault, debug.Stack())
			e = endedCall{result: agentsapi.Result{Status: agentsapi.StatusFailed, Text: "This failed by a fault of the tool itself."}}
		}
		e.result.Call, e.result.Took = c.ID, t.since(began)
	}()
	if ctx.Err() != nil {
		return endedCall{result: neverRan(c.ID, agentsapi.StopCancelled)}
	}
	var heard overheard
	does, out, status, err := t.attempt(ctx, c, &heard)
	if err != nil {
		out.Text = strings.TrimSpace(out.Text + "\n" + upper(err.Error()))
	}
	e.result = agentsapi.Result{Status: status, Text: out.Text, Files: out.Files, Detail: out.Detail}
	if err := t.spill(c, &e.result); err != nil {
		e.result.Status = agentsapi.StatusFailed
		e.result.Text += "\n" + upper(err.Error())
	}
	e.halted, e.result.Detail.Hooks = heard.halted, heard.runs
	e.result.Detail.Action, e.result.Detail.Command = does.action, does.command
	if len(heard.texts) > 0 {
		e.result.Text += "\n\n" + strings.Join(heard.texts, "\n\n")
	}
	if status == agentsapi.StatusOK {
		e.introduces = slices.DeleteFunc(slices.Clone(out.Introduces), func(name string) bool { return !t.has(name) })
	}
	return e
}

func upper(text string) string {
	r, size := utf8.DecodeRuneInString(text)
	return strings.ToUpper(string(r)) + text[size:]
}

// afterDenial is what the model is told with a call that was denied, so that
// it takes the denial for no more and no less than it is.
const afterDenial = "This one call was denied; others may still be allowed, of the same tool too. Go on another way, or say what you could not do."

// deed is what a call does or would have done, and the command it runs, "" for
// none.
type deed struct{ action, command string }

// attempt makes a call.
func (t *turn) attempt(ctx context.Context, c agentsapi.Call, heard *overheard) (does deed, out tool.Output, status agentsapi.Status, err error) {
	failed := func(out tool.Output, err error) (deed, tool.Output, agentsapi.Status, error) {
		if ctx.Err() != nil {
			return does, out, agentsapi.StatusCancelled, context.Cause(ctx)
		}
		return does, out, agentsapi.StatusFailed, err
	}
	found, err := t.kitOf.Find(c.Tool)
	if err != nil {
		return failed(tool.Output{}, err)
	}
	args := json.RawMessage(c.Args)
	if strings.TrimSpace(c.Args) == "" {
		args = json.RawMessage("{}")
	}
	plan, err := found.Plan(ctx, args)
	if err != nil {
		return failed(tool.Output{}, err)
	}
	does = deed{plan.Action, plan.Command}
	t.tell(agentsapi.ToolOutput{Call: c.ID, Action: does.action, Command: does.command})
	denied := func(err error) (deed, tool.Output, agentsapi.Status, error) {
		if ctx.Err() != nil {
			return failed(tool.Output{}, err)
		}
		return does, tool.Output{}, agentsapi.StatusDenied, fmt.Errorf("this did not run: %w", err)
	}
	if err := heard.before(ctx, t, c, args); err != nil {
		return denied(err)
	}
	err = t.allows(ctx, approval.Call{Scopes: t.allowedBy(), Standing: t.standing(), ID: c.ID, Tool: c.Tool, Args: args, Public: found.Spec().Public, Plan: plan})
	if moot, ok := errors.AsType[*approval.Moot](err); ok {
		return failed(tool.Output{}, moot.Why)
	}
	if err != nil {
		if errors.Is(err, approval.ErrDenied) {
			err = fmt.Errorf("%w. %s", err, afterDenial)
		}
		return denied(err)
	}
	if !found.Spec().Repeatable {
		select {
		case <-t.kept:
		case <-ctx.Done():
			return failed(tool.Output{}, context.Cause(ctx))
		}
	}
	t.touches(plan)
	live := t.liveOutput(c.ID)
	out, err = plan.Run(ctx, live.write)
	live.end()
	if hooks := heard.after(ctx, t, c, args, out, err); hooks != nil {
		heard.texts = append(heard.texts, "The hooks after it did not run: "+hooks.Error())
	}
	if err != nil {
		return failed(out, err)
	}
	return does, out, agentsapi.StatusOK, nil
}

// touches remembers the files of plan.
func (t *turn) touches(plan tool.Plan) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range plan.Claims {
		t.touched = append(append(t.touched, c.Files.Reads...), c.Files.Changes...)
	}
}

// spill puts a result too long for the model in a file.
func (t *turn) spill(c agentsapi.Call, r *agentsapi.Result) error {
	if len(r.Text) <= maxResult {
		return nil
	}
	if err := os.MkdirAll(t.scratch(), 0o700); err != nil {
		return fmt.Errorf("keep the whole of a long result: %w", err)
	}
	path := filepath.Join(t.scratch(), "result-"+t.s.deps.NewID()+".txt")
	if err := atomicfile.WriteFile(path, []byte(r.Text), 0o600); err != nil {
		return fmt.Errorf("keep the whole of a long result: %w", err)
	}
	whole := len(r.Text)
	r.Text = beginning(r.Text, shownOfSpilled)
	r.Text += fmt.Sprintf("\n\n[These are the first %d of %d bytes. The whole result of %s is in %s.]", len(r.Text), whole, c.Tool, path)
	r.Detail.Spilled = path
	return nil
}

// beginning is at most most bytes of text, whole characters of it.
func beginning(text string, most int) string {
	if len(text) <= most {
		return text
	}
	for most > 0 && !utf8.RuneStart(text[most]) {
		most--
	}
	return text[:most]
}

// liveOutput tells the followers what a call writes while it runs.
type liveOutput struct {
	gathered
	offset  int
	pending strings.Builder
}

func (t *turn) liveOutput(id agentsapi.CallID) *liveOutput {
	o := &liveOutput{}
	o.after = flushAfter
	o.flush = func() {
		text := o.pending.String()
		if text == "" {
			return
		}
		end := o.offset + len(text)
		if over := len(text) - agentsapi.MaxLiveOutput; over > 0 {
			for over < len(text) && !utf8.RuneStart(text[over]) {
				over++
			}
			text = text[over:]
		}
		t.tell(agentsapi.ToolOutput{Call: id, Offset: end - len(text), Text: text})
		o.offset = end
		o.pending.Reset()
	}
	return o
}

func (o *liveOutput) write(text string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.pending.WriteString(text)
	o.came()
}

func (o *liveOutput) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.now()
}
