package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
)

func TestTheFirstScreenGoesOnWithASession(t *testing.T) {
	run(t, projects, at(120, 40), func(c *client) {
		c.shows("claude-opus-5-6", "Recent sessions", "Rounding of the tooltip", "Retry uploads")
		c.hides("Colors of the new header")
		c.press(stroke(tea.KeyDown), stroke(tea.KeyDown), enter)
		if s := c.ui.CurrentSession(); s == nil {
			t.Errorf("no session is open in\n%s", c.text())
		}
	})
}

func TestASessionIsShown(t *testing.T) {
	run(t, said, at(120, 70).open(talked), func(c *client) {
		c.shows("The last letter of a tooltip is cut off", "I look at how the width is measured", "3 calls", "+3 -1", "rounded down", "Shell", "34%")
	})
}

func TestAPromptIsSentAndAnswered(t *testing.T) {
	run(t, projects, at(120, 40), func(c *client) {
		c.write("Fix the tooltip")
		c.press(enter)
		if len(c.service.Said) != 1 || c.service.Said[0].Text != "Fix the tooltip" {
			t.Fatalf("%+v was sent\n%s", c.service.Said, c.text())
		}
		id := c.service.Said[0].Session
		c.service.Happens(id, servicetest.Prompted(1, agentsapi.Text{Text: "Fix the tooltip"}), servicetest.Finished(2, agentsapi.Text{Text: "It is fixed."}))
		c.settle()
		if got := strings.Count(c.text(), "Fix the tooltip"); got == 0 {
			t.Errorf("the prompt is not in\n%s", c.text())
		}
		c.shows("It is fixed.")
	})
}

func TestAnApprovalIsAnswered(t *testing.T) {
	for key, want := range map[rune]agentsapi.Decision{'1': agentsapi.AllowOnce, '2': agentsapi.AllowAlways, '3': agentsapi.Deny} {
		run(t, editing, at(120, 50).open(talked), func(c *client) {
			c.shows("Run go test ./ui/tooltip", "Allow Once", "Deny")
			c.press(letter(key))
			if got := c.service.Decided; len(got) != 1 || got[0].Ask != approval.ID || got[0].Decision != want {
				t.Errorf("%c answers %+v\n%s", key, got, c.text())
			}
		})
	}
}

func TestEscapeTwiceStopsTheWork(t *testing.T) {
	run(t, said, at(120, 50).open(talked), func(c *client) {
		stopped := 0
		c.service.Cleared = func() { stopped++ }
		c.press(stroke(tea.KeyEscape))
		if stopped != 0 {
			t.Error("the first one stops it")
		}
		c.press(stroke(tea.KeyEscape))
		if stopped != 1 {
			t.Errorf("it is stopped %d times\n%s", stopped, c.text())
		}
	})
}

func TestTheFrameFitsEveryTerminal(t *testing.T) {
	for _, fill := range []func(*servicetest.Service){projects, said, editing} {
		for _, size := range [][2]int{{200, 60}, {100, 30}, {60, 24}, {30, 10}, {8, 4}, {1, 1}} {
			run(t, fill, at(size[0], size[1]).open(talked), func(c *client) {
				if lines := strings.Count(c.ui.View().Content, "\n") + 1; lines > size[1] {
					t.Errorf("%v has %d lines", size, lines)
				}
			})
		}
	}
}
