package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/shell/service/launcher"
)

var iconAI launcher.Icon = launcher.IconName("ld-message-circle-symbolic")

const (
	aiChatKeywordsMax = 64 << 10
	aiChatTitleMax    = 80
	aiMaxToolRounds   = 8
	aiNewChatEntryID  = "ai-new-chat"
)

var (
	errAIChatGone            = errors.New("the AI chat is no longer stored")
	errAINoProvider          = errors.New("no AI provider is configured")
	errAIKeyMissing          = errors.New("the AI provider's API key is unavailable")
	errAIBackendUnavailable  = errors.New("the chat backend is unavailable")
	errAIBackendDisconnected = errors.New("the chat backend disconnected")
	errAIBackendFailed       = errors.New("the chat backend failed")
	errAIBackendUnsupported  = errors.New("the chat backend cannot resume sessions")
)

// AIKeyAttributes are the Secret Service attributes an API key is stored under for provider.
func AIKeyAttributes(provider string) map[string]string {
	return map[string]string{"xdg:schema": config.AIProviderKeySchema, "provider": provider}
}

// AIChatToolCall is a tool call stored in an AI chat's transcript.
type AIChatToolCall struct {
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	// Public is that of the tool.
	Public *mcp.Public `json:"public,omitempty"`
}

// AIChatMessage is one message in a stored AI chat.
type AIChatMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCalls  []AIChatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
	Status     string           `json:"status,omitempty"`
	Stopped    bool             `json:"stopped,omitempty"`
}

// AIChat is a stored AI chat: its title, the provider that answered and its messages.
type AIChat struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	Provider  string          `json:"provider,omitempty"`
	Model     string          `json:"model,omitempty"`
	SessionID string          `json:"session_id,omitempty"`
	Pinned    bool            `json:"pinned,omitempty"`
	Created   time.Time       `json:"created"`
	Updated   time.Time       `json:"updated"`
	Messages  []AIChatMessage `json:"messages"`
}

// AIDeps is what the AI sources read and act through.
type AIDeps struct {
	Secrets         client.Keyring
	Chats           AIChatStore
	Tools           AITools
	Selection       PrimarySelection
	Clipboard       ClipboardText
	ToolTimeout     time.Duration
	Policy          *AIChatToolPolicy
	BackendFactory  func(cfg config.LauncherAIBackend, timeout time.Duration) (ChatBackend, error)
	Harness         string
	Now             func() time.Time
	providerFactory func(cfg config.LauncherAIProvider, key func(context.Context) (string, error), timeout time.Duration) (aiProvider, error)
}

type aiProviderEntry struct {
	name, model   string
	p             aiProvider
	backend       ChatBackend
	workingDir    string
	contextTokens int
}

// AI offers AI chats, answers and saved commands.
type AI struct {
	providers   []*aiProviderEntry
	defaultName string
	chats       AIChatStore
	tools       AITools
	selection   PrimarySelection
	clipboard   ClipboardText
	toolTimeout time.Duration
	policy      *AIChatToolPolicy
	now         func() time.Time
	seq         atomic.Uint64
}

func aiKeyLookup(secrets client.Keyring, provider string) func(context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		if secrets == nil {
			return "", fmt.Errorf("%w: no session bus to read it from the Secret Service", errAIKeyMissing)
		}
		value, err := client.Password(ctx, secrets, AIKeyAttributes(provider))
		if err != nil {
			return "", fmt.Errorf("%w: %w", errAIKeyMissing, err)
		}
		defer clear(value)
		return strings.TrimSpace(string(value)), nil
	}
}

// NewAI offers AI chats and answers from cfg and d.
func NewAI(cfg config.LauncherAIConfig, d AIDeps) *AI {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if cfg.TimeoutSeconds == 0 {
		timeout = aiDefaultTimeout
	}
	factory := d.providerFactory
	if factory == nil {
		factory = func(c config.LauncherAIProvider, key func(context.Context) (string, error), t time.Duration) (aiProvider, error) {
			return newHTTPAIProvider(c, t, key)
		}
	}
	backendFactory := d.BackendFactory
	if backendFactory == nil {
		backendFactory = func(c config.LauncherAIBackend, t time.Duration) (ChatBackend, error) {
			return newExternalChatBackend(c, t)
		}
	}
	selectedProvider, selectedModel, hasSelected := cfg.SelectedModel()
	var entries []*aiProviderEntry
	for _, pc := range cfg.Providers {
		name := strings.TrimSpace(pc.Name)
		if name == "" {
			log.Print("launcher: AI provider without a name is ignored")
			continue
		}
		kind := strings.ToLower(strings.TrimSpace(string(pc.Type)))
		if kind == "" {
			kind = strings.ToLower(strings.TrimSpace(pc.Kind))
		}
		model := strings.TrimSpace(pc.DefaultModel)
		if model == "" && len(pc.Models) > 0 {
			model = strings.TrimSpace(pc.Models[0].ID)
		}
		if model == "" {
			model = strings.TrimSpace(pc.Model)
		}
		if hasSelected && selectedProvider == name && selectedModel != "" {
			model = selectedModel
		}
		var key func(context.Context) (string, error)
		if kind == "anthropic" || kind == "openai" || kind == "openai-compat" {
			key = aiKeyLookup(d.Secrets, name)
		}
		pt := timeout
		if pc.TimeoutSeconds > 0 {
			pt = time.Duration(pc.TimeoutSeconds) * time.Second
		}
		contextTokens := 0
		if m, ok := pc.ModelByID(model); ok {
			contextTokens = int(m.ContextLimit)
		}
		effective := pc
		effective.Name, effective.Kind, effective.Model = name, kind, model
		p, err := factory(effective, key, pt)
		if err != nil {
			log.Printf("launcher: AI provider %q: %v", name, err)
			continue
		}
		entries = append(entries, &aiProviderEntry{name: name, model: model, p: p, contextTokens: contextTokens})
	}
	for _, bc := range withHarness(cfg.Backends, d.Harness) {
		name := strings.TrimSpace(bc.Name)
		if name == "" {
			log.Print("launcher: AI backend without a name is ignored")
			continue
		}
		if slices.ContainsFunc(entries, func(e *aiProviderEntry) bool { return e.name == name }) {
			log.Printf("launcher: AI backend %q shares a provider id and is ignored", name)
			continue
		}
		bt := timeout
		if bc.TimeoutSeconds > 0 {
			bt = time.Duration(bc.TimeoutSeconds) * time.Second
		}
		effective := bc
		effective.Name = name
		b, err := backendFactory(effective, bt)
		if err != nil {
			log.Printf("launcher: AI backend %q: %v", name, err)
			continue
		}
		entries = append(entries, &aiProviderEntry{name: name, backend: b, workingDir: bc.WorkingDir})
	}
	if len(entries) == 0 {
		return nil
	}
	defaultName := strings.TrimSpace(cfg.Backend)
	if defaultName == "" {
		defaultName = strings.TrimSpace(cfg.Provider)
	}
	if defaultName == "" && hasSelected {
		defaultName = selectedProvider
	}
	if defaultName != "" && !slices.ContainsFunc(entries, func(e *aiProviderEntry) bool { return e.name == defaultName }) {
		log.Printf("launcher: AI provider %q is not configured; using %q", defaultName, entries[0].name)
		defaultName = ""
	}
	if defaultName == "" {
		defaultName = entries[0].name
	}
	chats := d.Chats
	if chats == nil {
		chats = NewAIChatStore("", now)
	}
	ai := &AI{providers: entries, defaultName: defaultName, chats: chats, tools: d.Tools, selection: d.Selection, clipboard: d.Clipboard, toolTimeout: d.ToolTimeout, policy: d.Policy, now: now}
	for _, e := range entries {
		if e.backend == nil && e.p != nil {
			e.backend = &providerChatBackend{ai: ai, entry: e}
		}
	}
	return ai
}

func (a *AI) providerEntry(name string) *aiProviderEntry {
	for _, p := range a.providers {
		if p.name == name {
			return p
		}
	}
	return nil
}

func (a *AI) provider(name string) *aiProviderEntry {
	for _, p := range a.providers {
		if p.name == name {
			return p
		}
	}
	for _, p := range a.providers {
		if p.name == a.defaultName {
			return p
		}
	}
	if len(a.providers) > 0 {
		return a.providers[0]
	}
	return nil
}

func (a *AI) defaultProvider() *aiProviderEntry { return a.provider(a.defaultName) }

func (a *AI) defaultProviderName() string {
	if p := a.defaultProvider(); p != nil {
		return p.name
	}
	return ""
}

func chatTitle(text string) string {
	line := strings.TrimSpace(text)
	if at := strings.IndexByte(line, '\n'); at >= 0 {
		line = strings.TrimSpace(line[:at])
	}
	runes := []rune(line)
	if len(runes) > aiChatTitleMax {
		line = string(runes[:aiChatTitleMax]) + "…"
	}
	return line
}

func renderTranscript(chat AIChat) string {
	return renderTranscriptMessages(chat.Messages, "")
}

func renderTranscriptMessages(messages []AIChatMessage, pending string) string {
	statuses := map[string]string{}
	for _, m := range messages {
		if m.Role == "tool" && m.ToolCallID != "" && m.Status != "" {
			statuses[m.ToolCallID] = m.Status
		}
	}
	var b strings.Builder
	for _, m := range messages {
		role := m.Role
		switch role {
		case "user":
			role = i18n.T("launcher-ai-role-you")
		case "assistant":
			role = i18n.T("launcher-ai-role-ai")
		case "tool":
			if m.Name != "" {
				role = i18n.T("launcher-ai-role-tool-named", i18n.Str("name", m.Name))
			} else {
				role = i18n.T("launcher-ai-role-tool")
			}
			status := m.Status
			if status == "" {
				status = aiToolStatusOK
			}
			role += " [" + toolStatusLabel(status) + "]"
		case "error":
			role = i18n.T("launcher-ai-role-error")
		case "notice":
			role = i18n.T("launcher-ai-role-notice")
		}
		fmt.Fprintf(&b, "%s: %s", role, m.Content)
		for _, c := range m.ToolCalls {
			status := statuses[c.ID]
			if status == "" {
				status = aiToolStatusRun
			}
			fmt.Fprintf(&b, "\n  → %s %s [%s]", c.Name, toolArgsForDisplay(c), toolStatusLabel(status))
		}
		if m.Stopped {
			fmt.Fprintf(&b, "\n%s", i18n.T("launcher-ai-stopped"))
		}
		b.WriteString("\n\n")
	}
	if pending != "" {
		fmt.Fprintf(&b, "%s: %s", i18n.T("launcher-ai-role-ai"), pending)
	}
	return strings.TrimRight(b.String(), "\n")
}

func chatMessages(chat AIChat) []AIMessage {
	out := make([]AIMessage, 0, len(chat.Messages))
	for _, m := range chat.Messages {
		switch m.Role {
		case "user", "assistant", "tool":
		default:
			continue
		}
		if m.Role == "assistant" && m.Content == "" && len(m.ToolCalls) == 0 {
			continue
		}
		msg := AIMessage{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID, Name: m.Name}
		if len(m.ToolCalls) > 0 {
			msg.ToolCalls = make([]AIToolCall, len(m.ToolCalls))
			for i, c := range m.ToolCalls {
				msg.ToolCalls[i] = AIToolCall{ID: c.ID, Name: c.Name, Arguments: slices.Clone(c.Arguments)}
			}
		}
		out = append(out, msg)
	}
	return out
}

func lastAssistant(chat AIChat) string {
	for _, m := range slices.Backward(chat.Messages) {
		if m.Role == "assistant" && m.Content != "" {
			return m.Content
		}
	}
	return ""
}

func (a *AI) converse(ctx context.Context, p *aiProviderEntry, messages []AIMessage, runner *aiToolRunner, emit func(string), onSteps func([]AIChatMessage)) (aiConverseResult, error) {
	if p == nil || p.p == nil {
		return aiConverseResult{}, errAINoProvider
	}
	msgs := slices.Clone(messages)
	var steps []AIChatMessage
	publish := func() {
		if onSteps != nil {
			onSteps(cloneMessages(steps))
		}
	}
	addNotice := func(text string) {
		if text == "" {
			return
		}
		steps = append(steps, AIChatMessage{Role: "notice", Content: text})
		publish()
	}
	sess, notice := runner.ensure(ctx)
	addNotice(notice)
	for round := 0; round <= aiMaxToolRounds; round++ {
		if sess != nil {
			if refresher, ok := sess.(AIToolRefresher); ok {
				if err := refresher.Refresh(ctx); err != nil {
					if ctx.Err() != nil {
						return aiConverseResult{}, ctx.Err()
					}
					crashed := toolSessionCrashed(sess)
					runner.drop()
					sess = nil
					if crashed {
						addNotice(i18n.T("launcher-ai-tools-crashed"))
					} else {
						log.Printf("launcher: AI tools: %s", boundedText(err.Error(), aiToolErrorMax))
						addNotice(i18n.T("launcher-ai-tools-failed"))
					}
				}
			}
		}
		var tools []AITool
		var resources []AIResource
		if sess != nil {
			tools = sess.Tools()
			if rs, ok := sess.(AIToolResourceSession); ok {
				resources = rs.Resources()
			}
		}
		var delta strings.Builder
		roundEmit := func(text string) {
			delta.WriteString(text)
			if emit != nil {
				emit(delta.String())
			}
		}
		var resp AIMessage
		var err error
		if rp, ok := p.p.(aiResourceProvider); ok {
			resp, err = rp.streamWithResources(ctx, msgs, tools, resources, roundEmit)
		} else {
			resp, err = p.p.stream(ctx, msgs, tools, roundEmit)
		}
		if err != nil {
			return aiConverseResult{}, err
		}
		content := delta.String()
		if content == "" {
			content = resp.Content
		}
		if len(resp.ToolCalls) == 0 {
			return aiConverseResult{Answer: strings.TrimSpace(content), Steps: steps}, nil
		}
		if emit != nil {
			emit("")
		}
		calls := make([]AIToolCall, len(resp.ToolCalls))
		chatCalls := make([]AIChatToolCall, len(resp.ToolCalls))
		for i, c := range resp.ToolCalls {
			calls[i] = c
			if calls[i].ID == "" {
				calls[i].ID = fmt.Sprintf("call-%d-%d", round, i)
			}
			if len(calls[i].Arguments) == 0 {
				calls[i].Arguments = json.RawMessage("{}")
			}
			chatCalls[i] = AIChatToolCall{ID: calls[i].ID, Name: calls[i].Name, Arguments: slices.Clone(calls[i].Arguments), Public: publicOf(tools, calls[i].Name)}
		}
		assistantText := strings.TrimSpace(content)
		steps = append(steps, AIChatMessage{Role: "assistant", Content: assistantText, ToolCalls: chatCalls})
		publish()
		msgs = append(msgs, AIMessage{Role: "assistant", Content: assistantText, ToolCalls: calls})
		for _, c := range chatCalls {
			idx := len(steps)
			steps = append(steps, AIChatMessage{Role: "tool", ToolCallID: c.ID, Name: c.Name, Status: aiToolStatusRun})
			publish()
			status := aiToolStatusFail
			var output, modelResult string
			var callErr error
			if sess == nil {
				reason := i18n.T("launcher-ai-tools-unavailable")
				output = reason
				modelResult = i18n.T("launcher-ai-tool-failed") + ": " + reason
			} else if text, err := runner.call(ctx, sess, c.Name, c.Arguments); err != nil {
				callErr = err
				if ctx.Err() != nil {
					return aiConverseResult{}, ctx.Err()
				}
				reason := toolErrorDisplay(c, err)
				output = reason
				modelResult = i18n.T("launcher-ai-tool-failed") + ": " + reason
				if c.Public.HidesResult(c.Name) {
					log.Printf("launcher: AI tool %s failed", c.Name)
				} else {
					log.Printf("launcher: AI tool %s %s failed: %v", c.Name, toolArgsForDisplay(c), err)
				}
				if toolSessionCrashed(sess) {
					runner.drop()
					sess = nil
					steps[idx].Status = status
					steps[idx].Content = output
					publish()
					addNotice(i18n.T("launcher-ai-tools-crashed"))
					msgs = append(msgs, AIMessage{Role: "tool", Content: modelResult, ToolCallID: c.ID, Name: c.Name})
					continue
				}
			} else {
				status = aiToolStatusOK
				output = toolOutputForDisplay(c, text)
				modelResult = boundedText(text, aiToolOutputMax)
			}
			steps[idx].Status = status
			steps[idx].Content = output
			publish()
			msgs = append(msgs, AIMessage{Role: "tool", Content: modelResult, ToolCallID: c.ID, Name: c.Name})
			if callErr != nil && ctx.Err() != nil {
				return aiConverseResult{}, ctx.Err()
			}
		}
	}
	return aiConverseResult{}, errors.New("too many AI tool calls")
}

type aiChatSession struct {
	ai       *AI
	provider *aiProviderEntry
	mu       sync.Mutex
	chat     AIChat
	running  bool
	wait     chan struct{}
	cancel   context.CancelFunc
	stopped  bool
	session  ChatSession
	lvl      *Level
}

func lastUserPrompt(chat AIChat) string {
	for _, m := range slices.Backward(chat.Messages) {
		if m.Role == "user" {
			return m.Content
		}
	}
	return ""
}

func (s *aiChatSession) backendSession(ctx context.Context) (ChatSession, error) {
	if s.provider == nil || s.provider.backend == nil {
		return nil, errAINoProvider
	}
	s.mu.Lock()
	if s.session != nil {
		sess := s.session
		s.mu.Unlock()
		return sess, nil
	}
	chatID, sessionID := s.chat.ID, s.chat.SessionID
	s.mu.Unlock()
	req := ChatStart{ChatID: chatID, Model: s.provider.model, Policy: s.ai.policy.ForChat(chatID), WorkingDir: s.provider.workingDir}
	var sess ChatSession
	var err error
	if sessionID != "" && s.provider.backend.Capabilities().SessionResume {
		sess, err = s.provider.backend.Attach(ctx, sessionID, req)
	} else {
		sess, err = s.provider.backend.Start(ctx, req)
	}
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.session == nil {
		s.session = sess
		s.mu.Unlock()
		return sess, nil
	}
	existing := s.session
	s.mu.Unlock()
	_ = sess.Close()
	return existing, nil
}

func (s *aiChatSession) providerLabel() string {
	name, model := "", ""
	if s.provider != nil {
		name, model = s.provider.name, s.provider.model
	}
	if name == "" {
		name, model = s.chat.Provider, s.chat.Model
	}
	if name == "" {
		return i18n.T("launcher-ai-unknown-provider")
	}
	if model == "" {
		return name
	}
	return name + " · " + model
}

func (s *aiChatSession) pendingLocked() bool {
	if len(s.chat.Messages) == 0 {
		return false
	}
	return s.chat.Messages[len(s.chat.Messages)-1].Role == "user"
}

func (s *aiChatSession) active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running || s.pendingLocked()
}

func (s *aiChatSession) snapshot() AIChat {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneChat(s.chat)
}

func (s *aiChatSession) save(chat AIChat) { s.ai.saveChat(chat) }

func (s *aiChatSession) finishPartialLocked(content string, stopped bool) {
	if !s.pendingLocked() {
		return
	}
	s.chat.Messages = append(s.chat.Messages, AIChatMessage{Role: "assistant", Content: content, Stopped: stopped})
	s.chat.Updated = s.ai.now().UTC()
}

func (s *aiChatSession) ask(text string) Outcome {
	text = strings.TrimSpace(text)
	if text == "" {
		return Stay{}
	}
	if s.provider == nil {
		return Failed{Summary: i18n.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return Stay{Message: i18n.T("launcher-ai-busy")}
	}
	now := s.ai.now().UTC()
	if s.chat.ID == "" {
		s.chat.ID = s.ai.newChatID(now)
	}
	if s.chat.Created.IsZero() {
		s.chat.Created = now
	}
	s.chat.Provider, s.chat.Model = s.provider.name, s.provider.model
	s.chat.Messages = append(s.chat.Messages, AIChatMessage{Role: "user", Content: text})
	if s.chat.Title == "" {
		s.chat.Title = chatTitle(text)
	}
	s.chat.Updated = now
	chat := cloneChat(s.chat)
	s.mu.Unlock()
	s.save(chat)
	return Replace{Level: s.level()}
}

func (s *aiChatSession) generate(ctx context.Context, show func(string)) error {
	for {
		s.mu.Lock()
		if !s.pendingLocked() {
			text := renderChatTranscript(s.chat, s.provider)
			s.mu.Unlock()
			if show != nil {
				show(text)
			}
			return nil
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
		snap := cloneChat(s.chat)
		turnCtx, cancel := context.WithCancel(ctx)
		wait := make(chan struct{})
		s.running, s.wait, s.cancel, s.stopped = true, wait, cancel, false
		s.mu.Unlock()

		var streamed string
		var steps []AIChatMessage
		showTurn := func() {
			if show == nil {
				return
			}
			messages := append(slices.Clone(snap.Messages), steps...)
			headerChat := snap
			headerChat.Messages = messages
			show(renderChatTranscriptMessages(headerChat, messages, streamed, s.provider))
		}
		var result ChatResult
		budget := aiInputBudget(s.provider.contextLimit())
		fitted, _, fitErr := fitChatMessages(chatMessages(snap), budget)
		var err error
		if fitErr == nil {
			var sess ChatSession
			sess, err = s.backendSession(turnCtx)
			if err == nil {
				result, err = sess.Send(turnCtx, ChatTurn{Messages: fitted, Prompt: lastUserPrompt(snap)}, func(ev ChatEvent) {
					switch ev.Kind {
					case ChatEventText:
						streamed = ev.Text
						showTurn()
					case ChatEventSteps:
						steps = ev.Steps
						showTurn()
					}
				})
			}
		} else {
			err = fitErr
		}
		if fitErr != nil {
			cancel()
			s.mu.Lock()
			if s.running && s.wait == wait {
				s.running, s.wait, s.cancel = false, nil, nil
				close(wait)
			}
			if len(s.chat.Messages) == len(snap.Messages) && s.pendingLocked() {
				s.chat.Messages = append(s.chat.Messages, AIChatMessage{Role: "error", Content: aiChatErrorText(err)})
				s.chat.Updated = s.ai.now().UTC()
			}
			chat := cloneChat(s.chat)
			final := renderChatTranscript(s.chat, s.provider)
			s.mu.Unlock()
			s.save(chat)
			if show != nil {
				show(final)
			}
			return nil
		}
		cancel()

		s.mu.Lock()
		if s.running && s.wait == wait {
			s.running, s.wait, s.cancel = false, nil, nil
			close(wait)
		}
		stopped := s.stopped
		s.stopped = false
		if err != nil && ctx.Err() != nil {
			if stopped || streamed != "" {
				s.finishPartialLocked(streamed, true)
			}
			chat := cloneChat(s.chat)
			s.mu.Unlock()
			s.save(chat)
			return ctx.Err()
		}
		if err != nil && stopped {
			s.finishPartialLocked(streamed, true)
			chat := cloneChat(s.chat)
			final := renderChatTranscript(s.chat, s.provider)
			s.mu.Unlock()
			s.save(chat)
			if show != nil {
				show(final)
			}
			return nil
		}
		if err != nil {
			log.Printf("launcher: AI request: %v", err)
			if len(s.chat.Messages) == len(snap.Messages) && s.pendingLocked() {
				if len(steps) > 0 {
					s.chat.Messages = append(s.chat.Messages, cloneMessages(steps)...)
				}
				s.chat.Messages = append(s.chat.Messages, AIChatMessage{Role: "error", Content: aiChatErrorText(err)})
				s.chat.Updated = s.ai.now().UTC()
			}
			chat := cloneChat(s.chat)
			final := renderChatTranscript(s.chat, s.provider)
			s.mu.Unlock()
			s.save(chat)
			if show != nil {
				show(final)
			}
			return nil
		}
		if len(s.chat.Messages) == len(snap.Messages) && s.pendingLocked() {
			if result.SessionID != "" {
				s.chat.SessionID = result.SessionID
			}
			if len(result.Steps) > 0 {
				s.chat.Messages = append(s.chat.Messages, cloneMessages(result.Steps)...)
			}
			s.chat.Messages = append(s.chat.Messages, AIChatMessage{Role: "assistant", Content: result.Answer})
			s.chat.Updated = s.ai.now().UTC()
		}
		chat := cloneChat(s.chat)
		final := renderChatTranscript(s.chat, s.provider)
		s.mu.Unlock()
		s.save(chat)
		if show != nil {
			show(final)
		}
		return nil
	}
}

func aiChatErrorText(err error) string {
	switch {
	case errors.Is(err, errAINoProvider):
		return i18n.T("launcher-ai-no-provider")
	case errors.Is(err, errAIContextExhausted):
		exhausted, ok := errors.AsType[*aiContextExhaustedError](err)
		if !ok || exhausted.Empty {
			return i18n.T("launcher-ai-context-exhausted-empty")
		}
		return i18n.T("launcher-ai-context-exhausted", i18n.Int("tokens", int64(exhausted.Tokens)), i18n.Int("budget", int64(exhausted.Budget)))
	case errors.Is(err, context.DeadlineExceeded):
		return i18n.T("launcher-ai-request-failed") + " — " + i18n.T("launcher-ai-timeout")
	case errors.Is(err, errAIKeyMissing):
		return i18n.T("launcher-ai-request-failed") + " — " + i18n.T("launcher-ai-key-missing")
	case errors.Is(err, errAIBackendUnavailable):
		return i18n.T("launcher-ai-request-failed") + " — " + i18n.T("launcher-ai-backend-unavailable")
	case errors.Is(err, errAIBackendDisconnected):
		return i18n.T("launcher-ai-request-failed") + " — " + i18n.T("launcher-ai-backend-disconnected")
	case errors.Is(err, errAIBackendFailed):
		return i18n.T("launcher-ai-request-failed") + " — " + i18n.T("launcher-ai-backend-failed")
	default:
		return i18n.T("launcher-ai-request-failed")
	}
}

func (s *aiChatSession) stop() Outcome {
	s.mu.Lock()
	if s.running && s.cancel != nil {
		s.stopped = true
		cancel := s.cancel
		sess := s.session
		s.mu.Unlock()
		cancel()
		if sess != nil {
			_ = sess.Cancel()
		}
		return Return{}
	}
	if s.pendingLocked() {
		s.finishPartialLocked("", true)
		chat := cloneChat(s.chat)
		s.mu.Unlock()
		s.save(chat)
		return Return{}
	}
	s.mu.Unlock()
	return Stay{}
}

func (s *aiChatSession) previewStream(ctx context.Context, show func(launcher.PreviewContent)) error {
	err := s.generate(ctx, func(text string) { show(launcher.PreviewContent{Text: text}) })
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

func (s *aiChatSession) answer(ctx context.Context) (string, error) {
	if err := s.generate(ctx, nil); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return lastAssistant(s.chat), nil
}

func (s *aiChatSession) level() *Level {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lvl == nil {
		s.lvl = &Level{
			Title:       i18n.T("launcher-ai-chat-title"),
			Placeholder: i18n.T("launcher-ai-chat-placeholder"),
			SubmitTitle: i18n.T("launcher-action-send"),
			SubmitTyped: true,
			Multiline:   true,
			Leave:       s.closeTools,
			Submit: func(_ context.Context, text string) Outcome {
				return s.ask(text)
			},
			Providers: []Provider{&aiChatLevel{s: s}},
		}
	}
	return s.lvl
}

func (s *aiChatSession) closeTools() {
	s.mu.Lock()
	sess := s.session
	s.session = nil
	s.mu.Unlock()
	if sess != nil {
		_ = sess.Close()
	}
}

type aiChatLevel struct{ s *aiChatSession }

type aiAnswerRow struct{ s *aiChatSession }

func (*aiChatLevel) Spec() Spec { return Spec{Section: SectionNone} }

func (*aiChatLevel) Immediate() {}

// Unfiltered implements Unfiltered: the transcript row stays while a message is typed.
func (*aiChatLevel) Unfiltered() {}

func (p *aiChatLevel) Load(_ context.Context, publish func([]Entry)) {
	chat := p.s.snapshot()
	title := chat.Title
	if title == "" {
		title = i18n.T("launcher-ai-untitled")
	}
	id := "ai-answer:" + chat.ID
	if chat.ID == "" {
		id = "ai-answer"
	}
	publish([]Entry{{
		ID: id, Title: title, Subtitle: p.s.providerLabel(), Icon: iconAI,
		Preview: launcher.Preview{Stream: func(ctx context.Context, show func(launcher.PreviewContent)) error {
			return p.s.previewStream(ctx, show)
		}},
		Data: aiAnswerRow{s: p.s},
	}})
}

func (*aiChatLevel) Actions(e Entry) []Action {
	d, ok := e.Data.(aiAnswerRow)
	if !ok {
		return nil
	}
	s := d.s
	var actions []Action
	if s.active() {
		actions = append(actions, Action{Title: i18n.T("launcher-action-stop"), Icon: "ld-square-symbolic", Run: func(context.Context) Outcome {
			return s.stop()
		}})
	}
	answer := func(ctx context.Context) (string, error) { return s.answer(ctx) }
	failure := func(err error) Outcome {
		return Failed{Summary: i18n.T("launcher-ai-request-failed"), Err: err}
	}
	return append(actions,
		Action{Title: i18n.T("launcher-action-paste"), Icon: symbolic.Clipboard, Run: func(ctx context.Context) Outcome {
			text, err := answer(ctx)
			if err != nil {
				return failure(err)
			}
			return Type{Text: text}
		}},
		Action{Title: i18n.T("launcher-action-replace-selection"), Icon: "ld-corner-down-left-symbolic", Run: func(ctx context.Context) Outcome {
			text, err := answer(ctx)
			if err != nil {
				return failure(err)
			}
			return Type{Text: text}
		}},
		Action{Title: i18n.T("launcher-action-copy"), Icon: "ld-copy-symbolic", Run: func(ctx context.Context) Outcome {
			text, err := answer(ctx)
			if err != nil {
				return failure(err)
			}
			return Copy{Text: text}
		}},
	)
}

// openExternalSession opens a chat level attached to a live external session.
func (a *AI) openExternalSession(row aiExternalSessionRow) Outcome {
	p := a.providerEntry(row.provider)
	if p == nil {
		return Failed{Summary: i18n.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{
		ID: a.newChatID(now), Title: row.session.Name, Provider: p.name, Model: p.model,
		SessionID: row.session.ID, Created: now, Updated: now,
	}
	s := &aiChatSession{ai: a, provider: p, chat: chat}
	return Push{Level: s.level()}
}

// NewChat starts a chat level with a new stable chat ID.
func (a *AI) NewChat() Outcome {
	p := a.defaultProvider()
	if p == nil {
		return Failed{Summary: i18n.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{ID: a.newChatID(now), Provider: p.name, Model: p.model, Created: now, Updated: now}
	s := &aiChatSession{ai: a, provider: p, chat: chat}
	return Push{Level: s.level()}
}

func (a *AI) newChatID(now time.Time) string {
	return fmt.Sprintf("chat-%d-%d", now.UnixNano(), a.seq.Add(1))
}

func (a *AI) saveChat(chat AIChat) {
	if err := a.chats.Save(chat); err != nil {
		log.Printf("launcher: save AI chat: %v", err)
	}
}

// Ask answers query with AI as a fallback row.
func (a *AI) Ask(query string) Outcome {
	query = strings.TrimSpace(query)
	if query == "" {
		return Stay{}
	}
	p := a.defaultProvider()
	if p == nil {
		return Failed{Summary: i18n.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{
		ID: a.newChatID(now), Title: chatTitle(query), Provider: p.name, Model: p.model,
		Created: now, Updated: now, Messages: []AIChatMessage{{Role: "user", Content: query}},
	}
	a.saveChat(chat)
	s := &aiChatSession{ai: a, provider: p, chat: chat}
	return Push{Level: s.level()}
}

// Spec implements Provider.
func (a *AI) Spec() Spec { return Spec{Section: SectionAI, MinQuery: 2} }

// Suggests implements Suggester: New Chat is offered before anything is typed.
func (*AI) Suggests(e *Entry) bool { return e.ID == aiNewChatEntryID }

func aiNewChatEntry(a *AI) Entry {
	subtitle := a.defaultProviderName()
	if subtitle != "" {
		subtitle = i18n.T("launcher-ai-new-chat-subtitle", i18n.Str("provider", subtitle))
	}
	return Entry{
		ID: aiNewChatEntryID, Learn: aiNewChatEntryID, Title: i18n.T("launcher-ai-new-chat"),
		Subtitle: subtitle, Keywords: "chat new conversation ai start", Icon: iconAI, Data: aiNewChatRow{},
	}
}

type aiNewChatRow struct{}

// Load implements Loader: New Chat, live external sessions and stored chats
// matching the query.
func (a *AI) Load(ctx context.Context, publish func([]Entry)) {
	entries := []Entry{aiNewChatEntry(a)}
	chats, err := a.chats.List()
	if err != nil {
		logRead(ctx, "the AI chats", err)
	} else {
		entries = slices.Grow(entries, len(chats))
		for _, chat := range chats {
			title := chat.Title
			if title == "" {
				title = i18n.T("launcher-ai-untitled")
			}
			id := "ai-chat:" + chat.ID
			entries = append(entries, Entry{
				ID: id, Learn: id, Title: title, Subtitle: chatRowSubtitle(chat), Keywords: chatSearchKeywords(chat), Icon: iconAI,
				Preview: launcher.Preview{Text: renderChatTranscript(chat, a.provider(chat.Provider))}, Data: chat,
			})
		}
	}
	for _, p := range a.providers {
		lister, ok := p.backend.(ChatSessionLister)
		if !ok {
			continue
		}
		sessions, err := lister.ListSessions(ctx)
		if err != nil {
			logRead(ctx, "the external chat sessions", err)
			continue
		}
		for _, info := range sessions {
			subtitle := aiSessionSubtitle(info)
			id := "ai-session:" + p.name + ":" + info.ID
			keywords := strings.Join([]string{info.Name, info.Kind, info.Agent, info.Status, info.WorkingDir}, " ")
			entries = append(entries, Entry{
				ID: id, Learn: id, Title: info.Name, Subtitle: subtitle,
				Keywords: keywords, Icon: iconAI, Data: aiExternalSessionRow{provider: p.name, session: info},
			})
		}
	}
	publish(entries)
}

type aiExternalSessionRow struct {
	provider string
	session  ChatSessionInfo
}

func aiSessionSubtitle(info ChatSessionInfo) string {
	var parts []string
	if info.Agent != "" {
		parts = append(parts, info.Agent)
	}
	if info.Kind != "" && info.Kind != info.Agent {
		parts = append(parts, info.Kind)
	}
	if info.Status != "" {
		parts = append(parts, info.Status)
	}
	if info.WorkingDir != "" {
		parts = append(parts, info.WorkingDir)
	}
	if !info.LastActivity.IsZero() {
		parts = append(parts, info.LastActivity.Local().Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

// chatSearchKeywords is the searchable text of a chat: its title and
// every message and tool name, bounded.
func chatSearchKeywords(chat AIChat) string {
	var text strings.Builder
	text.WriteString(chat.Title)
	for _, m := range chat.Messages {
		if text.Len() >= aiChatKeywordsMax {
			break
		}
		text.WriteByte(' ')
		text.WriteString(m.Content)
		for _, c := range m.ToolCalls {
			text.WriteByte(' ')
			text.WriteString(c.Name)
		}
	}
	keywords := text.String()
	if len(keywords) > aiChatKeywordsMax {
		cut := aiChatKeywordsMax
		for cut > 0 && !utf8.RuneStart(keywords[cut]) {
			cut--
		}
		keywords = keywords[:cut]
	}
	return keywords
}

// Actions implements Actioner: open, copy, export, rename, pin and delete a stored chat, or start a new one.
func (a *AI) Actions(e Entry) []Action {
	if _, ok := e.Data.(aiNewChatRow); ok {
		return []Action{
			{Title: i18n.T("launcher-action-new-chat"), Icon: "ld-message-circle-symbolic", Run: func(context.Context) Outcome {
				return a.NewChat()
			}},
			{Title: i18n.T("launcher-action-clear-unpinned"), Icon: "ld-trash-2-symbolic", Run: func(context.Context) Outcome {
				return a.clearUnpinnedChats()
			}},
		}
	}
	if row, ok := e.Data.(aiExternalSessionRow); ok {
		return []Action{{Title: i18n.T("launcher-action-open"), Icon: "ld-message-circle-symbolic", Run: func(context.Context) Outcome {
			return a.openExternalSession(row)
		}}}
	}
	chat, ok := e.Data.(AIChat)
	if !ok {
		return nil
	}
	title := chat.Title
	if title == "" {
		title = i18n.T("launcher-ai-untitled")
	}
	missing := func() Outcome {
		return Failed{Summary: i18n.T("launcher-ai-chat-gone", i18n.Str("title", title)), Err: errAIChatGone}
	}
	actions := []Action{{Title: i18n.T("launcher-action-open"), Icon: "ld-message-circle-symbolic", Run: func(ctx context.Context) Outcome {
		current, found, err := a.chats.Get(chat.ID)
		if err != nil {
			return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
		}
		if !found {
			return missing()
		}
		p := a.provider(current.Provider)
		s := &aiChatSession{ai: a, provider: p, chat: current}
		return Push{Level: s.level()}
	}}}
	if answer := lastAssistant(chat); answer != "" {
		actions = append(actions, Action{Title: i18n.T("launcher-action-copy"), Icon: "ld-copy-symbolic", Run: func(context.Context) Outcome {
			return Copy{Text: answer}
		}})
	}
	if len(chat.Messages) > 0 {
		actions = append(actions,
			Action{Title: i18n.T("launcher-action-copy-transcript"), Icon: "ld-copy-symbolic", Run: func(context.Context) Outcome {
				current, found, err := a.chats.Get(chat.ID)
				if err != nil {
					return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
				}
				if !found {
					return missing()
				}
				return Copy{Text: renderTranscript(current)}
			}},
			Action{Title: i18n.T("launcher-action-export-markdown"), Icon: "ld-file-text-symbolic", Run: func(context.Context) Outcome {
				current, found, err := a.chats.Get(chat.ID)
				if err != nil {
					return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
				}
				if !found {
					return missing()
				}
				if exporter, ok := a.chats.(aiChatExporter); ok {
					path, err := exporter.ExportMarkdown(current)
					if err != nil {
						return Failed{Summary: i18n.T("launcher-ai-export-failed"), Err: err}
					}
					return Stay{Message: i18n.T("launcher-ai-exported-to", i18n.Str("path", path))}
				}
				return Copy{Text: renderChatMarkdown(current)}
			}},
		)
	}
	actions = append(actions, Action{Title: i18n.T("launcher-action-rename"), Icon: "ld-pencil-symbolic", Run: func(context.Context) Outcome {
		current, found, err := a.chats.Get(chat.ID)
		if err != nil {
			return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
		}
		if !found {
			return missing()
		}
		return Push{Level: a.renameChatLevel(current, title, missing)}
	}})
	if chat.Pinned {
		actions = append(actions, Action{Title: i18n.T("launcher-action-unpin"), Icon: "ld-x-symbolic", Run: func(context.Context) Outcome {
			return a.setPinned(chat.ID, false, title, missing)
		}})
	} else {
		actions = append(actions, Action{Title: i18n.T("launcher-action-pin"), Icon: "ld-bookmark-symbolic", Run: func(context.Context) Outcome {
			return a.setPinned(chat.ID, true, title, missing)
		}})
	}
	return append(actions, Action{Title: i18n.T("launcher-action-delete-chat"), Icon: "ld-trash-2-symbolic", Key: ActionKeyDelete, Run: func(context.Context) Outcome {
		if _, found, err := a.chats.Get(chat.ID); err != nil {
			return Failed{Summary: i18n.T("launcher-ai-chat-delete-failed", i18n.Str("title", title)), Err: err}
		} else if !found {
			return missing()
		}
		if err := a.chats.Delete(chat.ID); err != nil {
			return Failed{Summary: i18n.T("launcher-ai-chat-delete-failed", i18n.Str("title", title)), Err: err}
		}
		return Reload{}
	}})
}

type aiChatExporter interface {
	ExportMarkdown(chat AIChat) (string, error)
}

func (a *AI) setPinned(id string, pinned bool, title string, missing func() Outcome) Outcome {
	current, found, err := a.chats.Get(id)
	if err != nil {
		return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
	}
	if !found {
		return missing()
	}
	current.Pinned = pinned
	if err := a.chats.Save(current); err != nil {
		return Failed{Summary: i18n.T("launcher-ai-save-failed"), Err: err}
	}
	return Reload{}
}

func (a *AI) renameChatLevel(chat AIChat, title string, missing func() Outcome) *Level {
	return &Level{
		Title: i18n.T("launcher-ai-rename-title"), Placeholder: i18n.T("launcher-ai-rename-placeholder"), Query: chat.Title, SubmitTitle: i18n.T("launcher-action-rename"),
		Submit: func(_ context.Context, text string) Outcome {
			text = strings.TrimSpace(text)
			if text == "" {
				return Stay{Message: i18n.T("launcher-ai-rename-empty")}
			}
			current, found, err := a.chats.Get(chat.ID)
			if err != nil {
				return Failed{Summary: i18n.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
			}
			if !found {
				return missing()
			}
			current.Title = chatTitle(text)
			current.Updated = a.now().UTC()
			if err := a.chats.Save(current); err != nil {
				return Failed{Summary: i18n.T("launcher-ai-rename-failed"), Err: err}
			}
			return Return{}
		},
	}
}

func (a *AI) clearUnpinnedChats() Outcome {
	if bulk, ok := a.chats.(aiChatBulkStore); ok {
		if err := bulk.DeleteAll(true); err != nil {
			return Failed{Summary: i18n.T("launcher-ai-clear-failed"), Err: err}
		}
		return Reload{}
	}
	chats, err := a.chats.List()
	if err != nil {
		return Failed{Summary: i18n.T("launcher-ai-clear-failed"), Err: err}
	}
	for _, chat := range chats {
		if chat.Pinned {
			continue
		}
		if err := a.chats.Delete(chat.ID); err != nil && !errors.Is(err, errAIChatGone) {
			return Failed{Summary: i18n.T("launcher-ai-clear-failed"), Err: err}
		}
	}
	return Reload{}
}
