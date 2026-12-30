package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	// liveLines is how much of what a call writes shows while it runs, and
	// openLines how much of what it wrote.
	liveLines, openLines = 10, 200
	// earlierName is that of the item that reads what was said before.
	earlierName = "earlier"
)

// item is a piece of what was said.
type item struct {
	name string
	// from is what lines were made from, to be compared.
	from  any
	lines []string
	// text is what is copied of it, and folds that it opens and closes.
	text  string
	folds bool
	// hides is what else it shows once it is open, nil for nothing.
	hides func() string
	// close is that it stands right under the item before it.
	close bool
}

// talk is what was said in a session, as it shows.
type talk struct {
	c     *Client
	items []item
	made  map[string]item
	// lines are those of all items, and at where each begins in them.
	lines []string
	at    []int
	// opened are the items that show all of themselves.
	opened map[string]bool
	chosen int
	// up is how many lines are below those that show, and height how many show.
	up, height int
}

// look is what an item is made of besides what it tells.
type look struct {
	wide int
	open bool
}

// lay makes the lines of what was said.
func (t *talk) lay() {
	if t.c.seen == nil {
		return
	}
	v := t.c.seen
	chosen := ""
	if t.chosen < len(t.items) {
		chosen = t.items[t.chosen].name
	}
	was := t.made
	t.items, t.made = nil, map[string]item{}
	if v.Earlier {
		t.add(was, item{name: earlierName, folds: true}, nil, func() []string { return []string{quiet.Render(locale.T().Get("agents-earlier"))} })
	}
	calls := v.CallsIn(v.Messages)
	var run []desk.Called
	flush := func() {
		t.addCalls(was, run)
		run = nil
	}
	for _, m := range v.Messages {
		if m.Kind.Hidden() || m.Kind == agentsapi.KindResults {
			continue
		}
		if m.Kind != agentsapi.KindAnswer {
			flush()
			t.addSaid(was, m)
			continue
		}
		for i, p := range m.Parts {
			if c, ok := p.(agentsapi.Call); ok {
				run = append(run, calls.Of(c))
				continue
			}
			t.addPart(was, fmt.Sprintf("%d.%d", m.ID, i), p, v.Grows(m, i), flush)
		}
		if text := desk.EndedEarly(m.Finish); text != "" {
			flush()
			t.add(was, item{name: fmt.Sprintf("%d.end", m.ID)}, text, func() []string { return t.quietly(text) })
		}
	}
	flush()
	if failed := v.Session.Failed; failed != nil && v.Turn == nil {
		text := failed.Error()
		t.add(was, item{name: "failed", text: text}, text, func() []string { return painted(wrong, wrapped(plain(text), t.c.inside())) })
	}
	lines := len(t.lines)
	t.lines, t.at = nil, nil
	for i, it := range t.items {
		if i > 0 && !it.close {
			t.lines = append(t.lines, "")
		}
		t.at = append(t.at, len(t.lines))
		t.lines = append(t.lines, it.lines...)
	}
	if t.up > 0 {
		t.up = max(0, t.up+len(t.lines)-lines)
	}
	t.chosen = max(0, slices.IndexFunc(t.items, func(it item) bool { return it.name == chosen }))
}

// add adds an item, with the lines it had while it tells the same.
func (t *talk) add(was map[string]item, it item, from any, lines func() []string) {
	it.from = struct {
		look
		from any
	}{look{t.c.inside(), t.opened[it.name]}, from}
	if had, ok := was[it.name]; ok && had.from == it.from {
		it.lines = had.lines
	} else {
		it.lines = lines()
	}
	t.made[it.name] = it
	t.items = append(t.items, it)
}

func (t *talk) quietly(text string) []string {
	return painted(quiet, wrapped(plain(text), t.c.inside()))
}

func painted(look lipgloss.Style, lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = look.Render(line)
	}
	return out
}

// before has prefix stand before each of the lines.
func before(prefix string, lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prefix + line
	}
	return out
}

// addSaid adds what the user or another session said.
func (t *talk) addSaid(was map[string]item, m agentsapi.Message) {
	var said, files []string
	by := ""
	for _, p := range m.Parts {
		switch p := p.(type) {
		case agentsapi.Text:
			said = append(said, p.Text)
		case agentsapi.Said:
			by = locale.T().Get("agents-peer-said", i18n.Str("session", p.By.Title))
			said = append(said, p.Text)
		case agentsapi.File:
			files = append(files, desk.FileName(p))
		}
	}
	text, names := strings.Join(said, "\n\n"), strings.Join(files, between)
	t.add(was, item{name: fmt.Sprint(m.ID), text: text}, [3]string{text, names, by}, func() []string {
		var out []string
		wide := t.c.inside() - lipgloss.Width(bar)
		if by != "" {
			out = painted(quiet, wrapped(plain(by), wide))
		}
		if strings.TrimSpace(text) != "" {
			out = append(out, wrapped(plain(strings.TrimSpace(text)), wide)...)
		}
		if names != "" {
			out = append(out, painted(quiet, wrapped(plain(names), wide))...)
		}
		return before(marked.Render(bar), out)
	})
}

// addPart adds a part of an answer, after the calls before it, which flush
// adds.
func (t *talk) addPart(was map[string]item, name string, p agentsapi.Part, grows bool, flush func()) {
	switch p := p.(type) {
	case agentsapi.Text:
		if strings.TrimSpace(p.Text) == "" {
			return
		}
		flush()
		t.add(was, item{name: name, text: p.Text}, p, func() []string { return prose(p.Text, t.c.inside(), t.c.code) })
	case agentsapi.Reasoning:
		if !grows && strings.TrimSpace(p.Text) == "" {
			return
		}
		flush()
		t.add(was, item{name: name, text: p.Text, folds: true}, struct {
			agentsapi.Reasoning
			grows bool
		}{p, grows}, func() []string {
			out := []string{quiet.Render(desk.Thought(p.Took, grows))}
			if t.opened[name] {
				out = append(out, painted(quiet, before(tab, wrapped(plain(p.Text), t.c.inside()-len(tab))))...)
			}
			return out
		})
	case agentsapi.File:
		flush()
		text := desk.FileName(p)
		t.add(was, item{name: name}, text, func() []string { return t.quietly(text) })
	}
}

// addCalls adds calls in a row. Many finished ones have one line stand for
// them.
func (t *talk) addCalls(was map[string]item, run []desk.Called) {
	first := len(t.items)
	for len(run) > 0 {
		n := slices.IndexFunc(run, func(c desk.Called) bool { return !c.Done() })
		if n < 0 {
			n = len(run)
		}
		done, in := run[:n], ""
		if n >= desk.FewestSteps {
			all, steps := done, desk.StepsOf(done)
			name := "steps." + string(done[0].Call.ID)
			t.add(was, item{name: name, folds: true, hides: func() string { return saidByAll(all) }}, steps, func() []string {
				return []string{t.callLine(steps.Did, steps.Added, steps.Removed, "", false)}
			})
			if in = tab; !t.opened[name] {
				done = nil
			}
		}
		for _, c := range done {
			t.addCall(was, c, in)
		}
		if n < len(run) {
			t.addCall(was, run[n], "")
			n++
		}
		run = run[n:]
	}
	for i := first + 1; i < len(t.items); i++ {
		t.items[i].close = true
	}
}

// addCall adds a call that stands in by in.
func (t *talk) addCall(was map[string]item, c desk.Called, in string) {
	name := "call." + string(c.Call.ID)
	of := struct {
		call              agentsapi.Call
		live              agentsapi.LiveOutput
		in, end           string
		answered, already bool
	}{c.Call, c.Live, in, c.End(), c.Result != nil, c.Runs}
	command := c.Command()
	t.add(was, item{name: name, text: cmp.Or(command, c.Action()), folds: true, hides: func() string { return saidBy(c) }}, of, func() []string {
		words, d := c.Action(), agentsapi.Detail{}
		if command != "" {
			words = "$ " + command
		}
		if c.Result != nil {
			d = c.Result.Detail
		}
		bad := c.Result != nil && c.Result.Status == agentsapi.StatusFailed || d.Exit != nil && *d.Exit != 0
		out := []string{in + t.callLine(words, d.Added, d.Removed, c.End(), bad)}
		wide := t.c.inside() - len(in) - len(tab)
		switch {
		case c.Result == nil && c.Live.Text != "":
			lines := wrapped(strings.TrimRight(output(c.Live.Text), "\n"), wide)
			out = append(out, before(in+tab, painted(quiet, lines[max(0, len(lines)-liveLines):]))...)
		case t.opened[name]:
			out = append(out, before(in+tab, callBody(c, words, wide))...)
		}
		return out
	})
}

// saidBy is what a call says once it is open.
func saidBy(c desk.Called) string {
	if c.Result == nil {
		return c.Live.Text
	}
	return c.Result.Text + "\n" + c.Result.Detail.Diff
}

func saidByAll(calls []desk.Called) string {
	var out strings.Builder
	for _, c := range calls {
		fmt.Fprintln(&out, c.Command(), c.Action())
		fmt.Fprintln(&out, saidBy(c))
	}
	return out.String()
}

// callLine tells of what was done in one line.
func (t *talk) callLine(words string, plus, minus int, end string, bad bool) string {
	first, _, _ := strings.Cut(words, "\n")
	var ends []string
	if plus+minus > 0 {
		ends = append(ends, changedLines(plus, minus))
	}
	if end != "" {
		how := quiet
		if bad {
			how = wrong
		}
		ends = append(ends, how.Render(plain(end)))
	}
	after := strings.Join(ends, between)
	room := t.c.inside() - 2*len(tab)
	if after != "" {
		after = between + after
	}
	return quiet.Render(short(plain(first), room-lipgloss.Width(after))) + after
}

func changedLines(plus, minus int) string {
	return added.Render(fmt.Sprintf("+%d", plus)) + " " + removed.Render(fmt.Sprintf("−%d", minus))
}

// callBody is what a call did in full: all of what it was, and what came of
// it.
func callBody(c desk.Called, words string, wide int) []string {
	var out []string
	if strings.Contains(words, "\n") {
		out = append(out, wrapped(plain(words), wide)...)
	}
	r := c.Result
	if r == nil {
		return out
	}
	if r.Detail.Diff != "" {
		out = append(out, patch(r.Detail.Diff, wide)...)
	}
	if text := strings.TrimRight(output(r.Text), "\n"); text != "" && (r.Detail.Diff == "" || r.Status.Failed()) {
		out = append(out, wrapped(text, wide)...)
	}
	for _, f := range r.Files {
		out = append(out, quiet.Render(plain(desk.FileName(f))))
	}
	for _, h := range r.Detail.Hooks {
		out = append(out, painted(quiet, wrapped(plain(desk.HookSays(h)), wide))...)
	}
	if len(out) == 0 {
		out = []string{quiet.Render(locale.T().Get("agents-call-empty"))}
	}
	return firstOf(out, openLines)
}

// firstOf are the first lines, no more than most, and how many others there
// are.
func firstOf(lines []string, most int) []string {
	over := len(lines) - most
	if over <= 0 {
		return lines
	}
	return append(slices.Clone(lines[:most]), quiet.Render(locale.T().Get("agents-back-more", i18n.Int("count", int64(over)))))
}

// view are the lines that show of what was said, height with those over it.
func (t *talk) view(height int) []string {
	c := t.c
	head := []string{""}
	if c.seen != nil {
		head = []string{indented(c.heading()), ""}
	}
	t.height = max(0, height-len(head))
	t.up = max(0, min(t.up, len(t.lines)-t.height))
	from := max(0, len(t.lines)-t.height-t.up)
	marks := map[int]bool{}
	if c.focus == onList && t.chosen < len(t.at) {
		marks[t.at[t.chosen]] = true
	}
	out, query := head, ""
	if c.finder != nil {
		query = folded(c.finder.query)
	}
	for i, line := range t.lines[from:min(len(t.lines), from+t.height)] {
		out = append(out, listed(lit(line, query), marks[from+i]))
	}
	return append(out, slices.Repeat([]string{""}, max(0, height-len(out)))...)
}

// heading tells which session it is, where it works and how full it is.
func (c *Client) heading() string {
	t, s, wide := locale.T(), c.seen.Session, c.inside()
	place := c.projects.NameOf(s)
	if s.Worktree != nil {
		place = joined(place, t.Get("agents-copy-on", i18n.Str("branch", s.Worktree.Branch)))
	}
	if s.Window > 0 && s.Context > 0 {
		full := t.Get("agents-context-full", i18n.Str("percent", t.Integer(s.Context*100/s.Window)))
		if lipgloss.Width(joined(place, full)) <= wide/2 {
			place = joined(place, full)
		}
	}
	end := quiet.Render(short(plain(place), wide*2/3))
	return spread(strong.Render(short(oneLine(desk.Title(s)), wide-lipgloss.Width(end)-len(between))), end, wide)
}

// scroll goes up by lines.
func (t *talk) scroll(lines int) { t.up = max(0, min(t.up+lines, len(t.lines)-t.height)) }

func (t *talk) chooseLast() { t.choose(len(t.items) - 1) }

// choose has the keyboard on an item, which then shows.
func (t *talk) choose(i int) {
	t.chosen = max(0, min(i, len(t.items)-1))
	if t.chosen >= len(t.at) {
		return
	}
	first, last := t.at[t.chosen], t.at[t.chosen]+len(t.items[t.chosen].lines)
	from := max(0, len(t.lines)-t.height-t.up)
	switch {
	case first < from || last-first > t.height:
		t.up = max(0, len(t.lines)-t.height-first)
	case last > from+t.height:
		t.up = max(0, len(t.lines)-last)
	}
}

// showLine has a line show, about the middle where it did not.
func (t *talk) showLine(line int) {
	if from := max(0, len(t.lines)-t.height-t.up); line < from || line >= from+t.height {
		t.up = max(0, min(len(t.lines)-line-t.height/2, len(t.lines)-t.height))
	}
}

func (t *talk) pressed(k tea.KeyPressMsg) tea.Cmd {
	if len(t.items) == 0 {
		return t.c.writes(k)
	}
	it := t.items[t.chosen]
	switch k.String() {
	case "up":
		t.choose(t.chosen - 1)
	case "down":
		if t.chosen == len(t.items)-1 {
			t.c.focus, t.up = onField, 0
			return nil
		}
		t.choose(t.chosen + 1)
	case "home":
		t.choose(0)
	case "end":
		t.chooseLast()
	case "esc":
		t.c.focus, t.up = onField, 0
	case "enter", "space":
		switch {
		case it.name == earlierName:
			return t.readEarlier()
		case it.folds:
			t.opened[it.name] = !t.opened[it.name]
			t.lay()
			t.choose(t.chosen)
		}
	case "ctrl+y":
		if it.text != "" {
			return tea.Batch(tea.SetClipboard(it.text), t.c.say(locale.T().Get("agents-copied"), nil))
		}
	default:
		if k.Text != "" {
			return t.c.writes(k)
		}
	}
	return nil
}

func (t *talk) hints() []hint {
	var out []hint
	if t.chosen < len(t.items) {
		it := t.items[t.chosen]
		switch {
		case it.folds && t.opened[it.name]:
			out = append(out, hint{"Enter", "agents-close"})
		case it.folds:
			out = append(out, hint{"Enter", "agents-open"})
		}
		if it.text != "" {
			out = append(out, hint{"Ctrl+Y", "agents-copy"})
		}
	}
	return out
}

// readEarlier reads the messages before those that show.
func (t *talk) readEarlier() tea.Cmd {
	c, held := t.c, t.c.held
	req, ok := held.Before()
	if !ok {
		return nil
	}
	return call(c, func(ctx context.Context) ([]agentsapi.Message, error) { return c.cfg.Service.Messages(ctx, req) }, func(messages []agentsapi.Message, err error) tea.Cmd {
		switch {
		case held != c.held:
			return nil
		case err != nil:
			return c.failed("agents-earlier-failed", err)
		}
		held.Precede(req, messages)
		return c.show(held.Now())
	})
}
