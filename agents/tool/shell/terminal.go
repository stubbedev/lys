package shell

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/vt"
)

const (
	// typeName is the tool that types, and the program that its rules name.
	typeName = toolname.Type
	// glance is how often a program on a terminal is looked at, and pause for
	// how many looks it writes nothing when it is taken to wait for something.
	glance = 100 * time.Millisecond
	pause  = 10
	// maxPrompt is how many characters of what a program asks are shown.
	maxPrompt = 200

	ctrlKey = "ctrl-"
)

// screen is how large the terminals are.
var screen = unix.Winsize{Col: 120, Row: 40}

// keyboard types as on a terminal that no program changed.
var keyboard = vt.New(vt.Config{})

// keys are what the model may press beside letters with Ctrl.
var keys = map[string]vt.Key{
	"enter": vt.KeyEnter, "tab": vt.KeyTab, "backspace": vt.KeyBackspace, "delete": vt.KeyDelete, "escape": vt.KeyEscape,
	"up": vt.KeyUp, "down": vt.KeyDown, "left": vt.KeyLeft, "right": vt.KeyRight,
	"home": vt.KeyHome, "end": vt.KeyEnd, "page-up": vt.KeyPageUp, "page-down": vt.KeyPageDown,
}

// hidden is how it stands with what a program reads without showing it.
type hidden uint8

const (
	// hiddenNothing is a program that asks for no secret.
	hiddenNothing hidden = iota
	// hiddenAsked is that the user has the question, and hiddenGiven that they
	// answered it.
	hiddenAsked
	hiddenGiven
	// hiddenRefused is that nobody answers it.
	hiddenRefused
)

type typeArgs struct {
	Job  agentsapi.JobID `json:"job" doc:"The job, like job-1. It must run on a terminal."`
	Text string          `json:"text,omitempty" doc:"What to type, letter by letter. A new line presses Enter."`
	Keys []string        `json:"keys,omitempty" doc:"The keys to press after the text: enter, tab, backspace, delete, escape, up, down, left, right, home, end, page-up, page-down, or ctrl- with a letter, like ctrl-c."`
}

// pressed is what args type, as a program reads it and as the user does.
func (args typeArgs) pressed() (typed []byte, shown string, err error) {
	var says []string
	press := func(name string, sends []byte) {
		typed = append(typed, sends...)
		says = append(says, "["+name+"]")
	}
	text := strings.ReplaceAll(args.Text, "\r\n", "\n")
	if !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) {
		return nil, "", errors.New("the text holds control characters; press keys for those")
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			press("enter", keyboard.Key(vt.KeyEnter, 0))
		}
		if line != "" {
			typed = append(typed, line...)
			says = append(says, "“"+line+"”")
		}
	}
	for _, name := range args.Keys {
		letter, ctrl := strings.CutPrefix(name, ctrlKey)
		key, ok := keys[name]
		switch {
		case ok:
			press(name, keyboard.Key(key, 0))
		case ctrl && len(letter) == 1 && letter[0] >= 'a' && letter[0] <= 'z':
			press(name, keyboard.Typed(rune(letter[0]), vt.Ctrl))
		default:
			return nil, "", fmt.Errorf("there is no key %q", name)
		}
	}
	switch {
	case len(typed) == 0:
		return nil, "", errors.New("there is nothing to type")
	case len(typed) > agentsapi.MaxTyped:
		return nil, "", fmt.Errorf("%d bytes are typed at once at most", agentsapi.MaxTyped)
	}
	return typed, strings.Join(says, " "), nil
}

func (s *shell) typeTool() tool.Tool {
	return tool.Define(tool.Spec{
		Name: typeName, Description: "Type into a job that runs on a terminal, and read what it writes after that. " +
			"A program that asks for a password is answered by the user alone: they are asked by themselves, and nothing can be typed until it goes on or they say that it asks for none. " +
			"Never ask the user to tell you a password.",
	}, func(_ context.Context, args typeArgs) (tool.Plan, error) {
		j, err := s.job(args.Job)
		if err != nil {
			return tool.Plan{}, err
		}
		if j.command.terminal == nil {
			return tool.Plan{}, fmt.Errorf("%s runs on no terminal; start it again with in_terminal", j.ID)
		}
		typed, shown, err := args.pressed()
		if err != nil {
			return tool.Plan{}, err
		}
		if err := s.takesTyping(j); err != nil {
			return tool.Plan{}, err
		}
		command := i18n.Str("command", j.Command)
		claims := append(slices.Clone(j.claims), tool.Claim{
			Rule: exactly(typeName, j.Command, j.dir), Effect: op.Destructive, Allows: locale.Text("agents-always-type", command, i18n.Str("dir", j.dir)),
		})
		return tool.Plan{Action: locale.Text("agents-type", i18n.Str("text", shown), command), Claims: claims, Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			settles(ctx, j.output.written, j.command.Ended())
			if err := s.takesTyping(j); err != nil {
				return tool.Output{}, err
			}
			if err := j.command.terminal.Type(typed, s.refusesModel(j)); err != nil {
				return tool.Output{}, err
			}
			select {
			case <-s.rests(ctx, j):
			case <-j.command.Ended():
			case <-ctx.Done():
			}
			return tool.Output{Text: s.read(j), Detail: agentsapi.Detail{Job: j.ID}}, context.Cause(ctx)
		}}, nil
	})
}

// takesTyping is why the model cannot type into j now, nil when it can.
func (s *shell) takesTyping(j *job) error {
	select {
	case <-j.command.Ended():
		return fmt.Errorf("%s has ended", j.ID)
	default:
	}
	in, err := j.command.terminal.Input()
	if err != nil {
		return err
	}
	return s.refusesModel(j)(in)
}

// settles waits until a program wrote nothing between two looks, for a few
// looks at most. One that began to ask for a secret has then said so.
func settles(ctx context.Context, written func() int64, ended <-chan struct{}) {
	looks := time.NewTicker(glance)
	defer looks.Stop()
	wrote := written()
	for range pause {
		select {
		case <-ctx.Done():
			return
		case <-ended:
			return
		case <-looks.C:
		}
		now := written()
		if now == wrote {
			return
		}
		wrote = now
	}
}

// rests is closed once j, on a terminal, wrote nothing for a while and does not
// wait for the user.
func (s *shell) rests(ctx context.Context, j *job) <-chan struct{} {
	rests := make(chan struct{})
	go func() {
		looks := time.NewTicker(glance)
		defer looks.Stop()
		wrote, still := j.output.written(), 0
		for still < pause {
			select {
			case <-ctx.Done():
				return
			case <-j.command.Ended():
				return
			case <-looks.C:
			}
			now := j.output.written()
			if still++; now != wrote || s.hides(j) == hiddenAsked {
				wrote, still = now, 0
			}
		}
		close(rests)
	}()
	return rests
}

func (s *shell) hides(j *job) hidden {
	s.mu.Lock()
	defer s.mu.Unlock()
	return j.hidden
}

func (s *shell) setHidden(j *job, to hidden) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j.hidden = to
}

// typed is what the user answered to what a program asked.
type typed struct {
	agentsapi.SecretAnswer
	err error
}

// question is what the user is asked to type.
type question struct {
	// line is what the program wrote last when it was asked.
	line     string
	answer   chan typed
	withdraw context.CancelFunc
}

func (s *shell) askUser(j *job, guessed bool) *question {
	ctx, withdraw := context.WithCancel(context.Background())
	q := &question{line: j.output.lastLine(maxAsking), answer: make(chan typed, 1), withdraw: withdraw}
	go func() {
		defer withdraw()
		var t typed
		t.SecretAnswer, t.err = s.place.Host.AskSecret(ctx, agentsapi.Secret{
			Command: op.Visible(j.Command), Dir: op.Visible(j.dir), Prompt: op.Visible(j.output.lastLine(maxPrompt)), Guessed: guessed,
		})
		q.answer <- t
	}()
	return q
}

// mind has the user asked whenever j, on a terminal, waits for a secret, and
// types what they answer. It ends with j.
func (s *shell) mind(j *job) {
	var asks *question
	defer func() {
		if asks != nil {
			asks.withdraw()
			<-asks.answer
		}
	}()
	looks := time.NewTicker(glance)
	defer looks.Stop()
	wrote, given := int64(-1), int64(-1)
	for {
		var answer chan typed
		if asks != nil {
			answer = asks.answer
		}
		select {
		case <-j.command.Ended():
			return
		case t := <-answer:
			line := asks.line
			asks, given = nil, j.output.written()
			s.setHidden(j, s.answered(j, line, t))
			continue
		case <-looks.C:
		}
		in, err := j.command.terminal.Input()
		if err != nil {
			return
		}
		now := j.output.written()
		quiet := now == wrote
		wrote = now
		switch wants, state := s.asks(j, in), s.hides(j); {
		case wants == asksOpenly && asks != nil:
			asks.withdraw()
		case wants == asksOpenly:
			s.setHidden(j, hiddenNothing)
		case asks != nil, state == hiddenRefused, !quiet, state == hiddenGiven && now == given:
		default:
			s.setHidden(j, hiddenAsked)
			asks = s.askUser(j, wants == seemsSecret)
		}
	}
}

// answered does with j what the user answered to the line it wrote. A program
// that asks for no secret any more waits for it no longer.
func (s *shell) answered(j *job, line string, t typed) hidden {
	switch {
	case errors.Is(t.err, context.Canceled):
		return hiddenNothing
	case t.err != nil:
		return hiddenRefused
	}
	switch t.Reply {
	case agentsapi.SecretGiven:
	case agentsapi.SecretHarmless:
		s.mu.Lock()
		defer s.mu.Unlock()
		j.harmless = append(j.harmless, line)
		return hiddenNothing
	case agentsapi.SecretSkipped:
		return hiddenRefused
	}
	switch err := j.command.terminal.Answer(string(t.Password), s.refusesSecret(j)); {
	case errors.Is(err, errShown):
		return hiddenNothing
	case err != nil:
		return hiddenRefused
	}
	return hiddenGiven
}
