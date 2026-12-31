package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/ui/widget"
)

// edited is the result of a call that changed the file at path.
func edited(id agentsapi.MessageID, path, to string) agentsapi.What {
	return servicetest.Resulted(id, agentsapi.Result{Status: agentsapi.StatusOK, Detail: agentsapi.Detail{
		Path: path, Diff: "--- " + path + "\n+++ " + path + "\n@@ -1 +1 @@\n-a\n+" + to + "\n", Added: 1, Removed: 1,
	}})
}

func TestTheChangesStayAsTheSessionGoesOn(t *testing.T) {
	hs := writing(t, func(s *servicetest.Service) {
		s.Happens("s1", servicetest.Prompted(11, agentsapi.Text{Text: "go"}), begins, edited(12, "a.go", "b"), edited(13, "b.go", "b"),
			servicetest.Answered(14), agentsapi.PartSet{Message: 14, Part: agentsapi.Text{Text: "Well"}})
	})
	panel := hs.c.page.changed
	hs.until("the changes", func() bool { return panel.button.Visible() })
	hs.Do(func() { panel.show(true) })
	rows := func() (out []widget.Widget) {
		hs.Run(func() { out = slices.Clone(panel.list.Children()) })
		return out
	}
	happens := func(what agentsapi.What, until func() bool) []widget.Widget {
		hs.service.Happens("s1", what)
		hs.until("what happened", until)
		return rows()
	}
	last := func() agentsapi.Parts {
		all := hs.c.page.talk.shown.Messages
		return all[len(all)-1].Parts
	}
	was := rows()
	if now := happens(agentsapi.PartGrown{Message: 14, Offset: 4, Text: " then"}, func() bool { return last()[0] == agentsapi.Part(agentsapi.Text{Text: "Well then"}) }); len(was) != 2 || !slices.Equal(now, was) {
		t.Errorf("a word of the answer makes the %d differences anew", len(was))
	}
	if now := happens(edited(15, "b.go", "c"), func() bool { return len(panel.files[1].edits) == 2 }); len(now) != 2 || now[0] != was[0] || now[1] == was[1] {
		t.Errorf("another change of one file leaves the other: %t, among %d", now[0] == was[0], len(now))
	}
	if now := happens(edited(16, "c.go", "b"), func() bool { return len(panel.files) == 3 }); len(now) != 3 || now[0] != was[0] {
		t.Errorf("with one file more there are %d differences", len(now))
	}
	hs.Do(func() { panel.show(false) })
	if len(rows()) != 0 {
		t.Error("a panel that is closed keeps what it showed")
	}
	hs.Do(func() { panel.show(true) })
	if len(rows()) != 3 {
		t.Error("opened again it shows something else")
	}
	hs.Do(func() { hs.c.Open("s2") })
	hs.until("the other session", func() bool { return !panel.button.Visible() && !panel.open })
}

func TestChoicesThatStayDrawNothing(t *testing.T) {
	ref := agentsapi.ModelRef{Provider: "a", Model: "one"}
	hs := writing(t, func(s *servicetest.Service) {
		s.Forks = agentsapi.Branches{Copies: true, Current: "main", Names: []string{"main", "topic"}}
		s.Offers = []agentsapi.Model{{Ref: ref, Efforts: agentsapi.Efforts()}}
	})
	hs.Do(func() { hs.c.begin(agentsapi.WorkspaceID(home("lys"))) })
	place, choice := hs.c.page.talk.fresh.place, hs.composer().choice
	hs.until("the choices", func() bool { return place.root.Visible() && choice.known })
	hs.service.Change(hs.c.open(), func(one *agentsapi.Session) { one.Model = ref })
	hs.until("the efforts", func() bool { return choice.effort.Visible() })
	hs.Do(func() { choice.bare(&choice.bareEffort, true) })
	hs.Frames(hs.c.Root(), windowWidth, windowHeight).Draw()
	hs.Do(func() {
		was := widget.DamageGeneration()
		choice.lay()
		if widget.DamageGeneration() != was {
			t.Error("the same models and efforts are shown anew")
		}
		was = widget.DamageGeneration()
		place.lay()
		if widget.DamageGeneration() != was {
			t.Error("the same places are shown anew")
		}
	})
}
