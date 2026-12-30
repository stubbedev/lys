package client

import (
	"fmt"
	"testing"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

type look struct {
	name  string
	style func(*config.StylingConfig)
}

var looks = []look{
	{"dark", func(s *config.StylingConfig) { s.Appearance = config.AppearanceDark }},
	{"light", func(s *config.StylingConfig) {
		s.Appearance, s.PaletteBaseTheme = config.AppearanceLight, "gruvbox-dark"
	}},
}

// goldens are the shots that are held to what they were.
var goldens = windowtest.Goldens{
	"window-dark-1120": true, "window-light-1120": true, "window-light-480": true, "sidebar-dark-480": true, "empty-light-1120": true,
	"command-dark-1120": true, "change-light-1120": true, "form-light-480": true, "write-light-1120": true,
}

// keptBusy is the service of someone who has agents at work.
func keptBusy(s *servicetest.Service) {
	s.Has(home("dotfiles"), "d1", "Sort the shell aliases", 400*time.Hour)
	s.Has(home("work/site"), "w1", "Colors of the new header", 3*time.Hour)
	s.Has(home("work/site"), "w2", "Why the images load twice", 26*time.Hour)
	s.Happens("w1", begins)
	s.Has(home("lys"), "l1", "Rounding of the tooltip at 125 %", 4*time.Minute)
	s.Has(home("lys"), "l2", "Retry uploads on 503", 40*time.Minute)
	s.Has(home("lys"), "l3", "Notes of the release", 5*time.Hour)
	s.Has(home("lys"), "l4", "A test for the search in files with long names", 50*time.Hour)
	s.Happens("l1", begins)
	s.Happens("l2", begins, approval)
	s.Change("l3", func(s *agentsapi.Session) { s.Failed = agentsapi.Errorf(agentsapi.CodeModel, "overloaded") })
}

func scaled(l look, scale config.ScaleFactor) func(*config.StylingConfig) {
	return func(s *config.StylingConfig) {
		l.style(s)
		s.Scale = scale
	}
}

// asking is talk with a model to choose and the question what.
func asking(what agentsapi.What) func(*servicetest.Service) {
	return func(s *servicetest.Service) {
		talk(s)
		model := agentsapi.ModelRef{Provider: "anthropic", Model: "claude-opus-5-6"}
		s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "topic/uploads"}}
		s.Offers = []agentsapi.Model{{Ref: model, Efforts: agentsapi.Efforts()}}
		s.Known = []agentsapi.Command{
			{ID: "user:review", Description: "Reads the changes of the branch and says what is wrong"},
			{ID: "project:release", Hint: "<version>", Description: "Writes the notes and tags the commit"},
			{ID: "skill:pictures", Problem: "SKILL.md has no description"},
		}
		s.Change("l1", func(one *agentsapi.Session) {
			one.Model, one.Effort, one.Context, one.Window = model, agentsapi.EffortMedium, 84_000, 200_000
		})
		if what != nil {
			s.Happens("l1", what)
		}
	}
}

func questions() map[string]agentsapi.What {
	covers := "In every session of the project ~/lys, until you take it back."
	before, after := tooltip()
	return map[string]agentsapi.What{
		"command": agentsapi.ApprovalAsked{Approval: agentsapi.Approval{
			ID: "a1", Tool: "shell", Call: "c4", Action: "Run", Detail: agentsapi.Detail{Command: "go test ./ui/tooltip -run Width && git commit -am 'ui/tooltip: round widths up'", Dir: home("lys")},
			Always: []agentsapi.Grant{{Rule: "t", Says: "Run “go test” with anything after it"}, {Rule: "g", Says: "Run “git commit” with anything after it"}},
			Extent: agentsapi.ExtentProject, Covers: covers,
		}},
		"change": agentsapi.ApprovalAsked{Approval: agentsapi.Approval{
			ID: "a2", Tool: "edit", Call: "c4", Action: "Edit", Detail: agentsapi.Detail{Path: home("lys/ui/tooltip/tooltip.go"), Diff: diff.Lines(before, after).Unified(3), Added: 3, Removed: 1},
			Always: []agentsapi.Grant{{Rule: "w", Folders: []string{home("lys")}, Says: "Write files, in ~/lys and the folders in it"}},
			Extent: agentsapi.ExtentProject, Covers: covers,
		}},
		"form": agentsapi.FormAsked{Form: agentsapi.Form{ID: "f", Call: "c4", Questions: []agentsapi.Question{{
			Label: "Scale", Question: "Which scales should the test hold to?", Kind: agentsapi.QuestionMultiple,
			Choices: []agentsapi.Choice{{Label: "100 % and 125 %", Description: "Those that people have"}, {Label: "150 %"}, {Label: "200 %"}},
		}}}},
		"password": agentsapi.SecretAsked{Secret: agentsapi.Secret{ID: "p", Command: "sudo nixos-rebuild switch --flake .", Dir: home("lys"), Prompt: "[sudo] password for me:"}},
		"guess":    agentsapi.SecretAsked{Secret: agentsapi.Secret{ID: "p", Command: "node", Dir: home("lys"), Prompt: "code >", Guessed: true}},
		"write":    nil,
	}
}

func TestQuestionsAndTheFieldLayOut(t *testing.T) {
	treetest.BundledIcons(t)
	treetest.Faces(t)
	for _, l := range looks {
		for name, what := range questions() {
			for _, size := range []struct{ w, h int }{{windowWidth, windowHeight}, {480, 700}} {
				t.Run(fmt.Sprintf("%s-%s-%d", name, l.name, size.w), func(t *testing.T) {
					hs := newHarness(t, asking(what), setup{style: l.style, memory: Remembered{Session: "l1"}})
					win := hs.StillFrames(hs.c.Root(), size.w, size.h)
					hs.shows("l1")
					hs.Do(hs.c.page.takeKeyboard)
					if what == nil {
						hs.until("the models", func() bool { return hs.composer().choice.effort.Visible() })
						hs.Do(func() {
							hs.composer().files.add([]agentsapi.File{{Name: "widths.png", MIME: mediatype.PNG}})
							hs.composer().field.Insert("/")
						})
					}
					win.Draw()
					hs.Do(func() { hs.c.page.talk.lines.View.End() })
					win.Draw()
					win.Within(name, hs.c.Root())
					hs.Named(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, size.w))
				})
			}
		}
	}
}

// What opens over the window lays out, as does the place of the deleted.
func TestWhatOpensOverTheWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	treetest.Faces(t)
	for _, l := range looks {
		t.Run(l.name, func(t *testing.T) {
			hs := newHarness(t, func(s *servicetest.Service) {
				asking(nil)(s)
				s.Brought = theirs()
				s.Has(home("lys"), "s1", "", 0)
				worked(s)
				s.Change("s1", func(one *agentsapi.Session) {
					one.Title, one.Model, one.Effort = "Uploads fail during a deploy", s.Offers[0].Ref, agentsapi.EffortMedium
					one.Context, one.Window, one.Cost = 84_000, 200_000, 31*agentsapi.Dollar/100
					one.Usage = agentsapi.Usage{Input: 1200, CacheRead: 340_000, CacheWrite: 82_000, Output: 5600}
					one.Priced = one.Usage.Total()
				})
				s.Happens("w2", agentsapi.SessionDeleted{})
				s.Happens("d1", agentsapi.SessionDeleted{})
			}, setup{style: l.style, memory: Remembered{Session: "s1"}})
			win := hs.StillFrames(hs.c.Root(), windowWidth, windowHeight)
			hs.shows("s1")
			w := hs.composer()
			hs.until("the line over the field", func() bool { return w.trust.root.Visible() })
			window := func(name string) {
				t.Helper()
				win.Draw()
				win.Within(name, hs.c.Root())
				hs.Named(name, hs.c.Root())
				win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, windowWidth))
			}
			window("trust-line")
			card := func(name string, height int, open func()) {
				t.Helper()
				hs.Do(open)
				hs.until(name, func() bool { return len(hs.Popovers) > 0 })
				content := hs.Asked().Content
				var over *widget.Box
				hs.Run(func() {
					over = widget.NewBox(widget.Column, 0, 0).Append(content, false)
					over.AddClass("agents-offers")
					if _, err := hs.Popover(app.PopoverConfig{Content: over}); err != nil {
						t.Error(err)
					}
				})
				of := hs.Frames(over, cardW, height)
				of.Within(name, over)
				hs.Named(name, over)
				of.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, cardW))
				hs.Do(func() {
					hs.c.closeCard()
					hs.Popovers = nil
				})
			}
			card("trust", 640, func() { hs.c.review(w.trust.of, w.trust.root) })
			card("choose", 240, hs.c.chooseBack)
			card("back", 620, func() { hs.c.lookBack(desk.Prompts(hs.c.page.talk.shown)[1]) })
			card("spent", 420, func() { w.spent.button.ClickAt(widget.Point{}) })
			hs.service.Change("s1", func(one *agentsapi.Session) {
				one.Worktree = &agentsapi.Worktree{Path: home("lys/.worktrees/copy-1"), Root: home("lys/.worktrees/copy-1"), Branch: "agent/copy-1"}
			})
			hs.until("the branch", func() bool { return hs.c.page.copy.Visible() })
			window("copy")
			card("drop", 480, func() {
				drop, _ := hs.c.dropCard(hs.c.page.talk.shown.Session, heldCopy())
				hs.c.popover(hs.c.page.copy, drop, nil)
			})
			hs.service.Change("s1", func(one *agentsapi.Session) {
				one.Goal = agentsapi.Goal{Text: "Uploads go on when a deploy cuts them off, and a test shows it", State: agentsapi.GoalOpen}.Judged(agentsapi.GoalOpen, "The upload is tried again, but no test cuts one off.")
			})
			hs.until("the goal", func() bool { return w.goal.root.Visible() })
			window("goal-line")
			card("goal", 360, hs.c.askGoal)
			hs.Do(hs.c.openTrash)
			window("trash")
		})
	}
}

// The window lays out at every width, in both schemes and at twice the scale;
// with LYS_TEST_SHOTS set each is saved to be looked at.
func TestTheWindowLaysOut(t *testing.T) {
	treetest.BundledIcons(t)
	treetest.Faces(t)
	for _, l := range looks {
		for _, size := range []struct {
			w, h  int
			scale config.ScaleFactor
		}{{windowWidth, windowHeight, 1}, {480, 700, 1}, {2 * windowWidth, 2 * windowHeight, 2}} {
			t.Run(fmt.Sprintf("%s-%d", l.name, size.w), func(t *testing.T) {
				hs := newHarness(t, asking(nil), setup{style: scaled(l, size.scale), memory: Remembered{Session: "l1"}})
				win := hs.StillFrames(hs.c.Root(), size.w, size.h)
				shot := func(name string) {
					t.Helper()
					win.Draw()
					win.Within(name, hs.c.Root())
					hs.Named(name, hs.c.Root())
					win.Shot(goldens, fmt.Sprintf("%s-%s-%d", name, l.name, size.w))
				}
				hs.until("the conversation", func() bool { return hs.c.page.talk.shown != nil && hs.composer().choice.effort.Visible() })
				hs.Do(func() { hs.c.page.talk.lines.View.SetFolded(stepsPrefix+"2.2", false) })
				hs.until("the steps", func() bool { return hs.c.page.talk.lines.View.SetFolded("2.4", false) })
				hs.Do(func() { hs.c.page.talk.lines.View.Home() })
				shot("window")
				hs.Do(func() { hs.c.page.talk.lines.View.End() })
				shot("end")
				if size.w == 480 {
					hs.Do(func() { hs.c.panes.ToggleSidebar(nil) })
					shot("sidebar")
					hs.Do(func() { hs.c.panes.ToggleSidebar(nil) })
				}
				hs.Do(func() { hs.c.page.changed.show(true) })
				shot("changes")
				hs.Do(func() {
					hs.c.page.changed.show(false)
					hs.c.begin(agentsapi.WorkspaceID(home("lys")))
				})
				hs.until("the new session", func() bool { return hs.c.page.talk.fresh.head.Visible() })
				hs.service.Change(hs.c.open(), func(one *agentsapi.Session) {
					one.Model, one.Effort = hs.service.Offers[0].Ref, agentsapi.EffortMedium
				})
				hs.until("its model", func() bool { return hs.composer().choice.effort.Visible() })
				shot("new")
				hs.service.Change(hs.c.open(), func(one *agentsapi.Session) { one.Place = agentsapi.Place{Copy: true} })
				hs.until("the copy", func() bool { return hs.c.page.talk.fresh.place.from.Visible() })
				shot("new-copy")
			})
		}
		hs := newHarness(t, func(*servicetest.Service) {}, setup{style: l.style})
		win := hs.Frames(hs.c.Root(), windowWidth, windowHeight)
		win.Within("empty", hs.c.Root())
		win.Shot(goldens, fmt.Sprintf("empty-%s-%d", l.name, windowWidth))
	}
}
