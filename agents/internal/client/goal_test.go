package client

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// goalOpened opens the card of the goal by its key.
func (hs *harness) goalOpened() (card widget.Widget, field *goalField) {
	hs.t.Helper()
	hs.key('g', app.ModCtrl)
	asked := hs.Asked()
	field, ok := asked.Focus.(*goalField)
	if !ok {
		hs.t.Fatalf("the keyboard goes to %T", asked.Focus)
	}
	return asked.Content, field
}

func TestAGoalIsSetChangedAndCleared(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	line := hs.composer().goal
	goal := func(want string) {
		t.Helper()
		hs.until("the goal "+want, func() bool {
			return want == "" && line.now == nil && !line.root.Visible() || line.now != nil && line.now.Text == want && line.root.Visible()
		})
	}
	card, field := hs.goalOpened()
	hs.Do(func() {
		field.InterceptKey(field, widget.KeyEnter, 0)
		field.Insert(" every test passes ")
	})
	hs.press(card, "Set Goal")
	goal("every test passes")
	hs.service.Change("s1", func(s *agentsapi.Session) { s.Goal = s.Goal.Judged(agentsapi.GoalAsks, "It asks which port.") })
	hs.until("how it stands", func() bool { return line.now.State == agentsapi.GoalAsks })
	if says := hs.reads(line.root); !strings.Contains(says, "Goal: every test passes") || !strings.Contains(says, "it needs you") || !strings.Contains(says, "It asks which port.") {
		t.Errorf("it says %q", says)
	}
	_, field = hs.goalOpened()
	hs.Do(func() {
		if field.Text() != "every test passes" {
			t.Errorf("the goal is changed from %q", field.Text())
		}
		field.SetText("it builds")
		if !field.InterceptKey(field, widget.KeyEnter, 0) || field.InterceptKey(field, widget.KeyEnter, widget.ModShift) {
			t.Error("Enter does not set the goal, or Shift+Enter does")
		}
	})
	goal("it builds")
	hs.Do(hs.c.clearGoal)
	goal("")
}

func TestAGoalThatIsNotSetSaysSo(t *testing.T) {
	hs := writing(t, func(*servicetest.Service) {})
	_, field := hs.goalOpened()
	hs.service.Refuse(errors.New("no"))
	hs.Do(func() {
		field.SetText("it builds")
		field.InterceptKey(field, widget.KeyEnter, 0)
	})
	hs.until("what went wrong", func() bool { return strings.Contains(hs.logged.String(), "agents: no") })
	hs.Run(func() {
		if hs.composer().goal.now != nil {
			t.Error("the goal shows")
		}
	})
	hs.key(xkb.KeyEscape, 0)
}
