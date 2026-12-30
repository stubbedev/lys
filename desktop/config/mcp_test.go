package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestTheMCPSection(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "config.yaml", `mcp:
  deny-tools: [secret_*, mail_delete]
  deny-apps: [org.gnome.Terminal]
  deny-paths: [~/.ssh]
  deny-mail-accounts: [private]
  deny-mail-folders: [Spam]
  confirm: []
`)
	want := MCPConfig{
		DenyTools: []string{"secret_*", "mail_delete"}, DenyApps: []string{"org.gnome.Terminal"}, DenyPaths: []string{"~/.ssh"},
		DenyMailAccounts: []string{"private"}, DenyMailFolders: []string{"Spam"}, Confirm: []string{},
	}
	if got := Load(dir, DiscardDiagnostics).Config().MCP; !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
}

func TestHowAnMCPRuleIsWritten(t *testing.T) {
	for rule, entries := range map[MCPRule]struct{ right, wrong []string }{
		MCPTool:        {[]string{"mail_delete", "tray_*", "*"}, []string{"", "has space", "power.*", "mail_**", "_*", "tr*y_*", " mail_send"}},
		MCPApp:         {[]string{"org.gnome.Terminal", "org.gnome.*", "*"}, []string{"org.gnome.*x", "a b"}},
		MCPMailAccount: {[]string{"private", "work.*", "*"}, []string{"bad account"}},
		MCPMailFolder:  {[]string{"Spam", "[Gmail]/All Mail", "Archive.*", "*"}, []string{"line\nbreak", ""}},
		MCPFile:        {[]string{"~/.ssh", "/home/me/taxes", "relative/path", "~/My Files"}, []string{"*", "*.ssh", "~/sec*ret"}},
	} {
		for _, entry := range entries.right {
			if err := rule.Check(entry); err != nil {
				t.Errorf("%d %q: %v", rule, entry, err)
			}
		}
		for _, entry := range entries.wrong {
			if err := rule.Check(entry); err == nil {
				t.Errorf("%d %q was accepted", rule, entry)
			}
		}
	}
}

func TestEveryListOfMCPRulesIsChecked(t *testing.T) {
	if err := DefaultsMCP().Check(); err != nil {
		t.Fatalf("the defaults: %v", err)
	}
	for _, f := range fieldsOf(typeOf[MCPConfig]()) {
		cfg := DefaultsMCP()
		reflect.ValueOf(&cfg).Elem().FieldByIndex(f.index).Set(reflect.ValueOf([]string{"bad\n"}))
		if err := cfg.Check(); err == nil || !strings.Contains(err.Error(), "mcp."+f.key) {
			t.Errorf("%s: %v", f.key, err)
		}
	}
}
