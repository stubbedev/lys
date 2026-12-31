package client

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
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

// line tells of the call in one line.
func (c called) line() uidoc.Line {
	line := uidoc.Line{Icon: desk.ToolIcon(c.Call.Tool), Name: c.Action()}
	if command := c.Command(); command != "" {
		first, _, _ := strings.Cut(command, "\n")
		line.Parts = []uidoc.LinePart{{Text: "$", Look: lookPrompt}, {Text: first, Look: lookCommand, Gives: true}}
	} else {
		first, _, _ := strings.Cut(c.Action(), "\n")
		line.Parts = []uidoc.LinePart{{Text: first, Gives: true}}
	}
	if c.Result != nil && c.Result.Status == agentsapi.StatusOK {
		line.Parts = append(line.Parts, changedParts(c.Result.Detail.Added, c.Result.Detail.Removed)...)
	}
	if end := c.End(); end != "" {
		line = ends(line, end)
	}
	return line
}

// ends is line with end after what it tells.
func ends(line uidoc.Line, end string) uidoc.Line {
	line.Parts = append(line.Parts, uidoc.LinePart{Text: end, Look: lookEnd})
	line.Name += ", " + end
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
	desk.Steps
	open bool
}

func (s steps) section() uidoc.SectionSpec {
	return uidoc.SectionSpec{Kind: kindCall, Folded: !s.open, Summary: uidoc.Line{Icon: s.Icon, Parts: append(words(s.Did), changedParts(s.Added, s.Removed)...)}}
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
