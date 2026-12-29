package client

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// The looks of the parts of a call's line, which style them.
const (
	lookPrompt  = "sign"
	lookCommand = "ran"
	lookEnd     = "end"
)

// deed is what the calls of a tool have in common.
type deed struct {
	icon string
	// did is the message that counts what they did, "" for that of anyDeed.
	did string
}

// anyDeed is what a tool does that is not one of deeds.
var anyDeed = deed{icon: symbolic.Plug, did: "agents-did-other"}

// deeds are the tools of the service by their names.
var deeds = map[string]deed{
	"shell":      {symbolic.SquareTerminal, "agents-did-run"},
	"jobs":       {icon: symbolic.SquareTerminal},
	"read":       {symbolic.FileText, "agents-did-read"},
	"search":     {symbolic.Search, "agents-did-search"},
	"edit":       {symbolic.Pencil, "agents-did-edit"},
	"write":      {symbolic.Pencil, "agents-did-edit"},
	"lsp":        {icon: symbolic.Code},
	"fetch":      {symbolic.Globe, "agents-did-fetch"},
	"web_search": {symbolic.Globe, "agents-did-fetch"},
	"agent":      {icon: symbolic.Bot},
	"agents":     {icon: symbolic.Bot},
	"peers":      {icon: symbolic.MessageCircle},
	"question":   {icon: symbolic.MessageCircle},
	"todos":      {icon: symbolic.ListChecks},
	"memory":     {icon: symbolic.Bookmark},
	"skill":      {icon: symbolic.FileText},
}

func (c called) deed() deed {
	d, ok := deeds[c.call.Tool]
	if !ok {
		return anyDeed
	}
	if d.did == "" {
		d.did = anyDeed.did
	}
	return d
}

// command is the command that the call runs, "" for none.
func (c called) command() string {
	if c.result != nil {
		return c.result.Detail.Command
	}
	return c.live.Command
}

// line tells of the call in one line.
func (c called) line() uidoc.Line {
	line := uidoc.Line{Icon: c.deed().icon, Name: c.action()}
	if command := c.command(); command != "" {
		first, _, _ := strings.Cut(command, "\n")
		line.Parts = []uidoc.LinePart{{Text: "$", Look: lookPrompt}, {Text: first, Look: lookCommand, Gives: true}}
	} else {
		first, _, _ := strings.Cut(c.action(), "\n")
		line.Parts = []uidoc.LinePart{{Text: first, Gives: true}}
	}
	if c.result != nil && c.result.Status == agentsapi.StatusOK {
		line.Parts = append(line.Parts, changedParts(c.result.Detail.Added, c.result.Detail.Removed)...)
	}
	if end := c.end(); end != "" {
		line.Parts = append(line.Parts, uidoc.LinePart{Text: end, Look: lookEnd})
		line.Name += ", " + end
	}
	return line
}

func changedParts(added, removed int) []uidoc.LinePart {
	if added == 0 && removed == 0 {
		return nil
	}
	plus, minus := widgets.ChangedLines(added, removed)
	return []uidoc.LinePart{{Text: plus, Look: widget.DiffAdded}, {Text: minus, Look: widget.DiffRemoved}}
}

// steps is a group of calls, and whether each of them shows.
type steps struct {
	// did counts the calls by the message of what they did, in the order in
	// which they first did it, and icon is that of the first.
	did  string
	icon string
	open bool
	// added and removed are the lines that came and went by all of them.
	added, removed int
}

// stepsOf is the group of the calls run.
func stepsOf(run []called, open bool) steps {
	var order []deed
	count := map[string]int64{}
	added, removed := 0, 0
	for _, c := range run {
		d := c.deed()
		if count[d.did] == 0 {
			order = append(order, d)
		}
		count[d.did]++
		added, removed = added+c.result.Detail.Added, removed+c.result.Detail.Removed
	}
	said := make([]string, len(order))
	for i, d := range order {
		said[i] = locale.T().Get(d.did, i18n.Int("count", count[d.did]))
	}
	text := strings.Join(said, ", ")
	first, size := utf8.DecodeRuneInString(text)
	return steps{did: string(unicode.ToUpper(first)) + text[size:], icon: order[0].icon, open: open, added: added, removed: removed}
}

func (s steps) section() uidoc.SectionSpec {
	return uidoc.SectionSpec{Kind: kindCall, Folded: !s.open, Summary: uidoc.Line{Icon: s.icon, Parts: append(words(s.did), changedParts(s.added, s.removed)...)}}
}

// words are text as the only part of a line.
func words(text string) []uidoc.LinePart { return []uidoc.LinePart{{Text: text, Gives: true}} }

// changedFile is what a session did to a file.
type changedFile struct {
	path           string
	added, removed int
	edits          []agentsapi.Detail
}

// changes are the files that the messages changed, in the order in which they
// first did.
func changes(messages []agentsapi.Message) []changedFile {
	var out []changedFile
	for _, m := range messages {
		for _, p := range m.Parts {
			r, ok := p.(agentsapi.Result)
			if !ok || r.Status != agentsapi.StatusOK || r.Detail.Diff == "" {
				continue
			}
			d := r.Detail
			i := slices.IndexFunc(out, func(f changedFile) bool { return f.path == d.Path })
			if i < 0 {
				i = len(out)
				out = append(out, changedFile{path: d.Path})
			}
			out[i].added, out[i].removed, out[i].edits = out[i].added+d.Added, out[i].removed+d.Removed, append(out[i].edits, d)
		}
	}
	return out
}
