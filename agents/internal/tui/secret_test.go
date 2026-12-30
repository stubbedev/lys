package tui

import (
	"reflect"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/agents/internal/servicetest"
)

const password = "hunter2"

func asksPassword(s *servicetest.Service) {
	said(s)
	s.Happens(talked, agentsapi.SecretAsked{Secret: agentsapi.Secret{ID: "p", Command: "sudo ls", Dir: "/lys", Prompt: "Password for me:"}})
}

func TestAPasswordIsWrittenAndSentAlone(t *testing.T) {
	for name, write := range map[string]func(*harness){
		"typed":  func(h *harness) { h.write(password) },
		"pasted": func(h *harness) { h.send(tea.PasteMsg{Content: password + "\n"}) },
	} {
		t.Run(name, func(t *testing.T) {
			run(t, asksPassword, 100, 44, func(h *harness) {
				write(h)
				h.waits(desk.SettleTime)
				h.shows("A program asks for a password", "$ sudo ls", "Password for me:", "Enter Answer", "Esc Skip")
				write(h)
				h.shows("*******")
				h.hides(password)
				h.press(enter)
				if want := []agentsapi.AnswerSecret{{Session: talked, Ask: "p", Password: password}}; !reflect.DeepEqual(h.service.Typed, want) {
					t.Errorf("it is answered %+v", h.service.Typed)
				}
				if h.c.focus != onField || !h.c.field.draft().Empty() {
					t.Errorf("then the field has %+v", h.c.field.draft())
				}
			})
		})
	}
}

func TestAPasswordIsSkipped(t *testing.T) {
	run(t, asksPassword, 100, 44, func(h *harness) {
		h.waits(desk.SettleTime)
		h.write(password)
		h.press(escape)
		if want := []agentsapi.AnswerSecret{{Session: talked, Ask: "p", Dismissed: true}}; !reflect.DeepEqual(h.service.Typed, want) {
			t.Errorf("it is answered %+v", h.service.Typed)
		}
	})
}

func TestTheRestOfAPasswordGoesNowhere(t *testing.T) {
	run(t, asksPassword, 100, 44, func(h *harness) {
		h.waits(desk.SettleTime)
		h.write("hunt")
		h.happens(agentsapi.AskClosed{Ask: "p"})
		h.write("er2")
		h.send(tea.PasteMsg{Content: password})
		h.press(enter)
		h.hides("er2")
		if len(h.service.Said) != 0 || !h.c.field.draft().Empty() {
			t.Errorf("said %+v, the field has %+v", h.service.Said, h.c.field.draft())
		}
		h.press(stroke(tea.KeyTab))
		h.write("on")
		h.shows("on")
		if h.c.focus != onField {
			t.Errorf("the keyboard is with %d", h.c.focus)
		}
	})
}
