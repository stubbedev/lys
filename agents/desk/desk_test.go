package desk

import (
	"slices"
	"strings"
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

func TestCommandsThatRanCannotBeTakenBackWhoeverRanThem(t *testing.T) {
	said := func(id agentsapi.MessageID, parts ...agentsapi.Part) agentsapi.Message {
		return agentsapi.Message{ID: id, Parts: parts}
	}
	v := &agentsapi.View{Messages: []agentsapi.Message{
		said(1, agentsapi.Ran{Command: "before"}), said(2, agentsapi.Text{Text: "go"}),
		said(3, agentsapi.Result{Detail: agentsapi.Detail{Action: "Run make", Exit: new(int)}}), said(4, agentsapi.Ran{Command: "git push\nls"}),
	}}
	if got := Irrevocable(v, 2, "/work", "/home/u"); !slices.Equal(got, []string{"Run make", "git push"}) {
		t.Errorf("it names %q", got)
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

func TestOnlyTheSessionShowsAChangeOfAFile(t *testing.T) {
	const home = "/home/user"
	for name, tc := range map[string]struct {
		asked    agentsapi.Approval
		does, in string
		ok       bool
	}{
		"a command": {agentsapi.Approval{Action: "Run it", Detail: agentsapi.Detail{Command: "ls\npwd", Dir: home + "/lys"}}, "ls\npwd", "In ~/lys", true},
		"in words":  {agentsapi.Approval{Action: "Fetch a page"}, "Fetch a page", "", true},
		"a change":  {agentsapi.Approval{Action: "Edit a.go", Detail: agentsapi.Detail{Path: "/a.go"}}, "", "", false},
		"of many":   {agentsapi.Approval{Action: "Rename it", Detail: agentsapi.Detail{Diff: "@@"}}, "", "", false},
		"nothing":   {agentsapi.Approval{}, "", "", false},
	} {
		does, in, ok := Does(tc.asked, home)
		if does != tc.does || i18n.Unisolated(in) != tc.in || ok != tc.ok {
			t.Errorf("%s: %q, %q, %v", name, does, in, ok)
		}
	}
}

func TestTheOpeningOfAnAnswerIsPlainText(t *testing.T) {
	for answer, want := range map[string]string{
		"":                                "",
		"Done.":                           "Done.",
		"# Done\n\nAll of it.":            "Done",
		"It **works**\nwith `go test`.":   "It works with go test.",
		"```\ngo test\n```\n\nIt passes.": "It passes.",
		"- [one](https://lys.dev) &amp; <https://lys.dev>\n- two": "one & https://lys.dev",
		"a \\* b":        "a * b",
		"```\ncode\n```": "",
	} {
		if got := Opening(answer); got != want {
			t.Errorf("%q opens with %q, want %q", answer, got, want)
		}
	}
}

func FuzzAnOpeningIsOneLine(f *testing.F) {
	f.Add("# a\n\n- b &#10; c")
	f.Fuzz(func(t *testing.T, answer string) {
		if len(answer) > 1<<12 {
			return
		}
		if got := Opening(answer); strings.ContainsAny(got, "\n\r") {
			t.Errorf("%q opens with %q", answer, got)
		}
	})
}
