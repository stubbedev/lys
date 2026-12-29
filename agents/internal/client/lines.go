package client

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	uidoc "github.com/stubbedev/lys/ui/document"
)

// transcriptClass is that of the widgets of a conversation.
const transcriptClass = "agents-chat"

// The kinds of what stands in a conversation, which style it.
const (
	kindPrompt     = string(agentsapi.KindPrompt)
	kindPeer       = string(agentsapi.KindPeer)
	kindAnswer     = string(agentsapi.KindAnswer)
	kindThought    = "thought"
	kindCall       = "deed"
	kindCallFailed = "deed-failed"
	kindFailed     = string(agentsapi.StatusFailed)
	kindState      = "state"
)

// liveLines is how many lines of what a command writes show while it runs.
const liveLines = 10

// said is a piece of a message, and whether it is still written.
type said struct {
	part    agentsapi.Part
	kind    agentsapi.Kind
	growing bool
}

// called is a tool call as far as it is.
type called struct {
	call agentsapi.Call
	// result is nil until there is one, and live what it wrote until then.
	result *agentsapi.Result
	live   agentsapi.LiveOutput
	// runs is that it is still to have a result, and waits that the user is
	// asked about it.
	runs, waits bool
	// tight is that it follows another.
	tight bool
}

const (
	// quietSteps is how many finished calls in a row still show one by one.
	quietSteps = 3
	// stepsPrefix begins the name of a group of more, which goes on with that
	// of the first.
	stepsPrefix = "steps."
)

// steps is a group of calls, and whether each of them shows.
type steps struct {
	count int
	open  bool
}

func (s steps) section() uidoc.SectionSpec {
	return uidoc.SectionSpec{Kind: kindCall, Folded: !s.open, Summary: words(locale.T().Get("agents-steps", i18n.Int("count", int64(s.count))))}
}

// done reports a call that went well, which nobody has to look at.
func (c called) done() bool {
	return c.result != nil && c.result.Status == agentsapi.StatusOK && (c.result.Detail.Exit == nil || *c.result.Detail.Exit == 0)
}

// grouped has one line stand for many finished calls in a row, with each of
// them under it in a group that opens tells is open.
func grouped(items []transcript.Item, opens func(name string) bool) []transcript.Item {
	var out []transcript.Item
	for len(items) > 0 {
		n := slices.IndexFunc(items, func(it transcript.Item) bool {
			c, ok := it.Of.(called)
			return !ok || !c.done()
		})
		if n < 0 {
			n = len(items)
		}
		run := items[:n]
		if n > quietSteps {
			name := stepsPrefix + run[0].Name
			group := steps{count: n, open: opens(name)}
			out = append(out, transcript.Item{Name: name, Of: group, Section: group.section})
			if !group.open {
				run = nil
			}
			for i := range run {
				if c, ok := run[i].Of.(called); ok {
					c.tight = true
					run[i].Of, run[i].Section = c, c.section
				}
			}
		}
		out = append(out, run...)
		if n < len(items) {
			out = append(out, items[n])
			n++
		}
		items = items[n:]
	}
	return out
}

// transcriptItems are what shows of a session, in order, with the groups of
// calls open that opens tells.
func transcriptItems(v *agentsapi.View, opens func(name string) bool) []transcript.Item {
	results := map[agentsapi.CallID]*agentsapi.Result{}
	for _, m := range v.Messages {
		for _, p := range m.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				results[r.Call] = &r
			}
		}
	}
	waits := map[agentsapi.CallID]bool{}
	for _, a := range v.Approvals {
		waits[a.Call] = true
	}
	var out []transcript.Item
	afterCall := false
	add := func(name string, of any, section func() uidoc.SectionSpec) {
		_, afterCall = of.(called)
		out = append(out, transcript.Item{Name: name, Of: of, Section: section})
	}
	for _, m := range v.Messages {
		if m.Kind.Hidden() || m.Kind == agentsapi.KindResults {
			continue
		}
		for i, p := range m.Parts {
			name := fmt.Sprintf("%d.%d", m.ID, i)
			growing := m.Kind == agentsapi.KindAnswer && m.Finish == nil && v.Turn != nil && i == len(m.Parts)-1
			if c, ok := p.(agentsapi.Call); ok {
				one := called{call: c, result: results[c.ID], live: v.Output[c.ID], waits: waits[c.ID], tight: afterCall}
				one.runs = one.result == nil && v.Turn != nil && !c.Incomplete
				add(name, one, one.section)
				continue
			}
			one := said{part: p, kind: m.Kind, growing: growing}
			if one.shows() {
				add(name, one, one.section)
			}
		}
		if text := endedEarly(m.Finish); text != "" {
			add(fmt.Sprintf("%d.end", m.ID), text, stateSection(text))
		}
	}
	if failed := v.Session.Failed; failed != nil && v.Turn == nil {
		text := failed.Error()
		add(kindFailed, text, func() uidoc.SectionSpec {
			return uidoc.SectionSpec{Kind: kindFailed, Blocks: []uidoc.Block{transcript.Plain(text)}}
		})
	}
	if text := goesOn(v); text != "" {
		add(kindState, text, stateSection(text))
	}
	return grouped(out, opens)
}

func stateSection(text string) func() uidoc.SectionSpec {
	return func() uidoc.SectionSpec {
		return uidoc.SectionSpec{Kind: kindState, Blocks: []uidoc.Block{uidoc.Note{Text: text}}}
	}
}

// goesOn is what a turn does that nothing else in the conversation tells of,
// "" for none.
func goesOn(v *agentsapi.View) string {
	if v.Turn == nil {
		return ""
	}
	t := locale.T()
	switch v.Turn.Phase {
	case agentsapi.PhaseRetrying:
		return t.Get("agents-retrying", i18n.Str("why", v.Turn.Retry.Reason))
	case agentsapi.PhaseFolding:
		return t.Get("agents-folding")
	case agentsapi.PhaseRewinding, agentsapi.PhaseTools:
		return ""
	case agentsapi.PhaseAnswering:
	}
	if n := len(v.Messages); n > 0 {
		if last := v.Messages[n-1]; last.Kind == agentsapi.KindAnswer && last.Finish == nil && len(last.Parts) > 0 {
			return ""
		}
	}
	return t.Get("agents-works")
}

// endedEarly tells of an answer that ended before it was done, "" for any
// other.
func endedEarly(f *agentsapi.Finish) string {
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

// shows reports whether there is anything of it to see.
func (s said) shows() bool {
	switch p := s.part.(type) {
	case agentsapi.Text:
		return strings.TrimSpace(p.Text) != ""
	case agentsapi.Reasoning:
		return s.growing || strings.TrimSpace(p.Text) != ""
	}
	return true
}

func (s said) section() uidoc.SectionSpec {
	t := locale.T()
	switch p := s.part.(type) {
	case agentsapi.Reasoning:
		spec := uidoc.SectionSpec{Kind: kindThought, Folded: true, Summary: words(t.Get("agents-thinking")), Blocks: preview.ProseBlocks(p.Text)}
		if !s.growing {
			spec.Summary = words(t.Get("agents-thought"))
			if took := duration(t, p.Took); took != "" {
				spec.Summary = words(t.Get("agents-thought-for", i18n.Str("time", took)))
			}
		}
		return spec
	case agentsapi.Said:
		return uidoc.SectionSpec{Kind: kindPeer, Blocks: append([]uidoc.Block{
			uidoc.Note{Text: t.Get("agents-peer-said", i18n.Str("session", p.By.Title))},
		}, transcript.Typed(p.Text)...)}
	case agentsapi.File:
		return s.styled(fileBlock(p))
	case agentsapi.Text:
		if s.kind == agentsapi.KindAnswer {
			return s.styled(preview.ProseBlocks(p.Text)...)
		}
		return s.styled(transcript.Typed(p.Text)...)
	default:
		panic(fmt.Sprintf("agents: a %s part shows as a call", p.PartKind()))
	}
}

func (s said) styled(blocks ...uidoc.Block) uidoc.SectionSpec {
	if s.kind == agentsapi.KindAnswer {
		return uidoc.SectionSpec{Kind: kindAnswer, Blocks: blocks}
	}
	return uidoc.SectionSpec{Kind: kindPrompt, Hug: true, Blocks: blocks}
}

func fileBlock(f agentsapi.File) uidoc.Block {
	name := f.Name
	if mediatype.IsImage(f.MIME) {
		if name == "" {
			name = locale.T().Get("agents-picture")
		}
		return uidoc.Picture{Destination: urischeme.DataURL(f.MIME, f.Data), Text: words(name)}
	}
	if name == "" {
		name = f.MIME
	}
	return uidoc.Note{Text: locale.T().Get("agents-file", i18n.Str("name", name))}
}

func words(text string) uidoc.Inline { return uidoc.Inline{{Text: text}} }

// action is what the call does, as the user is told; the name of the tool
// until that is known.
func (c called) action() string {
	action := c.live.Action
	if c.result != nil {
		action = c.result.Detail.Action
	}
	if action == "" {
		return c.call.Tool
	}
	return action
}

func (c called) section() uidoc.SectionSpec {
	action := c.action()
	first, _, more := strings.Cut(action, "\n")
	spec := uidoc.SectionSpec{Kind: kindCall, Tight: c.tight, Folded: true, Summary: words(first)}
	if end := c.end(); end != "" {
		spec.Summary = append(spec.Summary, uidoc.Run{Text: " · " + end})
	}
	if more {
		spec.Blocks = append(spec.Blocks, uidoc.Code{Text: action})
	}
	switch {
	case c.result != nil:
		if c.result.Status == agentsapi.StatusFailed {
			spec.Kind = kindCallFailed
		}
		spec.Blocks = append(spec.Blocks, resultBlocks(*c.result)...)
	case c.live.Text != "":
		spec.Folded = false
		spec.Blocks = append(spec.Blocks, uidoc.Code{Text: lastLines(c.live.Text, liveLines)})
	}
	if len(spec.Blocks) == 0 {
		spec.Blocks = []uidoc.Block{uidoc.Note{Text: locale.T().Get("agents-call-empty")}}
	}
	return spec
}

// end is how the call went, or what holds it up; "" where there is nothing
// to tell.
func (c called) end() string {
	t := locale.T()
	switch {
	case c.waits:
		return t.Get("agents-waits")
	case c.runs:
		return t.Get("agents-call-runs")
	case c.result == nil:
		return t.Get("agents-call-never")
	}
	d := c.result.Detail
	switch c.result.Status {
	case agentsapi.StatusDenied:
		return t.Get("agents-call-denied")
	case agentsapi.StatusCancelled:
		return t.Get("agents-call-cancelled")
	case agentsapi.StatusUnknown:
		return t.Get("agents-call-unknown")
	case agentsapi.StatusOK, agentsapi.StatusFailed:
	}
	switch {
	case d.Exit != nil && *d.Exit != 0:
		return t.Get("agents-call-exit", i18n.Int("status", int64(*d.Exit)))
	case c.result.Status == agentsapi.StatusFailed:
		return t.Get("agents-failed")
	case d.Added > 0 || d.Removed > 0:
		return fmt.Sprintf("+%s −%s", t.Integer(int64(d.Added)), t.Integer(int64(d.Removed)))
	}
	return ""
}

func resultBlocks(r agentsapi.Result) []uidoc.Block {
	t := locale.T()
	var out []uidoc.Block
	pieces, err := diff.ReadUnified(r.Detail.Diff)
	switch {
	case err != nil:
		out = append(out, uidoc.Code{Text: r.Detail.Diff, Language: "diff"})
	case len(pieces) > 0:
		out = append(out, uidoc.Diff{Path: r.Detail.Path, Pieces: pieces})
	}
	if r.Text != "" && (len(out) == 0 || r.Status.Failed()) {
		out = append(out, uidoc.Code{Text: strings.TrimRight(r.Text, "\n")})
	}
	for _, f := range r.Files {
		out = append(out, fileBlock(f))
	}
	for _, h := range r.Detail.Hooks {
		out = append(out, uidoc.Note{Text: t.Get("agents-hook-"+string(h.Outcome), i18n.Str("hook", h.Name), i18n.Str("text", h.Text))})
	}
	return out
}

// lastLines are the last n lines of text.
func lastLines(text string, n int) string {
	lines := slices.Collect(strings.Lines(strings.TrimRight(text, "\n")))
	return strings.Join(lines[max(0, len(lines)-n):], "")
}

// duration is d in seconds and minutes, "" for less than a second.
func duration(t *i18n.Loader, d time.Duration) string {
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
