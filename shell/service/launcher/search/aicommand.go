package search

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

type aiPromptPart interface {
	fill(f *aiPromptFill, out *strings.Builder) error
}

type (
	aiLiteralPart   string
	aiSelectionPart struct{}
	aiClipboardPart struct{}
	aiArgumentPart  string
)

type aiPromptTemplate struct {
	parts         []aiPromptPart
	args          []string
	usesSelection bool
	usesClipboard bool
}

type aiPromptFill struct {
	ctx       context.Context
	selection PrimarySelection
	clipboard ClipboardText
	args      map[string]string
}

func (p aiLiteralPart) fill(_ *aiPromptFill, out *strings.Builder) error {
	out.WriteString(string(p))
	return nil
}

func (aiSelectionPart) fill(f *aiPromptFill, out *strings.Builder) error {
	if f.selection == nil {
		return errors.New("no primary selection is available")
	}
	sel, err := f.selection(f.ctx)
	if err != nil {
		return err
	}
	text, ok := sel.(SelectedText)
	if !ok {
		return errors.New("the primary selection holds no text")
	}
	if strings.TrimSpace(string(text)) == "" {
		return ErrNoSelection
	}
	out.WriteString(string(text))
	return nil
}

func (aiClipboardPart) fill(f *aiPromptFill, out *strings.Builder) error {
	if f.clipboard == nil {
		return errNoClipboardText
	}
	text, ok := f.clipboard()
	if !ok || text == "" {
		return errNoClipboardText
	}
	out.WriteString(text)
	return nil
}

func (p aiArgumentPart) fill(f *aiPromptFill, out *strings.Builder) error {
	v, ok := f.args[string(p)]
	if !ok {
		return fmt.Errorf("no value for {argument:%s}", string(p))
	}
	out.WriteString(v)
	return nil
}

func parseAIPrompt(text string) (aiPromptTemplate, error) {
	var t aiPromptTemplate
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			t.parts = append(t.parts, aiLiteralPart(literal.String()))
			literal.Reset()
		}
	}
	for text != "" {
		open := strings.IndexByte(text, '{')
		if open < 0 {
			literal.WriteString(text)
			break
		}
		literal.WriteString(text[:open])
		text = text[open:]
		inner, after, closed := strings.Cut(text[1:], "}")
		name := placeholderName(inner)
		if !closed || strings.ContainsRune(inner, '{') || (name != "selection" && name != "clipboard" && name != "argument") {
			literal.WriteByte('{')
			text = text[1:]
			continue
		}
		rest := inner[len(name):]
		switch name {
		case "selection":
			if rest != "" {
				return aiPromptTemplate{}, fmt.Errorf("{selection} takes nothing after its name: {selection%s}", rest)
			}
			t.usesSelection = true
			flush()
			t.parts = append(t.parts, aiSelectionPart{})
		case "clipboard":
			if rest != "" {
				return aiPromptTemplate{}, fmt.Errorf("{clipboard} takes nothing after its name: {clipboard%s}", rest)
			}
			t.usesClipboard = true
			flush()
			t.parts = append(t.parts, aiClipboardPart{})
		case "argument":
			arg := "argument"
			if rest != "" {
				named, ok := strings.CutPrefix(rest, ":")
				named = strings.TrimSpace(named)
				if !ok || named == "" {
					return aiPromptTemplate{}, fmt.Errorf("{argument%s}: an argument is named after a colon, as in {argument:name}", rest)
				}
				arg = named
			}
			if !slices.Contains(t.args, arg) {
				t.args = append(t.args, arg)
			}
			flush()
			t.parts = append(t.parts, aiArgumentPart(arg))
		}
		text = after
	}
	flush()
	return t, nil
}

func (t aiPromptTemplate) fill(f *aiPromptFill, out *strings.Builder) error {
	for _, p := range t.parts {
		if err := p.fill(f, out); err != nil {
			return err
		}
	}
	return nil
}

type aiCommandRead struct {
	config.LauncherAICommand
	template aiPromptTemplate
	err      error
}

type aiCommandRow struct{ command *aiCommandRead }

// AICommands offers the configured saved AI prompts.
type AICommands struct {
	ai    *AI
	reads []aiCommandRead
}

// NewAICommands offers cmds, asking ai.
func NewAICommands(cmds []config.LauncherAICommand, ai *AI) *AICommands {
	reads := make([]aiCommandRead, len(cmds))
	for i, c := range cmds {
		t, err := parseAIPrompt(c.Prompt)
		if err != nil {
			log.Printf("launcher: AI command %q: %v", c.Name, err)
		}
		reads[i] = aiCommandRead{LauncherAICommand: c, template: t, err: err}
	}
	return &AICommands{ai: ai, reads: reads}
}

// Spec implements Provider.
func (*AICommands) Spec() Spec { return Spec{Section: SectionAI, Weight: 8} }

// Immediate implements Provider: its commands are ready at once.
func (*AICommands) Immediate() {}

// Load implements Loader: the usable saved commands.
func (c *AICommands) Load(_ context.Context, publish func([]Entry)) {
	provider := c.ai.defaultProviderName()
	entries := make([]Entry, 0, len(c.reads))
	for i := range c.reads {
		cmd := &c.reads[i]
		if strings.TrimSpace(cmd.Name) == "" || strings.TrimSpace(cmd.Prompt) == "" {
			continue
		}
		id := "ai-command:" + cmd.Name
		entries = append(entries, Entry{
			ID: id, Learn: id, Title: cmd.Name, Subtitle: aiCommandSubtitle(cmd.template, provider),
			Keywords: cmd.Keyword, Icon: iconAI, Preview: launcher.Preview{Text: cmd.Prompt}, Data: aiCommandRow{command: cmd},
		})
	}
	publish(entries)
}

func aiCommandSubtitle(t aiPromptTemplate, provider string) string {
	switch {
	case t.usesSelection && t.usesClipboard:
		return shelllocale.T("launcher-ai-command-sends-both", i18n.Str("provider", provider))
	case t.usesSelection:
		return shelllocale.T("launcher-ai-command-sends-selection", i18n.Str("provider", provider))
	case t.usesClipboard:
		return shelllocale.T("launcher-ai-command-sends-clipboard", i18n.Str("provider", provider))
	}
	return shelllocale.T("launcher-ai-command-subtitle", i18n.Str("provider", provider))
}

// Actions implements Actioner: run the command.
func (c *AICommands) Actions(e Entry) []Action {
	row, ok := e.Data.(aiCommandRow)
	if !ok || row.command == nil {
		return nil
	}
	cmd := row.command
	return []Action{{Title: shelllocale.T("launcher-action-run"), Icon: symbolic.Play, Run: func(ctx context.Context) Outcome {
		return c.use(ctx, cmd, nil)
	}}}
}

func (c *AICommands) use(ctx context.Context, cmd *aiCommandRead, values map[string]string) Outcome {
	if cmd.err != nil {
		return Failed{Summary: shelllocale.T("launcher-ai-command-unusable", i18n.Str("name", cmd.Name)), Err: cmd.err}
	}
	if len(cmd.template.args) > len(values) {
		return Push{Level: c.argumentLevel(cmd, values)}
	}
	return c.runPrompt(ctx, cmd, values)
}

func (c *AICommands) argumentLevel(cmd *aiCommandRead, values map[string]string) *Level {
	name := cmd.template.args[len(values)]
	last := len(values) == len(cmd.template.args)-1
	submitTitle := shelllocale.T("launcher-ai-argument-next")
	if last {
		submitTitle = shelllocale.T("launcher-action-run")
	}
	return &Level{
		Title: cmd.Name, Placeholder: name, SubmitTitle: submitTitle,
		Submit: func(ctx context.Context, text string) Outcome {
			given := maps.Clone(values)
			if given == nil {
				given = map[string]string{}
			}
			given[name] = text
			if !last {
				return Replace{Level: c.argumentLevel(cmd, given)}
			}
			return c.runPrompt(ctx, cmd, given)
		},
	}
}

func (c *AICommands) runPrompt(ctx context.Context, cmd *aiCommandRead, values map[string]string) Outcome {
	provider := c.ai.defaultProvider()
	if provider == nil {
		return Failed{Summary: shelllocale.T("launcher-ai-no-provider"), Err: errors.New("no AI provider is configured")}
	}
	var out strings.Builder
	fill := &aiPromptFill{ctx: ctx, selection: c.ai.selection, clipboard: c.ai.clipboard, args: values}
	if err := cmd.template.fill(fill, &out); err != nil {
		return Failed{Summary: shelllocale.T("launcher-ai-command-failed", i18n.Str("name", cmd.Name)), Err: err}
	}
	prompt := strings.TrimSpace(out.String())
	if prompt == "" {
		return Failed{Summary: shelllocale.T("launcher-ai-command-useless", i18n.Str("name", cmd.Name)), Err: errors.New("the filled prompt is empty")}
	}
	s := &aiCommandSession{ai: c.ai, provider: provider, command: cmd.Name, prompt: prompt}
	return Push{Level: &Level{
		Title: cmd.Name, Placeholder: shelllocale.T("launcher-placeholder-filter"),
		Providers: []Provider{&aiCommandLevel{s: s}},
	}}
}

type aiCommandSession struct {
	ai       *AI
	provider *aiProviderEntry
	command  string
	prompt   string

	mu      sync.Mutex
	running bool
	wait    chan struct{}
	done    bool
	answer  string
	err     error
}

func (s *aiCommandSession) providerLabel() string {
	if s.provider == nil {
		return shelllocale.T("launcher-ai-unknown-provider")
	}
	return i18n.Detail(s.provider.name, s.provider.model)
}

func (s *aiCommandSession) generate(ctx context.Context, show func(string)) error {
	for {
		s.mu.Lock()
		if s.done {
			answer, err := s.answer, s.err
			s.mu.Unlock()
			if show != nil {
				if err != nil {
					show(s.failedText(answer, err))
				} else if answer != "" {
					show(answer)
				}
			}
			return err
		}
		if s.running {
			wait := s.wait
			s.mu.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		wait := make(chan struct{})
		s.running, s.wait = true, wait
		s.mu.Unlock()

		var result ChatResult
		var came string
		var err error
		if s.provider != nil && s.provider.backend != nil {
			chatID := "ai-command:" + s.command
			req := ChatStart{ChatID: chatID, Model: s.provider.model, Judge: s.ai.judge}
			var sess ChatSession
			sess, err = s.provider.backend.Start(ctx, req)
			if err == nil {
				result, err = sess.Send(ctx, ChatTurn{Messages: []AIMessage{{Role: "user", Content: s.prompt}}}, func(ev ChatEvent) {
					if ev.Kind != ChatEventText {
						return
					}
					came = ev.Text
					if show != nil {
						show(ev.Text)
					}
				})
				sess.Close()
			}
		} else {
			err = errAINoProvider
		}

		s.mu.Lock()
		if s.running && s.wait == wait {
			s.running, s.wait = false, nil
			close(wait)
		}
		if err != nil && ctx.Err() != nil {
			s.mu.Unlock()
			return ctx.Err()
		}
		if err != nil {
			result.Answer = came
		}
		s.done, s.answer, s.err = true, result.Answer, err
		s.mu.Unlock()
		if err != nil {
			if show != nil {
				show(s.failedText(result.Answer, err))
			}
			return err
		}
		if show != nil {
			show(result.Answer)
		}
		return nil
	}
}

// failedText is what came of the answer before err, and why it ended.
func (s *aiCommandSession) failedText(came string, err error) string {
	log.Printf("launcher: AI command %q: %v", s.command, loggableAI(err))
	return strings.TrimSpace(came + "\n\n" + aiErrorText(err))
}

func (s *aiCommandSession) previewStream(ctx context.Context, show func(launcher.PreviewContent)) error {
	err := s.generate(ctx, func(text string) { show(launcher.PreviewContent{Text: text}) })
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func (s *aiCommandSession) result(ctx context.Context) (string, error) {
	if err := s.generate(ctx, nil); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.answer, nil
}

type aiCommandLevel struct{ s *aiCommandSession }

type aiCommandAnswerRow struct{ s *aiCommandSession }

func (*aiCommandLevel) Spec() Spec { return Spec{Section: SectionNone} }

func (*aiCommandLevel) Immediate() {}

func (p *aiCommandLevel) Load(_ context.Context, publish func([]Entry)) {
	id := "ai-command-answer:" + p.s.command
	publish([]Entry{{
		ID: id, Title: p.s.command, Subtitle: shelllocale.T("launcher-ai-answer-subtitle", i18n.Str("provider", p.s.providerLabel())),
		Icon: iconAI,
		Preview: launcher.Preview{Stream: func(ctx context.Context, show func(launcher.PreviewContent)) error {
			return p.s.previewStream(ctx, show)
		}},
		Data: aiCommandAnswerRow{s: p.s},
	}})
}

func (*aiCommandLevel) Actions(e Entry) []Action {
	d, ok := e.Data.(aiCommandAnswerRow)
	if !ok {
		return nil
	}
	s := d.s
	failure := func(err error) Outcome {
		return Failed{Summary: shelllocale.T("launcher-ai-request-failed"), Err: loggableAI(err)}
	}
	return []Action{
		{Title: shelllocale.T("launcher-action-paste"), Icon: symbolic.Clipboard, Run: func(ctx context.Context) Outcome {
			text, err := s.result(ctx)
			if err != nil {
				return failure(err)
			}
			return Type{Text: text}
		}},
		{Title: shelllocale.T("launcher-action-replace-selection"), Icon: symbolic.CornerDownLeft, Run: func(ctx context.Context) Outcome {
			text, err := s.result(ctx)
			if err != nil {
				return failure(err)
			}
			return Type{Text: text}
		}},
		{Title: shelllocale.T("launcher-action-copy"), Icon: symbolic.Copy, Run: func(ctx context.Context) Outcome {
			text, err := s.result(ctx)
			if err != nil {
				return failure(err)
			}
			return Copy{Text: text}
		}},
	}
}
