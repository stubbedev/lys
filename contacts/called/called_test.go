package called

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

// loop does what it is given when it turns, and is the Book that is asked.
type loop struct {
	queue []func()
	calls map[string]string
	asked []string
	err   error
}

func (l *loop) Invoke(fn func()) { l.queue = append(l.queue, fn) }

func (l *loop) Spawn(fn func()) { l.queue = append(l.queue, fn) }

func (l *loop) turn() {
	for len(l.queue) > 0 {
		fn := l.queue[0]
		l.queue = l.queue[1:]
		fn()
	}
}

func (l *loop) ByAddress(_ context.Context, addresses []string) ([]contactsapi.Known, error) {
	l.asked = append(l.asked, strings.Join(addresses, " "))
	var out []contactsapi.Known
	for _, a := range addresses {
		if name, ok := l.calls[a]; ok {
			out = append(out, contactsapi.Known{Address: a, Summary: contactsapi.Summary{Name: name}})
		}
	}
	return out, l.err
}

func namesOf(t *testing.T, l *loop, learned func()) (*Names, *strings.Builder) {
	var logged strings.Builder
	return New(Config{Book: l, Life: t.Context(), Loop: l, Log: log.New(&logged, "", 0), Learned: learned}), &logged
}

func TestAnAddressIsNamedOnceTheContactsAnswered(t *testing.T) {
	l := &loop{calls: map[string]string{"bea@example.org": "Bea Smith"}}
	learned := 0
	n, _ := namesOf(t, l, func() { learned++ })
	if got := n.Of("Bea@Example.org", "bea"); got != "bea" {
		t.Errorf("before the answer: %q", got)
	}
	var told []string
	n.Tell("bea@example.org", "B.", func(name string) { told = append(told, name) })
	n.Tell("nobody@example.org", "No Body", func(name string) { told = append(told, name) })
	n.Of("", "nameless")
	l.turn()
	if want := []string{"B.", "No Body", "Bea Smith"}; !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
	if got := n.Of("bea@example.org", "bea"); got != "Bea Smith" {
		t.Errorf("after the answer: %q", got)
	}
	if got := n.Of("nobody@example.org", "No Body"); got != "No Body" {
		t.Errorf("whom nobody knows: %q", got)
	}
	n.Tell("bea@example.org", "B.", func(name string) { told = append(told, name) })
	l.turn()
	if want := []string{"bea@example.org nobody@example.org"}; !slices.Equal(l.asked, want) || learned != 1 {
		t.Errorf("asked %q and learned %d times, want %q once", l.asked, learned, want)
	}
	if told[len(told)-1] != "Bea Smith" || len(told) != 4 {
		t.Errorf("one known already is told %q", told)
	}
}

func TestOtherContactsNameOtherwise(t *testing.T) {
	l := &loop{calls: map[string]string{"bea@example.org": "Bea Smith"}}
	learned := 0
	n, _ := namesOf(t, l, func() { learned++ })
	n.Of("bea@example.org", "bea")
	l.turn()
	n.Renew()
	l.turn()
	if learned != 1 {
		t.Errorf("the same names were learned %d times", learned)
	}
	l.calls["bea@example.org"] = "Bea Jones"
	n.Renew()
	if got := n.Of("bea@example.org", ""); got != "Bea Smith" {
		t.Errorf("while it is asked again: %q", got)
	}
	l.turn()
	if got := n.Of("bea@example.org", ""); got != "Bea Jones" {
		t.Errorf("renamed: %q", got)
	}
	delete(l.calls, "bea@example.org")
	n.Renew()
	l.turn()
	if got := n.Of("bea@example.org", "bea"); got != "bea" || learned != 3 {
		t.Errorf("deleted: %q, learned %d times", got, learned)
	}
}

func TestContactsThatDoNotAnswerAreAskedAgainWhenANameIsNeeded(t *testing.T) {
	for name, tt := range map[string]struct {
		err    error
		logged bool
	}{"broken": {errors.New("broken"), true}, "not installed": {dbusx.ErrNotRunning, false}} {
		t.Run(name, func(t *testing.T) {
			l := &loop{calls: map[string]string{"bea@example.org": "Bea Smith"}, err: tt.err}
			n, logged := namesOf(t, l, nil)
			n.Of("bea@example.org", "bea")
			l.turn()
			if got := logged.Len() > 0; got != tt.logged {
				t.Errorf("logged %q", logged)
			}
			l.err = nil
			if got := n.Of("bea@example.org", "bea"); got != "bea" {
				t.Errorf("unanswered: %q", got)
			}
			l.turn()
			if got := n.Of("bea@example.org", "bea"); got != "Bea Smith" {
				t.Errorf("answered: %q", got)
			}
		})
	}
}
