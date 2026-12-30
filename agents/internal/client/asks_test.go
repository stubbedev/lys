package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

func asksFor(a agentsapi.Approval) agentsapi.What { return agentsapi.ApprovalAsked{Approval: a} }

func decided(s *servicetest.Service) []agentsapi.AnswerApproval { return s.Decided }

func (hs *harness) asked() string { return hs.reads(hs.c.page.talk.asks.root) }

func (hs *harness) isAsked(id agentsapi.AskID) {
	hs.t.Helper()
	hs.until("the question", func() bool { k := hs.c.page.talk.asks.shown; return k != nil && k.id == id })
	hs.lay(windowWidth, windowHeight)
}

func TestAnApprovalSaysWhatItAllows(t *testing.T) {
	patch := diff.Lines("a\n", "b\n").Unified(3)
	runs := agentsapi.Grant{Rule: "shell_go_test", Says: "Run go test with anything after it"}
	for _, tc := range []struct {
		name string
		a    agentsapi.Approval
		says []string
		not  []string
	}{
		{
			"a command",
			agentsapi.Approval{
				Action: "Run make", Detail: agentsapi.Detail{Command: "go test ./ui | tee \\u202e", Dir: home("lys/ui"), Note: "It runs a new script."},
				Always: []agentsapi.Grant{runs}, Extent: agentsapi.ExtentProject, Covers: "In every session of the project.",
			},
			[]string{"Run this command?", "go test ./ui | tee \\u202e", "In ~/lys/ui", "It runs a new script.", "Always for This Project", "allows from now on, without asking:", runs.Says, "In every session of the project."},
			nil,
		},
		{
			"a file",
			agentsapi.Approval{Detail: agentsapi.Detail{Path: home("lys/a.go"), Diff: patch, Added: 1, Removed: 1}, By: &agentsapi.Asker{Title: "Tests"}, Peer: &agentsapi.Peer{Title: "Docs"}},
			[]string{"Change a.go?", "The agent “Tests” is asking.", "The session “Docs” asked for this, not you."},
			[]string{"Always"},
		},
		{
			"a large change",
			agentsapi.Approval{Detail: agentsapi.Detail{Path: "/etc/a", Added: 9000}},
			[]string{"Change /etc/a?", "too large to show here: 9000 lines added and 0 removed"},
			nil,
		},
		{"anything else", agentsapi.Approval{Action: "Fetch https://lys.dev"}, []string{"Allow this?", "Fetch https://lys.dev"}, []string{"Always"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.a.ID = "a"
			hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
			hs.until("the project", func() bool { return hs.c.current() != nil })
			hs.service.Happens("s1", asksFor(tc.a))
			hs.isAsked("a")
			got := hs.asked()
			for _, want := range tc.says {
				if !strings.Contains(got, want) {
					t.Errorf("%q is not in %q", want, got)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(got, not) {
					t.Errorf("%q is in %q", not, got)
				}
			}
		})
	}
}

func TestAnAnswerIsWhatWasPressed(t *testing.T) {
	always := agentsapi.Approval{ID: "a", Always: []agentsapi.Grant{{Says: "all"}}, Extent: agentsapi.ExtentAgent}
	for label, want := range map[string]agentsapi.Decision{"Allow Once": agentsapi.AllowOnce, "Always for This Agent": agentsapi.AllowAlways, "Deny": agentsapi.Deny} {
		hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins, asksFor(always)) })
		hs.isAsked("a")
		hs.press(hs.c.page.talk.asks.root, label)
		if got := sent(hs, "the answer", decided, 1); got[0] != (agentsapi.AnswerApproval{Session: "s1", Ask: "a", Decision: want}) {
			t.Errorf("%s answers %+v", label, got)
		}
		hs.until("the question to go", func() bool { return hs.c.page.talk.asks.shown == nil })
	}
}

func (hs *harness) canAnswer() (out bool) {
	hs.Run(func() {
		out = slices.ContainsFunc(hs.c.page.talk.asks.shown.answers, func(w control) bool { return widget.IsEnabled(w) })
	})
	return out
}

// settles waits for a question to be ready for its answer.
func (hs *harness) settles() {
	hs.Elapse()
	hs.lay(windowWidth, windowHeight)
}

// Nothing that is typed or pressed for something else answers a question.
func TestAQuestionIsNotAnsweredByAccident(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
	hs.Hold()
	hs.types("wait")
	hs.service.Happens("s1", asksFor(agentsapi.Approval{ID: "a"}), asksFor(agentsapi.Approval{ID: "b"}))
	hs.isAsked("a")
	if hs.Focused != widget.Widget(hs.composer().field) {
		t.Errorf("the question took the keyboard to %T", hs.Focused)
	}
	hs.key(xkb.KeyReturn, 0)
	hs.key(xkb.KeySpace, 0)
	sent(hs, "the prompt", prompted, 1)

	hs.key(xkb.KeyF8, 0)
	if hs.canAnswer() {
		t.Error("a question can be answered as it comes")
	}
	hs.key(xkb.KeyReturn, 0)
	hs.settles()
	if got := len(sent(hs, "no answer", decided, 0)); got != 0 {
		t.Fatalf("%d answers", got)
	}
	if hs.Focused != widget.Widget(hs.c.page.talk.asks.shown.root) {
		t.Errorf("the keyboard that was asked for is in %T", hs.Focused)
	}
	hs.key(xkb.KeyReturn, 0)
	if got := sent(hs, "the answer", decided, 1); got[0].Decision != agentsapi.AllowOnce || got[0].Ask != "a" {
		t.Errorf("answered %+v", got)
	}
	hs.isAsked("b")
	if hs.canAnswer() {
		t.Error("the next one can be answered at once")
	}
	hs.key(xkb.KeyReturn, 0)
	if got := len(sent(hs, "one answer", decided, 1)); got != 1 {
		t.Errorf("%d answers", got)
	}
}

// A question stands in the place of a field with nothing in it, and has the
// keyboard there: Enter allows and Escape denies.
func TestAQuestionStandsWhereTheFieldIs(t *testing.T) {
	for _, tc := range []struct {
		key  xkb.Keysym
		want agentsapi.Decision
	}{{xkb.KeyReturn, agentsapi.AllowOnce}, {xkb.KeyEscape, agentsapi.Deny}} {
		hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
		hs.Hold()
		hs.lay(windowWidth, windowHeight)
		hs.key(xkb.KeyLeft, 0)
		hs.service.Happens("s1", asksFor(agentsapi.Approval{ID: "a"}))
		hs.isAsked("a")
		if hs.composer().frame.Visible() {
			t.Error("the empty field still stands under the question")
		}
		if hs.Focused != widget.Widget(hs.c.page.talk.asks.shown.root) {
			t.Fatalf("the keyboard is in %T", hs.Focused)
		}
		hs.settles()
		hs.key(tc.key, 0)
		if got := sent(hs, "the answer", decided, 1); got[0].Decision != tc.want {
			t.Errorf("answered %+v", got)
		}
		hs.until("the field", func() bool { return hs.composer().frame.Visible() })
		if hs.Focused != widget.Widget(hs.composer().field) {
			t.Errorf("then the keyboard is in %T", hs.Focused)
		}
	}
}

// What is typed at a question is for the field, which comes for it.
func TestTypingAtAQuestionWrites(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins, asksFor(agentsapi.Approval{ID: "a"})) })
	hs.isAsked("a")
	hs.Do(func() { hs.c.page.talk.asks.shown.root.InsertRune('n') })
	hs.lay(windowWidth, windowHeight)
	if got := hs.written(); got != "n" || hs.Focused != widget.Widget(hs.composer().field) || !hs.composer().frame.Visible() {
		t.Errorf("%q is written, and the keyboard is in %T", got, hs.Focused)
	}
	if got := len(sent(hs, "no answer", decided, 0)); got != 0 {
		t.Errorf("%d answers", got)
	}
}

func TestAFormIsAnswered(t *testing.T) {
	form := agentsapi.Form{ID: "f", By: &agentsapi.Asker{Title: "github"}, Questions: []agentsapi.Question{
		{Label: "go", Question: "Go on?", Kind: agentsapi.QuestionYesNo, Link: "https://example.org/sign-in?x=1"},
		{Label: "one", Question: "Which?", Kind: agentsapi.QuestionSingle, Choices: []agentsapi.Choice{{Label: "a"}, {Label: "b", Description: "the second"}}},
		{Label: "some", Question: "What else?", Kind: agentsapi.QuestionMultiple, Choices: []agentsapi.Choice{{Label: "c"}, {Label: "d"}}},
		{Label: "why", Question: "Why?", Kind: agentsapi.QuestionText},
	}}
	hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins, agentsapi.FormAsked{Form: form}) })
	hs.isAsked("f")
	k := hs.c.page.talk.asks
	if len(hs.Opened) != 0 {
		t.Errorf("opened %q unasked", hs.Opened)
	}
	hs.press(k.root, "Open example.org")
	if !slices.Equal(hs.Opened, []string{"https://example.org/sign-in?x=1"}) {
		t.Errorf("opened %q", hs.Opened)
	}
	check := func(label string) {
		hs.Do(func() {
			c := find(k.root, func(c *widget.CheckButton) bool { return widget.Describe(c).Name == label })
			if c == nil {
				t.Fatalf("there is no %q", label)
			}
			(*c).SetChecked(true)
		})
	}
	check("Yes")
	hs.Run(func() {
		if widget.IsEnabled(k.shown.send) {
			t.Error("half a form can be sent")
		}
	})
	for _, label := range []string{"a", "b", "c", "d"} {
		check(label)
	}
	hs.Do(func() { (*find(k.root, func(*widget.Entry) bool { return true })).SetText("so") })
	hs.press(k.root, "Answer")
	got := sent(hs, "the answers", func(s *servicetest.Service) []agentsapi.AnswerForm { return s.Replied }, 1)[0]
	want := []agentsapi.Reply{{Chosen: []string{"yes"}}, {Chosen: []string{"b"}}, {Chosen: []string{"c", "d"}}, {Text: "so"}}
	if !slices.EqualFunc(got.Replies, want, func(a, b agentsapi.Reply) bool { return a.Text == b.Text && slices.Equal(a.Chosen, b.Chosen) }) || got.Dismissed {
		t.Errorf("answered %+v", got)
	}
}

func TestAFormIsDismissed(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", begins, agentsapi.FormAsked{Form: agentsapi.Form{ID: "f", Questions: []agentsapi.Question{{Question: "Go on?", Kind: agentsapi.QuestionYesNo}}}})
	})
	hs.isAsked("f")
	hs.press(hs.c.page.talk.asks.root, "Skip")
	if got := sent(hs, "the answer", func(s *servicetest.Service) []agentsapi.AnswerForm { return s.Replied }, 1); !got[0].Dismissed || len(got[0].Replies) > 0 {
		t.Errorf("answered %+v", got)
	}
}
