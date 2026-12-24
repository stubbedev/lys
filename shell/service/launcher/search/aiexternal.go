package search

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type externalChatBackend struct {
	cfg     config.LauncherAIBackend
	timeout time.Duration
}

func newExternalChatBackend(cfg config.LauncherAIBackend, timeout time.Duration) (ChatBackend, error) {
	if err := cfg.Validate(cfg.Name); err != nil {
		return nil, err
	}
	if cfg.Kind == config.BackendHarness {
		return newHarnessChatBackend(cfg, timeout)
	}
	return &externalChatBackend{cfg: cfg, timeout: timeout}, nil
}

// Capabilities implements ChatBackend: the line protocol streams text, tool
// events and resumable session ids.
func (*externalChatBackend) Capabilities() ChatCapabilities {
	return ChatCapabilities{StreamText: true, ToolEvents: true, SessionResume: true}
}

// Start implements ChatBackend; nothing is spawned or dialled until a turn is
// sent.
func (b *externalChatBackend) Start(_ context.Context, req ChatStart) (ChatSession, error) {
	return &externalChatSession{backend: b, meta: req}, nil
}

// Attach implements ChatBackend; the session id travels in the turn request.
func (b *externalChatBackend) Attach(_ context.Context, sessionID string, req ChatStart) (ChatSession, error) {
	return &externalChatSession{backend: b, meta: req, id: sessionID}, nil
}

type externalChatSession struct {
	backend *externalChatBackend
	meta    ChatStart

	sendMu sync.Mutex
	mu     sync.Mutex
	id     string
	conn   *externalConn
	cancel context.CancelFunc
	seq    uint64
	closed bool
}

// SessionID implements ChatSession.
func (s *externalChatSession) SessionID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id
}

func (s *externalChatSession) setSessionID(id string) {
	if id == "" {
		return
	}
	s.mu.Lock()
	s.id = id
	s.mu.Unlock()
}

type externalRequest struct {
	Type    string `json:"type"`
	ID      uint64 `json:"id,omitempty"`
	Session string `json:"session,omitempty"`
	Prompt  string `json:"prompt,omitempty"`
}

type externalEvent struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Session   string          `json:"session"`
	SessionID string          `json:"session_id"`
	Message   string          `json:"message"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Public    mcp.Public      `json:"public"`
	Content   string          `json:"content"`
	Status    string          `json:"status"`
}

type externalLine struct {
	data []byte
	err  error
}

type externalConn struct {
	write  io.WriteCloser
	lines  chan externalLine
	done   chan struct{}
	close  func() error
	once   sync.Once
	mu     sync.Mutex
	closed bool
}

func (c *externalConn) writeJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errAIBackendDisconnected
	}
	if _, err := c.write.Write(data); err != nil {
		return fmt.Errorf("%w: %w", errAIBackendDisconnected, err)
	}
	return nil
}

func (c *externalConn) closeConn() {
	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()
		close(c.done)
		_ = c.close()
	})
}

func openExternalConn(cfg config.LauncherAIBackend) (*externalConn, error) {
	switch cfg.Kind {
	case config.BackendCommand:
		return openCommandConn(cfg)
	case config.BackendSocket, config.BackendPeer:
		return openSocketConn(cfg)
	default:
		return nil, fmt.Errorf("%w: unknown backend kind %q", errAIBackendUnavailable, cfg.Kind)
	}
}

func openCommandConn(cfg config.LauncherAIBackend) (*externalConn, error) {
	path, err := exec.LookPath(cfg.Command)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, cfg.Command, err)
	}
	cmd := exec.Command(path, cfg.Args...) //nolint:gosec // the user configured this chat backend command
	cmd.Dir = cfg.WorkingDir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errAIBackendFailed, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("%w: %w", errAIBackendFailed, err)
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, cfg.Command, err)
		}
		return nil, fmt.Errorf("%w: %s: %w", errAIBackendFailed, cfg.Command, err)
	}
	conn := &externalConn{
		write: stdin,
		lines: make(chan externalLine, 16),
		done:  make(chan struct{}),
	}
	conn.close = func() error {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		return nil
	}
	go readExternalLines(stdout, conn)
	return conn, nil
}

func openSocketConn(cfg config.LauncherAIBackend) (*externalConn, error) {
	path := strings.TrimSpace(cfg.Socket)
	if cfg.Kind == config.BackendPeer {
		var err error
		path, err = peerSocketPath(cfg.Peer)
		if err != nil {
			return nil, err
		}
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, path, err)
	}
	out := &externalConn{
		write: conn,
		lines: make(chan externalLine, 16),
		done:  make(chan struct{}),
	}
	out.close = conn.Close
	go readExternalLines(conn, out)
	return out, nil
}

func peerSocketPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("%w: peer file is empty", errAIBackendUnavailable)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, path, err)
	}
	if info.Mode()&os.ModeSocket != 0 {
		return path, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // configured peer file
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errAIBackendUnavailable, path, err)
	}
	socket := strings.TrimSpace(string(data))
	if socket == "" {
		return "", fmt.Errorf("%w: peer file %s is empty", errAIBackendUnavailable, path)
	}
	if !filepath.IsAbs(socket) {
		socket = filepath.Join(filepath.Dir(path), socket)
	}
	return socket, nil
}

func readExternalLines(r io.Reader, conn *externalConn) {
	defer close(conn.lines)
	reader := bufio.NewReaderSize(r, 64<<10)
	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			select {
			case conn.lines <- externalLine{data: trimmed}:
			case <-conn.done:
				return
			}
		}
		if err != nil {
			select {
			case conn.lines <- externalLine{err: err}:
			case <-conn.done:
			}
			return
		}
	}
}

func (s *externalChatSession) openConn() (*externalConn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, fmt.Errorf("%w: session is closed", errAIBackendUnavailable)
	}
	if s.conn != nil {
		return s.conn, nil
	}
	conn, err := openExternalConn(s.backend.cfg)
	if err != nil {
		return nil, err
	}
	s.conn = conn
	return conn, nil
}

func (s *externalChatSession) dropConn(conn *externalConn) {
	s.mu.Lock()
	if s.conn == conn {
		s.conn = nil
	}
	s.mu.Unlock()
	if conn != nil {
		conn.closeConn()
	}
}

// Send implements ChatSession.
func (s *externalChatSession) Send(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.backend.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.backend.timeout)
		defer cancel()
	}
	sendCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ChatResult{}, fmt.Errorf("%w: session is closed", errAIBackendUnavailable)
	}
	s.cancel = cancel
	seq := s.seq + 1
	s.seq = seq
	sessionID := s.id
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
	}()

	conn, err := s.openConn()
	if err != nil {
		return ChatResult{}, err
	}
	req := externalRequest{Type: "turn", ID: seq, Session: sessionID, Prompt: turn.Prompt}
	if err := conn.writeJSON(req); err != nil {
		s.dropConn(conn)
		return ChatResult{}, err
	}

	var answer strings.Builder
	var steps []AIChatMessage
	toolSteps := map[string]int{}
	toolCalls := map[string]AIChatToolCall{}
	publishSteps := func() {
		if emit != nil {
			emit(ChatEvent{Kind: ChatEventSteps, Steps: cloneMessages(steps)})
		}
	}
	finish := func() (ChatResult, error) {
		text := strings.TrimSpace(answer.String())
		return ChatResult{Answer: text, Steps: cloneMessages(steps), SessionID: s.SessionID()}, nil
	}
	for {
		select {
		case <-sendCtx.Done():
			s.dropConn(conn)
			if ctx.Err() != nil {
				return ChatResult{}, ctx.Err()
			}
			return ChatResult{}, context.Canceled
		case line, ok := <-conn.lines:
			if !ok || line.err != nil {
				s.dropConn(conn)
				if sendCtx.Err() != nil {
					if ctx.Err() != nil {
						return ChatResult{}, ctx.Err()
					}
					return ChatResult{}, context.Canceled
				}
				err := line.err
				if err == nil {
					err = io.EOF
				}
				return ChatResult{}, fmt.Errorf("%w: %w", errAIBackendDisconnected, err)
			}
			var ev externalEvent
			if err := json.Unmarshal(line.data, &ev); err != nil {
				return ChatResult{}, backendFailure("invalid event: %v", err)
			}
			if ev.Session != "" {
				s.setSessionID(ev.Session)
			}
			if ev.SessionID != "" {
				s.setSessionID(ev.SessionID)
			}
			switch ev.Type {
			case "text":
				answer.WriteString(ev.Text)
				if emit != nil {
					emit(ChatEvent{Kind: ChatEventText, Text: answer.String()})
				}
			case "tool_call":
				args := ev.Arguments
				if len(bytes.TrimSpace(args)) == 0 {
					args = json.RawMessage("{}")
				}
				call := AIChatToolCall{ID: ev.ID, Name: ev.Name, Arguments: slices.Clone(args), Public: ev.Public}
				toolCalls[ev.ID] = call
				steps = append(steps, AIChatMessage{Role: "assistant", ToolCalls: []AIChatToolCall{call}})
				idx := len(steps)
				toolSteps[ev.ID] = idx
				status := aiToolStatusRun
				content := ""
				decision, err := s.judge(sendCtx, call)
				allow := err == nil
				if !allow {
					status = aiToolStatusFail
					content = toolErrorDisplay(err)
				}
				steps = append(steps, AIChatMessage{Role: "tool", ToolCallID: ev.ID, Name: ev.Name, Status: status, Content: content})
				publishSteps()
				if err := conn.writeJSON(map[string]any{"type": "tool_decision", "id": ev.ID, "allow": allow, "decision": string(decision), "reason": content}); err != nil {
					s.dropConn(conn)
					return ChatResult{}, err
				}
			case "tool_result":
				call := toolCalls[ev.ID]
				name := cmp.Or(ev.Name, call.Name)
				idx, ok := toolSteps[ev.ID]
				if !ok {
					steps = append(steps, AIChatMessage{Role: "tool", ToolCallID: ev.ID, Name: name, Status: aiToolStatusRun})
					idx = len(steps) - 1
					toolSteps[ev.ID] = idx
				}
				status := aiToolStatusOK
				if ev.Status == aiToolStatusFail || ev.Status == "error" {
					status = aiToolStatusFail
				}
				content := toolOutputForDisplay(call, ev.Content)
				if status == aiToolStatusFail && strings.TrimSpace(content) == "" {
					content = shelllocale.T("launcher-ai-tool-failed")
				}
				steps[idx].Status = status
				steps[idx].Content = content
				if steps[idx].Name == "" {
					steps[idx].Name = name
				}
				publishSteps()
			case "done":
				return finish()
			case "error":
				return ChatResult{}, backendFailure("%s", ev.Message)
			default:
				return ChatResult{}, backendFailure("unknown event %q", ev.Type)
			}
		}
	}
}

// judge refuses the call when there is nobody to judge it.
func (s *externalChatSession) judge(ctx context.Context, call AIChatToolCall) (dialogqueueipc.Decision, error) {
	if s.meta.Judge == nil {
		return dialogqueueipc.Deny, &mcp.ToolFailure{Outcome: mcp.OutcomeDenied, Err: mcp.ErrUnconfirmed}
	}
	return s.meta.Judge.Judge(WithAIChatID(ctx, s.meta.ChatID), call)
}

// Cancel implements ChatSession: the running turn stops and its connection
// is dropped so the next turn starts or resumes cleanly.
func (s *externalChatSession) Cancel() error {
	s.mu.Lock()
	cancel := s.cancel
	conn := s.conn
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		s.dropConn(conn)
	}
	return nil
}

// Close implements ChatSession.
func (s *externalChatSession) Close() error {
	s.mu.Lock()
	s.closed = true
	cancel := s.cancel
	conn := s.conn
	s.cancel = nil
	s.conn = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		conn.closeConn()
	}
	return nil
}
