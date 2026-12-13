// Package ask answers the protocol's password, question, cached-password and
// keystroke requests from what is typed: prompts queue and show one at a
// time, oldest first, every password typed is cached for the next disk, and
// every buffer that held a secret is zeroed once it is no longer needed.
package ask

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/splash/internal/key"
	"github.com/stubbedev/lys/splash/internal/protocol"
	"github.com/stubbedev/lys/splash/internal/theme"
)

// Replier answers one request; *server.Call is one.
type Replier interface {
	Reply(r protocol.Response) error
}

// Conn identifies the connection a request came in on, so a hang-up drops
// every request of that connection.
type Conn any

// Secret is bytes that must not be printed: every fmt verb shows it
// redacted.
type Secret []byte

// Format prints a redaction in place of the secret, whatever the verb.
func (Secret) Format(f fmt.State, _ rune) {
	fmt.Fprint(f, "<secret>")
}

// GoString prints a redaction in place of the secret for %#v.
func (Secret) GoString() string {
	return "<secret>"
}

// interrupted is what plymouth answers a prompt abandoned with Ctrl-C or
// Ctrl-D.
const interrupted = "\x03"

const typedChunk = 64

type entry struct {
	kind   theme.PromptKind
	prompt string
	retry  bool
	reply  Replier
	conn   Conn
}

type watch struct {
	keys  string
	reply Replier
	conn  Conn
}

// Asker is the queue of prompts, the text typed into the one showing, the
// cached passwords and the keystroke watches. It is not safe for concurrent
// use.
type Asker struct {
	queue    []entry
	typed    Secret
	cache    []Secret
	watches  []watch
	answered string
}

// Password queues a password prompt answered by r.
func (a *Asker) Password(r Replier, c Conn, prompt string) {
	a.queue = append(a.queue, entry{kind: theme.PasswordPrompt, prompt: prompt, retry: prompt == a.answered, reply: r, conn: c})
}

// Question queues a question, whose answer is echoed, answered by r.
func (a *Asker) Question(r Replier, c Conn, prompt string) {
	a.queue = append(a.queue, entry{kind: theme.QuestionPrompt, prompt: prompt, reply: r, conn: c})
}

// Cached answers r with every password typed so far, or NO_ANSWER when
// there is none.
func (a *Asker) Cached(r Replier) error {
	if len(a.cache) == 0 {
		return r.Reply(protocol.NoAnswer{})
	}
	answers := make([][]byte, len(a.cache))
	for i, s := range a.cache {
		answers[i] = s
	}
	return r.Reply(protocol.MultipleAnswers{Answers: answers})
}

// Watch waits for one of keys, any key when keys is empty, while no prompt
// shows, and answers r with it.
func (a *Asker) Watch(r Replier, c Conn, keys string) {
	a.watches = append(a.watches, watch{keys: keys, reply: r, conn: c})
}

// Ignore drops the watches for exactly keys, answering each NO_ANSWER.
func (a *Asker) Ignore(keys string) error {
	var errs []error
	a.watches = slices.DeleteFunc(a.watches, func(w watch) bool {
		if w.keys != keys {
			return false
		}
		errs = append(errs, w.reply.Reply(protocol.NoAnswer{}))
		return true
	})
	return errors.Join(errs...)
}

// HangUp drops every prompt and watch of c, whose client is gone. A prompt
// showing closes and what was typed into it is zeroed.
func (a *Asker) HangUp(c Conn) {
	if len(a.queue) > 0 && a.queue[0].conn == c {
		a.forget()
	}
	a.queue = slices.DeleteFunc(a.queue, func(e entry) bool { return e.conn == c })
	a.watches = slices.DeleteFunc(a.watches, func(w watch) bool { return w.conn == c })
}

func (a *Asker) forget() {
	clear(a.typed)
	a.typed = a.typed[:0]
}

// Key applies a key press: to the prompt showing, or else to the first
// watch it matches. Escape belongs to the boot messages and is ignored here.
func (a *Asker) Key(k key.Key) error {
	if len(a.queue) == 0 {
		return a.watched(k)
	}
	return edits[k.Kind](a, k)
}

var edits = [...]func(*Asker, key.Key) error{
	key.Char:      (*Asker).typeKey,
	key.Enter:     (*Asker).enter,
	key.Backspace: (*Asker).backspace,
	key.Escape:    (*Asker).ignore,
	key.Interrupt: (*Asker).interrupt,
}

func (a *Asker) typeKey(k key.Key) error {
	a.typeRune(k.Rune)
	return nil
}

func (a *Asker) enter(key.Key) error {
	return a.submit()
}

func (a *Asker) backspace(key.Key) error {
	if _, n := utf8.DecodeLastRune(a.typed); n > 0 {
		clear(a.typed[len(a.typed)-n:])
		a.typed = a.typed[:len(a.typed)-n]
	}
	return nil
}

func (*Asker) ignore(key.Key) error {
	return nil
}

func (a *Asker) interrupt(key.Key) error {
	return a.reply(a.next(), []byte(interrupted))
}

func (a *Asker) typeRune(r rune) {
	if cap(a.typed)-len(a.typed) < utf8.UTFMax {
		grown := make(Secret, len(a.typed), 2*cap(a.typed)+typedChunk)
		copy(grown, a.typed)
		clear(a.typed[:cap(a.typed)])
		a.typed = grown
	}
	a.typed = utf8.AppendRune(a.typed, r)
}

func (a *Asker) submit() error {
	e := a.next()
	if e.kind.Secret() {
		a.cache = append(a.cache, slices.Clone(a.typed))
		a.answered = e.prompt
	}
	return a.reply(e, a.typed)
}

func (a *Asker) next() entry {
	e := a.queue[0]
	a.queue = a.queue[1:]
	a.answered = ""
	return e
}

func (a *Asker) reply(e entry, text []byte) error {
	err := e.reply.Reply(protocol.Answer{Data: text})
	a.forget()
	return err
}

func (a *Asker) watched(k key.Key) error {
	s, ok := k.Keystroke()
	if !ok {
		return nil
	}
	for i, w := range a.watches {
		if w.keys == "" || strings.Contains(w.keys, s) {
			a.watches = slices.Delete(a.watches, i, i+1)
			return w.reply.Reply(protocol.Answer{Data: []byte(s)})
		}
	}
	return nil
}

// Prompt is what the splash shows of the prompt in front: its question and a
// bullet per character typed for a password, or the text for a question.
func (a *Asker) Prompt() theme.Prompt {
	if len(a.queue) == 0 {
		return theme.Prompt{}
	}
	e := a.queue[0]
	p := theme.Prompt{Kind: e.kind, Text: e.prompt, Retry: e.retry}
	p.Shown = e.kind.Shown(a.typed)
	return p
}

// Close answers every prompt and watch still waiting NO_ANSWER and zeroes
// the text typed and every cached password, as the daemon quits.
func (a *Asker) Close() error {
	var errs []error
	for _, e := range a.queue {
		errs = append(errs, e.reply.Reply(protocol.NoAnswer{}))
	}
	for _, w := range a.watches {
		errs = append(errs, w.reply.Reply(protocol.NoAnswer{}))
	}
	a.queue, a.watches = nil, nil
	a.forget()
	for _, s := range a.cache {
		clear(s)
	}
	a.cache = nil
	return errors.Join(errs...)
}
