package search

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
)

// loadCounter is one row whose loads are counted.
type loadCounter struct{ loads atomic.Int32 }

func (*loadCounter) Spec() Spec { return Spec{Section: SectionNone} }
func (*loadCounter) Whole()     {}

func (p *loadCounter) Load(_ context.Context, publish func([]Entry)) {
	p.loads.Add(1)
	publish([]Entry{entry("Counted")})
}

func (*loadCounter) Actions(Entry) []Action { return nil }

// outcomeCase is an outcome an action answers with, and what the panel
// is told of it, or what the engine does with it, once it is applied.
type outcomeCase struct {
	outcome Outcome
	done    func(s *sink, loads int32) bool
}

// finishedWith holds once the panel was told to end the session with o.
func finishedWith(o Ending) func(*sink, int32) bool {
	return func(s *sink, _ int32) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return len(s.finished) == 1 && s.finished[0] == o
	}
}

// noticed holds once the panel was told message.
func noticed(message string) func(*sink, int32) bool {
	return func(s *sink, _ int32) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.Equal(s.notices, []string{message})
	}
}

// outcomeCases cover every outcome type, by its name.
func outcomeCases() map[string]outcomeCase {
	return map[string]outcomeCase{
		"Close":     {Close{}, finishedWith(Close{})},
		"Cancel":    {Cancel{}, finishedWith(Cancel{})},
		"Copy":      {Copy{Text: "copied"}, finishedWith(Copy{Text: "copied"})},
		"Type":      {Type{Text: "typed"}, finishedWith(Type{Text: "typed"})},
		"Paste":     {Paste{}, finishedWith(Paste{})},
		"CloseThen": {CloseThen{}, func(s *sink, _ int32) bool { return finishedLen(s) == 1 && isCloseThen(s) }},
		"SetQuery": {SetQuery{Text: "other"}, func(s *sink, _ int32) bool {
			f := s.last()
			return f.Query == "other" && f.SetField
		}},
		"RootQuery": {RootQuery{Text: "12 * 3"}, func(s *sink, _ int32) bool {
			f := s.last()
			return f.Query == "12 * 3" && f.SetField && f.Depth == 0
		}},
		"Narrow": {Narrow{Source: config.SearchApps, Text: "fire"}, func(s *sink, _ int32) bool {
			f := s.last()
			return f.Query == "fire" && f.SetField && f.Depth == 0 && f.Scope == ""
		}},
		"Push":         {Push{Level: &Level{Title: "pushed"}}, func(s *sink, _ int32) bool { f := s.last(); return f.Title == "pushed" && f.Depth == 1 }},
		"Replace":      {Replace{Level: &Level{Title: "replaced"}}, func(s *sink, _ int32) bool { f := s.last(); return f.Title == "replaced" && f.Depth == 0 }},
		"Reload":       {Reload{}, func(_ *sink, loads int32) bool { return loads >= 2 }},
		"Return":       {Return{}, func(s *sink, loads int32) bool { return loads >= 2 && s.last().Depth == 0 }},
		"LeaveActions": {LeaveActions{Then: SetQuery{Text: "other"}}, func(s *sink, _ int32) bool { f := s.last(); return f.Query == "other" && f.Depth == 0 }},
		"Restart":      {Restart{}, func(s *sink, loads int32) bool { f := s.last(); return loads >= 2 && f.Query == "" && f.Depth == 0 }},
		"Stay":         {Stay{Message: "stayed"}, noticed("stayed")},
		"Failed":       {Failed{Summary: "it failed", Err: errors.New("cause")}, noticed("it failed")},
	}
}

func finishedLen(s *sink) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.finished)
}

func isCloseThen(s *sink) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.finished[0].(CloseThen)
	return ok
}

// Every outcome an action answers with does what it says: an ending
// reaches the panel, the rest change the list or say something.
func TestEveryOutcomeDoesWhatItSays(t *testing.T) {
	logtest.Capture(t)
	for name, c := range outcomeCases() {
		t.Run(name, func(t *testing.T) {
			s := &sink{}
			p := &loadCounter{}
			e := start(t, s, nil, &fakeProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("Thing")}, actions: []Action{
				{Title: "Do", Run: func(context.Context) Outcome { return c.outcome }},
			}}, p)
			e.SetQuery("thi", 1)
			waittest.Until(t, func() bool { return slices.Contains(titles(s.last()), "Thing") }, "the row")
			e.Activate("Thing", 0)
			waittest.Until(t, func() bool { return c.done(s, p.loads.Load()) }, "the outcome's effect")
		})
	}
}

// outcomeTypes are the types in this package that apply as outcomes,
// read from its source.
func outcomeTypes(t *testing.T) []string {
	t.Helper()
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	fset := token.NewFileSet()
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Name(), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "apply" {
				continue
			}
			if id, ok := fn.Recv.List[0].Type.(*ast.Ident); ok {
				names = append(names, id.Name)
			}
		}
	}
	slices.Sort(names)
	return names
}

// A new outcome type is an Outcome only with an apply of its own, and the
// test above covers it, so none is passed over without anyone noticing.
func TestEveryOutcomeTypeIsCovered(t *testing.T) {
	types := outcomeTypes(t)
	if len(types) == 0 {
		t.Fatal("no outcome types found")
	}
	cases := outcomeCases()
	for _, name := range types {
		if _, ok := cases[name]; !ok {
			t.Errorf("outcome %s has no case in outcomeCases", name)
		}
	}
	for name := range cases {
		if !slices.Contains(types, name) {
			t.Errorf("outcomeCases covers %s, which is no outcome type", name)
		}
	}
}

// Return from a level goes back to the one under it and loads it again,
// its query as it was left.
func TestReturnGoesBackAndLoadsTheLevelUnderIt(t *testing.T) {
	s := &sink{}
	p := &loadCounter{}
	field := &Level{Title: "field", Submit: func(context.Context, string) Outcome { return Return{} }}
	e := start(t, s, nil, &fakeProvider{spec: Spec{Section: SectionNone}, entries: []Entry{entry("Thing")}, actions: []Action{
		{Title: "Edit", Run: func(context.Context) Outcome { return Push{Level: field} }},
	}}, p)
	e.SetQuery("thi", 1)
	waittest.Until(t, func() bool { return slices.Contains(titles(s.last()), "Thing") }, "the row")
	e.Activate("Thing", 0)
	waittest.Until(t, func() bool { return s.last().Title == "field" && s.last().Depth == 1 }, "the field")
	e.Submit("value")
	waittest.Until(t, func() bool {
		f := s.last()
		return f.Depth == 0 && f.Query == "thi" && f.SetField && p.loads.Load() >= 2
	}, "the level under the field, loaded again with its query")
}
