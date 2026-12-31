package client

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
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
	desk.Called
	// after is that it follows another, and within that it is in a group of
	// them.
	after, within bool
}

const (
	// stepsPrefix begins the name of a group of more, which goes on with that
	// of the first.
	stepsPrefix = "steps."
)

// grouped has one line stand for many finished calls in a row, with each of
// them under it in a group that opens tells is open.
func grouped(items []transcript.Item, opens func(name string) bool) []transcript.Item {
	var out []transcript.Item
	for len(items) > 0 {
		n := slices.IndexFunc(items, func(it transcript.Item) bool {
			c, ok := it.Of.(called)
			return !ok || !c.Done()
		})
		if n < 0 {
			n = len(items)
		}
		run := items[:n]
		if n >= desk.FewestSteps {
			name := stepsPrefix + run[0].Name
			calls := make([]desk.Called, 0, n)
			for _, it := range run {
				if c, ok := it.Of.(called); ok {
					calls = append(calls, c.Called)
				}
			}
			group := steps{desk.StepsOf(calls), opens(name)}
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
func (l *lines) actionsUnder(m agentsapi.Message, from string, rests bool) transcript.Item {
	t := locale.T()
	of := uidoc.Actions{From: from}
	if !m.Created.IsZero() {
		now := l.now()
		of.Text = shelllocale.Desktop().Recent(m.Created.In(now.Location()), now)
	}
	if m.Says() {
		of.Buttons = append(of.Buttons, uidoc.Action{ID: copyAct, Icon: symbolic.Copy, Name: t.Get("agents-copy")})
	}
	if m.Kind == agentsapi.KindPrompt && rests {
		of.Buttons = append(of.Buttons, uidoc.Action{ID: backAct, Icon: symbolic.Undo2, Name: t.Get("agents-go-back-here")})
	}
	return transcript.Item{Name: fmt.Sprintf("%d%s", m.ID, actionsEnd), Of: of, Section: func() uidoc.SectionSpec {
		return uidoc.SectionSpec{Kind: kindActions, Hug: m.Kind == agentsapi.KindPrompt, Apart: uidoc.ApartNone, Blocks: []uidoc.Block{of}}
	}}
}

// lines make what shows of a session, again and again as it goes on: a turn
// that is over and stands as it did is made only once.
type lines struct {
	// opens tells the groups of calls that are open.
	opens func(name string) bool
	// now is the time in the zone of the user.
	now   func() time.Time
	turns []turn
}

// turn is what shows of a prompt and of what the agent did about it.
type turn struct {
	messages []agentsapi.Message
	items    []transcript.Item
	// day is that by which the times under the messages are written, and rests
	// that nothing went on in the session.
	day   time.Time
	rests bool
	// over is that nothing in it waits for a result.
	over bool
}

// stands reports whether the turn t shows as was does.
func (t *turn) stands(was *turn, opens func(name string) bool) bool {
	return was.over && was.rests == t.rests && was.day.Equal(t.day) && slices.EqualFunc(t.messages, was.messages, agentsapi.Message.Stands) &&
		!slices.ContainsFunc(was.items, func(it transcript.Item) bool {
			group, ok := it.Of.(steps)
			return ok && group.open != opens(it.Name)
		})
}

// turnsOf are messages in turns, each from its prompt on.
func turnsOf(messages []agentsapi.Message) [][]agentsapi.Message {
	var out [][]agentsapi.Message
	from := 0
	for i, m := range messages {
		if i > from && m.Kind == agentsapi.KindPrompt {
			out, from = append(out, messages[from:i]), i
		}
	}
	return append(out, messages[from:])
}

// items are what shows of v, in order.
func (l *lines) items(v *desk.Seen) []transcript.Item {
	day, _ := i18n.RecentDays(l.now())
	rests := v.Turn == nil && len(v.Queue) == 0
	parts := turnsOf(v.Messages)
	turns := make([]turn, len(parts))
	var calls desk.Calls
	made, was := false, l.turns
	total, read := 0, 0
	for i, messages := range parts {
		t := &turns[i]
		*t = turn{messages: messages, day: day, rests: rests}
		if i < len(was) && i < len(parts)-1 && t.stands(&was[i], l.opens) {
			*t = was[i]
		} else {
			if !made {
				calls, made = v.CallsIn(v.Messages[read:]), true
			}
			l.make(t, v, calls, i == len(parts)-1)
		}
		total, read = total+len(t.items), read+len(messages)
	}
	l.turns = turns
	out := make([]transcript.Item, 0, total+1)
	for _, t := range turns {
		out = append(out, t.items...)
	}
	if failed := v.Session.Failed; failed != nil && v.Turn == nil {
		text := failed.Error()
		out = append(out, transcript.Item{Name: kindFailed, Of: text, Section: func() uidoc.SectionSpec {
			return uidoc.SectionSpec{Kind: kindFailed, Blocks: []uidoc.Block{transcript.Plain(text)}}
		}})
	}
	return out
}

// make fills in what shows of the messages of t, the last turn of v or one
// before it.
func (l *lines) make(t *turn, v *desk.Seen, calls desk.Calls, last bool) {
	var out []transcript.Item
	afterCall := false
	add := func(name string, of any, section func() uidoc.SectionSpec) {
		_, afterCall = of.(called)
		out = append(out, transcript.Item{Name: name, Of: of, Section: section})
	}
	t.over = true
	var answer transcript.Item
	for _, m := range t.messages {
		if m.Kind.Hidden() || m.Kind == agentsapi.KindResults {
			continue
		}
		first := len(out)
		for i, p := range m.Parts {
			name := fmt.Sprintf("%d.%d", m.ID, i)
			if c, ok := p.(agentsapi.Call); ok {
				one := called{Called: calls.Of(c), after: afterCall}
				t.over = t.over && one.Result != nil
				add(name, one, one.section)
				continue
			}
			if r, ok := p.(agentsapi.Ran); ok {
				one := ran{Called: desk.Ran(r)}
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
			one := said{part: p, at: at, kind: m.Kind, growing: v.Grows(m, i), after: i > 0}
			t.over = t.over && !one.growing
			if one.shows() {
				add(name, one, one.section)
			}
		}
		if text := desk.EndedEarly(m.Finish); text != "" {
			add(fmt.Sprintf("%d.end", m.ID), text, stateSection(text))
		}
		if first == len(out) {
			continue
		}
		switch {
		case m.Kind == agentsapi.KindPrompt:
			afterCall = false
			out = append(out, l.actionsUnder(m, out[first].Name, t.rests))
		case m.Kind == agentsapi.KindAnswer && m.Says():
			answer = l.actionsUnder(m, out[first].Name, t.rests)
		}
	}
	if answer.Of != nil && (!last || v.Turn == nil) {
		out = append(out, answer)
	}
	t.items = grouped(out, l.opens)
}

func stateSection(text string) func() uidoc.SectionSpec {
	return func() uidoc.SectionSpec {
		return uidoc.SectionSpec{Kind: kindState, Blocks: []uidoc.Block{uidoc.Note{Text: text}}}
	}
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
		return uidoc.SectionSpec{Kind: kindThought, Folded: true, Summary: thoughtLine(desk.Thought(p.Took, s.growing)), Blocks: preview.ProseBlocks(p.Text)}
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
		out = append(out, uidoc.Note{Text: desk.FileName(f.File)})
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

// ran is a command that the user ran themselves.
type ran called

func (r ran) section() uidoc.SectionSpec {
	spec := called(r).section()
	spec.Summary = ends(spec.Summary, locale.T().Get("agents-ran-by-user"))
	return spec
}

func (c called) section() uidoc.SectionSpec {
	action := c.Action()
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
	case c.Result != nil:
		if c.Result.Status == agentsapi.StatusFailed {
			spec.Kind = kindCallFailed
		}
		spec.Blocks = append(spec.Blocks, resultBlocks(*c.Result, c.At)...)
	case c.Live.Text != "":
		spec.Folded = false
		spec.Blocks = append(spec.Blocks, uidoc.Code{Text: lastLines(c.Live.Text, liveLines)})
	}
	if len(spec.Blocks) == 0 {
		spec.Blocks = []uidoc.Block{uidoc.Note{Text: locale.T().Get("agents-call-empty")}}
	}
	return spec
}

func resultBlocks(r agentsapi.Result, at agentsapi.FileRef) []uidoc.Block {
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
		out = append(out, uidoc.Note{Text: desk.HookSays(h)})
	}
	return out
}

// lastLines are the last n lines of text.
func lastLines(text string, n int) string {
	lines := slices.Collect(strings.Lines(strings.TrimRight(text, "\n")))
	return strings.Join(lines[max(0, len(lines)-n):], "")
}
