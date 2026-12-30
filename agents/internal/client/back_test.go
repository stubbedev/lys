package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// worked has two prompts in s1, after which a command ran and files changed.
func worked(s *servicetest.Service) {
	failed := 1
	s.Happens("s1",
		servicetest.Prompted(1, agentsapi.Text{Text: "Find it"}), servicetest.Answered(2, agentsapi.Text{Text: "Found."}),
		servicetest.Prompted(3, agentsapi.Text{Text: "Fix it"}), servicetest.Answered(4, agentsapi.Text{Text: "Fixed."}),
		servicetest.Resulted(5,
			agentsapi.Result{Call: "c1", Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Action: "Run git push", Exit: new(int)}},
			agentsapi.Result{Call: "c2", Status: agentsapi.StatusFailed, Detail: agentsapi.Detail{Action: "Run make", Exit: &failed}},
			agentsapi.Result{Call: "c3", Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Action: "Edit", Path: home("other/a.go"), Added: 1}},
			agentsapi.Result{Call: "c4", Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Action: "Edit", Path: home("lys/in.go"), Added: 1}},
			agentsapi.Result{Call: "c5", Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Action: "Read", Path: "/etc/hosts"}},
		),
	)
	s.Past = agentsapi.Past{Kept: true, Count: 4, Others: 1, Changes: []agentsapi.FileChange{
		{Path: "mine.go", Change: agentsapi.FileChanged, By: agentsapi.WriterOther},
		{Path: "new.go", Change: agentsapi.FileDeleted, By: agentsapi.WriterSession},
		{Path: "old.go", Change: agentsapi.FileCreated, By: agentsapi.WriterSession},
	}}
}

func rewinds(s *servicetest.Service) []agentsapi.Rewind { return s.Rewinds }

// back opens the card that goes back to before the last prompt.
func (hs *harness) back() string {
	hs.t.Helper()
	hs.key(xkb.KeyLeft, app.ModAlt)
	list := hs.Asked()
	if got := hs.reads(list.Content); strings.Index(got, "Fix it") > strings.Index(got, "Find it") || !strings.Contains(got, "Find it") {
		hs.t.Errorf("one can go back to %q", got)
	}
	hs.Do(func() { hs.c.lookBack(desk.Prompts(hs.c.page.talk.shown)[1]) })
	hs.until("the card", func() bool { return len(hs.Popovers) == 1 && hs.Popovers[0] != list })
	return hs.reads(hs.Asked().Content)
}

func TestGoingBackSaysWhatItChangesAndIsUndone(t *testing.T) {
	hs := writing(t, worked)
	got := hs.back()
	for _, want := range []string{
		"Go back to before “Fix it”?", "4 files of the project change", "1 of them was last written by you",
		"mine.go is changed back, not by this session", "new.go is deleted", "old.go comes back", "and 1 more",
		"cannot be undone", "Run git push", "Run make", "~/other/a.go",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
	for _, not := range []string{"in.go", "/etc/hosts"} {
		if strings.Contains(got, not) {
			t.Errorf("%q is in %q", not, got)
		}
	}
	if len(sent(hs, "nothing", rewinds, 0)) != 0 {
		t.Error("it went back before it was told to")
	}
	hs.press(hs.Asked().Content, "Go Back")
	if got := sent(hs, "the rewind", rewinds, 1); got[0] != (agentsapi.Rewind{Session: "s1", Prompt: 3, Restore: agentsapi.RestoreBoth}) {
		t.Errorf("asked for %+v", got)
	}
	messages := func(n int) func() bool {
		return func() bool { return len(hs.c.page.talk.shown.Messages) == n }
	}
	hs.until("the messages to go", messages(2))
	hs.until("the prompt in the field", func() bool { return hs.composer().field.Text() == "Fix it" })
	hs.Do(hs.c.history.Back)
	hs.until("the messages to come back", messages(5))
	hs.until("the field to be empty", func() bool { return hs.composer().field.Text() == "" })
}

func TestGoingBackIsUndoneAfterTheWindowWasClosed(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", servicetest.Prompted(1, agentsapi.Text{Text: "Find it"}))
		s.Change("s1", func(one *agentsapi.Session) { one.Undo = 7 })
		s.Dropped = []agentsapi.Message{{ID: 3, Kind: agentsapi.KindPrompt, Parts: []agentsapi.Part{agentsapi.Text{Text: "Fix it"}}}}
	})
	hs.Do(hs.c.undoBack)
	hs.until("the message to come back", func() bool { return len(hs.c.page.talk.shown.Messages) == 2 })
	hs.service.Happens("s1", begins)
	hs.until("the work", func() bool { return hs.c.page.talk.shown.Turn != nil })
	hs.Run(func() {
		if wentBack(hs.c, nil) {
			t.Error("it can be undone while the session works")
		}
	})
}

func TestOnlyWhatIsChosenGoesBack(t *testing.T) {
	hs := writing(t, worked)
	hs.back()
	card := hs.Asked().Content
	hs.Do(func() {
		visit(card, func(w widget.Widget) {
			if check, ok := w.(*widget.CheckButton); ok && widget.Describe(check).Name == "The files only" {
				check.Toggle()
			}
		})
	})
	if got := hs.reads(card); strings.Contains(got, "goes away") {
		t.Errorf("the conversation goes too: %q", got)
	}
	hs.press(card, "Go Back")
	if got := sent(hs, "the rewind", rewinds, 1); got[0].Restore != agentsapi.RestoreFiles {
		t.Errorf("asked for %+v", got)
	}
	if hs.written() != "" {
		t.Errorf("the field has %q", hs.written())
	}
}

func TestWithoutFilesOnlyTheConversationGoesBack(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		worked(s)
		s.Past = agentsapi.Past{}
	})
	if got := hs.back(); !strings.Contains(got, "were not kept") || strings.Contains(got, "The files only") {
		t.Errorf("it says %q", got)
	}
	hs.press(hs.Asked().Content, "Go Back")
	if got := sent(hs, "the rewind", rewinds, 1); got[0].Restore != agentsapi.RestoreConversation {
		t.Errorf("asked for %+v", got)
	}
}

func TestASessionAtWorkDoesNotGoBack(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		worked(s)
		s.Happens("s1", begins)
	})
	hs.key(xkb.KeyLeft, app.ModAlt)
	if len(hs.Popovers) != 0 {
		t.Error("one can go back while it works")
	}
}

func TestWhatASessionTookIsSaidInWords(t *testing.T) {
	for _, tc := range []struct {
		name           string
		context, limit int64
		spent          agentsapi.Spending
		want           string
	}{
		{"both", 84_000, 200_000, agentsapi.Spending{Cost: 31 * agentsapi.Dollar / 100, Usage: agentsapi.Usage{Input: 9}, Priced: 9}, "Context 42% full · $0.31"},
		{"little", 1000, 200_000, agentsapi.Spending{Cost: 1, Usage: agentsapi.Usage{Input: 9}, Priced: 9}, "Context 1% full · under $0.01"},
		{"free", 100_000, 200_000, agentsapi.Spending{Usage: agentsapi.Usage{Input: 9}, Priced: 9}, "Context 50% full"},
		{"no window", 100_000, 0, agentsapi.Spending{Cost: 2 * agentsapi.Dollar, Usage: agentsapi.Usage{Input: 9}, Priced: 9}, "$2.00"},
		{"partly unknown", 0, 0, agentsapi.Spending{Cost: 2 * agentsapi.Dollar, Usage: agentsapi.Usage{Input: 9}, Priced: 5}, "over $2.00"},
		{"unknown", 0, 0, agentsapi.Spending{Usage: agentsapi.Usage{Input: 9}}, "Cost So Far: Unknown"},
		{"nothing", 0, 200_000, agentsapi.Spending{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hs := writing(t, func(s *servicetest.Service) {
				worked(s)
				s.Change("s1", func(one *agentsapi.Session) { one.Context, one.Window, one.Spending = tc.context, tc.limit, tc.spent })
			})
			button := hs.composer().spent.button
			if _, got, _ := strings.Cut(hs.called(button), ": "); got != tc.want || button.Visible() != (tc.want != "") {
				t.Errorf("it says %q", got)
			}
		})
	}
}

func TestASessionIsSummedUpFromItsContext(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		worked(s)
		s.Change("s1", func(one *agentsapi.Session) {
			one.Context, one.Window, one.Usage, one.Priced = 84_000, 200_000, agentsapi.Usage{Input: 1200, CacheRead: 340_000, Output: 5600}, 346_800
		})
	})
	hs.Do(func() { hs.composer().spent.button.ClickAt(widget.Point{}) })
	card := hs.Asked().Content
	got := hs.reads(card)
	for _, want := range []string{"84,000 of 200,000 tokens", "1,200 tokens", "340,000 tokens", "5,600 tokens", "No charge by the token"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
	hs.press(card, "Summarize Now")
	sent(hs, "the summary", func(s *servicetest.Service) []struct{} { return slices.Repeat([]struct{}{{}}, s.Folded) }, 1)
}
