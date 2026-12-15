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
	mcp, err := settingsNode(data)
	if err != nil {
		return DefaultSettings(), err
	}
	if mcp == nil {
		return DefaultSettings(), nil
	}
	var raw rawSettings
	if err := mcp.Decode(&raw); err != nil {
		return DefaultSettings(), err
	}
	return Settings(raw), nil
}

func settingsNode(data []byte) (*yaml.Node, error) {
	var node yaml.Node
	if err := yaml.Unmarshal(data, &node); err != nil {
		return nil, err
	}
	if len(node.Content) == 0 {
		return nil, nil
	}
	root := node.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("mcp settings: expected a mapping")
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "mcp" {
			if root.Content[i+1].Kind != yaml.MappingNode {
				return nil, errors.New("mcp settings: mcp is not a mapping")
			}
			return root.Content[i+1], nil
		}
	}
	return nil, nil
}

func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func decodeStrings(n *yaml.Node) ([]string, error) {
	if n == nil {
		return nil, nil
	}
	var out []string
	if err := n.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// DecodeSettingsOverlay applies the mcp keys present in a runtime.yaml-style
// document on top of base, keeping the keys it leaves out.
func DecodeSettingsOverlay(base Settings, data []byte) (Settings, error) {
	mcp, err := settingsNode(data)
	if err != nil || mcp == nil {
		return base, err
	}
	s := Settings{
		Deny: DenySettings{Groups: slices.Clone(base.Deny.Groups), Tools: slices.Clone(base.Deny.Tools)},
		Mail: MailSettings{
			Accounts: ListDeny{Deny: slices.Clone(base.Mail.Accounts.Deny)},
			Folders:  ListDeny{Deny: slices.Clone(base.Mail.Folders.Deny)},
		},
		Files: FilesSettings{Paths: ListDeny{Deny: slices.Clone(base.Files.Paths.Deny)}},
		Apps:  ListDeny{Deny: slices.Clone(base.Apps.Deny)},
	}
	if base.Confirm != nil {
		c := slices.Clone(*base.Confirm)
		s.Confirm = &c
	}
	if deny := mappingValue(mcp, "deny"); deny != nil {
		if deny.Kind != yaml.MappingNode {
			return base, errors.New("mcp settings: deny is not a mapping")
		}
		if n := mappingValue(deny, "groups"); n != nil {
			if s.Deny.Groups, err = decodeStrings(n); err != nil {
				return base, err
			}
		}
		if n := mappingValue(deny, "tools"); n != nil {
			if s.Deny.Tools, err = decodeStrings(n); err != nil {
				return base, err
			}
		}
	}
	if mail := mappingValue(mcp, "mail"); mail != nil {
		if mail.Kind != yaml.MappingNode {
			return base, errors.New("mcp settings: mail is not a mapping")
		}
		if accounts := mappingValue(mail, "accounts"); accounts != nil {
			if n := mappingValue(accounts, "deny"); n != nil {
				if s.Mail.Accounts.Deny, err = decodeStrings(n); err != nil {
					return base, err
				}
			}
		}
		if folders := mappingValue(mail, "folders"); folders != nil {
			if n := mappingValue(folders, "deny"); n != nil {
				if s.Mail.Folders.Deny, err = decodeStrings(n); err != nil {
					return base, err
				}
			}
		}
	}
	if files := mappingValue(mcp, "files"); files != nil {
		if files.Kind != yaml.MappingNode {
			return base, errors.New("mcp settings: files is not a mapping")
		}
		if paths := mappingValue(files, "paths"); paths != nil {
			if n := mappingValue(paths, "deny"); n != nil {
				if s.Files.Paths.Deny, err = decodeStrings(n); err != nil {
					return base, err
				}
			}
		}
	}
	if apps := mappingValue(mcp, "apps"); apps != nil {
		if n := mappingValue(apps, "deny"); n != nil {
			if s.Apps.Deny, err = decodeStrings(n); err != nil {
				return base, err
			}
		}
	}
	if n := mappingValue(mcp, "confirm"); n != nil {
		c, err := decodeStrings(n)
		if err != nil {
			return base, err
		}
		if c == nil {
			c = []string{}
		}
		s.Confirm = &c
	}
	return s, nil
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

func overlayPath(path string) string {
	return filepath.Join(filepath.Dir(path), "runtime.yaml")
}

func shellRuntimePath(getenv func(string) string) string {
	dir := ConfigDir(getenv)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "lys-shell", "runtime.yaml")
}

// SettingsWatchPaths lists the files a running server watches for live
// settings changes: the mcp config candidates and their runtime overlays.
func SettingsWatchPaths(getenv func(string) string) []string {
	if explicit := getenv("LYS_MCP_CONFIG"); explicit != "" {
		return []string{explicit}
	}
	dir := ConfigDir(getenv)
	if dir == "" {
		return nil
	}
	return []string{
		filepath.Join(dir, "lys-mcp", "config.yaml"),
		filepath.Join(dir, "lys-mcp", "runtime.yaml"),
		filepath.Join(dir, "lys-shell", "config.yaml"),
		filepath.Join(dir, "lys-shell", "runtime.yaml"),
	}
}

func applyOverlay(s Settings, path string) (Settings, error) {
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path) //nolint:gosec
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return DecodeSettingsOverlay(s, data)
}

func LoadSettings(getenv func(string) string) (Settings, string, error) {
	if explicit := getenv("LYS_MCP_CONFIG"); explicit != "" {
		s, err := LoadSettingsFile(explicit)
		return s, explicit, err
	}
	s := DefaultSettings()
	base := ""
	for _, path := range SettingsPaths(getenv) {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		base = path
		loaded, err := LoadSettingsFile(path)
		if err != nil {
			return DefaultSettings(), path, err
		}
		s = loaded
		break
	}
	overlays := []string{}
	if base != "" {
		overlays = append(overlays, overlayPath(base))
	}
	if shellOverlay := shellRuntimePath(getenv); shellOverlay != "" && !slices.Contains(overlays, shellOverlay) {
		overlays = append(overlays, shellOverlay)
	}
	for _, path := range overlays {
		var err error
		if s, err = applyOverlay(s, path); err != nil {
			return DefaultSettings(), base, err
		}
	}
	return s, base, nil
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
