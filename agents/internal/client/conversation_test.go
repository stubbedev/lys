package client

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/transcript"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

func answered(id agentsapi.MessageID, reason agentsapi.StopReason) agentsapi.What {
	return agentsapi.MessageFinished{Message: id, Finish: agentsapi.Finish{Reason: reason}}
}

func closed(string) bool { return false }

// shownOf is what a conversation shows of v, with the groups open that opens
// tells.
func shownOf(v desk.Seen, opens func(name string) bool) []transcript.Item {
	made := lines{opens: opens, now: time.Now}
	return made.items(&v)
}

// inWords is a view in words, a line for each section: its kind, the line it
// folds under and what stands below.
func inWords(v *agentsapi.View) string {
	var out strings.Builder
	for _, it := range shownOf(desk.Seen{View: *v}, closed) {
		if _, ok := it.Of.(uidoc.Actions); ok {
			continue
		}
		s := it.Section()
		out.WriteString(s.Kind)
		if s.Apart == uidoc.ApartNone {
			out.WriteString("^")
		}
		out.WriteString(":")
		if parts := s.Summary.Parts; len(parts) > 0 {
			said := make([]string, len(parts))
			for i, p := range parts {
				said[i] = p.Text
			}
			out.WriteString(" [" + strings.Join(said, " · ") + "]")
			if !s.Folded {
				out.WriteString(" open")
			}
		}
		for _, b := range s.Blocks {
			switch b := b.(type) {
			case uidoc.Paragraph:
				out.WriteString(" " + b.Text.Text())
			case uidoc.Note:
				out.WriteString(" (" + b.Text + ")")
			case uidoc.Code:
				out.WriteString(" `" + b.Text + "`")
			case uidoc.Gallery:
				for _, one := range b.Pictures {
					out.WriteString(" picture " + one.Text.Text())
				}
			case uidoc.Diff:
				out.WriteString(" diff of " + b.Path)
			}
		}
		out.WriteString("\n")
	}
	return i18n.Unisolated(out.String())
}

func TestWhatIsSaidShows(t *testing.T) {
	patch := diff.Lines("a\n", "b\n").Unified(3)
	shell := agentsapi.Call{ID: "c1", Tool: "shell", Args: "{}"}
	for _, tc := range []struct {
		name  string
		whats []agentsapi.What
		want  string
	}{
		{"nothing", nil, ""},
		{
			"a prompt as it was typed",
			[]agentsapi.What{servicetest.Prompted(1, agentsapi.Text{Text: "do *this*\n```\nx\n```"}, agentsapi.File{Name: "a.png", MIME: mediatype.PNG}, agentsapi.File{Name: "a.txt", MIME: mediatype.Text})},
			"prompt: do *this* `x`\npictures: picture a.png\nprompt: (File a.txt)\n",
		},
		{"a turn that has not said anything", []agentsapi.What{begins, servicetest.Prompted(1, agentsapi.Text{Text: "hi"})}, "prompt: hi\n"},
		{
			"what was thought and said",
			[]agentsapi.What{begins, servicetest.Answered(2, agentsapi.Reasoning{Text: "hm", Took: 72 * time.Second}, agentsapi.Text{Text: "It **works**"})},
			"thought: [Thought for 1 min 12 s] hm\nanswer: It works\n",
		},
		{"a thought that goes on", []agentsapi.What{begins, servicetest.Answered(2, agentsapi.Reasoning{})}, "thought: [Thinking…]\n"},
		{
			"a call that runs",
			[]agentsapi.What{begins, servicetest.Answered(2, shell), agentsapi.ToolOutput{Call: "c1", Action: "Run make"}, agentsapi.ToolOutput{Call: "c1", Text: strings.Repeat("x\n", 20)}},
			"deed: [Run make · running] open `" + strings.Repeat("x\n", 9) + "x`\n",
		},
		{
			"a call that is asked about",
			[]agentsapi.What{begins, servicetest.Answered(2, shell), agentsapi.ToolOutput{Call: "c1", Action: "Run make"}, agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "a", Call: "c1"}}},
			"deed: [Run make · Waiting for you] (No output.)\n",
		},
		{"calls that ran", []agentsapi.What{servicetest.Answered(2, shell, agentsapi.Call{ID: "c2", Tool: "edit"}, agentsapi.Call{ID: "c3", Tool: "shell"}), servicetest.Resulted(3,
			agentsapi.Result{Call: "c1", Status: agentsapi.StatusOK, Text: "no\n", Detail: agentsapi.Detail{Action: "Run make\nin /tmp", Exit: new(2)}},
			agentsapi.Result{Call: "c2", Status: agentsapi.StatusOK, Text: "Edited.", Detail: agentsapi.Detail{Action: "Edit a.go", Path: "a.go", Diff: patch, Added: 1, Removed: 1}},
			agentsapi.Result{Call: "c3", Status: agentsapi.StatusDenied, Text: "Denied.", Detail: agentsapi.Detail{Action: "Run rm", Hooks: []agentsapi.HookRun{{Name: "guard", Outcome: agentsapi.HookRefused, Text: "no rm"}}}},
		)}, "deed: [Run make · exit status 2] `Run make\nin /tmp` `no`\ndeed^: [Edit a.go · +1 · −1] diff of a.go\ndeed^: [Run rm · denied] `Denied.` (The hook guard refused it: no rm)\n"},
		{
			"a failure in place of a diff",
			[]agentsapi.What{servicetest.Answered(2, shell), servicetest.Resulted(3, agentsapi.Result{Call: "c1", Status: agentsapi.StatusFailed, Text: "Broke.", Detail: agentsapi.Detail{Diff: "what"}})},
			"deed-failed: [shell · Failed] `what` `Broke.`\n",
		},
		{"a call that never ran", []agentsapi.What{servicetest.Answered(2, shell)}, "deed: [shell · did not run] (No output.)\n"},
		{"an answer that was stopped", []agentsapi.What{servicetest.Answered(2, agentsapi.Text{Text: "So"}), answered(2, agentsapi.StopCancelled)}, "answer: So\nstate: (Stopped)\n"},
		{
			"another session",
			[]agentsapi.What{agentsapi.MessageAdded{Message: agentsapi.Message{ID: 1, Kind: agentsapi.KindPeer, Parts: agentsapi.Parts{agentsapi.Said{By: agentsapi.Peer{Title: "Docs"}, Text: "done"}}}}},
			"peer: (From the session “Docs”) done\n",
		},
		{
			"commands that the user ran",
			[]agentsapi.What{
				servicetest.Ran(1, agentsapi.Ran{Command: "make", Output: "no\n", Exit: 2}), servicetest.Ran(2, agentsapi.Ran{Command: "true"}),
				servicetest.Ran(3, agentsapi.Ran{Command: "for i in a; do\ndone"}),
			},
			"deed: [$ · make · exit status 2 · run by you] `no`\ndeed: [$ · true · run by you] (No output.)\ndeed: [$ · for i in a; do · run by you] `for i in a; do\ndone`\n",
		},
		{"what is not the user's to see", []agentsapi.What{agentsapi.MessageAdded{Message: agentsapi.Message{ID: 1, Kind: agentsapi.KindNote, Parts: agentsapi.Parts{agentsapi.Text{Text: "psst"}}}}}, ""},
		{"a turn that failed", []agentsapi.What{agentsapi.SessionChanged{Session: agentsapi.Session{Failed: agentsapi.Errorf(agentsapi.CodeModel, "overloaded")}}}, "failed: overloaded\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := &agentsapi.View{}
			for i, what := range tc.whats {
				if err := v.Apply(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: uint64(i + 1)}, What: what}); err != nil {
					t.Fatal(err)
				}
			}
			if got := inWords(v); got != tc.want {
				t.Errorf("it shows\n%swant\n%s", got, tc.want)
			}
		})
	}
}

// showsLines waits for a conversation of so many rows, the line under each
// message among them.
func (hs *harness) showsLines(want int) {
	hs.t.Helper()
	hs.until("the conversation", func() bool {
		doc := hs.c.page.talk.lines.View.Document()
		return doc != nil && doc.Rows() == want
	})
}

func TestTheConversationGoesOn(t *testing.T) {
	hs := newHarness(t, func(s *servicetest.Service) {
		two(s)
		s.Happens("s1", servicetest.Prompted(5, agentsapi.Text{Text: "Fix it"}), begins, servicetest.Answered(6, agentsapi.Text{Text: "I "}))
	}, setup{memory: Remembered{Session: "s1"}})
	hs.showsLines(3)
	hs.service.Happens("s1", agentsapi.PartGrown{Message: 6, Index: 0, Offset: 2, Text: "look.\n\nIt is broken."})
	hs.showsLines(4)

	hs.Hold()
	hs.service.Refuse(errors.New("not running"))
	hs.until("the loss", func() bool { return hs.c.lost != nil })
	hs.showsLines(4)
	hs.service.Refuse(nil)
	hs.service.Happens("s1", agentsapi.PartGrown{Message: 6, Index: 0, Offset: 22, Text: "\n\nIt works."})
	hs.Elapse()
	hs.showsLines(5)

	hs.Do(func() { hs.c.Open("s2") })
	hs.showsLines(0)
	hs.service.Happens("s2", agentsapi.SessionDeleted{})
	hs.until("the session to be left", func() bool { return hs.c.open() == "" && hs.c.page.says == pageSaysNoSession })
}

func TestNothingWorksWhileTheServiceIsAway(t *testing.T) {
	const (
		works = "site: | New colors | lys: | *Fix the build (Working) | Read the docs"
		rests = "site: | New colors | lys: | *Fix the build | Read the docs"
		atIt  = "Stop, dots, Working, shell running"
	)
	begun := []agentsapi.What{servicetest.Prompted(5, agentsapi.Text{Text: "Fix it"}), begins, servicetest.Answered(6, agentsapi.Call{ID: "a", Tool: "shell"})}
	for name, tc := range map[string]struct {
		back       []agentsapi.What
		talk, side string
	}{
		"goes on":     {nil, atIt, works},
		"interrupted": {[]agentsapi.What{servicetest.Resulted(7, agentsapi.Result{Call: "a", Status: agentsapi.StatusUnknown}), servicetest.Ends}, "shell outcome unknown", rests},
	} {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, func(s *servicetest.Service) {
				two(s)
				s.Happens("s1", begun...)
			}, setup{memory: Remembered{Session: "s1"}})
			hs.Hold()
			hs.atWork(atIt, works)
			hs.service.Refuse(errors.New("not running"))
			hs.atWork("The agents service is not answering. Trying again…, shell outcome unknown", rests)
			hs.service.Refuse(nil)
			hs.service.Happens("s1", tc.back...)
			hs.Elapse()
			hs.atWork(tc.talk, tc.side)
		})
	}
}

// atWork waits until the conversation tells that it goes on as talk, and the
// sidebar as side.
func (hs *harness) atWork(talk, side string) {
	hs.t.Helper()
	tells := func() string {
		var out []string
		hs.Run(func() {
			v := hs.c.page.talk
			if v.shown == nil {
				return
			}
			if v.composer.halt.Visible() {
				out = append(out, "Stop")
			}
			if v.pulse.root.Visible() {
				if v.pulse.dots.Visible() {
					out = append(out, "dots")
				}
				out = append(out, v.pulse.text.Text())
			}
			for _, it := range shownOf(desk.Seen{View: *v.shown, Away: v.away}, closed) {
				if c, ok := it.Of.(called); ok {
					out = append(out, c.Action()+" "+c.End())
				}
			}
		})
		return strings.Join(out, ", ")
	}
	waittest.UntilShowing(hs.t, func() bool { return tells() == talk }, "a conversation with "+talk, tells)
	hs.lists(side)
}

func TestASessionThatIsGoneIsNotReopened(t *testing.T) {
	hs := newHarness(t, two, setup{memory: Remembered{Session: "gone"}})
	hs.until("nothing to be open", func() bool { return hs.c.open() == "" })
}

func TestWhatWasSaidEarlierIsReadWhenAskedFor(t *testing.T) {
	hs := newHarness(t, func(s *servicetest.Service) {
		two(s)
		for id := range agentsapi.MessageID(desk.EarlierMessages + 3) {
			s.Earlier["s1"] = append(s.Earlier["s1"], agentsapi.Message{ID: id + 1, Kind: agentsapi.KindPrompt, Parts: agentsapi.Parts{agentsapi.Text{Text: "more"}}})
		}
		s.Happens("s1", servicetest.Prompted(100, agentsapi.Text{Text: "last"}))
	}, setup{memory: Remembered{Session: "s1"}})
	hs.showsLines(2)
	more := func() (out bool) {
		hs.Run(func() { out = hs.c.page.talk.top.Visible() })
		return out
	}
	if !more() {
		t.Error("nothing offers what was said earlier")
	}
	for _, want := range []int{desk.EarlierMessages + 1, desk.EarlierMessages + 4} {
		hs.Do(hs.c.page.talk.readEarlier)
		hs.showsLines(2 * want)
	}
	if more() {
		t.Error("there is nothing earlier, and it is still offered")
	}
}

func TestALinkOpensOnlyInTheBrowser(t *testing.T) {
	hs := newHarness(t, two, setup{memory: Remembered{Session: "s1"}})
	hs.Run(func() {
		for _, to := range []string{"file:///etc/hosts", "/bin/true", "https://lys.dev"} {
			hs.c.page.talk.opens(to)
		}
	})
	if len(hs.Opened) != 1 || hs.Opened[0] != "https://lys.dev" {
		t.Errorf("opened %q", hs.Opened)
	}
}

// tooltip is a file before and after an edit.
func tooltip() (before, after string) {
	before = "package tooltip\n\nfunc width(text string, scale float64) int {\n\tw := measure(text)\n\treturn int(w * scale)\n}\n"
	after = strings.Replace(before, "int(w * scale)", "int(math.Ceil(w * scale))", 1)
	after = strings.Replace(after, "tooltip\n", "tooltip\n\nimport \"math\"\n", 1)
	return before, after
}

// talk is a session with one of everything in it.
func talk(s *servicetest.Service) {
	keptBusy(s)
	chart := image.NewNRGBA(image.Rect(0, 0, 360, 120))
	for x := range 360 {
		for y := 119; y > 119-(x/40+1)*12; y-- {
			if x%40 < 30 {
				chart.Set(x, y, color.NRGBA{R: 0x4c, G: 0x8d, B: 0xd8, A: 0xff})
			}
		}
	}
	var picture bytes.Buffer
	if err := png.Encode(&picture, chart); err != nil {
		panic(err)
	}
	before, after := tooltip()
	s.Happens("l1", agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r", Started: now.Add(-8 * time.Second), Phase: agentsapi.PhaseTools}},
		servicetest.Prompted(1, agentsapi.Text{Text: "The last letter of a tooltip is cut off at 125 %. Find out why and fix it."}, agentsapi.File{Name: "widths.png", MIME: mediatype.PNG, Data: picture.Bytes()}),
		servicetest.Answered(2, agentsapi.Reasoning{Text: "Where is the width rounded?", Took: 6 * time.Second}, agentsapi.Text{Text: "I look at how the width is measured."},
			agentsapi.Call{ID: "c1", Tool: "search"}, agentsapi.Call{ID: "c2", Tool: "read"}, agentsapi.Call{ID: "c3", Tool: "edit"}),
		agentsapi.MessageFinished{Message: 2, Finish: agentsapi.Finish{Reason: agentsapi.StopTools, Spending: agentsapi.Spending{Usage: agentsapi.Usage{Output: 1240}}}},
		servicetest.Resulted(3,
			agentsapi.Result{Call: "c1", Status: agentsapi.StatusOK, Text: "tooltip.go:5", Detail: agentsapi.Detail{Action: "Search for scale in ui/tooltip"}},
			agentsapi.Result{Call: "c2", Status: agentsapi.StatusOK, Text: before, Detail: agentsapi.Detail{Action: "Read ui/tooltip/tooltip.go"}},
			agentsapi.Result{Call: "c3", Status: agentsapi.StatusOK, Text: "Edited.", Detail: agentsapi.Detail{Action: "Edit ui/tooltip/tooltip.go", Path: "ui/tooltip/tooltip.go", Diff: diff.Lines(before, after).Unified(3), Added: 3, Removed: 1}},
		),
		servicetest.Answered(4, agentsapi.Text{Text: "The width was **cut to whole pixels** instead of rounded up:\n\n```go\nreturn int(math.Ceil(w * scale))\n```\n\n- At 100 % nothing changes.\n- At 125 % it is one pixel wider."}, agentsapi.Call{ID: "c4", Tool: "shell"}),
		agentsapi.ToolOutput{Call: "c4", Action: "Run go test ./ui/tooltip", Command: "go test ./ui/tooltip"},
		agentsapi.ToolOutput{Call: "c4", Text: "=== RUN   TestTheWidthHoldsTheText\n--- PASS: TestTheWidthHoldsTheText (0.01s)\n=== RUN   TestATooltipStaysOnItsOutput\n"},
	)
}

func TestTheConversationScrollsByTheKeys(t *testing.T) {
	hs := newHarness(t, talk, setup{memory: Remembered{Session: "l1"}})
	hs.until("the conversation", func() bool { return hs.c.page.talk.shown != nil })
	hs.lay(windowWidth, windowHeight/2)
	hs.lay(windowWidth, windowHeight/2)
	hs.Do(hs.c.page.takeKeyboard)
	hs.key(xkb.KeyF6, 0)
	if hs.Focused != widget.Widget(hs.c.page.talk.reading) {
		t.Fatalf("the keyboard is in %T", hs.Focused)
	}
	at := func() (y int) {
		hs.Run(func() { _, y = hs.c.page.talk.lines.View.Scroll().Offset() })
		return y
	}
	end := at()
	for _, sym := range []xkb.Keysym{xkb.KeyHome, xkb.KeyDown} {
		hs.key(sym, 0)
		hs.lay(windowWidth, windowHeight/2)
	}
	if y := at(); y <= 0 || y >= end {
		t.Errorf("a line below the top is at %d of %d", y, end)
	}
}

// ranSteps are finished calls, those in odd out of the ordinary.
func ranSteps(count int, odd ...int) []agentsapi.What {
	calls, ended := make(agentsapi.Parts, count), make(agentsapi.Parts, count)
	for i := range count {
		id := agentsapi.CallID(fmt.Sprint("c", i))
		calls[i] = agentsapi.Call{ID: id, Tool: "read"}
		r := agentsapi.Result{Call: id, Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Action: fmt.Sprint("Read ", i)}}
		if slices.Contains(odd, i) {
			r.Status = agentsapi.StatusFailed
		}
		ended[i] = r
	}
	return []agentsapi.What{servicetest.Answered(2, calls...), servicetest.Resulted(3, ended...)}
}

// Lines that were made as a session went on show what those made of the whole
// of it do, whatever they kept.
func TestLinesKeptShowWhatNewOnesDo(t *testing.T) {
	now, open := time.Date(2026, time.October, 5, 23, 0, 0, 0, time.UTC), map[string]bool{}
	made := func() lines {
		return lines{opens: func(name string) bool { return open[name] }, now: func() time.Time { return now }}
	}
	type line struct {
		name string
		of   any
		is   uidoc.SectionSpec
	}
	show := func(l lines, v *desk.Seen) (out []line) {
		for _, it := range l.items(v) {
			out = append(out, line{it.Name, it.Of, it.Section()})
		}
		return out
	}
	kept := made()
	var v agentsapi.View
	happens := func(what string, whats ...agentsapi.What) {
		t.Helper()
		for _, w := range whats {
			next := agentsapi.Cursor{Life: v.Cursor.Life, Seq: v.Cursor.Seq + 1}
			if err := v.Apply(agentsapi.Event{Cursor: next, What: w}); err != nil {
				t.Fatal(err)
			}
		}
		at := desk.Seen{View: v.Clone()}
		got := show(kept, &at)
		kept.items(&at)
		if want := show(made(), &at); !reflect.DeepEqual(got, want) {
			t.Errorf("after %s the lines kept show %+v, want %+v", what, got, want)
		}
		if again := show(kept, &at); !reflect.DeepEqual(again, got) {
			t.Errorf("after %s the lines show %+v at first and then %+v", what, got, again)
		}
	}
	happens("nothing")
	happens("a prompt", servicetest.Prompted(1, agentsapi.Text{Text: "Read it all"}))
	happens("many steps", ranSteps(desk.FewestSteps)...)
	happens("an answer", servicetest.Answered(4, agentsapi.Text{Text: "Read."}), answered(4, agentsapi.StopDone))
	happens("a prompt after it", servicetest.Prompted(5, agentsapi.Text{Text: "And now?"}), agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r"}})
	happens("a call that runs", servicetest.Answered(6, agentsapi.Call{ID: "x", Tool: "shell"}))
	happens("a prompt while it runs", servicetest.Prompted(7, agentsapi.Text{Text: "Hurry"}))
	happens("the result", servicetest.Resulted(8, agentsapi.Result{Call: "x", Status: agentsapi.StatusOK}))
	happens("a turn that ends", agentsapi.TurnEnded{Outcome: agentsapi.Outcome{Run: "r"}})
	open[stepsPrefix+"2.0"] = true
	happens("opening the steps")
	clear(open)
	happens("closing the steps")
	now = now.Add(2 * time.Hour)
	happens("midnight")
	happens("another text of the first answer", agentsapi.PartSet{Message: 4, Part: agentsapi.Text{Text: "Not read."}})
}

func TestManyStepsAreOneLine(t *testing.T) {
	names := func(v *agentsapi.View, open ...string) string {
		var out []string
		for _, it := range shownOf(desk.Seen{View: *v}, func(name string) bool { return slices.Contains(open, name) }) {
			if _, ok := it.Of.(uidoc.Actions); ok {
				continue
			}
			out = append(out, it.Name+" "+i18n.Unisolated(it.Section().Summary.Text()))
		}
		return strings.Join(out, " | ")
	}
	for _, tc := range []struct {
		name  string
		whats []agentsapi.What
		open  string
		want  string
	}{
		{"few", ranSteps(2), "", "2.0 Read 0 | 2.1 Read 1"},
		{"many", ranSteps(3), "", "steps.2.0 Read 3 files"},
		{"many, opened", ranSteps(4), "steps.2.0", "steps.2.0 Read 4 files | 2.0 Read 0 | 2.1 Read 1 | 2.2 Read 2 | 2.3 Read 3"},
		{"one that failed", ranSteps(6, 4), "", "steps.2.0 Read 4 files | 2.4 Read 4 Failed | 2.5 Read 5"},
		{"one that runs", append([]agentsapi.What{begins}, ranSteps(5)[0], servicetest.Resulted(3, ranSteps(4)[1].(agentsapi.MessageAdded).Message.Parts...)), "", "steps.2.0 Read 4 files | 2.4 read running"},
	} {
		v := &agentsapi.View{}
		for i, what := range tc.whats {
			if err := v.Apply(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: uint64(i + 1)}, What: what}); err != nil {
				t.Fatal(err)
			}
		}
		if got := names(v, tc.open); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// What can be done about a message stands under it: the time and to go back
// under a prompt, and under an answer once the turn is over.
func TestWhatCanBeDoneStandsUnderAMessage(t *testing.T) {
	turn := []agentsapi.What{
		begins, servicetest.Prompted(1, agentsapi.Text{Text: "Fix it"}), servicetest.Answered(2, agentsapi.Text{Text: "I look."}, agentsapi.Call{ID: "c", Tool: "read"}),
		servicetest.Resulted(3, agentsapi.Result{Call: "c", Status: agentsapi.StatusOK}), servicetest.Answered(4, agentsapi.Text{Text: "Done."}),
	}
	for _, tc := range []struct {
		name  string
		whats []agentsapi.What
		want  string
	}{
		{"while it works", turn, "1.actions under 1.0: copy-text"},
		{"once it is done", append(slices.Clone(turn), servicetest.Ends), "1.actions under 1.0: copy-text go-back | 4.actions under 4.0: copy-text"},
		{"a picture alone", []agentsapi.What{servicetest.Prompted(1, agentsapi.File{Name: "a.png", MIME: mediatype.PNG})}, "1.actions under 1.0: go-back"},
		{"nothing said", nil, ""},
	} {
		v := &agentsapi.View{}
		for i, what := range tc.whats {
			if err := v.Apply(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: uint64(i + 1)}, What: what}); err != nil {
				t.Fatal(err)
			}
		}
		var out []string
		for _, it := range shownOf(desk.Seen{View: *v}, closed) {
			if of, ok := it.Of.(uidoc.Actions); ok {
				line := []string{it.Name, "under", of.From + ":"}
				for _, b := range of.Buttons {
					line = append(line, b.ID)
				}
				out = append(out, strings.Join(line, " "))
			}
		}
		if got := strings.Join(out, " | "); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAMessageIsCopiedAndGoneBackTo(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", begins, servicetest.Prompted(1, agentsapi.Text{Text: "Fix it"}), servicetest.Answered(2, agentsapi.Text{Text: "It is **done**."}), servicetest.Ends)
	})
	hs.until("the conversation", func() bool { v := hs.c.page.talk.shown; return v != nil && len(v.Messages) == 2 && v.Turn == nil })
	hs.Do(func() { hs.c.page.talk.act("2"+actionsEnd, copyAct) })
	if len(hs.copied) != 1 {
		t.Fatalf("%d copies", len(hs.copied))
	}
	hs.Do(func() { hs.c.page.talk.act("1"+actionsEnd, backAct) })
	hs.until("what goes back", func() bool { return len(hs.Popovers) > 0 })
}

func TestWhatTheTurnIsAtIsTold(t *testing.T) {
	wrote := func(id agentsapi.MessageID, output int64) agentsapi.What {
		return agentsapi.MessageFinished{Message: id, Finish: agentsapi.Finish{Reason: agentsapi.StopTools, Spending: agentsapi.Spending{Usage: agentsapi.Usage{Output: output}}}}
	}
	retries := agentsapi.TurnChanged{Turn: agentsapi.Turn{Started: now, Phase: agentsapi.PhaseRetrying, Retry: &agentsapi.Retry{Reason: "busy"}}}
	for _, tc := range []struct {
		name  string
		after time.Duration
		whats []agentsapi.What
		want  string
	}{
		{"at once", 0, []agentsapi.What{begins}, "Working"},
		{"for a while", 72 * time.Second, []agentsapi.What{begins}, "Working · 1 min 12 s"},
		{"what it wrote for this prompt", 0, []agentsapi.What{begins, servicetest.Answered(1), wrote(1, 900), servicetest.Prompted(2), servicetest.Answered(3), wrote(3, 40)}, "Working · 40 tokens"},
		{"what it wrote in several answers", 0, []agentsapi.What{begins, servicetest.Prompted(1), servicetest.Answered(2), wrote(2, 900), servicetest.Answered(3), wrote(3, 340)}, "Working · 1.2k tokens"},
		{"that it tries again", 0, []agentsapi.What{retries}, "The model did not answer (busy). Trying again…"},
	} {
		v := &agentsapi.View{}
		for i, what := range tc.whats {
			if err := v.Apply(agentsapi.Event{Cursor: agentsapi.Cursor{Seq: uint64(i + 1)}, What: what}); err != nil {
				t.Fatal(err)
			}
		}
		if got := plain(desk.AtWorkFor(v, now.Add(tc.after))); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// plain is text with plain spaces and without isolates.
func plain(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, i18n.Unisolated(text))
}

func TestTheChangesOfASessionAreThoseThatWentWell(t *testing.T) {
	edit := func(path string, status agentsapi.Status, added int) agentsapi.Result {
		return agentsapi.Result{Status: status, Detail: agentsapi.Detail{Path: path, Diff: "d", Added: added, Removed: 1}}
	}
	got := changes([]agentsapi.Message{{Parts: agentsapi.Parts{
		edit("b", agentsapi.StatusOK, 2), edit("a", agentsapi.StatusOK, 1), edit("b", agentsapi.StatusOK, 3), edit("c", agentsapi.StatusFailed, 9),
		agentsapi.Result{Status: agentsapi.StatusOK, Detail: agentsapi.Detail{Path: "read"}},
	}}})
	if len(got) != 2 || got[0].path != "b" || got[0].added != 5 || got[0].removed != 2 || len(got[0].edits) != 2 || got[1].path != "a" {
		t.Errorf("it changed %+v", got)
	}
}

func TestASessionIsReadOnWhereItWasLeft(t *testing.T) {
	hs := newHarness(t, talk, setup{memory: Remembered{Session: "l1"}})
	shown := func(id agentsapi.SessionID) {
		hs.until("the conversation", func() bool { v := hs.c.page.talk.shown; return v != nil && v.Session.ID == id })
	}
	shown("l1")
	win := hs.Frames(hs.c.Root(), windowWidth, windowHeight/2)
	view := hs.c.page.talk.lines.View
	at := func() (y int) {
		hs.Run(func() { _, y = view.Scroll().Offset() })
		return y
	}
	hs.Do(func() {
		view.Home()
		view.ScrollBy(90)
	})
	win.Draw()
	left := at()
	for _, id := range []agentsapi.SessionID{"l2", "l1"} {
		hs.Do(func() { hs.c.Open(id) })
		shown(id)
		win.Draw()
	}
	if back := at(); left == 0 || back != left {
		t.Errorf("it was left at %d and is read on at %d", left, back)
	}
}
