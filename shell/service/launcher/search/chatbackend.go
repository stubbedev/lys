package search

import (
	"context"
	"errors"
	"sync"
)

// ChatCapabilities is what a chat backend can do.
type ChatCapabilities struct {
	// StreamText reports whether the backend streams answer text while a
	// turn runs.
	StreamText bool
	// ToolEvents reports whether the backend reports the tool calls it
	// makes while a turn runs.
	ToolEvents bool
	// SessionResume reports whether Attach can resume a saved session.
	SessionResume bool
}

// ChatStart is what a chat backend is asked to open.
type ChatStart struct {
	ChatID     string
	Model      string
	Policy     *AIChatToolPolicy
	WorkingDir string
}

// ChatTurn is one prompt sent to a chat session.
type ChatTurn struct {
	Messages []AIMessage
	Prompt   string
}

// ChatEventKind is what a chat event carries.
type ChatEventKind uint8

const (
	// ChatEventText carries the turn's answer text so far.
	ChatEventText ChatEventKind = iota + 1
	// ChatEventSteps carries the transcript steps of the turn so far.
	ChatEventSteps
)

// ChatEvent is one update while a chat turn runs.
type ChatEvent struct {
	Kind  ChatEventKind
	Text  string
	Steps []AIChatMessage
}

// ChatResult is a finished chat turn.
type ChatResult struct {
	Answer    string
	Steps     []AIChatMessage
	SessionID string
}

// ChatSession is one open backend conversation.
type ChatSession interface {
	SessionID() string
	Send(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error)
	Cancel() error
	Close() error
}

// ChatBackend is a chat implementation behind the launcher's chat mode: an
// HTTP model provider or an external agent harness.
type ChatBackend interface {
	Capabilities() ChatCapabilities
	Start(ctx context.Context, req ChatStart) (ChatSession, error)
	Attach(ctx context.Context, sessionID string, req ChatStart) (ChatSession, error)
}

type providerChatBackend struct {
	ai    *AI
	entry *aiProviderEntry
}

// Capabilities implements ChatBackend: HTTP providers stream text and tool
// events but keep no resumable session.
func (*providerChatBackend) Capabilities() ChatCapabilities {
	return ChatCapabilities{StreamText: true, ToolEvents: true}
}

// Start implements ChatBackend.
func (b *providerChatBackend) Start(_ context.Context, req ChatStart) (ChatSession, error) {
	id := req.ChatID
	if id == "" {
		id = "provider-session"
	}
	return &providerChatSession{ai: b.ai, entry: b.entry, id: id}, nil
}

// Attach implements ChatBackend: providers do not resume sessions.
func (*providerChatBackend) Attach(context.Context, string, ChatStart) (ChatSession, error) {
	return nil, errAIBackendUnsupported
}

type providerChatSession struct {
	ai     *AI
	entry  *aiProviderEntry
	id     string
	mu     sync.Mutex
	runner *aiToolRunner
	closed bool
}

// SessionID implements ChatSession.
func (s *providerChatSession) SessionID() string { return s.id }

func (s *providerChatSession) toolRunner() (*aiToolRunner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("the provider session is closed")
	}
	if s.runner == nil {
		s.runner = newAIToolRunner(s.ai.tools, s.ai.toolTimeout, s.id)
	}
	return s.runner, nil
}

// Send implements ChatSession.
func (s *providerChatSession) Send(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
	runner, err := s.toolRunner()
	if err != nil {
		return ChatResult{}, err
	}
	result, err := s.ai.converse(WithAIChatID(ctx, s.id), s.entry, turn.Messages, runner, func(text string) {
		if emit != nil {
			emit(ChatEvent{Kind: ChatEventText, Text: text})
		}
	}, func(steps []AIChatMessage) {
		if emit != nil {
			emit(ChatEvent{Kind: ChatEventSteps, Steps: steps})
		}
	})
	if err != nil {
		return ChatResult{}, err
	}
	return ChatResult{Answer: result.Answer, Steps: result.Steps}, nil
}

// Cancel implements ChatSession: the turn context cancels the provider.
func (*providerChatSession) Cancel() error { return nil }

// Close implements ChatSession.
func (s *providerChatSession) Close() error {
	s.mu.Lock()
	s.closed = true
	runner := s.runner
	s.runner = nil
	s.mu.Unlock()
	if runner != nil {
		runner.close()
	}
	return nil
}
