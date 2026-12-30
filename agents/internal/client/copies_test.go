package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/widget"
)

func heldCopy() agentsapi.Copy {
	return agentsapi.Copy{
		Files: []string{"net/retry.go", "net/retry_test.go"}, Commits: []string{"4f2c1ab Retry once on 503"}, Ignored: []string{"build/"}, Digest: "seen",
	}
}

// copied has a session that works in a copy.
func copied(s *servicetest.Service) {
	s.Change("s1", func(one *agentsapi.Session) {
		one.Place = agentsapi.Place{Copy: true}
		one.Worktree = &agentsapi.Worktree{Path: home("lys/.worktrees/copy-1"), Root: home("lys/.worktrees/copy-1"), Branch: "agent/copy-1"}
	})
	s.Happens("s1", servicetest.Prompted(1, agentsapi.Text{Text: "Find it"}))
}

func takenBack(s *servicetest.Service) []agentsapi.TakeBack { return s.TakenBack }

func (hs *harness) hasCopy() (has bool) {
	hs.Run(func() { has = inCopy(hs.c, nil) && hs.c.page.copy.Visible() })
	return has
}

func TestANewSessionChoosesWhereItWorks(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "topic"}}
	})
	place := hs.c.page.talk.fresh.place
	shows := func() (out string) {
		hs.Run(func() {
			if out = place.in.Selection(); place.from.Visible() {
				out += " from " + place.from.Selection()
			}
		})
		return i18n.Unisolated(out)
	}
	hs.until("the choice", func() bool { return place.root.Visible() })
	if got := shows(); got != "In lys" {
		t.Errorf("it begins %q", got)
	}
	at := func() (at agentsapi.Place) {
		hs.Run(func() { at = hs.c.page.talk.shown.Session.Place })
		return at
	}
	hs.Do(func() { place.in.SetSelected(1) })
	hs.until("the copy", func() bool { return place.from.Visible() })
	if got := shows(); got != "In a Copy from main, As It Is Now" || at() != (agentsapi.Place{Copy: true}) {
		t.Errorf("it shows %q for %+v", got, at())
	}
	hs.Do(func() { place.from.SetSelected(2) })
	hs.until("the branch", func() bool { return hs.c.page.talk.shown.Session.Place.From == "topic" })
	if got := shows(); got != "In a Copy from topic" {
		t.Errorf("it shows %q", got)
	}
	hs.Do(func() { place.in.SetSelected(0) })
	hs.until("the project", func() bool { return hs.c.page.talk.shown.Session.Place == agentsapi.Place{} })
	if shows() != "In lys" {
		t.Errorf("it shows %q", shows())
	}
}

func TestWithoutARepositoryThereIsNoChoice(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	hs.Run(func() {
		if hs.c.page.talk.fresh.place.root.Visible() {
			t.Error("it offers a copy")
		}
	})
	if hs.hasCopy() {
		t.Error("the project is told as a copy")
	}
}

func TestTheChangesOfACopyAreBroughtOver(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		copied(s)
		s.Over.Files = []string{"a", "b"}
	})
	hs.until("the copy", func() bool { return hs.c.page.copy.Visible() })
	if got := hs.called(hs.c.page.copy); got != "Works in a copy, on agent/copy-1" {
		t.Errorf("it is called %q", got)
	}
	hs.Do(hs.c.bringOver)
	hs.until("it to be told", func() bool { return len(hs.Offers) > 0 })
	if got := i18n.Unisolated(hs.Offers[0].Text); got != "2 files brought over to lys" {
		t.Errorf("it says %q", got)
	}
	hs.Do(hs.c.history.Back)
	if got := sent(hs, "it to be taken back", takenBack, 1); got[0].Session != "s1" || got[0].After != "after" {
		t.Errorf("there is taken back %+v", got)
	}
}

func TestACopyThatDoesNotGoTogetherSaysWhere(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		copied(s)
		s.Over.Clashes = []string{"net/retry.go"}
	})
	hs.Do(hs.c.bringOver)
	hs.until("the card", func() bool { return len(hs.Popovers) > 0 })
	if got := hs.reads(hs.Asked().Content); !strings.Contains(got, "Nothing was brought over") || !strings.Contains(got, "net/retry.go") {
		t.Errorf("it says %q", got)
	}
	if len(hs.Offers) > 0 {
		t.Errorf("it is told as done: %+v", hs.Offers)
	}
}

func TestACopyIsThrownAwayOnlyWhenNothingIsLostOrSaidSo(t *testing.T) {
	for name, held := range map[string]agentsapi.Copy{"nothing in it": {Digest: "seen"}, "work in it": heldCopy()} {
		t.Run(name, func(t *testing.T) {
			hs := writing(t, func(s *servicetest.Service) {
				copied(s)
				s.Copy = held
			})
			hs.Do(hs.c.dropCopy)
			if held.Holds() {
				hs.until("the question", func() bool { return len(hs.Popovers) > 0 })
				card := hs.Asked()
				got := hs.reads(card.Content)
				for _, want := range slices.Concat(held.Files, held.Commits, held.Ignored, []string{"cannot be undone"}) {
					if !strings.Contains(got, want) {
						t.Errorf("%q is not in %q", want, got)
					}
				}
				if focus, ok := card.Focus.(*widget.Button); !ok || shownWords(focus) != "Keep It" {
					t.Errorf("the keyboard is on %v", card.Focus)
				}
				if !hs.hasCopy() {
					t.Fatal("it went before anybody said so")
				}
				hs.press(card.Content, "Throw Away")
			}
			hs.until("the copy to go", func() bool { return !inCopy(hs.c, nil) })
			if hs.hasCopy() {
				t.Error("the header still tells of it")
			}
		})
	}
}

func TestACopyThatChangedSinceIsLookedAtAgain(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		copied(s)
		s.Copy = heldCopy()
	})
	hs.Do(hs.c.dropCopy)
	hs.until("the question", func() bool { return len(hs.Popovers) > 0 })
	hs.service.Mu.Lock()
	hs.service.Copy.Digest = "later"
	hs.service.Mu.Unlock()
	hs.press(hs.Asked().Content, "Throw Away")
	hs.until("the refusal", func() bool { return strings.Contains(hs.logged.String(), "changed since") })
	if !hs.hasCopy() {
		t.Error("it is gone")
	}
}
