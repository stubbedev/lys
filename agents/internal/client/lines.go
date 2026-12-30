package client

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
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
	kindStep       = "part-of-run"
	kindCallFailed = "deed-failed"
	kindFailed     = string(agentsapi.StatusFailed)
	kindState      = "state"
	kindPictures   = "pictures"
	kindActions    = "about"
)

// liveLines is how many lines of what a command writes show while it runs.
const liveLines = 10

// said is a piece of a message, and whether it is still written.
type said struct {
	part agentsapi.Part
	// at is where it is.
	at      agentsapi.FileRef
	kind    agentsapi.Kind
	growing bool
	// after is that it follows another piece of its message.
	after bool
}

// called is a tool call as far as it is.
type called struct {
	call agentsapi.Call
	// result is nil until there is one, and live what it wrote until then.
	result *agentsapi.Result
	// at is where the result is.
	at   agentsapi.FileRef
	live agentsapi.LiveOutput
	// runs is that it is still to have a result, and waits that the user is
	// asked about it.
	runs, waits bool
	// lost is that the service went away while it ran.
	lost bool
	// after is that it follows another, and within that it is in a group of
	// them.
	after, within bool
}

const (
	// fewestSteps is how many finished calls in a row have one line stand for
	// them.
	fewestSteps = 3
	// stepsPrefix begins the name of a group of more, which goes on with that
	// of the first.
	stepsPrefix = "steps."
)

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
		if n >= fewestSteps {
			name := stepsPrefix + run[0].Name
			calls := make([]called, 0, n)
			for _, it := range run {
				if c, ok := it.Of.(called); ok {
					calls = append(calls, c)
				}
			}
			group := stepsOf(calls, opens(name))
			out = append(out, transcript.Item{Name: name, Of: group, Section: group.section})
			if !group.open {
				run = nil
			}
			for i := range run {
				if c, ok := run[i].Of.(called); ok {
					c.after, c.within = true, true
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

// The ends of the names of the actions under messages, and what they do.
const (
	actionsEnd = ".actions"
	copyAct    = "copy-text"
	backAct    = "go-back"
)

// actionsUnder are what can be done about the message m, which shows from the
// section from on.
func actionsUnder(m agentsapi.Message, from, when string, rests bool) transcript.Item {
	t := locale.T()
	of := uidoc.Actions{From: from, Text: when}
	if strings.TrimSpace(m.Text()) != "" {
		of.Buttons = append(of.Buttons, uidoc.Action{ID: copyAct, Icon: symbolic.Copy, Name: t.Get("agents-copy")})
	}
	if m.Kind == agentsapi.KindPrompt && rests {
		of.Buttons = append(of.Buttons, uidoc.Action{ID: backAct, Icon: symbolic.Undo2, Name: t.Get("agents-go-back-here")})
	}
	return transcript.Item{Name: fmt.Sprintf("%d%s", m.ID, actionsEnd), Of: of, Section: func() uidoc.SectionSpec {
		return uidoc.SectionSpec{Kind: kindActions, Hug: m.Kind == agentsapi.KindPrompt, Apart: uidoc.ApartNone, Blocks: []uidoc.Block{of}}
	}}
}

// items are what shows of a session, in order, with the groups of calls open
// that opens tells and the time of a message as when writes it.
func (v *seen) items(opens func(name string) bool, when func(time.Time) string) []transcript.Item {
	results, places := map[agentsapi.CallID]*agentsapi.Result{}, map[agentsapi.CallID]agentsapi.FileRef{}
	for _, m := range v.Messages {
		for i, p := range m.Parts {
			if r, ok := p.(agentsapi.Result); ok {
				results[r.Call], places[r.Call] = &r, agentsapi.FileRef{Session: v.Session.ID, Message: m.ID, Part: i}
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
	rests := v.Turn == nil && len(v.Queue) == 0
	var answer transcript.Item
	answered := func() {
		if answer.Of != nil {
			out = append(out, answer)
		}
		answer = transcript.Item{}
	}
	for _, m := range v.Messages {
		if m.Kind.Hidden() || m.Kind == agentsapi.KindResults {
			continue
		}
		if m.Kind == agentsapi.KindPrompt {
			answered()
		}
		first := len(out)
		for i, p := range m.Parts {
			name := fmt.Sprintf("%d.%d", m.ID, i)
			growing := m.Kind == agentsapi.KindAnswer && m.Finish == nil && v.Turn != nil && !v.away && i == len(m.Parts)-1
			if c, ok := p.(agentsapi.Call); ok {
				one := called{call: c, result: results[c.ID], at: places[c.ID], live: v.Output[c.ID], waits: waits[c.ID], after: afterCall}
				one.runs = one.result == nil && v.Turn != nil && !c.Incomplete
				one.lost = one.runs && v.away
				add(name, one, one.section)
				continue
			}
			at := agentsapi.FileRef{Session: v.Session.ID, Message: m.ID, Part: i}
			if side := picturesFrom(m.Parts, at); len(side) > 0 {
				if i == 0 || !isPicturePart(m.Parts[i-1]) {
					one := pictures{files: side, prompt: m.Kind == agentsapi.KindPrompt, after: i > 0}
					add(name, one, one.section)
				}
				continue
			}
			one := said{part: p, at: at, kind: m.Kind, growing: growing, after: i > 0}
			if one.shows() {
				add(name, one, one.section)
			}
		}
		if text := endedEarly(m.Finish); text != "" {
			add(fmt.Sprintf("%d.end", m.ID), text, stateSection(text))
		}
		if first == len(out) {
			continue
		}
		switch under := actionsUnder(m, out[first].Name, when(m.Created), rests); {
		case m.Kind == agentsapi.KindPrompt:
			afterCall = false
			out = append(out, under)
		case m.Kind == agentsapi.KindAnswer && strings.TrimSpace(m.Text()) != "":
			answer = under
		}
	}
	if v.Turn == nil {
		answered()
	}
	if failed := v.Session.Failed; failed != nil && v.Turn == nil {
		text := failed.Error()
		add(kindFailed, text, func() uidoc.SectionSpec {
			return uidoc.SectionSpec{Kind: kindFailed, Blocks: []uidoc.Block{transcript.Plain(text)}}
		})
	}
	return grouped(out, opens)
}

func stateSection(text string) func() uidoc.SectionSpec {
	return func() uidoc.SectionSpec {
		return uidoc.SectionSpec{Kind: kindState, Blocks: []uidoc.Block{uidoc.Note{Text: text}}}
	}
}

// goesOn is what the turn of v is at.
func goesOn(v *agentsapi.View) string {
	t := locale.T()
	switch v.Turn.Phase {
	case agentsapi.PhaseRetrying:
		return t.Get("agents-retrying", i18n.Str("why", v.Turn.Retry.Reason))
	case agentsapi.PhaseFolding:
		return t.Get("agents-folding")
	case agentsapi.PhaseRewinding, agentsapi.PhaseTools, agentsapi.PhaseAnswering:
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
		spec := uidoc.SectionSpec{Kind: kindThought, Folded: true, Summary: thoughtLine(t.Get("agents-thinking")), Blocks: preview.ProseBlocks(p.Text)}
		if !s.growing {
			spec.Summary = thoughtLine(t.Get("agents-thought"))
			if took := duration(t, p.Took); took != "" {
				spec.Summary = thoughtLine(t.Get("agents-thought-for", i18n.Str("time", took)))
			}
		}
		return spec
	case agentsapi.Said:
		return uidoc.SectionSpec{Kind: kindPeer, Blocks: append([]uidoc.Block{
			uidoc.Note{Text: t.Get("agents-peer-said", i18n.Str("session", p.By.Title))},
		}, transcript.Typed(p.Text)...)}
	case agentsapi.File:
		return s.styled(fileBlocks([]saidFile{{File: p, at: s.at}})...)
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
	spec := uidoc.SectionSpec{Kind: kindPrompt, Hug: true, Apart: uidoc.ApartTurn, Blocks: blocks}
	if s.after {
		spec.Apart = uidoc.ApartBlock
	}
	return spec
}

// galleryAcross is how many pictures stand side by side at most.
const galleryAcross = 3

// saidFile is a file in a message, and where it is.
type saidFile struct {
	agentsapi.File
	at agentsapi.FileRef
}

// filesOfResult are the files of a result, which is at a place itself.
func filesOfResult(r agentsapi.Result, at agentsapi.FileRef) []saidFile {
	out := make([]saidFile, len(r.Files))
	for i, f := range r.Files {
		at.Nth = i
		out[i] = saidFile{File: f, at: at}
	}
	return out
}

func isPicture(f agentsapi.File) bool { return mediatype.IsImage(f.MIME) }

// fileBlocks are the files, pictures next to each other side by side.
func fileBlocks(files []saidFile) []uidoc.Block {
	t := locale.T()
	var out []uidoc.Block
	var side []uidoc.Picture
	flush := func() {
		for row := range slices.Chunk(side, galleryAcross) {
			out = append(out, uidoc.Gallery{Pictures: row})
		}
		side = nil
	}
	for _, f := range files {
		if isPicture(f.File) {
			side = append(side, uidoc.Picture{Destination: addressOf(f.at), Text: uidoc.Inline{{Text: cmp.Or(f.Name, t.Get("agents-picture"))}}})
			continue
		}
		flush()
		out = append(out, uidoc.Note{Text: t.Get("agents-file", i18n.Str("name", cmp.Or(f.Name, f.MIME)))})
	}
	flush()
	return out
}

// pictures are those next to each other in a message, which show by
// themselves.
type pictures struct {
	files  []saidFile
	prompt bool
	// after is that they follow another piece of their message.
	after bool
}

func (p pictures) section() uidoc.SectionSpec {
	spec := uidoc.SectionSpec{Kind: kindPictures, Hug: p.prompt, Blocks: fileBlocks(p.files)}
	if p.prompt && !p.after {
		spec.Apart = uidoc.ApartTurn
	}
	return spec
}

// picturesFrom are the pictures next to each other in parts, those of the
// message at, from the one that at is on.
func picturesFrom(parts agentsapi.Parts, at agentsapi.FileRef) []saidFile {
	var out []saidFile
	for i, p := range parts[at.Part:] {
		f, ok := p.(agentsapi.File)
		if !ok || !isPicture(f) {
			break
		}
		here := at
		here.Part += i
		out = append(out, saidFile{File: f, at: here})
	}
	return out
}

func isPicturePart(p agentsapi.Part) bool {
	f, ok := p.(agentsapi.File)
	return ok && isPicture(f)
}

func thoughtLine(text string) uidoc.Line {
	return uidoc.Line{Icon: symbolic.Lightbulb, Parts: words(text)}
}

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
	spec := uidoc.SectionSpec{Kind: kindCall, Folded: true, Summary: c.line()}
	if c.within {
		spec.Kind = kindStep
	}
	if c.after {
		spec.Apart = uidoc.ApartNone
	}
	if strings.Contains(action, "\n") {
		spec.Blocks = append(spec.Blocks, uidoc.Code{Text: action})
	}
	switch {
	case c.result != nil:
		if c.result.Status == agentsapi.StatusFailed {
			spec.Kind = kindCallFailed
		}
		spec.Blocks = append(spec.Blocks, resultBlocks(*c.result, c.at)...)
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
	case c.lost:
		return t.Get("agents-call-unknown")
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
	}
	return ""
}

func resultBlocks(r agentsapi.Result, at agentsapi.FileRef) []uidoc.Block {
	t := locale.T()
	var out []uidoc.Block
	pieces, err := diff.ReadUnified(r.Detail.Diff)
	switch {
	case err != nil:
		out = append(out, uidoc.Code{Text: r.Detail.Diff, Language: "diff"})
	case len(pieces) > 0:
		out = append(out, uidoc.Diff{Path: r.Detail.Path, Pieces: pieces, Patch: r.Detail.Diff})
	}
	if r.Text != "" && (len(out) == 0 || r.Status.Failed()) {
		out = append(out, uidoc.Code{Text: strings.TrimRight(r.Text, "\n")})
	}
	out = append(out, fileBlocks(filesOfResult(r, at))...)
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
