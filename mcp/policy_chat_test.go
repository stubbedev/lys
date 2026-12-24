package mcp

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func TestPerChatAllowChatCannotOverrideGlobalDeny(t *testing.T) {
	settings := DefaultSettings()
	settings.Deny.Groups = []string{"secret"}
	audit := NewAuditLog()
	chat := NewChatPermissions("chat-1")
	p := Policy{Settings: settings, Chat: chat, Audit: audit}

	if chat.AllowedForChat("secret_get") {
		t.Fatal("a fresh chat already allows secret_get")
	}

	args := json.RawMessage(`{"item":"vault","value":"topsecret","body":"secret body"}`)
	err := p.RecordDecision("secret_get", dialogqueueipc.AllowChat, Public{Arguments: []string{"to"}}.Mask(args))
	if !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("RecordDecision = %v, want ErrPolicyDenied", err)
	}
	if chat.AllowedForChat("secret_get") || p.ChatAllowed("secret_get") {
		t.Fatal("AllowChat made a globally denied tool callable")
	}
	entries := audit.Entries()
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	last := entries[0]
	if last.Tool != "secret_get" || last.Decision != dialogqueueipc.Deny || last.Outcome != OutcomeDenied || last.ChatID != "chat-1" {
		t.Fatalf("audit entry = %+v", last)
	}
	if contains(string(last.Args), "topsecret") || contains(string(last.Args), "secret body") || contains(string(last.Args), "vault") {
		t.Fatalf("audit leaked secret arguments: %s", last.Args)
	}
}

func TestAllowOnceIsNotRememberedAndAllowChatPersistsOnlyAllowedTools(t *testing.T) {
	settings := DefaultSettings()
	audit := NewAuditLog()
	chat := NewChatPermissions("chat-2")
	p := Policy{Settings: settings, Chat: chat, Audit: audit}

	if err := p.RecordDecision("mail_send", dialogqueueipc.AllowOnce, Public{Arguments: []string{"to"}}.Mask(json.RawMessage(`{"to":["a@b"],"body":"hello"}`))); err != nil {
		t.Fatal(err)
	}
	if chat.AllowedForChat("mail_send") || p.ChatAllowed("mail_send") {
		t.Fatal("Allow once persisted for the chat")
	}
	if err := p.RecordDecision("mail_send", dialogqueueipc.AllowChat, Public{Arguments: []string{"to"}}.Mask(json.RawMessage(`{"to":["a@b"],"body":"hello"}`))); err != nil {
		t.Fatal(err)
	}
	if !p.ChatAllowed("mail_send") {
		t.Fatal("Allow for this chat was not remembered")
	}

	entries := audit.Entries()
	if len(entries) != 2 || entries[0].Decision != dialogqueueipc.AllowOnce || entries[1].Decision != dialogqueueipc.AllowChat {
		t.Fatalf("audit entries = %+v", entries)
	}
	for _, e := range entries {
		if contains(string(e.Args), "hello") {
			t.Fatalf("audit leaked the mail body: %s", e.Args)
		}
	}
}

func TestDenyAndUnknownDecisionsAreAuditedAsDenied(t *testing.T) {
	p := Policy{Settings: DefaultSettings(), Chat: NewChatPermissions("chat-3"), Audit: NewAuditLog()}
	if err := p.RecordDecision("mail_delete", dialogqueueipc.Deny, Public{Arguments: []string{"to"}}.Mask(json.RawMessage(`{}`))); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordDecision("mail_delete", dialogqueueipc.Decision("maybe"), Public{Arguments: []string{"to"}}.Mask(json.RawMessage(`{}`))); !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("unknown decision error = %v", err)
	}
	entries := p.Audit.Entries()
	if len(entries) != 2 {
		t.Fatalf("audit entries = %d", len(entries))
	}
	for _, e := range entries {
		if e.Decision != dialogqueueipc.Deny || e.Outcome != OutcomeDenied {
			t.Errorf("entry = %+v, want denied", e)
		}
	}
}
