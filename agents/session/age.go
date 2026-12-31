package session

import (
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/store"
)

const (
	// ageAt, in percent of the budget, is how full it is before what is old
	// is sent shortened, and ageFor how much that must free.
	ageAt  = 50
	ageFor = 10
	// An old result past longResult is left out, and an old answer past
	// longAnswer is cut to shownOfAnswer.
	longResult    = 300
	longAnswer    = 6_000
	shownOfAnswer = 2_000
)

// ageing is which messages the model is sent shortened. It moves seldom, as
// each move makes the provider read the whole request again.
type ageing struct {
	// Results before results are left out, and what was said before said is
	// shortened: the turn that ran when they moved is not.
	results, said agentsapi.MessageID
	// at is the last message there was when it moved: what the provider
	// counted until then no longer holds.
	at agentsapi.MessageID
}

// shorten is history as the model is sent it. What is stored stays whole.
func (a ageing) shorten(history []store.Message) []store.Message {
	if a.results == 0 {
		return history
	}
	out := make([]store.Message, len(history))
	for i, m := range history {
		out[i] = a.of(m)
	}
	return out
}

func (a ageing) of(m store.Message) store.Message {
	switch {
	case m.Kind == agentsapi.KindAnswer && m.ID < a.said && slices.ContainsFunc(m.Parts, isLong):
		m.Parts = mapped(m.Parts, cutAnswer)
		m.Sent = nil
	case (m.Kind.Asks() || m.Kind == agentsapi.KindCommand) && m.ID < a.said, m.Kind == agentsapi.KindResults && m.ID < a.results:
		m.Parts = mapped(m.Parts, stub)
	}
	return m
}

func mapped(parts agentsapi.Parts, do func(agentsapi.Part) agentsapi.Part) agentsapi.Parts {
	out := make(agentsapi.Parts, len(parts))
	for i, p := range parts {
		out[i] = do(p)
	}
	return out
}

func isLong(p agentsapi.Part) bool {
	t, ok := p.(agentsapi.Text)
	return ok && len(t.Text) > longAnswer
}

// cutAnswer is p itself unless it is a long text.
func cutAnswer(p agentsapi.Part) agentsapi.Part {
	t, ok := p.(agentsapi.Text)
	if !ok || !isLong(t) {
		return p
	}
	return agentsapi.Text{Text: fmt.Sprintf("%s\n[The rest of this answer, %d bytes in all, is no longer shown.]", beginning(t.Text, shownOfAnswer), len(t.Text))}
}

func stub(p agentsapi.Part) agentsapi.Part {
	switch p := p.(type) {
	case agentsapi.File:
		if p.IsPicture() {
			return agentsapi.Text{Text: fmt.Sprintf("[The picture %s is no longer shown.]", p.Name)}
		}
	case agentsapi.Ran:
		if len(p.Output) > longResult {
			p.Output = fmt.Sprintf("[This output, %d bytes, is no longer shown.]", len(p.Output))
		}
		return p
	case agentsapi.Result:
		if len(p.Text) > longResult {
			p.Text = fmt.Sprintf("[This result, %d bytes, is no longer shown. If you need it, look again.]", len(p.Text))
			if p.Detail.Spilled != "" {
				p.Text += " It is in " + p.Detail.Spilled + "."
			}
		}
		if len(p.Files) > 0 {
			p.Text += "\n[Its pictures are no longer shown.]"
			p.Files = nil
		}
		return p
	}
	return p
}

// age shortens what is old once the budget is half full, when that frees
// enough to be worth it. The latest messages stay whole, and so does what the
// model has not answered yet.
func (t *turn) age(budget int64) {
	if t.used()*100 <= budget*ageAt {
		return
	}
	first := len(t.history)
	for i, m := range slices.Backward(t.history) {
		if m.Kind == agentsapi.KindAnswer {
			first = i
			break
		}
	}
	if first == len(t.history) {
		return
	}
	for kept := estimate(t.history[first:]); first > 0; first-- {
		if kept += estimate(t.history[first-1 : first]); kept > budget*keepOf/100 {
			break
		}
	}
	if first == 0 {
		return
	}
	next := ageing{results: t.history[first].ID, at: t.history[len(t.history)-1].ID, said: t.ageing.said}
	if t.asked > 0 {
		next.said = min(next.results, t.history[t.asked].ID)
	}
	if freed := estimate(t.shown()) - estimate(next.shorten(t.history)); freed*100 < budget*ageFor {
		return
	}
	t.ageing = next
}

// shown is the history as the model is sent it.
func (t *turn) shown() []store.Message { return t.ageing.shorten(t.history) }

// maxOpenFiles is how many files a summary names.
const maxOpenFiles = 20

// open is what the service knows to be under way when old is folded, for the
// summary: a model may have left it out.
func (t *turn) open(old []store.Message) string {
	t.mu.Lock()
	todos, jobs := t.view.Session.Todos, slices.Clone(t.view.Jobs)
	t.mu.Unlock()
	var out strings.Builder
	list := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&out, "\n\n%s:\n- %s", title, strings.Join(lines, "\n- "))
		}
	}
	var left, running []string
	for _, todo := range todos {
		if todo.Status != agentsapi.TodoCompleted {
			left = append(left, fmt.Sprintf("%s (%s)", todo.Text, todo.Status))
		}
	}
	for _, j := range jobs {
		if j.Ended.IsZero() {
			running = append(running, fmt.Sprintf("%s: %s", j.ID, beginning(j.Command, longResult)))
		}
	}
	list("Todos that are left", left)
	list("Jobs that still run", running)
	list("Files read or changed last", filesOf(old))
	return out.String()
}

// filesOf are the files that the calls of messages read or changed, the
// latest first.
func filesOf(messages []store.Message) []string {
	var paths []string
	changed := map[string]bool{}
	for _, m := range slices.Backward(messages) {
		for _, p := range slices.Backward(m.Parts) {
			r, ok := p.(agentsapi.Result)
			if !ok || r.Status != agentsapi.StatusOK || r.Detail.Path == "" {
				continue
			}
			if !slices.Contains(paths, r.Detail.Path) {
				if len(paths) == maxOpenFiles {
					continue
				}
				paths = append(paths, r.Detail.Path)
			}
			changed[r.Detail.Path] = changed[r.Detail.Path] || r.Detail.Added+r.Detail.Removed > 0
		}
	}
	for i, path := range paths {
		if changed[path] {
			paths[i] += " (changed)"
		}
	}
	return paths
}
