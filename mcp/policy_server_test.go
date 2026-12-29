package mcp

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/jsonrpc"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func TestServerPerChatGrantSkipsConfirmAndAuditsRedactedArguments(t *testing.T) {
	settings := DefaultSettings()
	settings.Confirm = &[]string{"mail_send"}
	confirmer := &fakeConfirmer{decision: dialogqueueipc.AllowChat}
	calls := 0
	tool := testTool("mail_send", op.Write, func(context.Context, json.RawMessage) (Result, error) {
		calls++
		return Result{Text: "sent"}, nil
	})
	tool.Public.Arguments = []string{"to"}
	reg := NewRegistry([]Group{testGroupWith("mail", tool)}, settings, confirmer, nil)
	chats := NewChatScopes()
	audit := NewAuditLog()
	srv := NewServer(reg, func(chatID string) Policy {
		return Policy{Settings: settings, Chat: chats.For(chatID), Audit: audit}
	})
	call := func(chatID, args string) map[string]any {
		t.Helper()
		params, err := json.Marshal(map[string]any{
			"name": "mail_send", "arguments": json.RawMessage(args), "chat": chatID,
		})
		if err != nil {
			t.Fatal(err)
		}
		res, rerr := srv.dispatch(context.Background(), &jsonrpc.Message{Method: "tools/call", Params: params})
		if rerr != nil {
			t.Fatalf("dispatch error: %+v", rerr)
		}
		return res.(map[string]any)
	}

	args := `{"to":["a@b"],"body":"top secret body"}`
	for range 2 {
		res := call("chat-1", args)
		if isErr, _ := res["isError"].(bool); isErr {
			t.Fatalf("chat-1 call result = %+v, want success", res)
		}
	}
	if confirmer.calls != 1 {
		t.Fatalf("confirmer calls after two calls in chat-1 = %d, want 1", confirmer.calls)
	}
	if calls != 2 {
		t.Fatalf("tool calls = %d, want 2", calls)
	}

	call("chat-2", args)
	if confirmer.calls != 2 {
		t.Fatalf("confirmer calls after chat-2 = %d, want 2", confirmer.calls)
	}

	entries := audit.Entries()
	if len(entries) < 2 {
		t.Fatalf("audit entries = %d, want at least 2", len(entries))
	}
	if !slices.ContainsFunc(entries, func(e AuditEntry) bool {
		return e.ChatID == "chat-1" && e.Decision == dialogqueueipc.AllowChat && e.Outcome == OutcomeOK
	}) {
		t.Errorf("audit entries = %+v, want the chat-1 allow-chat decision", entries)
	}
	for _, e := range entries {
		if contains(string(e.Args), "top secret body") {
			t.Fatalf("audit leaked the mail body: %+v", e)
		}
		if e.Tool == "mail_send" && !contains(string(e.Args), "a@b") {
			t.Errorf("audit entry %+v dropped the redacted recipient", e)
		}
	}
}

func TestServerLiveReloadMakesGlobalDenyBeatAPerChatGrant(t *testing.T) {
	settings := DefaultSettings()
	settings.Confirm = &[]string{"mail_send"}
	confirmer := &fakeConfirmer{decision: dialogqueueipc.AllowChat}
	tool := testTool("mail_send", op.Write, func(context.Context, json.RawMessage) (Result, error) {
		return Result{Text: "sent"}, nil
	})
	reg := NewRegistry([]Group{testGroupWith("mail", tool)}, settings, confirmer, nil)
	chats := NewChatScopes()
	audit := NewAuditLog()
	srv := NewServer(reg, func(chatID string) Policy {
		return Policy{Settings: settings, Chat: chats.For(chatID), Audit: audit}
	})
	params := json.RawMessage(`{"name":"mail_send","arguments":{"to":["a@b"]},"chat":"chat-1"}`)
	if _, rerr := srv.dispatch(context.Background(), &jsonrpc.Message{Method: "tools/call", Params: params}); rerr != nil {
		t.Fatal(rerr)
	}
	if !chats.For("chat-1").AllowedForChat("mail_send") {
		t.Fatal("the chat grant was not remembered")
	}
	settings.Deny.Tools = append(settings.Deny.Tools, "mail_send")
	reg.SetSettings(settings)
	if res, rerr := srv.dispatch(context.Background(), &jsonrpc.Message{Method: "tools/call", Params: params}); rerr == nil || rerr.Code != jsonrpc.CodeInvalidParams {
		t.Fatalf("call after reload = %+v, %+v, want an unknown-tool error", res, rerr)
	}
	if p := (Policy{Settings: settings, Chat: chats.For("chat-1"), Audit: audit}); p.ChatAllowed("mail_send") {
		t.Fatal("a per-chat grant overrode the reloaded global deny")
	}
}
