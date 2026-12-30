package client

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/servicetest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

const password = "hunter2"

var asksPassword = agentsapi.SecretAsked{Secret: agentsapi.Secret{ID: "p", Command: "sudo ls", Dir: "/lys", Prompt: "Password for me:"}}

func typedIn(s *servicetest.Service) []agentsapi.AnswerSecret { return s.Typed }

// askedPassword has a session ask for a password while its field is empty and
// has the keyboard.
func askedPassword(t *testing.T) *harness {
	t.Helper()
	hs := writing(t, func(s *servicetest.Service) { s.Happens("s1", begins) })
	hs.Hold()
	hs.lay(windowWidth, windowHeight)
	hs.key(xkb.KeyLeft, 0)
	hs.service.Happens("s1", asksPassword)
	hs.isAsked("p")
	hs.key(xkb.KeyLeft, 0)
	return hs
}

func (hs *harness) typesPassword() {
	for _, r := range password {
		hs.Do(func() { hs.Focused.(widget.RuneHandler).InsertRune(r) })
	}
}

func TestAPasswordIsTypedAndSentAlone(t *testing.T) {
	hs := askedPassword(t)
	for _, want := range []string{"A program asks for a password", "sudo ls", "Password for me:"} {
		if got := hs.asked(); !strings.Contains(got, want) {
			t.Errorf("the question reads %q, without %q", got, want)
		}
	}
	hs.typesPassword()
	hs.settles()
	entry := hs.c.page.talk.asks.shown.hidden
	if hs.Focused != widget.Widget(entry) {
		t.Fatalf("the keyboard is in %T", hs.Focused)
	}
	if entry.Text() != "" {
		t.Errorf("what was typed as it came counts: %d letters", len(entry.Text()))
	}
	hs.typesPassword()
	if entry.Echo() != widget.EchoPassword {
		t.Error("the password shows")
	}
	hs.key(xkb.KeyReturn, 0)
	if got := sent(hs, "the password", typedIn, 1)[0]; got != (agentsapi.AnswerSecret{Session: "s1", Ask: "p", Answer: agentsapi.SecretAnswer{Reply: agentsapi.SecretGiven, Password: password}}) {
		t.Errorf("answered %+v", got)
	}
	hs.until("the field", func() bool { return hs.composer().frame.Visible() })
	if got := hs.written(); got != "" {
		t.Errorf("the field has %q", got)
	}
}

func TestAPasswordIsDismissed(t *testing.T) {
	hs := askedPassword(t)
	hs.settles()
	hs.press(hs.c.page.talk.asks.root, "Skip")
	if got := sent(hs, "the answer", typedIn, 1)[0]; got.Answer != (agentsapi.SecretAnswer{Reply: agentsapi.SecretSkipped}) {
		t.Errorf("answered %+v", got)
	}
}

func TestOnlyAGuessIsNoPassword(t *testing.T) {
	const harmless = "Not a Password"
	hs := askedPassword(t)
	if got := hs.asked(); strings.Contains(got, harmless) {
		t.Errorf("a password may be none: %q", got)
	}
	guess := asksPassword
	guess.Secret.ID, guess.Secret.Guessed = "g", true
	hs.service.Happens("s1", agentsapi.AskClosed{Ask: "p"}, guess)
	hs.isAsked("g")
	hs.settles()
	hs.press(hs.c.page.talk.asks.root, harmless)
	if got, want := sent(hs, "the answer", typedIn, 1)[0], (agentsapi.AnswerSecret{Session: "s1", Ask: "g", Answer: agentsapi.SecretAnswer{Reply: agentsapi.SecretHarmless}}); got != want {
		t.Errorf("answered %+v", got)
	}
}

func TestTheRestOfAPasswordGoesNowhere(t *testing.T) {
	hs := askedPassword(t)
	hs.settles()
	hs.typesPassword()
	hs.key(xkb.KeyLeft, 0)
	hs.service.Happens("s1", agentsapi.AskClosed{Ask: "p"})
	hs.until("the question to go", func() bool { return hs.c.page.talk.asks.shown == nil })
	if hs.Focused != nil {
		t.Errorf("the keyboard is in %T", hs.Focused)
	}
	if got := hs.written(); got != "" {
		t.Errorf("the field has %q", got)
	}
}
