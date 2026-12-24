package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

func TestEveryToolDeclaresItsEffect(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range desktopGroups(dial.New()) {
		for _, tool := range g.Tools() {
			if seen[tool.Name] {
				t.Errorf("tool %s is declared twice", tool.Name)
			}
			seen[tool.Name] = true
			if tool.Effect == 0 {
				t.Errorf("tool %s declares no effect", tool.Name)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("no tools")
	}
}

type refusing struct{ asked int }

func (r *refusing) Confirm(context.Context, string, string) (dialogqueueipc.Decision, error) {
	r.asked++
	return dialogqueueipc.Deny, nil
}

// Every tool that asked before it was an operation still asks, by its own
// effect or by a default rule.
func TestWhatAskedBeforeItWasAnOperationStillAsks(t *testing.T) {
	asked := &refusing{}
	reg := mcp.NewRegistry(desktopGroups(dial.New()), mcp.DefaultSettings(), asked, nil)
	for i, tool := range []struct{ before, now, args string }{
		{"apps.run", "app_run", `{"command":["sh","-c","ls"]}`},
		{"launcher.run", "launcher_run", `{"row":"links/quicklink:Lys"}`},
		{"launcher.clear_history", "launcher_clear", "{}"},
		{"files.write", "file_write", `{"path":"/tmp/a","text":"a"}`},
		{"files.empty_trash", "file_empty_trash", "{}"},
		{"mail.send", "mail_send", `{"to":["ann@example.org"],"text":"a"}`},
		{"mail.delete", "mail_delete", `{"message":[1]}`},
		{"mail.reply", "mail_send_reply", `{"message":1}`},
		{"mail.reply_all", "mail_send_reply", `{"message":1,"all":true}`},
		{"mail.forward", "mail_send_forward", `{"message":1,"to":["ann@example.org"]}`},
		{"network.wifi_forget", "wifi_forget", `{"network":"Home"}`},
		{"notifications.clear", "notification_clear", "{}"},
		{"power.suspend", "session_suspend", "{}"},
		{"power.logout", "session_logout", "{}"},
		{"power.reboot", "session_reboot", "{}"},
		{"power.shutdown", "session_shutdown", "{}"},
		{"secrets.read", "secret_get", `{"item":"Router"}`},
		{"secrets.delete", "secret_remove", `{"item":"Router"}`},
		{"secrets.vault_field", "vault_get", `{"item":"Bank"}`},
		{"settings.reset_all", "config_reset_all", "{}"},
		{"windows.close", "window_close", `{"window":7}`},
		{"windows.dispatch", "wm_dispatch", `{"action":["closewindow 7"]}`},
	} {
		if _, outcome, _ := reg.Call(t.Context(), tool.now, json.RawMessage(tool.args)); outcome != mcp.OutcomeDenied || asked.asked != i+1 {
			t.Errorf("%s, which was %s, ended with %s and %d questions, want it refused", tool.now, tool.before, outcome, asked.asked)
		}
	}
}

func TestEveryDefaultRuleIsForATool(t *testing.T) {
	var tools []string
	for _, g := range desktopGroups(dial.New()) {
		for _, tool := range g.Tools() {
			tools = append(tools, tool.Name)
		}
	}
	for _, rule := range mcp.DefaultSettings().ConfirmPatterns() {
		if !slices.Contains(tools, rule) {
			t.Errorf("%s asks by default and is no tool", rule)
		}
	}
}
