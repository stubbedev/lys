package search

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func TestAIChatPolicyGlobalDenyIsAHardFloorOverPerChatAllow(t *testing.T) {
	settings := mcp.DefaultSettings()
	settings.Deny.Tools = []string{"secrets.read"}
	confirmer := &fakePolicyConfirmer{decision: dialogqueueipc.AllowChat}
	audit := mcp.NewAuditLog()
	root := &AIChatToolPolicy{Settings: settings, Confirmer: confirmer, Audit: audit}
	policy := root.ForChat("chat-1")
	args := json.RawMessage(`{"item":"vault","value":"topsecret","body":"secret body"}`)
	decision, err := policy.Decide(context.Background(), AIChatToolCall{Name: "secrets.read", Arguments: args})
	if decision != dialogqueueipc.Deny {
		t.Fatalf("decision = %v, want deny", decision)
	}
	var failure *mcp.ToolFailure
	if !errors.As(err, &failure) || failure.Outcome != mcp.OutcomeDenied {
		t.Fatalf("error = %v, want a denied tool failure", err)
	}
	if confirmer.calls != 0 {
		t.Fatalf("a globally denied tool asked for confirmation %d times", confirmer.calls)
	}
	if policy.Chat.AllowedForChat("secrets.read") {
		t.Fatal("the chat grant stored a globally denied tool")
	}
	entries := audit.Entries()
	if len(entries) != 1 {
		t.Fatalf("audit entries = %+v, want one denial", entries)
	}
	entry := entries[0]
	if entry.ChatID != "chat-1" || entry.Tool != "secrets.read" || entry.Decision != dialogqueueipc.Deny || entry.Outcome != mcp.OutcomeDenied {
		t.Errorf("audit entry = %+v", entry)
	}
	for _, secret := range []string{"topsecret", "secret body", "vault"} {
		if containsString(string(entry.Args), secret) {
			t.Fatalf("audit leaked %q: %s", secret, entry.Args)
		}
	}
}

func TestAIChatPolicyAllowChatIsPerChatAndAllowOnceIsNotRemembered(t *testing.T) {
	settings := mcp.DefaultSettings()
	confirmer := &fakePolicyConfirmer{decision: dialogqueueipc.AllowChat}
	audit := mcp.NewAuditLog()
	root := &AIChatToolPolicy{Settings: settings, Confirmer: confirmer, Audit: audit}
	chat1 := root.ForChat("chat-1")
	args := json.RawMessage(`{"to":["a@b"],"body":"secret body"}`)
	for i, wantCalls := range []int{1, 1} {
		decision, err := chat1.Decide(context.Background(), AIChatToolCall{Name: "mail.send", Arguments: args})
		if err != nil || decision != dialogqueueipc.AllowChat {
			t.Fatalf("call %d = %v, %v, want AllowChat", i+1, decision, err)
		}
		if confirmer.calls != wantCalls {
			t.Fatalf("call %d confirmer calls = %d, want %d", i+1, confirmer.calls, wantCalls)
		}
	}
	if !chat1.Chat.AllowedForChat("mail.send") {
		t.Fatal("AllowChat was not remembered")
	}
	chat1Again := root.ForChat("chat-1")
	if !chat1Again.Chat.AllowedForChat("mail.send") {
		t.Fatal("the chat grant was not shared by the same chat id")
	}
	chat2 := root.ForChat("chat-2")
	if chat2.Chat.AllowedForChat("mail.send") {
		t.Fatal("chat-1's grant leaked into chat-2")
	}
	if _, err := chat2.Decide(context.Background(), AIChatToolCall{Name: "mail.send", Arguments: args}); err != nil {
		t.Fatal(err)
	}
	if confirmer.calls != 2 {
		t.Fatalf("chat-2 confirmer calls = %d, want 2", confirmer.calls)
	}

	onceConfirmer := &fakePolicyConfirmer{decision: dialogqueueipc.AllowOnce}
	onceRoot := &AIChatToolPolicy{Settings: settings, Confirmer: onceConfirmer}
	once := onceRoot.ForChat("chat-3")
	decision, err := once.Decide(context.Background(), AIChatToolCall{Name: "mail.send", Arguments: args})
	if err != nil || decision != dialogqueueipc.AllowOnce {
		t.Fatalf("AllowOnce = %v, %v", decision, err)
	}
	if once.Chat.AllowedForChat("mail.send") {
		t.Fatal("Allow once persisted for the chat")
	}
	if _, err := once.Decide(context.Background(), AIChatToolCall{Name: "mail.send", Arguments: args}); err != nil {
		t.Fatal(err)
	}
	if onceConfirmer.calls != 2 {
		t.Fatalf("AllowOnce calls = %d, want 2", onceConfirmer.calls)
	}

	for _, entry := range audit.Entries() {
		if containsString(string(entry.Args), "secret body") {
			t.Fatalf("audit leaked the mail body: %s", entry.Args)
		}
	}
}

func TestAIChatPolicyDenyAndAutomaticAllowAreAudited(t *testing.T) {
	settings := mcp.DefaultSettings()
	denyConfirmer := &fakePolicyConfirmer{decision: dialogqueueipc.Deny}
	audit := mcp.NewAuditLog()
	policy := (&AIChatToolPolicy{Settings: settings, Confirmer: denyConfirmer, Audit: audit}).ForChat("chat-1")
	if decision, err := policy.Decide(context.Background(), AIChatToolCall{Name: "files.list", Arguments: json.RawMessage(`{"path":"/tmp"}`)}); err != nil || decision != dialogqueueipc.AllowOnce {
		t.Fatalf("automatic allow = %v, %v", decision, err)
	}
	decision, err := policy.Decide(context.Background(), AIChatToolCall{Name: "mail.send", Arguments: json.RawMessage(`{"body":"secret"}`)})
	if decision != dialogqueueipc.Deny || err == nil {
		t.Fatalf("deny = %v, %v, want denied", decision, err)
	}
	entries := audit.Entries()
	if len(entries) != 2 {
		t.Fatalf("audit entries = %+v, want 2", entries)
	}
	if entries[0].Decision != dialogqueueipc.AllowOnce || entries[0].Outcome != mcp.OutcomeOK {
		t.Errorf("automatic allow entry = %+v", entries[0])
	}
	if entries[1].Decision != dialogqueueipc.Deny || entries[1].Outcome != mcp.OutcomeDenied {
		t.Errorf("deny entry = %+v", entries[1])
	}
}

func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
