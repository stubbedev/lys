package config

import (
	"strings"
	"testing"
)

func TestValidateMCPPattern(t *testing.T) {
	for kind, entries := range map[string][]string{
		"group":   {"secrets", "power.*", "*"},
		"tool":    {"mail.delete", "power.*", "tray_*", "*"},
		"account": {"private", "work.*", "*"},
		"folder":  {"Spam", "[Gmail]/Spam", "Archive.*", "*"},
		"app":     {"org.gnome.Terminal", "org.gnome.*", "*"},
		"confirm": {"mail.send", "power.*", "tray_*", "*"},
		"path":    {"~/.ssh", "/home/me/Documents/taxes", "relative/path", "~/My Files"},
	} {
		for _, entry := range entries {
			if err := ValidateMCPPattern(kind, entry); err != nil {
				t.Errorf("%s %q: %v", kind, entry, err)
			}
		}
	}
	for kind, entries := range map[string][]string{
		"group":   {"", " secret", "se*crets", "power.**", "tray_*"},
		"tool":    {"has space", "mail.**", "_*", "tr*y_*"},
		"account": {"bad account"},
		"folder":  {"line\nbreak"},
		"app":     {"org.gnome.*x"},
		"confirm": {" mail.send"},
		"path":    {"*.ssh", "~/sec*ret"},
	} {
		for _, entry := range entries {
			if err := ValidateMCPPattern(kind, entry); err == nil {
				t.Errorf("%s %q was accepted", kind, entry)
			}
		}
	}
}

func TestMCPConfigValidateChecksEveryArea(t *testing.T) {
	cfg := DefaultsMCP()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("defaults invalid: %v", err)
	}
	cfg.Files.Paths.Deny = []string{"~/.ssh*"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("a wildcard in a file path was accepted")
	}
	cfg = DefaultsMCP()
	cfg.Mail.Folders.Deny = []string{"bad folder\n"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "folder") {
		t.Fatalf("folder validation = %v", err)
	}
}
