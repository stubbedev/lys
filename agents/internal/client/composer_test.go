package client

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// writing is a window with the keyboard in the field of s1.
func writing(t *testing.T, fill func(*servicetest.Service)) *harness {
	t.Helper()
	hs := newHarness(t, func(s *servicetest.Service) {
		two(s)
		fill(s)
	}, setup{memory: Remembered{Session: "s1"}})
	hs.shows("s1")
	hs.lay(windowWidth, windowHeight)
	hs.Do(hs.c.page.takeKeyboard)
	return hs
}

func (hs *harness) shows(id agentsapi.SessionID) {
	hs.t.Helper()
	hs.until("the session", func() bool { v := hs.c.page.talk.shown; return v != nil && v.Session.ID == id })
}

func (hs *harness) composer() *composer { return hs.c.page.talk.composer }

func (hs *harness) types(text string) {
	hs.t.Helper()
	hs.Do(func() { hs.composer().field.Insert(text) })
	hs.lay(windowWidth, windowHeight)
}

func (hs *harness) written() (text string) {
	hs.Run(func() { text = hs.composer().field.Text() })
	return text
}

func prompted(s *servicetest.Service) []agentsapi.Prompt { return s.Said }

func TestWhatIsWrittenIsSent(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	hs.key(xkb.KeyReturn, 0)
	hs.types("Fix")
	hs.key(xkb.KeyReturn, app.ModShift)
	hs.types("it")
	hs.key(xkb.KeyReturn, 0)
	got := sent(hs, "the prompt", prompted, 1)
	if len(got) != 1 || got[0].Session != "s1" || got[0].Text != "Fix\nit" || hs.written() != "" {
		t.Errorf("sent %+v, and %q is left", got, hs.written())
	}
}

func TestWhatWasNotSentIsWrittenAgain(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	for _, tc := range []struct {
		err  error
		says string
	}{
		{errors.New("the disk is full"), "Not sent: the disk is full"},
		{agentsapi.Errorf(agentsapi.CodeNoModel, "none"), "No model is set up. Add an AI provider in the settings."},
	} {
		hs.Hold()
		hs.service.Refuse(tc.err)
		hs.types("x")
		want := hs.written()
		hs.key(xkb.KeyReturn, 0)
		if hs.written() != want {
			t.Errorf("%q is left of %q", hs.written(), want)
		}
		if got := hs.reads(hs.composer().problem); got != tc.says {
			t.Errorf("it says %q", got)
		}
		hs.service.Refuse(nil)
	}
}

func TestEachSessionKeepsWhatIsWrittenInIt(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	hs.types("half")
	hs.Do(func() { hs.c.Open("s2") })
	if got := hs.written(); got != "" {
		t.Errorf("the other session begins with %q", got)
	}
	hs.Do(func() { hs.c.Open("s1") })
	if got := hs.written(); got != "half" {
		t.Errorf("%q is left", got)
	}
}

func TestWhatWaitsIsTakenBack(t *testing.T) {
	for name, back := range map[string]func(*harness){
		"taken back": func(hs *harness) { hs.press(hs.composer().queue, "Take Back") },
		"stopped":    func(hs *harness) { hs.key('.', app.ModCtrl) },
	} {
		t.Run(name, func(t *testing.T) {
			hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
			hs.Do(func() { hs.composer().files.add([]agentsapi.File{{Name: "a.txt", MIME: mediatype.Text}}) })
			for _, text := range []string{"one", "two"} {
				hs.types(text)
				hs.key(xkb.KeyReturn, 0)
			}
			sent(hs, "the prompts", prompted, 2)
			hs.until("the queue", func() bool { return len(hs.c.page.talk.shown.Queue) == 2 })
			if got := hs.reads(hs.composer().queue); !strings.Contains(got, "Queued until the model gets to it") || !strings.Contains(got, "one two") {
				t.Errorf("it says %q", got)
			}
			hs.types("three")
			hs.service.Cleared = func() {
				hs.until("the empty queue", func() bool { return len(hs.c.page.talk.shown.Queue) == 0 })
			}
			back(hs)
			hs.until("what waited", func() bool { return hs.composer().field.Text() == "one\n\ntwo\n\nthree" })
			hs.Run(func() {
				if files := hs.composer().files.all; len(files) != 1 || files[0].Name != "a.txt" {
					t.Errorf("with it come %+v", files)
				}
			})
		})
	}
}

func TestWhatWaitedAsTheServiceEndedGoesOn(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", agentsapi.QueueChanged{Queue: []agentsapi.Queued{{Text: "later"}}})
	})
	hs.press(hs.composer().queue, "Continue")
	if got := sent(hs, "the empty prompt", prompted, 1); got[0].Text != "" {
		t.Errorf("sent %+v", got)
	}
}

func TestTheQueueStaysAsTheAnswerGoesOn(t *testing.T) {
	queue := agentsapi.QueueChanged{Queue: []agentsapi.Queued{{Text: "later"}}}
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", servicetest.Prompted(1, agentsapi.Text{Text: "go"}), begins, servicetest.Answered(2), agentsapi.PartSet{Message: 2, Part: agentsapi.Text{Text: "Well"}}, queue)
	})
	rows := func() (out []widget.Widget) {
		hs.Run(func() { out = slices.Clone(hs.composer().queue.Children()) })
		return out
	}
	hs.until("the queue", func() bool { return hs.composer().queue.Visible() })
	was := rows()
	hs.service.Happens("s1", agentsapi.PartGrown{Message: 2, Offset: 4, Text: ", then"})
	hs.until("the rest of the answer", func() bool {
		parts := hs.c.page.talk.shown.Messages[1].Parts
		return len(parts) == 1 && parts[0] == agentsapi.Part(agentsapi.Text{Text: "Well, then"})
	})
	if now := rows(); len(was) != 2 || !slices.Equal(now, was) {
		t.Errorf("the %d rows of the queue are others after a word of the answer", len(was))
	}
	hs.service.Happens("s1", agentsapi.TurnEnded{})
	hs.until("the way on", func() bool { return strings.Contains(shownWords(hs.composer().queue), "Continue") })
}

func TestACommandIsOfferedAndRun(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Known = []agentsapi.Command{
			{ID: "user:deploy", Description: "Puts it live", Hint: "<where>"},
			{ID: "project:review"},
			{ID: "skill:review"},
			{ID: "user:broken", Problem: "It cannot be read"},
		}
	})
	hs.types("/")
	if got := hs.reads(hs.composer().offers.root); !strings.Contains(got, "/deploy <where> Puts it live") || !strings.Contains(got, "/project:review") || !strings.Contains(got, "It cannot be read") {
		t.Errorf("offered are %q", got)
	}
	hs.types("dep")
	hs.key(xkb.KeyReturn, 0)
	if got := hs.written(); got != "/deploy " {
		t.Fatalf("it became %q", got)
	}
	hs.types("the site")
	hs.key(xkb.KeyReturn, 0)
	ran := sent(hs, "the command", func(s *servicetest.Service) []agentsapi.RunCommand { return s.Ran }, 1)
	if ran[0].Command != "user:deploy" || ran[0].Arguments != "the site" || ran[0].Session != "s1" {
		t.Errorf("ran %+v", ran)
	}
	hs.types("/etc/hosts is odd")
	hs.key(xkb.KeyReturn, 0)
	if got := sent(hs, "the prompt", prompted, 1); got[0].Text != "/etc/hosts is odd" {
		t.Errorf("sent %+v", got)
	}
}

func TestTheOffersThatStayAreLeftAsTheyAre(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Known = []agentsapi.Command{{ID: "user:deploy", Description: "Puts it live"}, {ID: "user:depend", Description: "Adds a package"}}
	})
	details := func() map[string]*widget.Label {
		out := map[string]*widget.Label{}
		hs.Run(func() {
			for _, l := range treetest.All[*widget.Label](hs.composer().offers.root) {
				out[l.Text()] = l
			}
		})
		return out
	}
	hs.types("/")
	was := details()
	hs.types("de")
	if now := details(); len(was) != 4 || !maps.Equal(now, was) {
		t.Errorf("the same offers are made anew: %d of %d words", len(now), len(was))
	}
	hs.types("plo")
	if now := details(); now["Puts it live"] != was["Puts it live"] || now["Adds a package"] != nil {
		t.Errorf("one offer less leaves %d words", len(now))
	}
	hs.key(xkb.KeyReturn, 0)
	if got := hs.written(); got != "/deploy " {
		t.Errorf("it became %q", got)
	}
}

func TestAFileOfTheProjectIsOffered(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.go", "docs/read me.md", "build.log"} {
		put(t, filepath.Join(root, name), "x")
	}
	put(t, filepath.Join(root, ".gitignore"), "*.log\n")
	hs := newHarness(t, func(s *servicetest.Service) { s.Has(root, "p", "Here", 0) }, setup{memory: Remembered{Session: "p"}})
	hs.shows("p")
	hs.lay(windowWidth, windowHeight)
	hs.Do(hs.c.page.takeKeyboard)
	hs.types("see @")
	if got := hs.reads(hs.composer().offers.root); !strings.Contains(got, "docs/read me.md") || strings.Contains(got, "build.log") {
		t.Errorf("offered are %q", got)
	}
	hs.key(xkb.KeyEscape, 0)
	hs.types("mai")
	hs.Run(func() {
		if hs.composer().offers.shows {
			t.Error("what was closed is offered again")
		}
	})
	hs.types(" @mai")
	hs.key(xkb.KeyReturn, 0)
	if got := hs.written(); got != "see @mai @main.go " {
		t.Errorf("it became %q", got)
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func TestDroppedFilesGoWithThePrompt(t *testing.T) {
	dir := t.TempDir()
	note, blob := filepath.Join(dir, "note.txt"), filepath.Join(dir, "blob.bin")
	put(t, note, "hello")
	put(t, blob, "a\x00b")
	hs := writing(t, func(*servicetest.Service) {})
	hs.Do(func() {
		if !hs.composer().take(mediatype.URIList, []byte(urischeme.File+note+"\r\n"+urischeme.File+blob+"\r\n")) {
			t.Error("the files were not taken")
		}
		if hs.composer().take(mediatype.Text, []byte("x")) {
			t.Error("a text was taken for a file")
		}
	})
	if got := hs.written(); got != blob+" " {
		t.Errorf("it names %q", got)
	}
	hs.key(xkb.KeyReturn, 0)
	got := sent(hs, "the prompt", prompted, 1)[0].Files
	if len(got) != 1 || got[0].Name != "note.txt" || got[0].MIME != mediatype.Text || string(got[0].Data) != "hello" {
		t.Errorf("with it went %+v", got)
	}
}

func TestNoMoreFilesThanAMessageTakes(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	hs.Do(func() { hs.composer().files.add(make([]agentsapi.File, agentsapi.MaxFiles+2)) })
	hs.Run(func() {
		if n := len(hs.composer().files.all); n != agentsapi.MaxFiles || !hs.composer().problem.Visible() {
			t.Errorf("%d files, and it says %q", n, hs.composer().problem.Text())
		}
	})
	hs.key(xkb.KeyBackSpace, 0)
	hs.Run(func() {
		if n := len(hs.composer().files.all); n != agentsapi.MaxFiles-1 {
			t.Errorf("%d files are left", n)
		}
	})
}

func TestTheModelIsChosen(t *testing.T) {
	first, second := agentsapi.ModelRef{Provider: "a", Model: "one"}, agentsapi.ModelRef{Provider: "b", Model: "two"}
	hs := writing(t, func(s *servicetest.Service) {
		s.Offers = []agentsapi.Model{{Ref: first}, {Ref: second, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortHigh}}}
		s.Change("s1", func(one *agentsapi.Session) { one.Model = first })
	})
	choice := hs.composer().choice
	hs.until("the models", func() bool {
		return slices.Equal(choice.model.Items(), []string{"a", "one", "b", "two"}) && choice.model.Selection() == "one"
	})
	hs.Run(func() {
		if choice.effort.Visible() {
			t.Error("a model that takes no effort offers some")
		}
		choice.model.SetSelected(3)
	})
	hs.until("the efforts", func() bool { return choice.effort.Visible() && choice.session.Model == second })
	hs.Do(func() { choice.effort.SetSelected(2) })
	hs.until("the effort", func() bool {
		return choice.session.Effort == agentsapi.EffortHigh && choice.effort.Selection() == "High"
	})
}

// That a session never asks is asked back, once in a project.
func TestToNeverAskIsAskedBackOnce(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	at := func(of agentsapi.Approvals) int {
		return slices.Index(agentsapi.ApprovalsByCare(), of)
	}
	choose := func(of agentsapi.Approvals) { hs.Do(func() { hs.composer().choice.approvals.OnSelect(at(of)) }) }
	holds := func(want agentsapi.Approvals) {
		t.Helper()
		hs.until("the choice", func() bool {
			h := hs.composer().choice
			return h.session.Approvals == want && h.approvals.Selected() == at(want)
		})
	}
	choose(agentsapi.ApproveEdits)
	holds(agentsapi.ApproveEdits)
	choose(agentsapi.ApproveAll)
	holds(agentsapi.ApproveEdits)
	card := hs.Asked().Content
	if got := hs.reads(card); !strings.Contains(got, "Agents in lys may run any command and change any file you can, without asking.") {
		t.Errorf("it says %q", got)
	}
	hs.press(card, "Cancel")
	holds(agentsapi.ApproveEdits)
	choose(agentsapi.ApproveAll)
	hs.press(hs.Asked().Content, "Never Ask")
	holds(agentsapi.ApproveAll)
	choose(agentsapi.ApproveByRules)
	holds(agentsapi.ApproveByRules)
	choose(agentsapi.ApproveAll)
	holds(agentsapi.ApproveAll)
}

// That sessions never ask is asked back where it is set, not by each of them.
func TestANewSessionAsksAsTheConfigSays(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Approvals = agentsapi.ApproveAll
		s.Change("s2", func(one *agentsapi.Session) { one.Title, one.Context = "", 0 })
	})
	in := hs.c.current().ID
	hs.Do(func() { hs.c.begin(in) })
	hs.until("the unused session", func() bool {
		h := hs.composer().choice
		return h.session.ID == "s2" && h.session.Approvals == agentsapi.ApproveAll && h.approvals.HasClass("agents-unasked")
	})
	begun := 0
	hs.Do(func() {
		hs.service.Mu.Lock()
		defer hs.service.Mu.Unlock()
		begun = hs.service.Begun
	})
	if begun != 0 {
		t.Errorf("%d sessions were begun", begun)
	}
}

func TestTheFieldSaysWhatItIsFor(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", servicetest.Prompted(1, agentsapi.Text{Text: "Fix it"}))
		s.Change("s2", func(one *agentsapi.Session) { one.Context = 0 })
	})
	says := func(want string) {
		t.Helper()
		hs.until(want, func() bool { return i18n.Unisolated(hs.composer().field.Placeholder()) == want })
	}
	says("Reply…")
	hs.Do(func() { hs.c.Open("s2") })
	says("Ask for a change in lys, or about it")
}

func TestOnlyWhatIsNextStandsOut(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
	filled := func(where string, want bool) {
		t.Helper()
		var got bool
		hs.Run(func() { got = hs.composer().send.HasClass(css.SuggestedAction) })
		if got != want {
			t.Errorf("%s: Send stands out: %v", where, got)
		}
	}
	filled("nothing is written", false)
	hs.types("Go on")
	filled("something is written", true)
	hs.service.Happens("s1", asksFor(agentsapi.Approval{ID: "a"}))
	hs.isAsked("a")
	filled("a question waits", false)
	hs.service.Happens("s1", agentsapi.AskClosed{Ask: "a"})
	hs.until("the question to go", func() bool { return hs.c.page.talk.asks.shown == nil })
	filled("it is answered", true)
}

func TestStopStandsInThePlaceOfSend(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	shows := func(where string, stops bool) {
		t.Helper()
		hs.until(where, func() bool { return hs.composer().halt.Visible() == stops && hs.composer().send.Visible() != stops })
	}
	shows("at rest", false)
	hs.service.Happens("s1", begins)
	shows("it works", true)
	hs.types("And then")
	shows("something waits to be sent", false)
	hs.Do(func() { hs.composer().write(desk.Draft{}) })
	shows("it was taken out again", true)
	hs.service.Happens("s1", servicetest.Ends)
	shows("the turn ended", false)
}

func TestTheMenuBeginsACommandOrAFile(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	hs.types("look at")
	hs.Do(func() { hs.composer().mark(desk.FileMark) })
	if got := hs.composer().field.Text(); got != "look at @" {
		t.Errorf("the field has %q", got)
	}
	hs.Do(func() { hs.composer().mark(desk.CommandMark) })
	if got := hs.composer().field.Text(); got != "/look at @" {
		t.Errorf("the field has %q", got)
	}
}

func TestTheKeyboardGoesToTheFieldOnceThereIsOne(t *testing.T) {
	hs := newHarness(t, two, setup{})
	hs.Do(func() { hs.c.turnTo("s1") })
	hs.until("the field to have the keyboard", func() bool { return hs.Focused == widget.Widget(hs.composer().field) })
}
