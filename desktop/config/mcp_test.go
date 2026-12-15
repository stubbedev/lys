package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMCPConfigDefaultsAndDecode(t *testing.T) {
	def := DefaultsMCP()
	if len(def.Confirm) != 8 || len(def.Deny.Groups) != 0 || len(def.Mail.Folders.Deny) != 0 || len(def.Files.Paths.Deny) != 0 {
		t.Fatalf("defaults = %+v", def)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	body := "mcp:\n  deny:\n    groups: [secrets]\n    tools: [mail.delete]\n  mail:\n    accounts:\n      deny: [private]\n    folders:\n      deny: [Spam]\n  files:\n    paths:\n      deny: [~/.ssh]\n  apps:\n    deny: [org.gnome.Terminal]\n  confirm: []\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.MCP.Deny.Groups; len(got) != 1 || got[0] != "secrets" {
		t.Fatalf("deny groups = %v", got)
	}
	if got := cfg.MCP.Deny.Tools; len(got) != 1 || got[0] != "mail.delete" {
		t.Fatalf("deny tools = %v", got)
	}
	if got := cfg.MCP.Mail.Accounts.Deny; len(got) != 1 || got[0] != "private" {
		t.Fatalf("mail accounts = %v", got)
	}
	if got := cfg.MCP.Mail.Folders.Deny; len(got) != 1 || got[0] != "Spam" {
		t.Fatalf("mail folders = %v", got)
	}
	if got := cfg.MCP.Files.Paths.Deny; len(got) != 1 || got[0] != "~/.ssh" {
		t.Fatalf("file paths = %v", got)
	}
	if got := cfg.MCP.Apps.Deny; len(got) != 1 || got[0] != "org.gnome.Terminal" {
		t.Fatalf("apps = %v", got)
	}
	if len(cfg.MCP.Confirm) != 0 {
		t.Fatalf("confirm = %v, want empty", cfg.MCP.Confirm)
	}
}
