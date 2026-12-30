package tui

import (
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/urischeme"
)

func TestMain(m *testing.M) { testhome.Run(m) }

const (
	home = "/home/user"
	lys  = home + "/lys"
	site = home + "/site"
	// talked is the session of editing.
	talked = servicetest.Knots
)

var now = servicetest.Now

// harness is the client over a service, without a terminal.
type harness struct {
	t       *testing.T
	c       *Client
	service *servicetest.Service
	came    chan tea.Msg
	quit    bool
}

// run has the client show what fill has the service hold, in the project lys.
func run(t *testing.T, fill func(*servicetest.Service), cols, rows int, test func(h *harness)) {
	t.Helper()
	runAs(t, func(*Config) {}, fill, cols, rows, test)
}

// runAs is run of a client whose config set changes.
func runAs(t *testing.T, set func(*Config), fill func(*servicetest.Service), cols, rows int, test func(h *harness)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		h := &harness{t: t, service: servicetest.New(), came: make(chan tea.Msg)}
		fill(h.service)
		cfg := Config{
			Service: h.service, Dir: lys, Home: home, Environ: func() []string { return nil }, Zone: time.UTC, Now: func() time.Time { return now },
		}
		set(&cfg)
		h.c = New(ctx, cfg)
		h.do(h.c.Init())
		h.send(tea.WindowSizeMsg{Width: cols, Height: rows})
		if s, ok := h.c.projects.Session(talked); ok && !desk.Blank(s) && h.service.Views[talked].Messages != nil {
			h.do(h.c.open(talked))
			h.settle()
		}
		test(h)
		stop()
		time.Sleep(time.Hour)
	})
}

func (h *harness) do(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		select {
		case h.came <- msg:
		case <-h.c.ctx.Done():
		}
	}()
}

// settle has everything done that was begun, without the time going on.
func (h *harness) settle() {
	for {
		synctest.Wait()
		select {
		case msg := <-h.came:
			switch msg := msg.(type) {
			case nil:
			case tea.BatchMsg:
				for _, cmd := range msg {
					h.do(cmd)
				}
			case tea.QuitMsg:
				h.quit = true
			default:
				_, cmd := h.c.Update(msg)
				h.c.View()
				h.do(cmd)
			}
		default:
			return
		}
	}
}

func (h *harness) send(msg tea.Msg) {
	_, cmd := h.c.Update(msg)
	h.do(cmd)
	h.settle()
}

func (h *harness) press(keys ...tea.KeyPressMsg) {
	for _, k := range keys {
		h.send(k)
	}
}

func (h *harness) write(text string) {
	for _, r := range text {
		h.press(letter(r))
	}
}

// waits has time go by.
func (h *harness) waits(d time.Duration) {
	time.Sleep(d)
	h.settle()
}

func (h *harness) happens(whats ...agentsapi.What) {
	h.service.Happens(h.c.session, whats...)
	h.settle()
}

// text is what stands on the screen.
func (h *harness) text() string {
	return ansi.Strip(h.c.View().Content)
}

func (h *harness) shows(wants ...string) {
	h.t.Helper()
	got := h.text()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			h.t.Errorf("%q is not in\n%s", want, got)
		}
	}
}

func (h *harness) hides(wants ...string) {
	h.t.Helper()
	got := h.text()
	for _, want := range wants {
		if strings.Contains(got, want) {
			h.t.Errorf("%q is in\n%s", want, got)
		}
	}
}

func stroke(code rune, mod ...tea.KeyMod) tea.KeyPressMsg {
	k := tea.KeyPressMsg{Code: code}
	for _, m := range mod {
		k.Mod |= m
	}
	return k
}

func letter(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }

var (
	enter   = stroke(tea.KeyEnter)
	newLine = stroke(tea.KeyEnter, tea.ModShift)
	onward  = stroke(tea.KeyTab)
	up      = stroke(tea.KeyUp)
	down    = stroke(tea.KeyDown)
	escape  = stroke(tea.KeyEscape)
	erase   = stroke(tea.KeyBackspace)
	more    = stroke('p', tea.ModCtrl)
	quit    = stroke('c', tea.ModCtrl)
	undo    = stroke('z', tea.ModCtrl)
	another = stroke('n', tea.ModCtrl)
)

// projects are two of them, with sessions to go on with.
func projects(s *servicetest.Service) {
	s.Has(site, "w1", "Colors of the new header", 3*time.Hour)
	s.Has(lys, "l3", "Notes of the release", 5*time.Hour)
	s.Has(lys, "l2", "Retry uploads on 503", 40*time.Minute)
	s.Has(lys, talked, "Rounding of the tooltip at 125 %", 4*time.Minute)
	s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "next"}}
	s.Offers = []agentsapi.Model{
		{Ref: agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, Efforts: []agentsapi.Effort{agentsapi.EffortLow, agentsapi.EffortHigh}},
		{Ref: agentsapi.ModelRef{Provider: "claude", Model: "claude-haiku-5-5"}},
	}
}

var begins = agentsapi.TurnChanged{Turn: agentsapi.Turn{Run: "r", Started: now.Add(-48 * time.Second), Phase: agentsapi.PhaseTools}}

const (
	before125 = "package tooltip\n\nfunc width(text string, scale float64) int {\n\tw := measure(text)\n\treturn int(w * scale)\n}\n"
	after125  = "package tooltip\n\nimport \"math\"\n\nfunc width(text string, scale float64) int {\n\tw := measure(text)\n\treturn int(math.Ceil(w * scale))\n}\n"
)

// said is a session that is asked whether a command may run.
func said(s *servicetest.Service) {
	projects(s)
	s.Change(talked, func(one *agentsapi.Session) {
		one.Model, one.Effort, one.Approvals = agentsapi.ModelRef{Provider: "claude", Model: "claude-opus-5-6"}, agentsapi.EffortHigh, agentsapi.ApproveByRules
		one.Context, one.Window = 68_000, 200_000
	})
	patch := diff.Lines(before125, after125).Unified(2)
	did := func(call agentsapi.CallID, d agentsapi.Detail) agentsapi.Result {
		return agentsapi.Result{Call: call, Status: agentsapi.StatusOK, Text: "found", Detail: d}
	}
	s.Happens(talked, begins,
		servicetest.Prompted(1, agentsapi.Text{Text: "The last letter of a tooltip is cut off at 125 %. Find out why and fix it."}, agentsapi.File{Name: "widths.png", MIME: mediatype.PNG, Data: []byte("png")}),
		servicetest.Answered(2, agentsapi.Reasoning{Text: "Where is the width rounded?", Took: 6 * time.Second}, agentsapi.Text{Text: "I look at how the width is measured."},
			agentsapi.Call{ID: "c1", Tool: "search"}, agentsapi.Call{ID: "c2", Tool: "read"}, agentsapi.Call{ID: "c3", Tool: "edit"}),
		servicetest.Resulted(3, did("c1", agentsapi.Detail{Action: "Search for scale in ui/tooltip"}), did("c2", agentsapi.Detail{Action: "Read ui/tooltip/tooltip.go", Path: lys + "/ui/tooltip/tooltip.go"}),
			did("c3", agentsapi.Detail{Action: "Edit ui/tooltip/tooltip.go", Path: lys + "/ui/tooltip/tooltip.go", Diff: patch, Added: 3, Removed: 1})),
		servicetest.Answered(4, agentsapi.Text{Text: "The width is **rounded down** after it is scaled:\n\n- `measure` gives 82.4 pixels\n- at 125 % that is 103, but the text takes 103.2\n\nIt is rounded up now. I run the tests."},
			agentsapi.Call{ID: "c4", Tool: "shell"}),
	)
}

// editing is said, asked about a command.
func editing(s *servicetest.Service) {
	said(s)
	s.Happens(talked, agentsapi.ApprovalAsked{Approval: approval})
}

var approval = agentsapi.Approval{
	ID: "a", Call: "c4", Tool: "shell", Action: "Run go test ./ui/tooltip", Detail: agentsapi.Detail{Command: "go test ./ui/tooltip", Dir: lys},
	Always: []agentsapi.Grant{{Rule: "shell:go test", Says: "Commands that begin with “go test”"}}, Extent: agentsapi.ExtentProject, Covers: "In every session of this project",
}

func TestTheScreenFitsEveryTerminal(t *testing.T) {
	for _, fill := range []func(*servicetest.Service){projects, said, editing} {
		for _, size := range [][2]int{{200, 60}, {100, 30}, {60, 24}, {30, 10}, {8, 4}, {1, 1}} {
			run(t, fill, size[0], size[1], func(h *harness) {
				for _, keys := range [][]tea.KeyPressMsg{nil, {onward}, {more}} {
					h.press(keys...)
					lines := strings.Split(h.c.View().Content, "\n")
					if len(lines) != size[1] {
						t.Errorf("%v has %d lines", size, len(lines))
					}
					for _, l := range lines {
						if lipgloss.Width(l) > size[0] {
							t.Errorf("%v: %q is %d wide", size, ansi.Strip(l), lipgloss.Width(l))
						}
					}
				}
			})
		}
	}
}

func TestWhatTheFirstScreenTells(t *testing.T) {
	run(t, projects, 100, 30, func(h *harness) {
		h.shows("What shall we do in lys?", "Ask for a change in lys, or about it", "Ask First", "In lys", "main", "Recent", "Rounding of the tooltip", "Colors of the new header", "site", "Enter Send", "Ctrl+P")
	})
}

func TestANarrowTerminalStillNamesTheKeyToEverything(t *testing.T) {
	for _, fill := range []func(*servicetest.Service){projects, said, editing} {
		run(t, fill, 60, 24, func(h *harness) { h.shows("Ctrl+P More Actions") })
	}
}

func TestEveryWordIsThere(t *testing.T) {
	for name, keys := range map[string][]tea.KeyPressMsg{"the field": nil, "the list": {onward}, "the question": {onward, onward}, "the actions": {more}} {
		for _, fill := range []func(*servicetest.Service){projects, said, editing} {
			run(t, fill, 100, 40, func(h *harness) {
				h.press(keys...)
				if got := h.text(); strings.Contains(got, "No localization") || strings.Contains(got, "agents-") {
					t.Errorf("in %s a word is missing:\n%s", name, got)
				}
			})
		}
	}
}

func TestTheKeysOfTheFirstScreen(t *testing.T) {
	for name, tc := range map[string]struct {
		keys []tea.KeyPressMsg
		said string
		open agentsapi.SessionID
	}{
		"nothing to send":     {keys: []tea.KeyPressMsg{letter(' '), enter}},
		"a prompt":            {keys: []tea.KeyPressMsg{letter('a'), newLine, letter('b'), enter}, said: "a\nb"},
		"the second session":  {keys: []tea.KeyPressMsg{onward, down, enter}, open: "l2"},
		"from the field":      {keys: []tea.KeyPressMsg{down, enter}, open: talked},
		"back to the field":   {keys: []tea.KeyPressMsg{onward, up, letter('a'), enter}, said: "a"},
		"writing in the list": {keys: []tea.KeyPressMsg{onward, letter('a'), enter}, said: "a"},
		"no further":          {keys: []tea.KeyPressMsg{onward, down, down, down, down, down, enter}, open: "l3"},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, projects, 100, 30, func(h *harness) {
				began := h.c.session
				h.press(tc.keys...)
				if tc.open == "" {
					tc.open = began
				}
				var want []string
				if tc.said != "" {
					want = []string{tc.said}
				}
				var sent []string
				for _, p := range h.service.Said {
					sent = append(sent, p.Text)
				}
				if h.c.session != tc.open || !slices.Equal(sent, want) {
					t.Errorf("%s is open and %q sent", h.c.session, sent)
				}
			})
		})
	}
}

func TestASessionWithoutAPromptIsUsedAgain(t *testing.T) {
	run(t, func(s *servicetest.Service) {
		projects(s)
		s.Has(lys, "blank", "", 0)
		s.Change("blank", func(one *agentsapi.Session) { one.Context = 0 })
	}, 100, 30, func(h *harness) {
		if h.c.session != "blank" || h.service.Begun != 0 {
			t.Errorf("%s is open, and %d were begun", h.c.session, h.service.Begun)
		}
	})
}

func TestASessionBeginsWithItsApprovals(t *testing.T) {
	for name, tc := range map[string]struct {
		blank  bool
		wanted agentsapi.Approvals
		config agentsapi.Approvals
		first  agentsapi.Approvals
	}{
		"as the config says":           {config: agentsapi.ApproveAll, first: agentsapi.ApproveAll},
		"one that is used again":       {blank: true, config: agentsapi.ApproveAll, first: agentsapi.ApproveAll},
		"never asking":                 {wanted: agentsapi.ApproveAll, config: agentsapi.ApproveEdits, first: agentsapi.ApproveAll},
		"never asking, one used again": {blank: true, wanted: agentsapi.ApproveAll, config: agentsapi.ApproveEdits, first: agentsapi.ApproveAll},
	} {
		t.Run(name, func(t *testing.T) {
			runAs(t, func(cfg *Config) { cfg.Approvals = tc.wanted }, func(s *servicetest.Service) {
				projects(s)
				s.Approvals = tc.config
				if tc.blank {
					s.Has(lys, "blank", "", 0)
					s.Change("blank", func(one *agentsapi.Session) { one.Context = 0 })
				}
			}, 100, 44, func(h *harness) {
				if got := h.c.seen.Session; got.Approvals != tc.first || (got.ID == "blank") != tc.blank {
					t.Errorf("it begins with %+v", got)
				}
				h.shows("Never Ask")
				h.happens(servicetest.Prompted(1, agentsapi.Text{Text: "Fix it"}))
				h.service.Change(h.c.session, func(one *agentsapi.Session) { one.Title = "Fixed" })
				h.settle()
				was := h.c.session
				h.press(another)
				if got := h.c.seen.Session; got.ID == was || got.Approvals != tc.config {
					t.Errorf("then comes %+v", got)
				}
			})
		})
	}
}

func TestTheConversation(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.shows("Rounding of the tooltip", "lys", "34% full", "│ The last letter of a tooltip", "widths.png", "Thought for 6", "I look at how", "Searched once, read one file, edited one file   +3 −1",
			"The width is rounded down", "• measure gives", "shell", "running", "Working · 48", "Reply…", "Esc Stop")
		h.hides("Read ui/tooltip/tooltip.go", "Where is the width")
		h.press(onward, up, up)
		h.press(enter)
		h.shows("Read ui/tooltip/tooltip.go")
		h.press(down, down, down, enter)
		h.shows(`+ import "math"`, "-     return int(w * scale)", "+     return int(math.Ceil(w * scale))")
		h.press(enter)
		h.hides(`import "math"`)
		h.write("x")
		if got := h.c.field.area.Value(); got != "x" || h.c.focus != onField {
			t.Errorf("the field has %q", got)
		}
	})
}

func TestCodeInALineIsToldApart(t *testing.T) {
	run(t, said, 100, 60, func(h *harness) {
		for _, tc := range []struct {
			profile colorprofile.Profile
			want    string
		}{
			{colorprofile.ANSI, strong.Render("measure") + " gives"},
			{colorprofile.NoTTY, "`measure` gives"},
			{colorprofile.ASCII, strong.Render("measure") + " gives"},
		} {
			h.send(tea.ColorProfileMsg{Profile: tc.profile})
			if got := h.c.View().Content; !strings.Contains(got, tc.want) {
				t.Errorf("with %s %q is not in %q", tc.profile, tc.want, got)
			}
		}
	})
}

func TestWhatACommandWritesShowsWhileItRuns(t *testing.T) {
	run(t, said, 100, 50, func(h *harness) {
		h.happens(agentsapi.ToolOutput{Call: "c4", Action: "Run go test", Command: "go test ./...", Text: "first\n" + strings.Repeat("line\n", liveLines) + "\x1b[31mthe end\x1b[0m\x1b]0;title\a\n"})
		h.shows("$ go test ./...", "the end")
		h.hides("first", "title")
		h.happens(servicetest.Resulted(5, agentsapi.Result{Call: "c4", Status: agentsapi.StatusOK, Text: "ok", Detail: agentsapi.Detail{Command: "go test ./...", Exit: new(1)}}), servicetest.Ends)
		h.shows("exit status 1")
		h.hides("the end", "Working", "Esc Stop")
	})
}

// styles are the sequences that color or stress text.
var styles = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func TestTheColorsAreThoseOfTheTerminal(t *testing.T) {
	run(t, editing, 100, 60, func(h *harness) {
		h.press(onward, up, up, enter, down, down, down, enter)
		for _, style := range styles.FindAllStringSubmatch(h.c.View().Content, -1) {
			for code := range strings.SplitSeq(style[1], ";") {
				n, _ := strconv.Atoi(code)
				if stress, dim, bright := n < 30, n >= 30 && n <= 37 || n == 39, n >= 90 && n <= 97; !stress && !dim && !bright {
					t.Errorf("%q sets a color of its own, or a background", style[0])
				}
			}
		}
		h.shows("›", "5 -", "7 +", "+3 −1")
	})
}

func TestNothingSteersTheTerminal(t *testing.T) {
	const evil = "\x1b[2J\x1b]52;c;aGk=\a\u202eevil\u009b2J"
	run(t, func(s *servicetest.Service) {
		projects(s)
		ask := approval
		ask.Detail.Command = "rm x" + evil
		s.Change(talked, func(one *agentsapi.Session) { one.Title = "t" + evil })
		s.Happens(talked, begins, servicetest.Prompted(1, agentsapi.Text{Text: evil}),
			servicetest.Answered(2, agentsapi.Text{Text: evil + "\n\n&#27;]0;x&#7; [a](http://x&#27;y)\n\n```\n" + evil + "\n```"}, agentsapi.Call{ID: "c4", Tool: "shell" + evil}),
			agentsapi.ApprovalAsked{Approval: ask})
	}, 100, 60, func(h *harness) {
		content := h.c.View().Content
		bare := ansi.Strip(content)
		if strings.ContainsAny(bare, "\x1b\a\u202e\u009b") {
			t.Errorf("%q steers the terminal", bare)
		}
		for _, sign := range []string{"\x1b[2J", "\x1b]", "\u202e", "\u009b"} {
			if strings.Contains(content, sign) {
				t.Errorf("%q is in %q", sign, content)
			}
		}
		h.shows("rm x␛[2J")
	})
}

func TestAnApprovalIsAnsweredByOneKey(t *testing.T) {
	for name, tc := range map[string]struct {
		key  tea.KeyPressMsg
		want agentsapi.Decision
	}{
		"once": {letter('1'), agentsapi.AllowOnce}, "deny": {letter('2'), agentsapi.Deny}, "always": {letter('3'), agentsapi.AllowAlways}, "escape": {escape, agentsapi.Deny},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, editing, 100, 44, func(h *harness) {
				h.shows("Run this command?", "$ go test ./ui/tooltip", "In ~/lys", "1  Allow Once", "2  Deny", "3  Always for This Project", "Commands that begin with", "Waiting for you")
				h.hides("Reply…", "Working")
				h.waits(desk.SettleTime)
				h.press(tc.key)
				want := []agentsapi.AnswerApproval{{Session: talked, Ask: "a", Decision: tc.want}}
				if !reflect.DeepEqual(h.service.Decided, want) {
					t.Errorf("it is answered %+v", h.service.Decided)
				}
				h.hides("Run this command?")
				h.shows("Reply…")
			})
		})
	}
}

func TestAKeyMeantForSomethingElseAnswersNothing(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.write("I wanted ")
		h.happens(agentsapi.ApprovalAsked{Approval: approval})
		h.write("1")
		h.shows("Run this command?", "I wanted 1")
		h.waits(desk.SettleTime)
		h.write("2")
		if got := h.c.field.area.Value(); got != "I wanted 12" || len(h.service.Decided) > 0 {
			t.Errorf("the field has %q, and it is answered %+v", got, h.service.Decided)
		}
		h.press(onward, letter('1'))
		if len(h.service.Decided) != 1 {
			t.Error("with the keyboard in the question it is not answered")
		}
	})
	run(t, editing, 100, 44, func(h *harness) {
		h.press(escape, enter, letter('1'))
		if got := h.c.field.area.Value(); got != "1" || len(h.service.Decided) > 0 {
			t.Errorf("a question that just came: the field has %q, and it is answered %+v", got, h.service.Decided)
		}
	})
	run(t, func(s *servicetest.Service) {
		said(s)
		ask := approval
		ask.Always = nil
		s.Happens(talked, agentsapi.ApprovalAsked{Approval: ask})
	}, 100, 44, func(h *harness) {
		h.waits(desk.SettleTime)
		h.hides("Always for")
		h.press(letter('3'))
		if len(h.service.Decided) > 0 {
			t.Errorf("what is not offered is answered: %+v", h.service.Decided)
		}
	})
}

func TestAnEditIsAskedAboutWithAllOfIt(t *testing.T) {
	run(t, func(s *servicetest.Service) {
		said(s)
		s.Happens(talked, agentsapi.ApprovalAsked{Approval: agentsapi.Approval{ID: "a", Call: "c4", Tool: "edit", Detail: agentsapi.Detail{
			Path: lys + "/a.txt", Diff: diff.Lines("", strings.Repeat("line\n", 30)+"the end\n").Unified(3), Added: 31,
		}}})
	}, 100, 30, func(h *harness) {
		h.waits(desk.SettleTime)
		h.shows("Change a.txt?", " 1 + line", "more", "Up/Down Scroll")
		h.hides("the end")
		for range 31 {
			h.press(down)
		}
		h.shows("31 + the end")
		h.hides("more")
	})
}

func TestAFormIsAnsweredQuestionByQuestion(t *testing.T) {
	form := agentsapi.Form{ID: "f", Questions: []agentsapi.Question{
		{Label: "db", Question: "Which database?", Kind: agentsapi.QuestionSingle, Choices: []agentsapi.Choice{{Label: "SQLite", Description: "One file"}, {Label: "Postgres"}}},
		{Label: "with", Question: "With what?", Kind: agentsapi.QuestionMultiple, Choices: []agentsapi.Choice{{Label: "Tests"}, {Label: "Docs"}, {Label: "Logs"}}},
		{Label: "sure", Question: "Sure?", Kind: agentsapi.QuestionYesNo},
		{Label: "name", Question: "Which name?", Kind: agentsapi.QuestionText},
	}}
	run(t, func(s *servicetest.Service) {
		said(s)
		s.Happens(talked, agentsapi.FormAsked{Form: form})
	}, 100, 44, func(h *harness) {
		h.waits(desk.SettleTime)
		h.shows("Which database?", "Question 1 of 4", "2  Postgres", "One file", "Esc Skip")
		h.press(letter('2'))
		h.shows("With what?", "[ ] Docs")
		h.press(letter('1'), letter('2'), letter('3'), letter('2'), enter)
		h.shows("Sure?", "1  Yes")
		h.press(letter('1'))
		h.shows("Which name?")
		h.write("1 a")
		h.press(enter)
		want := []agentsapi.AnswerForm{{Session: talked, Ask: "f", Replies: []agentsapi.Reply{{Chosen: []string{"Postgres"}}, {Chosen: []string{"Tests", "Logs"}}, {Chosen: []string{agentsapi.ChoiceYes}}, {Text: "1 a"}}}}
		if !reflect.DeepEqual(h.service.Replied, want) {
			t.Errorf("it is answered %+v", h.service.Replied)
		}
		if err := form.CheckReplies(h.service.Replied[0].Replies); err != nil {
			t.Error(err)
		}
	})
}

func TestWhatWaitedComesBackWithItsFiles(t *testing.T) {
	picture := agentsapi.File{Name: "a.png", MIME: mediatype.PNG, Data: []byte("png")}
	for name, back := range map[string]tea.KeyPressMsg{"taken back": up, "stopped": escape} {
		t.Run(name, func(t *testing.T) {
			run(t, said, 100, 44, func(h *harness) {
				h.c.field.files = []agentsapi.File{picture}
				h.write("and this")
				h.press(enter)
				h.shows("Queued until the model gets to it", "and this", "Up Take Back")
				h.press(back)
				if got, want := h.c.field.draft(), (desk.Draft{Text: "and this", Files: []agentsapi.File{picture}}); !reflect.DeepEqual(got, want) {
					t.Errorf("the field has %+v", got)
				}
				h.shows("a.png")
				h.hides("Queued until")
			})
		})
	}
}

func TestAPasteOfManyLinesIsOnePrompt(t *testing.T) {
	paste := strings.TrimSuffix(strings.Repeat("a line of it\n", 400), "\n")
	run(t, said, 60, 24, func(h *harness) {
		h.send(tea.PasteMsg{Content: paste})
		if len(h.service.Said) > 0 {
			t.Fatal("a paste sends itself")
		}
		if rows := h.c.field.area.Height(); rows > tallest {
			t.Errorf("the field has %d rows", rows)
		}
		h.press(enter)
		if len(h.service.Said) != 1 || h.service.Said[0].Text != paste {
			t.Errorf("%d prompts are sent", len(h.service.Said))
		}
	})
}

func TestTheFileOfAPastedPathGoesAlong(t *testing.T) {
	dir := t.TempDir()
	drawn := filepath.Join(dir, "a picture.png")
	file, err := os.Create(drawn)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(file, image.NewGray(image.Rect(0, 0, 1, 1))), file.Close()); err != nil {
		t.Fatal(err)
	}
	for paste, want := range map[string]struct {
		text  string
		files int
	}{
		drawn: {"", 1}, "'" + drawn + "'": {"", 1}, strings.ReplaceAll(drawn, " ", `\ `): {"", 1}, urischeme.File + strings.ReplaceAll(drawn, " ", "%20"): {"", 1},
		filepath.Join(dir, "none"): {filepath.Join(dir, "none"), 0}, "/ is the root": {"/ is the root", 0}, dir: {dir + " ", 0},
	} {
		run(t, said, 100, 44, func(h *harness) {
			h.send(tea.PasteMsg{Content: paste})
			if got := h.c.field.draft(); got.Text != want.text || len(got.Files) != want.files {
				t.Errorf("%q becomes %q with %d files", paste, got.Text, len(got.Files))
			}
		})
	}
}

func TestCommandsAreOffered(t *testing.T) {
	run(t, func(s *servicetest.Service) {
		said(s)
		s.Known = []agentsapi.Command{{ID: "user:review", Description: "Review the changes"}, {ID: "user:release", Hint: "[version]"}}
	}, 100, 44, func(h *harness) {
		h.write("/re")
		h.shows("/review", "Review the changes", "/release [version]")
		h.write("l")
		h.hides("Review the changes")
		h.press(enter)
		if got := h.c.field.area.Value(); got != "/release " {
			t.Errorf("the field has %q", got)
		}
		h.write("2")
		h.press(enter)
		if ran := h.service.Ran; len(ran) != 1 || ran[0].Command != "user:release" || ran[0].Arguments != "2" {
			t.Errorf("there ran %+v", ran)
		}
	})
}

func TestTheActionsOfTheKeyboard(t *testing.T) {
	choose := func(h *harness, words ...string) {
		h.press(more)
		for _, w := range words {
			h.write(w)
			h.press(enter)
		}
	}
	session := func(h *harness) agentsapi.Session { return h.service.Views[talked].Session }
	for name, tc := range map[string]struct {
		do   func(h *harness)
		well func(h *harness) bool
	}{
		"model":    {func(h *harness) { choose(h, "model", "haiku") }, func(h *harness) bool { return session(h).Model.Model == "claude-haiku-5-5" }},
		"effort":   {func(h *harness) { choose(h, "effort", "low") }, func(h *harness) bool { return session(h).Effort == agentsapi.EffortLow }},
		"edits":    {func(h *harness) { choose(h, "when", "edit") }, func(h *harness) bool { return session(h).Approvals == agentsapi.ApproveEdits }},
		"not sure": {func(h *harness) { choose(h, "when", "never"); h.press(enter) }, func(h *harness) bool { return session(h).Approvals == agentsapi.ApproveByRules }},
		"never":    {func(h *harness) { choose(h, "when", "never"); h.press(down, enter) }, func(h *harness) bool { return session(h).Approvals == agentsapi.ApproveAll }},
		"rename": {func(h *harness) {
			choose(h, "rename")
			for range len("Rounding of the tooltip at 125 %") {
				h.press(erase)
			}
			h.write("Tooltips")
			h.press(enter)
		}, func(h *harness) bool { return session(h).Title == "Tooltips" }},
		"undone": {func(h *harness) { choose(h, "rename"); h.write("!"); h.press(enter, undo) }, func(h *harness) bool { return session(h).Title == "Rounding of the tooltip at 125 %" }},
		"goal": {func(h *harness) { choose(h, "goal"); h.write("Tests pass"); h.press(enter) }, func(h *harness) bool {
			return session(h).Goal != nil && session(h).Goal.Text == "Tests pass" && strings.Contains(h.text(), "Goal: Tests pass")
		}},
		"no goal": {func(h *harness) {
			choose(h, "goal")
			h.write("x")
			h.press(enter)
			choose(h, "clear goal")
		}, func(h *harness) bool { return session(h).Goal == nil && !strings.Contains(h.text(), "Goal: ") }},
		"goal left": {func(h *harness) { choose(h, "goal"); h.write("x"); h.press(escape) }, func(h *harness) bool { return session(h).Goal == nil }},
		"delete": {func(h *harness) { choose(h, "delete") }, func(h *harness) bool {
			return session(h).ID == talked && h.service.Views[talked].Deleted && h.c.session != talked
		}},
		"session": {func(h *harness) { choose(h, "sessions", "retry") }, func(h *harness) bool { return h.c.session == "l2" }},
		"new":     {func(h *harness) { choose(h, "new") }, func(h *harness) bool { return h.c.fresh() && h.c.projects.NameOf(h.c.seen.Session) == "lys" }},
		"project": {func(h *harness) { choose(h, "open a", "site") }, func(h *harness) bool { return h.c.fresh() && h.c.projects.NameOf(h.c.seen.Session) == "site" }},
		"folder":  {func(h *harness) { choose(h, "open a", "~/notes") }, func(h *harness) bool { return h.c.fresh() && h.c.projects.NameOf(h.c.seen.Session) == "notes" }},
		"closed":  {func(h *harness) { h.press(more, escape); h.write("a") }, func(h *harness) bool { return h.c.chooser == nil && h.c.field.area.Value() == "a" }},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, func(s *servicetest.Service) {
				said(s)
				s.Happens(talked, servicetest.Ends)
			}, 100, 44, func(h *harness) {
				tc.do(h)
				if !tc.well(h) {
					t.Errorf("it is not so: %+v\n%s", session(h), h.text())
				}
			})
		})
	}
}

func TestACopyIsChosenBroughtOverAndThrownAway(t *testing.T) {
	run(t, projects, 100, 44, func(h *harness) {
		h.press(more)
		h.write("where")
		h.press(enter, down, enter)
		h.write("next")
		h.press(enter)
		if got := h.c.seen.Session.Place; got != (agentsapi.Place{Copy: true, From: "next"}) {
			t.Errorf("it is to work in %+v", got)
		}
		h.shows("In a Copy   next")
	})
	inCopy := func(s *servicetest.Service) {
		said(s)
		s.Happens(talked, servicetest.Ends)
		s.Change(talked, func(one *agentsapi.Session) { one.Worktree = &agentsapi.Worktree{Root: "/copies/l1", Branch: "lys/l1"} })
		s.Over = agentsapi.BroughtOver{Files: []string{"a.txt"}, Undo: agentsapi.TakeBack{Session: talked, Before: "x"}}
		s.Copy = agentsapi.Copy{Files: []string{"a.txt"}, Digest: "d"}
	}
	run(t, inCopy, 100, 44, func(h *harness) {
		h.shows("Works in a copy, on lys/l1")
		h.press(more)
		h.write("bring")
		h.press(enter)
		h.shows("1 file brought over to lys", "Ctrl+Z Undo")
		h.press(undo)
		if len(h.service.TakenBack) != 1 {
			t.Error("it is not undone")
		}
		h.press(more)
		h.write("throw")
		h.press(enter)
		h.shows("Throw the copy away?", "a.txt", "This cannot be undone")
		h.press(enter)
		if h.c.seen.Session.Worktree == nil {
			t.Error("the copy is gone before the user says so")
		}
		h.press(more)
		h.write("throw")
		h.press(enter, down, enter)
		h.shows("The copy is gone")
	})
}

func TestNothingWorksWhileTheServiceIsAway(t *testing.T) {
	for name, tc := range map[string]struct {
		back  []agentsapi.What
		shows []string
		hides []string
	}{
		"goes on":     {nil, []string{"Working", "Esc Stop"}, []string{"not answering"}},
		"interrupted": {[]agentsapi.What{servicetest.Resulted(5, agentsapi.Result{Call: "c4", Status: agentsapi.StatusUnknown}), servicetest.Ends}, []string{"outcome unknown"}, []string{"Working", "Esc Stop", "not answering"}},
	} {
		t.Run(name, func(t *testing.T) {
			run(t, said, 100, 44, func(h *harness) {
				h.service.Refuse(errors.New("not running"))
				h.settle()
				h.shows("The agents service is not answering", "outcome unknown")
				h.hides("Working", "Esc Stop")
				h.service.Refuse(nil)
				h.service.Happens(talked, tc.back...)
				h.waits(firstRetry)
				h.shows(tc.shows...)
				h.hides(tc.hides...)
			})
		})
	}
}

func TestWhatIsWrittenBeforeTheServiceAnswersIsKept(t *testing.T) {
	run(t, func(s *servicetest.Service) {
		projects(s)
		s.Refuse(errors.New("not running"))
	}, 100, 30, func(h *harness) {
		h.write("early")
		h.press(enter, onward, more, escape, up, down, escape)
		h.shows("early", "The agents service is not answering")
		h.service.Refuse(nil)
		h.waits(lastRetry)
		h.shows("early", "What shall we do in lys?")
		h.hides("not answering")
		h.press(enter)
		if said := h.service.Said; len(said) != 1 || said[0].Text != "early" || h.service.Begun != 1 {
			t.Errorf("%+v was sent, and %d sessions begun", said, h.service.Begun)
		}
	})
}

func TestADraftIsClearedBeforeTheProgramEnds(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.write("a")
		h.shows("Ctrl+C Clear")
		h.press(quit)
		if h.quit || !h.c.field.draft().Empty() {
			t.Error("it ended with a draft in it")
		}
		h.press(quit)
		if !h.quit {
			t.Error("it goes on")
		}
	})
}

func TestADraftStaysWithItsSession(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.write("for later")
		h.do(h.c.open("l2"))
		h.settle()
		if !h.c.field.draft().Empty() {
			t.Error("the draft went along")
		}
		h.do(h.c.open(talked))
		h.settle()
		h.shows("for later")
	})
}

func TestARefusedPromptIsWrittenAgain(t *testing.T) {
	run(t, said, 100, 44, func(h *harness) {
		h.service.Mu.Lock()
		h.service.Refused = errors.New("no room")
		h.service.Mu.Unlock()
		h.write("a")
		h.press(enter)
		h.shows("Not sent: no room")
		if got := h.c.field.area.Value(); got != "a" {
			t.Errorf("the field has %q", got)
		}
	})
}

func TestProse(t *testing.T) {
	for src, want := range map[string]string{
		"a\nb":                        "a\nb",
		"# Head\n\ntext":              "Head\n\ntext",
		"1. one\n2. two\n   more":     "1. one\n2. two\n   more",
		"- a\n  - b":                  "• a\n  • b",
		"- [x] done":                  "• [x] done",
		"```go\nx := 1\n```":          "    x := 1",
		"> said":                      "│ said",
		"[lys](https://lys.dev)":      "lys (https://lys.dev)",
		"https://lys.dev":             "https://lys.dev",
		`a \* b &amp; c`:              "a * b & c",
		"| a | b |\n|-|-|\n| 1 | 2 |": "a  b\n1  2",
		"| a | b |\n|-|-|\n| long enough | not to fit it |": "a  long enough\nb  not to fit it",
	} {
		lines := prose(src, 24, ticked)
		for i, l := range lines {
			lines[i] = strings.TrimRight(ansi.Strip(l), " ")
		}
		if got := strings.Join(lines, "\n"); got != want {
			t.Errorf("%q is\n%s\nwant\n%s", src, got, want)
		}
	}
}

func FuzzProseIsNoWiderThanItMay(f *testing.F) {
	for _, src := range []string{"a **b** `c`", "1. a\n   > b\n\n| a | b |\n|-|-|\n| 1 | 2 |", "\x1b[2J&#27;", "- \n- [ ] é世界"} {
		f.Add(src, 20)
	}
	f.Fuzz(func(t *testing.T, src string, wide int) {
		if len(src) > 1<<12 || wide < 20 || wide > 200 {
			return
		}
		for _, l := range prose(src, wide, ticked) {
			if bare := ansi.Strip(l); strings.ContainsAny(bare, "\x1b\n") || slices.Contains([]byte(bare), 7) {
				t.Errorf("%q steers the terminal", l)
			}
		}
	})
}

func TestTheServiceKnowsWhatTheUserHasBeforeThem(t *testing.T) {
	run(t, editing, 100, 40, func(h *harness) {
		for _, step := range []struct {
			msg  tea.Msg
			want bool
		}{{nil, true}, {tea.BlurMsg{}, false}, {tea.FocusMsg{}, true}} {
			if step.msg != nil {
				h.send(step.msg)
			}
			now, err := h.service.Activity(t.Context(), agentsapi.None{})
			if err != nil {
				t.Fatal(err)
			}
			if got := now.Sessions[talked].Attended; got != step.want {
				t.Errorf("after %T it is attended: %v", step.msg, got)
			}
		}
		if !h.c.View().ReportFocus {
			t.Error("the terminal is not asked where the keyboard is")
		}
	})
}
