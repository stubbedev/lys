package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/store"
)

const (
	// maxBudget is how many tokens a request may hold though the model takes
	// more: past it an answer costs more and is worse.
	maxBudget = 256_000
	// foldAt and keepOf, in percent of the budget, are how full it is before
	// the oldest messages are folded between turns, and how much of the
	// latest is kept word for word.
	foldAt = 75
	keepOf = 25
	// Within a turn everything is folded once less than spareOf percent is
	// left, or spareTokens where a window past smallWindow has more.
	spareOf     = 20
	spareTokens = 20_000
	smallWindow = 200_000
	// outputShare is the least part of the window that is left for a request,
	// one in so many parts being kept for its answer.
	outputShare = 4
)

// reserved is how long an answer of the model may be, when the user lets it
// have most tokens, 0 for as many as lys does.
func reserved(info model.Info, most int) int {
	most = cmp.Or(most, model.DefaultMaxOutput)
	if info.MaxOutput > 0 {
		most = min(most, info.MaxOutput)
	}
	if info.Window > 0 {
		most = min(most, info.Window/outputShare)
	}
	return most
}

// taken is effort when the model takes it, and else what it does on its own.
func taken(info model.Info, effort agentsapi.Effort) agentsapi.Effort {
	if info.Efforts != nil && !slices.Contains(info.Efforts, effort) {
		return agentsapi.EffortDefault
	}
	return effort
}

// budgetOf is how many tokens a request to the model may hold beside an answer
// of most tokens, 0 for unknown.
func budgetOf(info model.Info, most int) int64 {
	if info.Window == 0 {
		return 0
	}
	return int64(min(info.Window-reserved(info, most), maxBudget))
}

// setWindow records how many tokens the session's model takes.
func (t *turn) setWindow(info model.Info) error {
	window := budgetOf(info, t.s.deps.Defaults().MaxOutput)
	if t.session().Window == window {
		return nil
	}
	return t.change(context.WithoutCancel(t.ctx), func(s *agentsapi.Session) { s.Window = window })
}

// used is about how many tokens the next request holds: what the provider
// counted for the last one, and an estimate of what came after it.
func (t *turn) used() int64 {
	for i, m := range slices.Backward(t.history) {
		if m.Kind == agentsapi.KindSummary {
			break
		}
		if m.ID <= t.ageing.at {
			break
		}
		if m.Finish != nil && m.Finish.Usage.Context() > 0 && (t.history[0].Kind != agentsapi.KindSummary || m.ID > t.history[0].ID) {
			return m.Finish.Usage.Context() + estimate(t.history[i+1:])
		}
	}
	return estimate(t.shown()) + estimateSetup(t.setup)
}

func estimateSetup(setup store.Setup) int64 {
	n := 0
	for _, s := range setup.System {
		n += len(s)
	}
	for _, t := range setup.Tools {
		n += len(t.Name) + len(t.Description) + len(fmt.Sprint(t.Schema))
	}
	return int64(n / bytesPerToken)
}

func (t *turn) budget(ctx context.Context) (int64, error) {
	var info model.Info
	err := model.Retry(ctx, model.DefaultRetries, func() (err error) {
		_, info, err = t.s.open(ctx, t.session().Model)
		return err
	}, func(r agentsapi.Retry) { t.phase(agentsapi.PhaseRetrying, &r) })
	return budgetOf(info, t.s.deps.Defaults().MaxOutput), err
}

// fitBetween folds the oldest turns when the session has become long. The
// latest ones stay word for word.
func (t *turn) fitBetween(ctx context.Context) error {
	budget, err := t.budget(ctx)
	if err != nil {
		return err
	}
	if budget == 0 {
		return nil
	}
	t.age(budget)
	if t.used()*100 <= budget*foldAt {
		return nil
	}
	cut := t.cutOldest(budget * keepOf / 100)
	if !t.foldable(cut) {
		return nil
	}
	return t.fold(ctx, cut, hook.Auto)
}

// fitWithin folds everything when a turn has left too little room for its
// next step.
func (t *turn) fitWithin(ctx context.Context) error {
	budget, err := t.budget(ctx)
	if err != nil || budget == 0 {
		return err
	}
	t.age(budget)
	spare := budget * spareOf / 100
	if budget > smallWindow {
		spare = spareTokens
	}
	if budget-t.used() >= spare || !t.foldable(t.cutAll()) {
		return nil
	}
	return t.fold(ctx, t.cutAll(), hook.Auto)
}

// cutOldest is where history is cut for at most keep tokens of the latest
// turns to stay: at a prompt, and at the last one if that alone is longer.
func (t *turn) cutOldest(keep int64) int {
	cut, history := t.asked, t.shown()
	for i := t.asked - 1; i > 0; i-- {
		if estimate(history[i:]) > keep {
			break
		}
		if history[i].Kind.Asks() {
			cut = i
		}
	}
	return cut
}

// cutAll is where history is cut to keep as little as may be: the prompt of
// the turn while nothing answers it yet, else nothing.
func (t *turn) cutAll() int {
	if t.asked == len(t.history)-1 {
		return t.asked
	}
	return len(t.history)
}

// foldedAway is where the prompt of a turn is once a summary stands for it.
const foldedAway = -1

// foldable reports whether there is anything before cut to sum up.
func (t *turn) foldable(cut int) bool {
	return cut > 1 || cut == 1 && t.history[0].Kind != agentsapi.KindSummary
}

// fold replaces what is before cut by a summary, for the model. What is
// stored and shown stays.
func (t *turn) fold(ctx context.Context, cut int, why hook.Trigger, asks ...string) error {
	old, kept := t.history[:cut], t.history[cut:]
	if !t.foldable(cut) {
		return agentsapi.Errorf(agentsapi.CodeTooLarge, "the session holds nothing that could be summed up")
	}
	t.phase(agentsapi.PhaseFolding, nil)
	said, err := t.aside(ctx, hook.Input{Event: hook.PreCompact, Trigger: why})
	if err != nil {
		return err
	}
	if said.Refused != "" && why == hook.Manual {
		return agentsapi.Errorf(agentsapi.CodeHook, "a hook refused the summary: %s", said.Refused)
	}
	m := message(agentsapi.KindSummary)
	m.Keeps = old[len(old)-1].ID + 1
	if len(kept) > 0 {
		m.Keeps = kept[0].ID
	}
	began := t.s.now()
	reply, ref, info, err := t.summarise(ctx, transcript(old), append(asks, said.Context...))
	if err != nil {
		return fmt.Errorf("sum up the session: %w", err)
	}
	text := agentsapi.Message{Parts: reply.Parts}.Text() + t.open(old)
	if t.asked < cut && t.words != "" {
		text += "\n\nThe user's latest message, word for word:\n\n" + t.words
	}
	m.Parts, m.Model, m.Created = agentsapi.Parts{agentsapi.Text{Text: text}}, ref, began
	m.Finish = &agentsapi.Finish{Reason: agentsapi.StopDone, Usage: reply.Usage, Cost: info.Price.Of(reply.Usage), Took: t.since(began)}
	next := append([]store.Message{m}, kept...)
	if err := t.goOn(ctx); err != nil {
		return err
	}
	if err := t.folded(ctx, cut, m, next); err != nil {
		return err
	}
	t.charge(m.Finish.Usage, m.Finish.Cost)
	_, err = t.beside(ctx, hook.Input{Event: hook.PostCompact, Trigger: why, Message: text})
	return err
}

// folded has the session go on from next, which begins with the summary m of
// what was before cut.
func (t *turn) folded(ctx context.Context, cut int, m store.Message, next []store.Message) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	session := t.view.Session
	session.Usage, session.Cost, session.Updated = session.Usage.Plus(m.Finish.Usage), session.Cost+m.Finish.Cost, t.s.now()
	session.Context = estimate(next) + estimateSetup(t.setup)
	stored, err := t.s.deps.Store.AddSummary(context.WithoutCancel(ctx), session, m)
	if err != nil {
		return err
	}
	next[0] = stored
	t.asked = max(foldedAway, t.asked-cut+1)
	t.history = next
	t.outcome.Usage, t.outcome.Cost = t.outcome.Usage.Plus(m.Finish.Usage), t.outcome.Cost+m.Finish.Cost
	t.emit(agentsapi.MessageAdded{Message: stored.Message})
	t.emit(agentsapi.SessionChanged{Session: session})
	return nil
}

// summarise asks the small model for a summary when text fits it, and the
// session's own when it does not or when the small one fails.
func (t *turn) summarise(ctx context.Context, text string, asks []string) (model.Reply, agentsapi.ModelRef, model.Info, error) {
	session := t.session()
	system := append([]string{prompt.Summary}, asks...)
	refs := []agentsapi.ModelRef{session.Small}
	if session.Small != session.Model {
		refs = append(refs, session.Model)
	}
	var errs []error
	for i, ref := range refs {
		reply, info, err := t.s.quick(ctx, ref, system, text, i < len(refs)-1)
		if err == nil {
			return reply, ref, info, nil
		}
		if ctx.Err() != nil {
			return model.Reply{}, ref, info, context.Cause(ctx)
		}
		errs = append(errs, fmt.Errorf("%s: %w", ref, err))
	}
	return model.Reply{}, agentsapi.ModelRef{}, model.Info{}, errors.Join(errs...)
}

// errNoRoom is a text that a model cannot be asked about whole.
var errNoRoom = errors.New("the text is longer than the model takes")

// quick asks a model one thing about a text. When the text is longer than
// the model takes, its beginning is left out, or with whole it is refused.
func (s *Service) quick(ctx context.Context, ref agentsapi.ModelRef, system []string, text string, whole bool) (reply model.Reply, info model.Info, err error) {
	err = model.Retry(ctx, model.DefaultRetries, func() error {
		client, told, err := s.open(ctx, ref)
		if err != nil {
			return err
		}
		info = told
		defaults := s.deps.Defaults()
		if room := budgetOf(info, defaults.MaxOutput) * bytesPerToken * foldAt / 100; room > 0 && int64(len(text)) > room {
			if whole {
				return errNoRoom
			}
			text = "[The beginning is left out.]\n" + strings.ToValidUTF8(text[int64(len(text))-room:], "")
		}
		reply, err = client.Stream(ctx, model.Request{
			System: system, Messages: []model.Message{told2user(text)},
			MaxOutput: reserved(info, defaults.MaxOutput), Effort: taken(info, defaults.Small), Thinking: info.Thinking,
		}, model.Discard{})
		if err == nil && strings.TrimSpace(agentsapi.Message{Parts: reply.Parts}.Text()) == "" {
			return fmt.Errorf("the model answered nothing (%s)", reply.Stop)
		}
		return err
	}, func(agentsapi.Retry) {})
	return reply, info, err
}

// compact folds the whole session because the user asked for it.
func (t *turn) compact(ctx context.Context, instructions string) error {
	if err := t.ready(ctx); err != nil {
		return err
	}
	t.asked = len(t.history)
	if !t.foldable(len(t.history)) {
		return agentsapi.Errorf(agentsapi.CodeInvalid, "the session holds nothing that could be summed up")
	}
	var asks []string
	if instructions = strings.TrimSpace(instructions); instructions != "" {
		asks = append(asks, "The user asks of this summary: "+instructions)
	}
	return t.fold(ctx, len(t.history), hook.Manual, asks...)
}
