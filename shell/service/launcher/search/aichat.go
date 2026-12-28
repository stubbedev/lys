package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
)

var iconAI launcher.Icon = launcher.IconName(symbolic.MessageCircle)

const (
	aiChatKeywordsMax = 64 << 10
	aiChatTitleMax    = 80
	aiMaxToolRounds   = 12
	aiNewChatEntryID  = "ai-new-chat"
)

var (
	errAIChatGone            = errors.New("the AI chat is no longer stored")
	errAINoProvider          = errors.New("no AI provider is configured")
	errAIKeyMissing          = errors.New("the AI provider's API key is unavailable")
	errAIBackendUnavailable  = errors.New("the chat backend is unavailable")
	errAIBackendDisconnected = errors.New("the chat backend disconnected")
	errAIBackendFailed       = errors.New("the chat backend failed")
	errAINoPictures          = errors.New("the model takes no pictures")
	errAIPictureUnreadable   = errors.New("a picture of the chat cannot be read")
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
	Public mcp.Public `json:"public"`
}

// AIChatMessage is one message in a stored AI chat.
type AIChatMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content"`
	ToolCalls  []AIChatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Name       string           `json:"name,omitempty"`
	Status     string           `json:"status,omitempty"`
	// Added is the tools that the call added to the chat.
	Added   []string `json:"added,omitempty"`
	Stopped bool     `json:"stopped,omitempty"`
	// Pictures are the paths of the pictures sent with the message.
	Pictures []string `json:"pictures,omitempty"`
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
	Secrets     client.Keyring
	Chats       AIChatStore
	Tools       AITools
	Selection   PrimarySelection
	Clipboard   ClipboardText
	ToolTimeout time.Duration
	// Open hands a link or a picture's path to the user's default app, nil
	// for none.
	Open func(target string) error
	// Pictures reads what is attached to a message, nil for a chat that
	// takes no pictures.
	Pictures PictureReader
	// Files finds the pictures to attach.
	Files           *Files
	Judge           AIToolJudge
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
	// learnedContext is what the provider said contextTokens is, once
	// answeredContext.
	learnedContext  atomic.Int64
	answeredContext atomic.Bool
	// blind is a model known to read no pictures.
	blind bool
	// maxTools is how many tools a request may offer, 0 for no known limit.
	maxTools int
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
	judge       AIToolJudge
	pictures    PictureReader
	files       *Files
	open        func(target string) error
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
		kind := pc.Protocol()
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
		if kind.NeedsKey() {
			key = aiKeyLookup(d.Secrets, name)
		}
		pt := timeout
		if pc.TimeoutSeconds > 0 {
			pt = time.Duration(pc.TimeoutSeconds) * time.Second
		}
		known, _ := pc.ModelByID(model)
		effective := pc
		effective.Name, effective.Kind, effective.Model = name, kind, model
		p, err := factory(effective, key, pt)
		if err != nil {
			log.Printf("launcher: AI provider %q: %v", name, err)
			continue
		}
		entries = append(entries, &aiProviderEntry{name: name, model: model, p: p, contextTokens: int(known.ContextLimit), blind: known.Lacks(config.CapabilityVision), maxTools: kind.MaxTools()})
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
	ai := &AI{providers: entries, defaultName: defaultName, chats: chats, tools: d.Tools, selection: d.Selection, clipboard: d.Clipboard, toolTimeout: d.ToolTimeout, judge: d.Judge, pictures: d.Pictures, files: d.Files, open: d.Open, now: now}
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
	messages := chat.Messages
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
			role = shelllocale.T("launcher-ai-role-you")
		case "assistant":
			role = shelllocale.T("launcher-ai-role-ai")
		case "tool":
			if m.Name != "" {
				role = shelllocale.T("launcher-ai-role-tool-named", i18n.Str("name", m.Name))
			} else {
				role = shelllocale.T("launcher-ai-role-tool")
			}
			status := m.Status
			if status == "" {
				status = aiToolStatusOK
			}
			role += " [" + toolStatusLabel(status) + "]"
		case "error":
			role = shelllocale.T("launcher-ai-role-error")
		}
		fmt.Fprintf(&b, "%s: %s", role, withPictureNotes(m.Content, len(m.Pictures), shelllocale.T("launcher-ai-picture")))
		for _, c := range m.ToolCalls {
			status := statuses[c.ID]
			if status == "" {
				status = aiToolStatusRun
			}
			fmt.Fprintf(&b, "\n  → %s %s [%s]", c.Name, toolArgsForDisplay(c), toolStatusLabel(status))
		}
		if m.Stopped {
			fmt.Fprintf(&b, "\n%s", shelllocale.T("launcher-ai-stopped"))
		}
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func chatMessages(chat AIChat) []AIMessage {
	out := make([]AIMessage, 0, len(chat.Messages))
	var offered []string
	for _, m := range chat.Messages {
		switch m.Role {
		case "user", "assistant", "tool":
		default:
			continue
		}
		if m.Role == "assistant" && m.Content == "" && len(m.ToolCalls) == 0 {
			continue
		}
		msg := AIMessage{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID, Name: m.Name, Pictures: m.Pictures, Added: newIn(m.Added, offered)}
		offered = append(offered, msg.Added...)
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

// startsWith reports whether tools begins with all of before. A provider
// refuses the reasoning in a reply once the tools it was made with changed.
func startsWith(tools, before []AITool) bool {
	return len(before) <= len(tools) && reflect.DeepEqual(tools[:len(before)], before)
}

// newIn is names, each once, but those in others.
func newIn(names, others []string) []string {
	var out []string
	for _, name := range names {
		if !slices.Contains(others, name) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func (a *AI) converse(ctx context.Context, p *aiProviderEntry, turn ChatTurn, emit func(string), onSteps func([]AIChatMessage)) (aiConverseResult, error) {
	if p == nil || p.p == nil {
		return aiConverseResult{}, errAINoProvider
	}
	msgs := slices.Clone(turn.Messages)
	tools := aiToolbox{added: slices.Clone(turn.Tools), limit: p.maxTools}
	var steps []AIChatMessage
	var offered []AITool
	publish := func() {
		if onSteps != nil {
			onSteps(cloneMessages(steps))
		}
	}
	for round := 0; round <= aiMaxToolRounds; round++ {
		tools.groups = a.toolGroups(ctx)
		var delta strings.Builder
		roundEmit := func(text string) {
			delta.WriteString(text)
			if emit != nil {
				emit(delta.String())
			}
		}
		before := offered
		if offered = tools.offered(); !startsWith(offered, before) {
			for i := range msgs {
				msgs[i].Sent = nil
			}
		}
		resp, err := p.p.stream(ctx, msgs, offered, roundEmit)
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
			chatCalls[i] = AIChatToolCall{ID: calls[i].ID, Name: calls[i].Name, Arguments: slices.Clone(calls[i].Arguments), Public: tools.publicOf(calls[i].Name)}
		}
		assistantText := strings.TrimSpace(content)
		steps = append(steps, AIChatMessage{Role: "assistant", Content: assistantText, ToolCalls: chatCalls})
		publish()
		msgs = append(msgs, AIMessage{Role: "assistant", Content: assistantText, ToolCalls: calls, Sent: resp.Sent})
		for _, c := range chatCalls {
			idx := len(steps)
			steps = append(steps, AIChatMessage{Role: "tool", ToolCallID: c.ID, Name: c.Name, Status: aiToolStatusRun})
			publish()
			status := aiToolStatusFail
			var output, modelResult, text string
			var firstOffered []string
			var err error
			if finds(c.Name) {
				text, steps[idx].Added, err = tools.answer(c.Name, c.Arguments)
				firstOffered = newIn(steps[idx].Added, tools.fitting(tools.added))
				tools.added = append(tools.added, steps[idx].Added...)
			} else {
				text, err = a.callTool(ctx, c.Name, c.Arguments)
			}
			if err != nil {
				if ctx.Err() != nil {
					return aiConverseResult{}, ctx.Err()
				}
				output = toolErrorDisplay(err)
				modelResult = shelllocale.T("launcher-ai-tool-failed") + ": " + output
			} else {
				status = aiToolStatusOK
				output = toolOutputForDisplay(c, text)
				modelResult = boundedText(text, aiToolOutputMax)
			}
			steps[idx].Status = status
			steps[idx].Content = output
			publish()
			msgs = append(msgs, AIMessage{Role: "tool", Content: modelResult, ToolCallID: c.ID, Name: c.Name, Added: firstOffered})
		}
	}
	return aiConverseResult{}, errors.New("too many AI tool calls")
}

func aiRequestFailed(why string, args ...i18n.Arg) string {
	return aiFailedBecause(shelllocale.T(why, args...))
}

func aiFailedBecause(why string) string {
	return shelllocale.T("launcher-ai-request-failed") + " — " + why
}

func aiErrorText(err error) string {
	if refused, ok := errors.AsType[*aiProviderError](err); ok {
		return refused.shown()
	}
	if unset, ok := errors.AsType[*config.UnsetHeaderError](err); ok {
		return aiRequestFailed("launcher-ai-header-unset", i18n.Str("header", unset.Header), i18n.Str("variable", string(unset.Variable)))
	}
	switch {
	case errors.Is(err, errAINoProvider):
		return shelllocale.T("launcher-ai-no-provider")
	case errors.Is(err, errAIContextExhausted):
		exhausted, ok := errors.AsType[*aiContextExhaustedError](err)
		if !ok || exhausted.Empty {
			return shelllocale.T("launcher-ai-context-exhausted-empty")
		}
		return shelllocale.T("launcher-ai-context-exhausted", i18n.Int("tokens", int64(exhausted.Tokens)), i18n.Int("budget", int64(exhausted.Budget)))
	case errors.Is(err, context.DeadlineExceeded):
		return aiRequestFailed("launcher-ai-timeout")
	case errors.Is(err, errAIAnswerTooLong):
		return shelllocale.T("launcher-ai-answer-too-long")
	case errors.Is(err, errAIDeclined):
		return shelllocale.T("launcher-ai-declined")
	case errors.Is(err, errAINoPictures):
		return shelllocale.T("launcher-ai-model-no-pictures")
	case errors.Is(err, errAIPictureUnreadable):
		return aiRequestFailed("launcher-ai-picture-unreadable")
	case errors.Is(err, errAIKeyMissing):
		return aiRequestFailed("launcher-ai-key-missing")
	case errors.Is(err, errAIBackendUnavailable):
		return aiRequestFailed("launcher-ai-backend-unavailable")
	case errors.Is(err, errAIBackendDisconnected):
		return aiRequestFailed("launcher-ai-backend-disconnected")
	case errors.Is(err, errAIBackendFailed):
		return aiRequestFailed("launcher-ai-backend-failed")
	default:
		return shelllocale.T("launcher-ai-request-failed")
	}
}

// openExternalSession opens a chat level attached to a live external session.
func (a *AI) openExternalSession(row aiExternalSessionRow) Outcome {
	p := a.providerEntry(row.provider)
	if p == nil {
		return Failed{Summary: shelllocale.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{
		ID: a.newChatID(now), Title: row.session.Name, Provider: p.name, Model: p.model,
		SessionID: row.session.ID, Created: now, Updated: now,
	}
	return Push{Level: newAIChatSession(a, p, chat).lvl}
}

// NewChat starts a chat level with a new stable chat ID.
func (a *AI) NewChat() Outcome {
	p := a.defaultProvider()
	if p == nil {
		return Failed{Summary: shelllocale.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{ID: a.newChatID(now), Provider: p.name, Model: p.model, Created: now, Updated: now}
	return Push{Level: newAIChatSession(a, p, chat).lvl}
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
		return Failed{Summary: shelllocale.T("launcher-ai-no-provider"), Err: errAINoProvider}
	}
	now := a.now().UTC()
	chat := AIChat{
		ID: a.newChatID(now), Title: chatTitle(query), Provider: p.name, Model: p.model,
		Created: now, Updated: now, Messages: []AIChatMessage{{Role: "user", Content: query}},
	}
	a.saveChat(chat)
	return Push{Level: newAIChatSession(a, p, chat).lvl}
}

// Spec implements Provider.
func (a *AI) Spec() Spec { return Spec{Section: SectionAI, MinQuery: 2} }

// Suggests implements Suggester: New Chat is offered before anything is typed.
func (*AI) Suggests(e *Entry) bool { return e.ID == aiNewChatEntryID }

func aiNewChatEntry(a *AI) Entry {
	subtitle := a.defaultProviderName()
	if subtitle != "" {
		subtitle = shelllocale.T("launcher-ai-new-chat-subtitle", i18n.Str("provider", subtitle))
	}
	return Entry{
		ID: aiNewChatEntryID, Learn: aiNewChatEntryID, Title: shelllocale.T("launcher-ai-new-chat"),
		Subtitle: subtitle, Keywords: "chat new conversation ai start", Icon: iconAI, Data: aiNewChatRow{},
	}
}

type aiNewChatRow struct{}

// stored is a chat nothing answers now as it shows.
func (a *AI) stored(chat AIChat) conversation.Conversation {
	c := conversationOf(chat, a.provider(chat.Provider))
	settleCalls(c.Items)
	return c
}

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
			id := "ai-chat:" + chat.ID
			entries = append(entries, Entry{
				ID: id, Learn: id, Title: chatShownTitle(chat), Subtitle: chatRowSubtitle(chat), Keywords: chatSearchKeywords(chat), Icon: iconAI,
				Preview: launcher.Preview{Chat: func() conversation.Conversation { return a.stored(chat) }}, Data: chat,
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
		parts = append(parts, shelllocale.Desktop().DateTime(info.LastActivity.Local()))
	}
	return i18n.Detail(parts...)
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
			{Title: shelllocale.T("launcher-action-new-chat"), Icon: symbolic.MessageCircle, Run: func(context.Context) Outcome {
				return a.NewChat()
			}},
			{Title: shelllocale.T("launcher-action-clear-unpinned"), Icon: symbolic.Trash2, Run: func(context.Context) Outcome {
				return a.clearUnpinnedChats()
			}},
		}
	}
	if row, ok := e.Data.(aiExternalSessionRow); ok {
		return []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.MessageCircle, Run: func(context.Context) Outcome {
			return a.openExternalSession(row)
		}}}
	}
	chat, ok := e.Data.(AIChat)
	if !ok {
		return nil
	}
	title := chatShownTitle(chat)
	missing := func() Outcome {
		return Failed{Summary: shelllocale.T("launcher-ai-chat-gone", i18n.Str("title", title)), Err: errAIChatGone}
	}
	actions := []Action{{Title: shelllocale.T("launcher-action-open"), Icon: symbolic.MessageCircle, Run: func(ctx context.Context) Outcome {
		current, found, err := a.chats.Get(chat.ID)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
		}
		if !found {
			return missing()
		}
		p := a.provider(current.Provider)
		return Push{Level: newAIChatSession(a, p, current).lvl}
	}}}
	if answer := lastAssistant(chat); answer != "" {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-copy"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
			return Copy{Text: answer}
		}})
	}
	if len(chat.Messages) > 0 {
		actions = append(actions,
			Action{Title: shelllocale.T("launcher-action-copy-transcript"), Icon: symbolic.Copy, Run: func(context.Context) Outcome {
				current, found, err := a.chats.Get(chat.ID)
				if err != nil {
					return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
				}
				if !found {
					return missing()
				}
				return Copy{Text: renderTranscript(current)}
			}},
			Action{Title: shelllocale.T("launcher-action-export-markdown"), Icon: symbolic.FileText, Run: func(context.Context) Outcome {
				current, found, err := a.chats.Get(chat.ID)
				if err != nil {
					return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
				}
				if !found {
					return missing()
				}
				if exporter, ok := a.chats.(aiChatExporter); ok {
					path, err := exporter.ExportMarkdown(current)
					if err != nil {
						return Failed{Summary: shelllocale.T("launcher-ai-export-failed"), Err: err}
					}
					return Stay{Message: shelllocale.T("launcher-ai-exported-to", i18n.Str("path", path))}
				}
				return Copy{Text: renderChatMarkdown(current)}
			}},
		)
	}
	actions = append(actions, Action{Title: shelllocale.T("launcher-action-rename"), Icon: symbolic.Pencil, Run: func(context.Context) Outcome {
		current, found, err := a.chats.Get(chat.ID)
		if err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
		}
		if !found {
			return missing()
		}
		return Push{Level: a.renameChatLevel(current, title, missing)}
	}})
	if chat.Pinned {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-unpin"), Icon: symbolic.X, Run: func(context.Context) Outcome {
			return a.setPinned(chat.ID, false, title, missing)
		}})
	} else {
		actions = append(actions, Action{Title: shelllocale.T("launcher-action-pin"), Icon: symbolic.Bookmark, Run: func(context.Context) Outcome {
			return a.setPinned(chat.ID, true, title, missing)
		}})
	}
	return append(actions, Action{Title: shelllocale.T("launcher-action-delete-chat"), Icon: symbolic.Trash2, Key: ActionKeyDelete, Run: func(context.Context) Outcome {
		if _, found, err := a.chats.Get(chat.ID); err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-chat-delete-failed", i18n.Str("title", title)), Err: err}
		} else if !found {
			return missing()
		}
		if err := a.chats.Delete(chat.ID); err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-chat-delete-failed", i18n.Str("title", title)), Err: err}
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
		return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
	}
	if !found {
		return missing()
	}
	current.Pinned = pinned
	if err := a.chats.Save(current); err != nil {
		return Failed{Summary: shelllocale.T("launcher-ai-save-failed"), Err: err}
	}
	return Reload{}
}

func (a *AI) renameChatLevel(chat AIChat, title string, missing func() Outcome) *Level {
	return &Level{
		Title: shelllocale.T("launcher-ai-rename-title"), Placeholder: shelllocale.T("launcher-ai-rename-placeholder"), Query: chat.Title, SubmitTitle: shelllocale.T("launcher-action-rename"),
		Submit: func(_ context.Context, text string) Outcome {
			text = strings.TrimSpace(text)
			if text == "" {
				return Stay{Message: shelllocale.T("launcher-ai-rename-empty")}
			}
			current, found, err := a.chats.Get(chat.ID)
			if err != nil {
				return Failed{Summary: shelllocale.T("launcher-ai-chat-open-failed", i18n.Str("title", title)), Err: err}
			}
			if !found {
				return missing()
			}
			current.Title = chatTitle(text)
			current.Updated = a.now().UTC()
			if err := a.chats.Save(current); err != nil {
				return Failed{Summary: shelllocale.T("launcher-ai-rename-failed"), Err: err}
			}
			return Return{}
		},
	}
}

func (a *AI) clearUnpinnedChats() Outcome {
	if bulk, ok := a.chats.(aiChatBulkStore); ok {
		if err := bulk.DeleteAll(true); err != nil {
			return Failed{Summary: shelllocale.T("launcher-ai-clear-failed"), Err: err}
		}
		return Reload{}
	}
	chats, err := a.chats.List()
	if err != nil {
		return Failed{Summary: shelllocale.T("launcher-ai-clear-failed"), Err: err}
	}
	for _, chat := range chats {
		if chat.Pinned {
			continue
		}
		if err := a.chats.Delete(chat.ID); err != nil && !errors.Is(err, errAIChatGone) {
			return Failed{Summary: shelllocale.T("launcher-ai-clear-failed"), Err: err}
		}
	}
	return Reload{}
}
