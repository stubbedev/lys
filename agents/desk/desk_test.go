package desk

import (
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestCallsAreToldTogetherByWhatTheyDid(t *testing.T) {
	run := func(tools ...string) []Called {
		out := make([]Called, len(tools))
		for i, name := range tools {
			out[i] = Called{Call: agentsapi.Call{Tool: name}, Result: &agentsapi.Result{}}
		}
		return out
	}
	for want, calls := range map[string][]Called{
		"Ran 3 commands, edited 2 files": run("shell", "edit", "shell", "write", "shell"),
		"Read one file, took one step":   run("read", "todos"),
		"Took 2 steps":                   run("nobody_knows", "lsp"),
		"Searched once, opened 2 pages":  run("search", "fetch", "web_search"),
	} {
		if got := i18n.Unisolated(StepsOf(calls).Did); got != want {
			t.Errorf("it says %q, want %q", got, want)
		}
	}
}

func TestWhatIsOfferedDependsOnTheWord(t *testing.T) {
	for _, tc := range []struct {
		text      string
		line, col int
		want      Word
	}{
		{"/dep", 0, 4, Word{Mark: "/", Rest: "dep"}},
		{"/dep loy", 0, 8, Word{}},
		{"a /dep", 0, 6, Word{}},
		{"a\n/dep", 1, 4, Word{}},
		{"é @ma x", 0, 5, Word{From: 2, Mark: "@", Rest: "ma"}},
		{"me@home", 0, 7, Word{}},
		{"", 0, 0, Word{}},
	} {
		if got, ok := WordAt(tc.text, tc.line, tc.col); got != tc.want || ok != (tc.want != Word{}) {
			t.Errorf("%q at %d,%d: %+v, %v", tc.text, tc.line, tc.col, got, ok)
		}
	}
}
