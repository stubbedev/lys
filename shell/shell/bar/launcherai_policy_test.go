package bar

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type policyTestConfirmer struct{ allow bool }

func (c policyTestConfirmer) Confirm(context.Context, string, string) (dialogqueueipc.Decision, error) {
	if c.allow {
		return dialogqueueipc.AllowOnce, nil
	}
	return dialogqueueipc.Deny, nil
}

func TestLauncherAIPolicyFallsBackToTheShellConfigWithoutAnMCPFile(t *testing.T) {
	cfg := config.DefaultsMCP()
	cfg.Deny.Tools = append(cfg.Deny.Tools, "files.delete")
	confirmer := policyTestConfirmer{allow: true}
	policy := launcherAIPolicy(cfg, nil, confirmer)
	if policy == nil || policy.Confirmer != confirmer {
		t.Fatalf("policy = %+v, want the confirmer kept", policy)
	}
	if policy.Settings.ToolAllowed("files.delete") {
		t.Error("the shell config's denied tool was allowed")
	}
	if !policy.Settings.NeedsConfirm("mail_send") {
		t.Error("the shell config's confirmed tool no longer needs confirmation")
	}
}

func TestLauncherAIPolicyLoadsTheMCPConfigFileWhenPresent(t *testing.T) {
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, mcp.Program)
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mcpDir, "config.yaml"), []byte("mcp:\n  deny:\n    groups: [secrets]\n  confirm: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(key string) string {
		switch key {
		case xdg.ConfigHomeEnv:
			return dir
		case "HOME":
			return dir
		default:
			return ""
		}
	}
	cfg := config.DefaultsMCP()
	cfg.Deny.Tools = append(cfg.Deny.Tools, "mail_delete")
	policy := launcherAIPolicy(cfg, env, nil)
	if policy.Settings.ToolAllowed("secrets.read") {
		t.Error("the MCP config file's denied group was allowed")
	}
	if !policy.Settings.ToolAllowed("mail_delete") {
		t.Error("the shell config leaked into a policy that has an MCP config file")
	}
	if len(policy.Settings.ConfirmPatterns()) != 0 {
		t.Errorf("confirm patterns = %v, want the file's empty list", slices.Clone(policy.Settings.ConfirmPatterns()))
	}
}

func TestLauncherAIPolicyFallsBackOnAMalformedMCPConfigFile(t *testing.T) {
	dir := t.TempDir()
	mcpDir := filepath.Join(dir, mcp.Program)
	if err := os.MkdirAll(mcpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mcpDir, "config.yaml"), []byte("mcp: [not a mapping]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := func(key string) string {
		if key == xdg.ConfigHomeEnv {
			return dir
		}
		return ""
	}
	cfg := config.DefaultsMCP()
	cfg.Deny.Tools = []string{"files.delete"}
	policy := launcherAIPolicy(cfg, env, nil)
	if policy.Settings.ToolAllowed("files.delete") {
		t.Error("a malformed MCP config file disabled the shell config's denials")
	}
	if !policy.Settings.NeedsConfirm("files.list") {
		t.Error("a malformed MCP config file lets a tool run without asking")
	}
}
