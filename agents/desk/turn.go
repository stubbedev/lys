package desk

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

// EndedEarly tells of an answer that ended before it was done, "" for any
// other.
func EndedEarly(f *agentsapi.Finish) string {
	if f == nil {
		return ""
	}
	switch f.Reason {
	case agentsapi.StopLength:
		return locale.T().Get("agents-stopped-length")
	case agentsapi.StopDeclined:
		return locale.T().Get("agents-stopped-declined")
	case agentsapi.StopCancelled:
		return locale.T().Get("agents-stopped")
	case agentsapi.StopInterrupted:
		return locale.T().Get("agents-stopped-interrupted")
	case agentsapi.StopDone, agentsapi.StopTools, agentsapi.StopError:
	}
	return ""
}

// Pulse is what goes on in the session: what its turn is at, how long it has
// taken and how much it wrote, or that nobody knows. It is "" where nothing
// goes on, or the user is asked.
func (v *Seen) Pulse(now time.Time) string {
	switch {
	case v.Turn == nil:
		return ""
	case v.Away:
		return locale.T().Get("agents-lost")
	case v.Asks() > 0:
		return ""
	}
	return AtWorkFor(&v.View, now)
}

// AtWorkFor is what the turn of v is at, how long it has taken and how much it
// wrote.
func AtWorkFor(v *agentsapi.View, now time.Time) string {
	t := locale.T()
	said := []string{goesOn(v)}
	if took := Duration(now.Sub(v.Turn.Started)); !v.Turn.Started.IsZero() && took != "" {
		said = append(said, took)
	}
	if wrote := wroteSince(v); wrote > 0 {
		said = append(said, tokensInShort(t, wrote))
	}
	return strings.Join(said, " · ")
}

// goesOn is what the turn of v is at.
func goesOn(v *agentsapi.View) string {
	t := locale.T()
	switch v.Turn.Phase {
	case agentsapi.PhaseRetrying:
		return t.Get("agents-retrying", i18n.Str("why", v.Turn.Retry.Reason))
	case agentsapi.PhaseFolding:
		return t.Get("agents-folding")
	case agentsapi.PhaseJudging:
		return t.Get("agents-judging")
	case agentsapi.PhaseRewinding, agentsapi.PhaseTools, agentsapi.PhaseAnswering:
	}
	return t.Get("agents-works")
}

// tokensInShort is n tokens, in thousands from the first on.
func tokensInShort(t *i18n.Loader, n int64) string {
	if n < 1000 {
		return t.Get("agents-tokens", i18n.Str("count", t.Integer(n)))
	}
	return t.Get("agents-tokens-thousands", i18n.Str("count", t.Decimal(float64(n)/1000, 1)))
}

// wroteSince is how many tokens the model wrote in the turn of v.
func wroteSince(v *agentsapi.View) (n int64) {
	for _, m := range slices.Backward(v.Messages) {
		if m.Kind == agentsapi.KindPrompt {
			break
		}
		if m.Finish != nil {
			n += m.Finish.Usage.Output
		}
	}
	return n
}

// Thought is what is said over what a model thought.
func Thought(took time.Duration, grows bool) string {
	t := locale.T()
	if grows {
		return t.Get("agents-thinking")
	}
	if d := Duration(took); d != "" {
		return t.Get("agents-thought-for", i18n.Str("time", d))
	}
	return t.Get("agents-thought")
}

// Duration is d in seconds and minutes, "" for less than a second.
func Duration(d time.Duration) string {
	t := locale.T()
	whole := int64(d.Round(time.Second) / time.Second)
	seconds := t.WithUnit(t.Integer(whole%60), "s")
	switch {
	case whole == 0:
		return ""
	case whole < 60:
		return seconds
	}
	return t.WithUnit(t.Integer(whole/60), "min") + " " + seconds
}
