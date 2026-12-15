package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type DenySettings struct {
	Groups []string `yaml:"groups"`
	Tools  []string `yaml:"tools"`
}

type ListDeny struct {
	Deny []string `yaml:"deny"`
}

type MailSettings struct {
	Accounts ListDeny `yaml:"accounts"`
	Folders  ListDeny `yaml:"folders"`
}

type FilesSettings struct {
	Paths ListDeny `yaml:"paths"`
}

type Settings struct {
	Deny    DenySettings  `yaml:"deny"`
	Mail    MailSettings  `yaml:"mail"`
	Files   FilesSettings `yaml:"files"`
	Apps    ListDeny      `yaml:"apps"`
	Confirm *[]string     `yaml:"confirm"`
}

var defaultConfirm = []string{
	"mail.send",
	"mail.delete",
	"power.shutdown",
	"power.reboot",
	"power.logout",
	"power.suspend",
	"secrets.read",
	"secrets.vault_field",
}

func DefaultSettings() Settings {
	c := slices.Clone(defaultConfirm)
	return Settings{Confirm: &c}
}

func (s Settings) ConfirmPatterns() []string {
	if s.Confirm == nil {
		return slices.Clone(defaultConfirm)
	}
	return slices.Clone(*s.Confirm)
}

type rawSettings struct {
	Deny    DenySettings  `yaml:"deny"`
	Mail    MailSettings  `yaml:"mail"`
	Files   FilesSettings `yaml:"files"`
	Apps    ListDeny      `yaml:"apps"`
	Confirm *[]string     `yaml:"confirm"`
}

func DecodeSettings(data []byte) (Settings, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return DefaultSettings(), err
	}
	if len(node.Content) == 0 {
		return DefaultSettings(), nil
	}
	root := node.Content[0]
	if root.Kind != yaml.MappingNode {
		return DefaultSettings(), errors.New("mcp settings: expected a mapping")
	}
	target := root
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "mcp" && root.Content[i+1].Kind == yaml.MappingNode {
			target = root.Content[i+1]
			break
		}
	}
	var raw rawSettings
	if err := target.Decode(&raw); err != nil {
		return DefaultSettings(), err
	}
	return Settings{
		Deny:    raw.Deny,
		Mail:    raw.Mail,
		Files:   raw.Files,
		Apps:    raw.Apps,
		Confirm: raw.Confirm,
	}, nil
}

func ConfigDir(getenv func(string) string) string {
	home := getenv("HOME")
	if dir := getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return dir
	}
	if filepath.IsAbs(home) {
		return filepath.Join(home, ".config")
	}
	return ""
}

func LoadSettingsFile(path string) (Settings, error) {
	data, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return DefaultSettings(), err
	}
	return DecodeSettings(data)
}

func SettingsPaths(getenv func(string) string) []string {
	dir := ConfigDir(getenv)
	if dir == "" {
		return nil
	}
	return []string{
		filepath.Join(dir, "lys-mcp", "config.yaml"),
		filepath.Join(dir, "lys-shell", "config.yaml"),
	}
}

func LoadSettings(getenv func(string) string) (Settings, string, error) {
	if explicit := getenv("LYS_MCP_CONFIG"); explicit != "" {
		s, err := LoadSettingsFile(explicit)
		return s, explicit, err
	}
	for _, path := range SettingsPaths(getenv) {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		s, err := LoadSettingsFile(path)
		if path == filepath.Join(ConfigDir(getenv), "lys-mcp", "config.yaml") {
			return s, path, err
		}
		if err != nil {
			return DefaultSettings(), path, err
		}
		return s, path, nil
	}
	return DefaultSettings(), "", nil
}

func matchPattern(name, pattern string) bool {
	if pattern == "*" || pattern == name {
		return true
	}
	if prefix, ok := strings.CutSuffix(pattern, ".*"); ok {
		return name == prefix || strings.HasPrefix(name, prefix+".")
	}
	return false
}

func matchAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if matchPattern(name, p) {
			return true
		}
	}
	return false
}

func (s Settings) GroupAllowed(group string) bool {
	return !matchAny(group, s.Deny.Groups)
}

func (s Settings) ToolAllowed(tool string) bool {
	group, _, _ := strings.Cut(tool, ".")
	if group != "" && !s.GroupAllowed(group) {
		return false
	}
	return !matchAny(tool, s.Deny.Tools)
}

func (s Settings) NeedsConfirm(tool string) bool {
	return matchAny(tool, s.ConfirmPatterns())
}
