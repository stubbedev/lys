package search

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
)

func writeFakeHarness(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "harness")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil { //nolint:gosec // a test executable
		t.Fatal(err)
	}
	return path
}

func harnessTestBackend(t *testing.T, dir string) *harnessChatBackend {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "run"))
	b, err := newHarnessChatBackend(config.LauncherAIBackend{
		Name: "agent", Kind: config.BackendHarness, Command: writeFakeHarness(t, dir),
	}, 2*time.Second)
	if err != nil {
		t.Fatalf("newHarnessChatBackend: %v", err)
	}
	return b
}

func writeHarnessRecord(t *testing.T, dir string, rec map[string]any) string {
	t.Helper()
	return writeHarnessRecordNamed(t, dir, jsonNumber(rec["pid"])+".json", rec)
}

func writeHarnessRecordNamed(t *testing.T, dir, name string, rec map[string]any) string {
	t.Helper()
	sessions := filepath.Join(dir, "claude", "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(sessions, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func jsonNumber(v any) string {
	switch n := v.(type) {
	case int:
		return jsonInt(n)
	default:
		return "0"
	}
}

func jsonInt(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func fakePeerSocket(t *testing.T, dir, name string) (string, net.Listener) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "run", "cc-socks"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "run", "cc-socks", name)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = os.Remove(path) })
	return path, ln
}

func TestHarnessBackendListsLiveSessionsAndSkipsMalformedRecords(t *testing.T) {
	dir := shortTempDir(t)
	backend := harnessTestBackend(t, dir)
	liveSock, _ := fakePeerSocket(t, dir, "target.sock")
	now := time.Now().UnixMilli()
	live := writeHarnessRecord(t, dir, map[string]any{
		"pid": os.Getpid(), "sessionId": "sess-live", "name": "api-worker", "cwd": "/work/api",
		"kind": "interactive", "status": "busy", "updatedAt": now,
		"messagingSocketPath": liveSock, "version": "harness", "actor": "harness",
	})
	_ = live
	// Malformed and stale records are skipped, not listed.
	sessions := filepath.Join(dir, "claude", "sessions")
	if err := os.WriteFile(filepath.Join(sessions, "broken.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeHarnessRecordNamed(t, dir, "no-socket.json", map[string]any{
		"pid": os.Getpid(), "name": "no socket", "messagingSocketPath": filepath.Join(dir, "missing.sock"),
	})
	writeHarnessRecordNamed(t, dir, "dead.json", map[string]any{
		"pid": 2147483647, "name": "dead", "messagingSocketPath": liveSock,
	})
	regular := filepath.Join(dir, "not-a-socket")
	if err := os.WriteFile(regular, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeHarnessRecordNamed(t, dir, "regular.json", map[string]any{
		"pid": os.Getpid(), "name": "regular file", "messagingSocketPath": regular,
	})

	rows, err := backend.ListSessions(context.Background())
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("sessions = %+v, want only the live one", rows)
	}
	got := rows[0]
	if got.ID != "sess-live" || got.Name != "api-worker" || got.Kind != "interactive" || got.Agent != "harness" || got.Status != "busy" || got.WorkingDir != "/work/api" || got.Socket != liveSock || got.LastActivity.UnixMilli() != now {
		t.Errorf("session = %+v", got)
	}
}

func TestHarnessBackendAttachesSendsReceivesAndCancels(t *testing.T) {
	dir := shortTempDir(t)
	backend := harnessTestBackend(t, dir)
	targetSock, ln := fakePeerSocket(t, dir, "target.sock")
	writeHarnessRecord(t, dir, map[string]any{
		"pid": os.Getpid(), "sessionId": "sess-live", "name": "target", "cwd": "/work",
		"kind": "interactive", "status": "idle", "updatedAt": time.Now().UnixMilli(),
		"messagingSocketPath": targetSock,
	})
	requests := make(chan harnessPeerEnvelope, 2)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		r := bufio.NewReader(conn)
		line, err := r.ReadBytes('\n')
		if err != nil {
			_ = conn.Close()
			return
		}
		var req harnessPeerEnvelope
		if json.Unmarshal(line, &req) != nil {
			_ = conn.Close()
			return
		}
		requests <- req
		// Reply through the launcher's advertised inbox address.
		replyConn, err := net.Dial("unix", req.From)
		if err == nil {
			env := harnessPeerEnvelope{
				Type: "user", From: "target", SessionID: "sess-live", MsgID: "reply-1",
				Message: json.RawMessage(`{"content":"done"}`),
			}
			_ = writeHarnessEnvelope(replyConn, env)
			_ = replyConn.Close()
		}
		_ = conn.Close()
		// Hold the next request without replying so Cancel can stop it.
		conn2, err := ln.Accept()
		if err != nil {
			return
		}
		r2 := bufio.NewReader(conn2)
		line2, err := r2.ReadBytes('\n')
		if err == nil {
			var req2 harnessPeerEnvelope
			if json.Unmarshal(line2, &req2) == nil {
				requests <- req2
			}
		}
	}()

	sess, err := backend.Attach(context.Background(), "sess-live", ChatStart{ChatID: "chat-1"})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	if sess.SessionID() != "sess-live" {
		t.Errorf("SessionID = %q, want sess-live", sess.SessionID())
	}
	var events []ChatEvent
	res, err := sess.Send(context.Background(), ChatTurn{Prompt: "hello agent"}, func(ev ChatEvent) {
		events = append(events, ev)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.Answer != "done" || res.SessionID != "sess-live" {
		t.Errorf("result = %+v, want done in sess-live", res)
	}
	if len(events) != 1 || events[0].Kind != ChatEventText || events[0].Text != "done" {
		t.Errorf("events = %+v, want the reply text", events)
	}
	req := <-requests
	if req.Type != "user" || req.From == "" || req.SessionID != "sess-live" || req.MsgID == "" || req.body() != "hello agent" {
		t.Errorf("peer request = %+v body=%q", req, req.body())
	}
	if _, err := os.Stat(req.From); err != nil {
		t.Errorf("the advertised inbox socket %q does not exist: %v", req.From, err)
	}
	// The launcher's own advertised record is hidden from its listing.
	rows, err := backend.ListSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != "sess-live" {
		t.Errorf("sessions during send = %+v, want only the target", rows)
	}

	cancelErr := make(chan error, 1)
	go func() {
		_, err := sess.Send(context.Background(), ChatTurn{Prompt: "wait"}, nil)
		cancelErr <- err
	}()
	select {
	case second := <-requests:
		if second.body() != "wait" {
			t.Errorf("second request body = %q", second.body())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the second turn was never sent")
	}
	if err := sess.Cancel(); err != nil {
		t.Errorf("Cancel: %v", err)
	}
	select {
	case err := <-cancelErr:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled Send error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Cancel did not stop Send")
	}
	if err := sess.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	<-done
}

func TestHarnessBackendReportsDisconnectedAndTimeout(t *testing.T) {
	dir := shortTempDir(t)
	backend := harnessTestBackend(t, dir)
	targetSock, ln := fakePeerSocket(t, dir, "target.sock")
	writeHarnessRecord(t, dir, map[string]any{
		"pid": os.Getpid(), "sessionId": "sess-live", "name": "target", "cwd": "/work",
		"status": "idle", "messagingSocketPath": targetSock,
	})
	accepted := make(chan struct{})
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		r := bufio.NewReader(conn)
		_, _ = r.ReadBytes('\n')
		close(accepted)
		_ = conn.Close()
		_ = ln.Close()
		_ = os.Remove(targetSock)
	}()
	sess, err := backend.Attach(context.Background(), "sess-live", ChatStart{})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}
	_, err = sess.Send(context.Background(), ChatTurn{Prompt: "hello"}, nil)
	<-accepted
	if !errors.Is(err, errAIBackendDisconnected) {
		t.Errorf("Send error = %v, want disconnected", err)
	}

	t.Run("missing socket", func(t *testing.T) {
		dir := shortTempDir(t)
		backend := harnessTestBackend(t, dir)
		sock := filepath.Join(dir, "gone.sock")
		writeHarnessRecord(t, dir, map[string]any{
			"pid": os.Getpid(), "sessionId": "sess-live", "name": "target",
			"messagingSocketPath": sock,
		})
		// The record is only listed while its socket exists.
		rows, err := backend.ListSessions(context.Background())
		if err != nil || len(rows) != 0 {
			t.Errorf("sessions = %+v, %v, want none without a socket", rows, err)
		}
		if _, err := backend.Attach(context.Background(), "sess-live", ChatStart{}); !errors.Is(err, errAIBackendUnavailable) {
			t.Errorf("Attach error = %v, want unavailable", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		dir := shortTempDir(t)
		backend := harnessTestBackend(t, dir)
		backend.timeout = 100 * time.Millisecond
		sock, ln := fakePeerSocket(t, dir, "target.sock")
		writeHarnessRecord(t, dir, map[string]any{
			"pid": os.Getpid(), "sessionId": "sess-live", "name": "target",
			"messagingSocketPath": sock,
		})
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				go func(c net.Conn) {
					_, _ = bufio.NewReader(c).ReadBytes('\n')
					_ = c.Close()
				}(conn)
			}
		}()
		sess, err := backend.Attach(context.Background(), "sess-live", ChatStart{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = sess.Send(context.Background(), ChatTurn{Prompt: "no reply"}, nil)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Send error = %v, want a timeout", err)
		}
		_ = sess.Close()
	})
}

func TestHarnessBackendIsAbsentWithoutHarnessInstalled(t *testing.T) {
	dir := shortTempDir(t)
	t.Setenv("PATH", dir)
	cfg := config.LauncherAIConfig{
		Backend:  "agent",
		Backends: config.AIBackendList{{Name: "agent", Kind: config.BackendHarness}},
	}
	if ai := NewAI(cfg, AIDeps{Chats: NewAIChatStore("", aiNow), Now: aiNow}); ai != nil {
		t.Fatal("the harness entry exists although no harness is installed")
	}
	_, err := newHarnessChatBackend(config.LauncherAIBackend{Name: "agent", Kind: config.BackendHarness}, time.Second)
	if !errors.Is(err, errAIBackendUnavailable) {
		t.Errorf("newHarnessChatBackend error = %v, want unavailable", err)
	}
}

func TestHarnessBackendSessionsAppearInChatModeAndOpenAttached(t *testing.T) {
	dir := shortTempDir(t)
	harness := writeFakeHarness(t, dir)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "run"))
	targetSock, ln := fakePeerSocket(t, dir, "target.sock")
	writeHarnessRecord(t, dir, map[string]any{
		"pid": os.Getpid(), "sessionId": "sess-1", "name": "api-worker", "cwd": "/work/api",
		"kind": "interactive", "status": "idle", "updatedAt": time.Now().UnixMilli(),
		"messagingSocketPath": targetSock,
	})
	received := make(chan harnessPeerEnvelope, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		line, _ := bufio.NewReader(conn).ReadBytes('\n')
		var req harnessPeerEnvelope
		if json.Unmarshal(line, &req) == nil {
			received <- req
			if reply, err := net.Dial("unix", req.From); err == nil {
				_ = writeHarnessEnvelope(reply, harnessPeerEnvelope{
					Type: "user", From: "api-worker", Message: json.RawMessage(`{"content":"attached reply"}`),
				})
				_ = reply.Close()
			}
		}
		_ = conn.Close()
	}()
	cfg := config.LauncherAIConfig{
		Backend:  "harness",
		Backends: config.AIBackendList{{Name: "harness", Kind: config.BackendHarness, Command: harness}},
	}
	ai := NewAI(cfg, AIDeps{Chats: NewAIChatStore("", aiNow), Now: aiNow})
	if ai == nil {
		t.Fatal("NewAI returned nil with the harness backend")
	}
	var row Entry
	for _, e := range loaded(t, ai) {
		if strings.Contains(e.Subtitle, "api-worker") || e.Title == "api-worker" {
			row = e
		}
	}
	if row.ID == "" {
		t.Fatal("the live harness session is not listed in chat mode")
	}
	for _, want := range []string{"idle", "/work/api"} {
		if !strings.Contains(row.Subtitle, want) {
			t.Errorf("session row subtitle %q lacks %q", row.Subtitle, want)
		}
	}
	opened, ok := actionTitled(t, ai.Actions(row), i18n.T("launcher-action-open")).Run(context.Background()).(Push)
	if !ok || opened.Level == nil {
		t.Fatalf("Open = %#v, want a chat level", opened)
	}
	next, ok := opened.Level.Submit(context.Background(), "hello").(Replace)
	if !ok || next.Level == nil {
		t.Fatalf("Submit = %#v, want a chat level", next)
	}
	session := next.Level.Providers[0].(*aiChatLevel).s
	updates := previewUpdates(t, loaded(t, &aiChatLevel{s: session})[0])
	if len(updates) == 0 || !strings.Contains(updates[len(updates)-1], "attached reply") {
		t.Errorf("preview updates %q lack the reply", updates)
	}
	select {
	case req := <-received:
		if req.SessionID != "sess-1" || req.body() != "hello" {
			t.Errorf("request = %+v body=%q", req, req.body())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the fake peer received no prompt")
	}
}

func TestHarnessBackendConfigKindIsValid(t *testing.T) {
	b := config.LauncherAIBackend{Name: "agent", Kind: "harness"}
	if err := b.Validate("agent"); err != nil {
		t.Errorf("kind harness refused: %v", err)
	}
	if !slices.Contains([]config.LauncherBackendKind{config.BackendHarness}, config.BackendHarness) {
		t.Fatal("missing BackendHarness constant")
	}
}
