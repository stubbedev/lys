package search

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
	"github.com/stubbedev/lys/shell/service/launcher"
)

type fakeChatBackend struct {
	caps    ChatCapabilities
	session func(resume bool) ChatSession

	mu       sync.Mutex
	starts   []ChatStart
	attaches []ChatStart
	resumed  []string
}

func (b *fakeChatBackend) Capabilities() ChatCapabilities { return b.caps }

func (b *fakeChatBackend) Start(_ context.Context, req ChatStart) (ChatSession, error) {
	b.mu.Lock()
	b.starts = append(b.starts, req)
	b.mu.Unlock()
	return b.session(false), nil
}

func (b *fakeChatBackend) Attach(_ context.Context, id string, req ChatStart) (ChatSession, error) {
	b.mu.Lock()
	b.attaches = append(b.attaches, req)
	b.resumed = append(b.resumed, id)
	b.mu.Unlock()
	return b.session(true), nil
}

func (b *fakeChatBackend) started() []ChatStart {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.starts)
}

func (b *fakeChatBackend) resumedIDs() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.resumed)
}

type fakeChatSession struct {
	id   string
	send func(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error)

	mu      sync.Mutex
	turns   []ChatTurn
	cancels int
	closes  int
}

func (s *fakeChatSession) SessionID() string { return s.id }

func (s *fakeChatSession) Send(ctx context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
	s.mu.Lock()
	s.turns = append(s.turns, turn)
	s.mu.Unlock()
	return s.send(ctx, turn, emit)
}

func (s *fakeChatSession) Cancel() error {
	s.mu.Lock()
	s.cancels++
	s.mu.Unlock()
	return nil
}

func (s *fakeChatSession) Close() error {
	s.mu.Lock()
	s.closes++
	s.mu.Unlock()
	return nil
}

func (s *fakeChatSession) cancelCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancels
}

func (s *fakeChatSession) closeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closes
}

func backendConfig(kind config.LauncherBackendKind, name string) config.LauncherAIConfig {
	return config.LauncherAIConfig{
		Backend:  name,
		Backends: []config.LauncherAIBackend{{Name: name, Kind: kind, Command: name, Socket: name, Peer: name}},
	}
}

func TestAIChatThroughAnExternalBackendKeepsItsSessionAndResumes(t *testing.T) {
	store := NewAIChatStore(filepath.Join(t.TempDir(), "chats.json"), aiNow)
	first := &fakeChatSession{id: "live-1", send: func(_ context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
		if turn.Prompt != "hi" {
			t.Errorf("prompt = %q, want hi", turn.Prompt)
		}
		emit(ChatEvent{Kind: ChatEventText, Text: "hello"})
		return ChatResult{Answer: "hello", SessionID: "sess-1"}, nil
	}}
	second := &fakeChatSession{id: "live-2", send: func(_ context.Context, turn ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
		if turn.Prompt != "continue" {
			t.Errorf("follow-up prompt = %q, want continue", turn.Prompt)
		}
		emit(ChatEvent{Kind: ChatEventText, Text: "again"})
		return ChatResult{Answer: "again", SessionID: "sess-1"}, nil
	}}
	backend := &fakeChatBackend{
		caps: ChatCapabilities{StreamText: true, ToolEvents: true, SessionResume: true},
		session: func(resume bool) ChatSession {
			if resume {
				return second
			}
			return first
		},
	}
	factory := func(config.LauncherAIBackend, time.Duration) (ChatBackend, error) { return backend, nil }
	cfg := backendConfig(config.BackendPeer, "agent")
	ai := NewAI(cfg, AIDeps{Chats: store, BackendFactory: factory, Now: aiNow})
	if ai == nil {
		t.Fatal("NewAI returned nil with only a chat backend configured")
	}
	push, ok := ai.Ask("hi").(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Ask = %#v, want a chat level", push)
	}
	session := push.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	if len(updates) == 0 || !strings.Contains(updates[len(updates)-1], "AI: hello") {
		t.Errorf("streamed preview updates %q", updates)
	}
	if starts := backend.started(); len(starts) != 1 || starts[0].ChatID != session.snapshot().ID {
		t.Errorf("starts = %+v, want one start for the chat", starts)
	}
	chat := session.snapshot()
	if chat.Provider != "agent" || chat.SessionID != "sess-1" || len(chat.Messages) != 2 || chat.Messages[1].Content != "hello" {
		t.Fatalf("chat after the turn = %+v", chat)
	}
	saved, found, err := store.Get(chat.ID)
	if err != nil || !found || saved.SessionID != "sess-1" {
		t.Fatalf("saved chat = %+v (found %v, err %v)", saved, found, err)
	}

	reopened := NewAI(cfg, AIDeps{Chats: store, BackendFactory: factory, Now: aiNow})
	var row Entry
	for _, e := range loaded(t, reopened) {
		if e.Title == "hi" {
			row = e
		}
	}
	if row.ID == "" {
		t.Fatal("the saved chat is not listed")
	}
	opened, ok := actionTitled(t, reopened.Actions(row), i18n.T("launcher-action-open")).Run(context.Background()).(Push)
	if !ok || opened.Level == nil {
		t.Fatalf("Open = %#v, want a chat level", opened)
	}
	next, ok := opened.Level.Submit(context.Background(), "continue").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("Submit = %#v, want a replaced chat level", next)
	}
	previewUpdates(t, loaded(t, &aiChatLevel{s: next.Level.Providers[0].(*aiChatLevel).s})[0])
	if got := backend.resumedIDs(); !slices.Equal(got, []string{"sess-1"}) {
		t.Errorf("resumed session ids = %v, want sess-1", got)
	}
	saved, _, _ = store.Get(chat.ID)
	if len(saved.Messages) != 4 || saved.Messages[2].Content != "continue" || saved.Messages[3].Content != "again" {
		t.Fatalf("saved chat after the follow-up = %+v", saved.Messages)
	}
	if second.cancelCount() != 0 || first.cancelCount() != 0 {
		t.Errorf("turns were cancelled")
	}
}

func TestAIChatStopCancelsAnExternalBackendSession(t *testing.T) {
	store := NewAIChatStore("", aiNow)
	started := make(chan struct{})
	session := &fakeChatSession{id: "live", send: func(ctx context.Context, _ ChatTurn, emit func(ChatEvent)) (ChatResult, error) {
		emit(ChatEvent{Kind: ChatEventText, Text: "partial "})
		close(started)
		<-ctx.Done()
		return ChatResult{}, ctx.Err()
	}}
	backend := &fakeChatBackend{
		caps:    ChatCapabilities{StreamText: true},
		session: func(bool) ChatSession { return session },
	}
	ai := NewAI(backendConfig(config.BackendSocket, "agent"), AIDeps{
		Chats: store,
		BackendFactory: func(config.LauncherAIBackend, time.Duration) (ChatBackend, error) {
			return backend, nil
		},
		Now: aiNow,
	})
	push, ok := ai.Ask("start").(Push)
	if !ok || push.Level == nil {
		t.Fatalf("Ask = %#v", push)
	}
	cs := push.Level.Providers[0].(*aiChatLevel).s
	row := loaded(t, &aiChatLevel{s: cs})[0]
	done := make(chan error, 1)
	go func() {
		done <- row.Preview.Stream(context.Background(), func(launcher.PreviewContent) {})
	}()
	<-started
	if _, ok := actionTitled(t, (&aiChatLevel{s: cs}).Actions(row), i18n.T("launcher-action-stop")).Run(context.Background()).(Return); !ok {
		t.Fatal("Stop did not leave the actions panel")
	}
	if err := <-done; err != nil {
		t.Fatalf("stream after Stop: %v", err)
	}
	if session.cancelCount() != 1 {
		t.Errorf("session cancels = %d, want 1", session.cancelCount())
	}
	chat, _, _ := store.Get(cs.snapshot().ID)
	if len(chat.Messages) != 2 || chat.Messages[1].Content != "partial " || !chat.Messages[1].Stopped {
		t.Fatalf("chat after Stop = %+v, want the partial answer kept", chat.Messages)
	}
	if session.closeCount() != 0 {
		t.Errorf("the session was closed mid-chat: %d closes", session.closeCount())
	}
}

func TestAIChatToolPolicyAppliesDenialsAndConfirmation(t *testing.T) {
	var none *AIChatToolPolicy
	if _, err := none.Decide(context.Background(), AIChatToolCall{Name: "files.delete", Arguments: nil}); err != nil {
		t.Errorf("nil policy refused a tool: %v", err)
	}
	settings := mcp.DefaultSettings()
	settings.Deny.Tools = []string{"files.delete"}
	confirm := &fakePolicyConfirmer{allow: true}
	policy := &AIChatToolPolicy{Settings: settings, Confirmer: confirm}
	if _, err := policy.Decide(context.Background(), AIChatToolCall{Name: "files.list", Arguments: json.RawMessage(`{}`)}); err != nil {
		t.Errorf("an allowed tool was refused: %v", err)
	}
	_, err := policy.Decide(context.Background(), AIChatToolCall{Name: "files.delete", Arguments: json.RawMessage(`{}`)})
	failure, ok := errors.AsType[*mcp.ToolFailure](err)
	if !ok || failure.Outcome != mcp.OutcomeDenied || !strings.Contains(failure.Detail, "policy") {
		t.Errorf("denied tool = %v, want a policy denial", err)
	}
	if confirm.calls != 0 {
		t.Errorf("a denied tool asked for confirmation %d times", confirm.calls)
	}

	if _, err := policy.Decide(context.Background(), AIChatToolCall{Name: "mail_send", Arguments: json.RawMessage(`{"body":"secret"}`)}); err != nil {
		t.Errorf("confirmed tool refused: %v", err)
	}
	if confirm.calls != 1 || confirm.tool != "mail_send" || !strings.HasPrefix(confirm.action, "mail_send ") || confirm.client != identity.Name {
		t.Errorf("confirmation = %+v, want one for mail_send with the action, asked by the shell", confirm)
	}

	withoutConfirmer := &AIChatToolPolicy{Settings: settings}
	_, err = withoutConfirmer.Decide(context.Background(), AIChatToolCall{Name: "mail_send", Arguments: json.RawMessage(`{}`)})
	failure, ok = errors.AsType[*mcp.ToolFailure](err)
	if !ok || failure.Outcome != mcp.OutcomeDenied || !strings.Contains(failure.Detail, "no shell dialog") {
		t.Errorf("confirm without confirmer = %v, want unavailable", err)
	}

	refusing := &AIChatToolPolicy{Settings: settings, Confirmer: &fakePolicyConfirmer{allow: false}}
	_, err = refusing.Decide(context.Background(), AIChatToolCall{Name: "mail_send", Arguments: json.RawMessage(`{}`)})
	failure, ok = errors.AsType[*mcp.ToolFailure](err)
	if !ok || failure.Outcome != mcp.OutcomeDenied || !strings.Contains(failure.Detail, "denied by user") {
		t.Errorf("user refusal = %v, want denied by user", err)
	}

	timingOut := &AIChatToolPolicy{Settings: settings, Confirmer: &fakePolicyConfirmer{err: context.DeadlineExceeded}}
	_, err = timingOut.Decide(context.Background(), AIChatToolCall{Name: "mail_send", Arguments: json.RawMessage(`{}`)})
	failure, ok = errors.AsType[*mcp.ToolFailure](err)
	if !ok || failure.Outcome != mcp.OutcomeTimeout {
		t.Errorf("confirmation timeout = %v, want a timeout failure", err)
	}

	broken := &AIChatToolPolicy{Settings: settings, Confirmer: &fakePolicyConfirmer{err: errors.New("no dialog")}}
	_, err = broken.Decide(context.Background(), AIChatToolCall{Name: "mail_send", Arguments: json.RawMessage(`{}`)})
	failure, ok = errors.AsType[*mcp.ToolFailure](err)
	if !ok || failure.Outcome != mcp.OutcomeDenied || !strings.Contains(failure.Detail, "confirmation unavailable") {
		t.Errorf("broken confirmer = %v, want unavailable", err)
	}
}

type fakePolicyConfirmer struct {
	allow    bool
	decision dialogqueueipc.Decision
	err      error
	calls    int
	tool     string
	action   string
	client   string
}

func (f *fakePolicyConfirmer) Confirm(ctx context.Context, tool, action string) (dialogqueueipc.Decision, error) {
	f.calls++
	f.tool, f.action, f.client = tool, action, mcp.PolicyOf(ctx).Client
	if f.err != nil {
		return dialogqueueipc.Deny, f.err
	}
	if f.decision != "" {
		return f.decision, nil
	}
	if f.allow {
		return dialogqueueipc.AllowOnce, nil
	}
	return dialogqueueipc.Deny, nil
}

func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "lys-chat-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func startUnixBackend(t *testing.T, dir, address string, handler func(net.Conn)) (<-chan struct{}, string) {
	t.Helper()
	sock := filepath.Join(dir, address)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer ln.Close()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		handler(conn)
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return done, sock
}

func readExternalJSON(t *testing.T, r *bufio.Reader, v any) bool {
	t.Helper()
	line, err := r.ReadBytes('\n')
	if err != nil {
		t.Errorf("reading a request: %v", err)
		return false
	}
	if err := json.Unmarshal(line, v); err != nil {
		t.Errorf("decoding request %q: %v", line, err)
		return false
	}
	return true
}

func writeExternalJSON(t *testing.T, w io.Writer, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Errorf("encoding event: %v", err)
		return
	}
	data = append(data, '\n')
	if _, err := w.Write(data); err != nil {
		t.Errorf("writing an event: %v", err)
	}
}

func TestExternalChatBackendSpeaksTheLineProtocolWithToolDecisions(t *testing.T) {
	dir := shortTempDir(t)
	requests := make(chan externalRequest, 2)
	decisions := make(chan struct {
		Type   string `json:"type"`
		ID     string `json:"id"`
		Allow  bool   `json:"allow"`
		Reason string `json:"reason"`
	}, 1)
	done, _ := startUnixBackend(t, dir, "agent.sock", func(conn net.Conn) {
		r := bufio.NewReader(conn)
		var req externalRequest
		if !readExternalJSON(t, r, &req) {
			return
		}
		requests <- req
		writeExternalJSON(t, conn, map[string]any{"type": "text", "text": "Hel"})
		writeExternalJSON(t, conn, map[string]any{"type": "text", "text": "lo"})
		writeExternalJSON(t, conn, map[string]any{
			"type": "tool_call", "id": "c1", "name": "files.list", "arguments": map[string]any{"path": "/tmp"}, "public": mcp.Public{Result: true},
		})
		var decision struct {
			Type   string `json:"type"`
			ID     string `json:"id"`
			Allow  bool   `json:"allow"`
			Reason string `json:"reason"`
		}
		if !readExternalJSON(t, r, &decision) {
			return
		}
		decisions <- decision
		writeExternalJSON(t, conn, map[string]any{
			"type": "tool_result", "id": "c1", "name": "files.list", "content": "a.txt", "status": "ok",
		})
		writeExternalJSON(t, conn, map[string]any{"type": "done", "session": "sess-9"})

		var next externalRequest
		if !readExternalJSON(t, r, &next) {
			return
		}
		requests <- next
		writeExternalJSON(t, conn, map[string]any{"type": "text", "text": "next"})
		writeExternalJSON(t, conn, map[string]any{"type": "done"})
	})
	peer := filepath.Join(dir, "agent.peer")
	if err := os.WriteFile(peer, []byte("agent.sock\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	backend, err := newExternalChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendPeer, Peer: peer,
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := backend.Start(context.Background(), ChatStart{ChatID: "chat-1", Policy: &AIChatToolPolicy{Settings: mcp.DefaultSettings()}})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	var events []ChatEvent
	res, err := sess.Send(context.Background(), ChatTurn{Prompt: "hello"}, func(ev ChatEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	second, err := sess.Send(context.Background(), ChatTurn{Prompt: "again"}, nil)
	if err != nil {
		t.Fatalf("second Send: %v", err)
	}
	_ = sess.Close()
	<-done

	if res.Answer != "Hello" || res.SessionID != "sess-9" {
		t.Errorf("result = %+v, want Hello in sess-9", res)
	}
	var texts []string
	for _, ev := range events {
		if ev.Kind == ChatEventText {
			texts = append(texts, ev.Text)
		}
	}
	if !slices.Equal(texts, []string{"Hel", "Hello"}) {
		t.Errorf("streamed texts = %v, want Hel then Hello", texts)
	}
	if len(res.Steps) != 2 || len(res.Steps[0].ToolCalls) != 1 || res.Steps[0].ToolCalls[0].Name != "files.list" {
		t.Fatalf("steps = %+v, want the tool call", res.Steps)
	}
	if step := res.Steps[1]; step.Role != "tool" || step.Name != "files.list" || step.Status != aiToolStatusOK || step.Content != "a.txt" {
		t.Errorf("tool step = %+v, want the succeeded result", step)
	}
	if second.Answer != "next" {
		t.Errorf("second answer = %q, want next", second.Answer)
	}
	first, next := <-requests, <-requests
	if first.Type != "turn" || first.Prompt != "hello" || first.Session != "" {
		t.Errorf("first request = %+v", first)
	}
	if next.Session != "sess-9" || next.Prompt != "again" {
		t.Errorf("second request = %+v, want the saved session resumed", next)
	}
	decision := <-decisions
	if decision.Type != "tool_decision" || decision.ID != "c1" || !decision.Allow {
		t.Errorf("tool decision = %+v, want c1 allowed", decision)
	}
}

func TestExternalChatBackendDeniesAToolThroughThePolicy(t *testing.T) {
	dir := shortTempDir(t)
	decisions := make(chan struct {
		Allow    bool   `json:"allow"`
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}, 1)
	done, sock := startUnixBackend(t, dir, "agent.sock", func(conn net.Conn) {
		r := bufio.NewReader(conn)
		var req externalRequest
		if !readExternalJSON(t, r, &req) {
			return
		}
		writeExternalJSON(t, conn, map[string]any{
			"type": "tool_call", "id": "c1", "name": "mail_send", "arguments": map[string]any{"to": "a@b"},
		})
		var decision struct {
			Allow    bool   `json:"allow"`
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		if !readExternalJSON(t, r, &decision) {
			return
		}
		decisions <- decision
		writeExternalJSON(t, conn, map[string]any{"type": "done"})
	})
	backend, err := newExternalChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendSocket, Socket: sock,
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := backend.Start(context.Background(), ChatStart{ChatID: "chat-1", Policy: &AIChatToolPolicy{
		Settings: mcp.DefaultSettings(), Confirmer: &fakePolicyConfirmer{allow: false},
	}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := sess.Send(context.Background(), ChatTurn{Prompt: "send it"}, nil)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	_ = sess.Close()
	<-done
	decision := <-decisions
	if decision.Allow || decision.Decision != string(dialogqueueipc.Deny) || !strings.Contains(decision.Reason, i18n.T("launcher-ai-tool-denied")) {
		t.Errorf("decision = %+v, want a denial naming the reason", decision)
	}
	if len(res.Steps) != 2 || res.Steps[1].Status != aiToolStatusFail || !strings.Contains(res.Steps[1].Content, i18n.T("launcher-ai-tool-denied")) {
		t.Errorf("steps = %+v, want the denied tool step", res.Steps)
	}
}

func TestExternalChatBackendRemembersAllowChatAndAuditsRedactedDecisions(t *testing.T) {
	dir := shortTempDir(t)
	decisions := make(chan struct {
		ID       string `json:"id"`
		Allow    bool   `json:"allow"`
		Decision string `json:"decision"`
	}, 2)
	done, sock := startUnixBackend(t, dir, "agent.sock", func(conn net.Conn) {
		r := bufio.NewReader(conn)
		var req externalRequest
		if !readExternalJSON(t, r, &req) {
			return
		}
		for _, id := range []string{"c1", "c2"} {
			writeExternalJSON(t, conn, map[string]any{
				"type": "tool_call", "id": id, "name": "mail_send",
				"arguments": map[string]any{"to": "a@b", "body": "secret body"},
			})
			var decision struct {
				ID       string `json:"id"`
				Allow    bool   `json:"allow"`
				Decision string `json:"decision"`
			}
			if !readExternalJSON(t, r, &decision) {
				return
			}
			decisions <- decision
		}
		writeExternalJSON(t, conn, map[string]any{"type": "done"})
	})
	backend, err := newExternalChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendSocket, Socket: sock,
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	confirmer := &fakePolicyConfirmer{decision: dialogqueueipc.AllowChat}
	audit := mcp.NewAuditLog()
	root := &AIChatToolPolicy{Settings: mcp.DefaultSettings(), Confirmer: confirmer, Audit: audit}
	sess, err := backend.Start(context.Background(), ChatStart{ChatID: "chat-1", Policy: root.ForChat("chat-1")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Send(context.Background(), ChatTurn{Prompt: "send twice"}, nil); err != nil {
		t.Fatalf("Send: %v", err)
	}
	_ = sess.Close()
	<-done
	if confirmer.calls != 1 {
		t.Fatalf("confirmer calls = %d, want 1 for two calls in one chat", confirmer.calls)
	}
	for _, wantID := range []string{"c1", "c2"} {
		decision := <-decisions
		if decision.ID != wantID || !decision.Allow || decision.Decision != string(dialogqueueipc.AllowChat) {
			t.Errorf("decision = %+v, want %s allowed for chat", decision, wantID)
		}
	}
	entries := audit.Entries()
	if len(entries) != 2 {
		t.Fatalf("audit entries = %+v, want 2", entries)
	}
	for _, entry := range entries {
		if entry.ChatID != "chat-1" || entry.Decision != dialogqueueipc.AllowChat || containsString(string(entry.Args), "secret body") {
			t.Errorf("audit entry = %+v", entry)
		}
	}
}

// TestExternalChatBackendRepeatsOnlyWhatACallTellsIsPublic has the backend
// call a tool with a secret, and reads the transcript and the audit log.
func TestExternalChatBackendRepeatsOnlyWhatACallTellsIsPublic(t *testing.T) {
	const secret = "s3cr3t"
	for name, tc := range map[string]struct {
		public       any
		resultOf     string
		args, result bool
	}{
		"public":                   {public: mcp.Public{Arguments: []string{"entry"}, Result: true}, resultOf: "c1", args: true, result: true},
		"nothing told":             {resultOf: "c1"},
		"only the argument":        {public: map[string]any{"arguments": []string{"entry"}}, resultOf: "c1", args: true},
		"the result of no call":    {public: mcp.Public{Result: true}, resultOf: "c2"},
		"told with another result": {public: map[string]any{"arguments": []string{"other"}, "result": false}, resultOf: "c1"},
	} {
		t.Run(name, func(t *testing.T) {
			done, sock := startUnixBackend(t, shortTempDir(t), "agent.sock", func(conn net.Conn) {
				r := bufio.NewReader(conn)
				var req externalRequest
				if !readExternalJSON(t, r, &req) {
					return
				}
				call := map[string]any{"type": "tool_call", "id": "c1", "name": "clipboard_get", "arguments": map[string]any{"entry": "in " + secret}}
				if tc.public != nil {
					call["public"] = tc.public
				}
				writeExternalJSON(t, conn, call)
				var decision struct{ Allow bool }
				if !readExternalJSON(t, r, &decision) {
					return
				}
				writeExternalJSON(t, conn, map[string]any{"type": "tool_result", "id": tc.resultOf, "name": "clipboard_get", "content": "out " + secret, "status": "ok"})
				writeExternalJSON(t, conn, map[string]any{"type": "done"})
			})
			backend, err := newExternalChatBackend(config.LauncherAIBackend{Name: "agent", Kind: config.BackendSocket, Socket: sock}, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			audit := mcp.NewAuditLog()
			policy := &AIChatToolPolicy{Settings: mcp.DefaultSettings(), Audit: audit}
			sess, err := backend.Start(t.Context(), ChatStart{ChatID: "chat-1", Policy: policy})
			if err != nil {
				t.Fatal(err)
			}
			res, err := sess.Send(t.Context(), ChatTurn{Prompt: "go"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			_ = sess.Close()
			<-done
			shown := renderTranscript(AIChat{Messages: res.Steps})
			if got := strings.Contains(shown, "in "+secret); got != tc.args {
				t.Errorf("the transcript holds the argument: %t, want %t: %s", got, tc.args, shown)
			}
			if got := strings.Contains(shown, "out "+secret); got != tc.result {
				t.Errorf("the transcript holds the result: %t, want %t: %s", got, tc.result, shown)
			}
			if entries := audit.Entries(); len(entries) != 1 || strings.Contains(string(entries[0].Args), secret) != tc.args {
				t.Errorf("audited %+v", entries)
			}
		})
	}
}

func TestExternalChatBackendRunsACommandOverStdinAndStdout(t *testing.T) {
	backend, err := newExternalChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendCommand, Command: "sh",
		Args: []string{"-c", `IFS= read -r line; printf '%s\n' '{"type":"text","text":"ok"}' '{"type":"done"}'`},
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := backend.Start(context.Background(), ChatStart{ChatID: "chat-1"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	res, err := sess.Send(context.Background(), ChatTurn{Prompt: "hello"}, nil)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	_ = sess.Close()
	if res.Answer != "ok" {
		t.Errorf("answer = %q, want ok", res.Answer)
	}
}

func TestExternalChatBackendFailsDefinedlyWhenUnavailableOrDisconnected(t *testing.T) {
	t.Run("missing command", func(t *testing.T) {
		backend, err := newExternalChatBackend(config.LauncherAIBackend{
			Name: "agent", Kind: config.BackendCommand, Command: "lys-no-such-chat-backend-xyz",
		}, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		sess, err := backend.Start(context.Background(), ChatStart{})
		if err != nil {
			t.Fatalf("Start spawned the command: %v", err)
		}
		_, err = sess.Send(context.Background(), ChatTurn{Prompt: "hi"}, nil)
		if !errors.Is(err, errAIBackendUnavailable) || !strings.Contains(err.Error(), "lys-no-such-chat-backend-xyz") {
			t.Errorf("Send error = %v, want unavailable naming the command", err)
		}
	})
	t.Run("missing socket", func(t *testing.T) {
		backend, err := newExternalChatBackend(config.LauncherAIBackend{
			Name: "agent", Kind: config.BackendSocket, Socket: filepath.Join(shortTempDir(t), "missing.sock"),
		}, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := backend.Start(context.Background(), ChatStart{})
		_, err = sess.Send(context.Background(), ChatTurn{Prompt: "hi"}, nil)
		if !errors.Is(err, errAIBackendUnavailable) {
			t.Errorf("Send error = %v, want unavailable", err)
		}
	})
	t.Run("empty and missing peer files", func(t *testing.T) {
		dir := shortTempDir(t)
		empty := filepath.Join(dir, "empty.peer")
		if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
			t.Fatal(err)
		}
		for name, peer := range map[string]string{
			"empty":   empty,
			"missing": filepath.Join(dir, "missing.peer"),
		} {
			if path, err := peerSocketPath(peer); !errors.Is(err, errAIBackendUnavailable) || path != "" {
				t.Errorf("%s peer = %q, %v, want unavailable", name, path, err)
			}
		}
	})
	t.Run("socket closes before done", func(t *testing.T) {
		done, sock := startUnixBackend(t, shortTempDir(t), "agent.sock", func(conn net.Conn) {
			r := bufio.NewReader(conn)
			var req externalRequest
			readExternalJSON(t, r, &req)
		})
		backend, err := newExternalChatBackend(config.LauncherAIBackend{
			Name: "agent", Kind: config.BackendSocket, Socket: sock,
		}, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		sess, _ := backend.Start(context.Background(), ChatStart{})
		_, err = sess.Send(context.Background(), ChatTurn{Prompt: "hi"}, nil)
		<-done
		if !errors.Is(err, errAIBackendDisconnected) {
			t.Errorf("Send error = %v, want disconnected", err)
		}
	})
	t.Run("malformed and unknown events", func(t *testing.T) {
		for name, line := range map[string]string{
			"malformed": "not json\n",
			"unknown":   `{"type":"mystery"}` + "\n",
			"error":     `{"type":"error","message":"boom"}` + "\n",
		} {
			t.Run(name, func(t *testing.T) {
				done, sock := startUnixBackend(t, shortTempDir(t), "agent.sock", func(conn net.Conn) {
					r := bufio.NewReader(conn)
					var req externalRequest
					readExternalJSON(t, r, &req)
					if _, err := io.WriteString(conn, line); err != nil {
						t.Errorf("writing event: %v", err)
					}
				})
				backend, err := newExternalChatBackend(config.LauncherAIBackend{
					Name: "agent", Kind: config.BackendSocket, Socket: sock,
				}, time.Second)
				if err != nil {
					t.Fatal(err)
				}
				sess, _ := backend.Start(context.Background(), ChatStart{})
				_, err = sess.Send(context.Background(), ChatTurn{Prompt: "hi"}, nil)
				<-done
				if !errors.Is(err, errAIBackendFailed) {
					t.Errorf("Send error = %v, want backend failure", err)
				}
				if name == "error" && !strings.Contains(err.Error(), "boom") {
					t.Errorf("Send error = %v, want the backend's message", err)
				}
			})
		}
	})
}

func TestExternalChatBackendCancelDropsTheTurnAndReconnects(t *testing.T) {
	dir := shortTempDir(t)
	sock := filepath.Join(dir, "agent.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	turnSeen := make(chan struct{})
	secondTurn := make(chan externalRequest, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		first, err := ln.Accept()
		if err != nil {
			return
		}
		r := bufio.NewReader(first)
		var req externalRequest
		if !readExternalJSON(t, r, &req) {
			_ = first.Close()
			return
		}
		close(turnSeen)
		_ = first.SetDeadline(time.Time{})
		_, _ = io.Copy(io.Discard, r)
		_ = first.Close()
		second, err := ln.Accept()
		if err != nil {
			return
		}
		defer second.Close()
		_ = second.SetDeadline(time.Now().Add(5 * time.Second))
		var next externalRequest
		if !readExternalJSON(t, bufio.NewReader(second), &next) {
			return
		}
		secondTurn <- next
		writeExternalJSON(t, second, map[string]any{"type": "text", "text": "second"})
		writeExternalJSON(t, second, map[string]any{"type": "done"})
	}()
	backend, err := newExternalChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendSocket, Socket: sock,
	}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := backend.Start(context.Background(), ChatStart{ChatID: "chat-1"})
	if err != nil {
		t.Fatal(err)
	}
	sendErr := make(chan error, 1)
	go func() {
		_, err := sess.Send(context.Background(), ChatTurn{Prompt: "first"}, nil)
		sendErr <- err
	}()
	<-turnSeen
	if err := sess.Cancel(); err != nil {
		t.Errorf("Cancel: %v", err)
	}
	if err := <-sendErr; !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Send error = %v, want context.Canceled", err)
	}
	res, err := sess.Send(context.Background(), ChatTurn{Prompt: "second"}, nil)
	if err != nil {
		t.Errorf("Send after Cancel: %v", err)
	} else if res.Answer != "second" {
		t.Errorf("answer after Cancel = %q, want second", res.Answer)
	}
	select {
	case req := <-secondTurn:
		if req.Prompt != "second" || req.Session != "" {
			t.Errorf("reconnected request = %+v, want a fresh turn", req)
		}
	case <-time.After(5 * time.Second):
		t.Error("the backend never received the reconnected turn")
	}
	_ = sess.Close()
	<-done
}
