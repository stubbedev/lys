package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/lib/xdg"
	own "github.com/stubbedev/lys/mcp/identity"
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
	// Unread is why the saved settings could not be read, nil when they were.
	Unread error `yaml:"-"`
}

func DefaultSettings() Settings {
	c := config.DefaultsMCP().Confirm
	return Settings{Confirm: &c}
}

func (s Settings) ConfirmPatterns() []string {
	if s.Confirm == nil {
		return config.DefaultsMCP().Confirm
	}
	return slices.Clone(*s.Confirm)
}

const (
	ownDir   = own.Name
	shellDir = identity.Name

	explicitFile = "LYS_MCP_CONFIG"
)

// SettingsWatchPaths lists the files a running server watches for live
// settings changes.
func SettingsWatchPaths(getenv func(string) string) []string {
	if explicit := getenv(explicitFile); explicit != "" {
		return []string{explicit}
	}
	var paths []string
	for _, of := range []string{ownDir, shellDir} {
		if dir, ok := xdg.Env(getenv).ConfigDir(of); ok {
			paths = append(paths, settingsIn(dir)...)
		}
	}
	return paths
}

// settingsFile is a document whose key mcp has settings.
type settingsFile struct {
	path string
	// shared says that others keep their settings under other keys of it.
	shared bool
}

// read puts what the file sets onto s, and leaves the rest of it. A key that
// nobody reads is an error: it may have been to keep a tool off.
func (f settingsFile) read(s *Settings) error {
	data, err := os.ReadFile(f.path)
	if err != nil {
		return err
	}
	document := struct {
		MCP    *Settings      `yaml:"mcp"`
		Others map[string]any `yaml:",inline"`
	}{MCP: s}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&document); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read %s: %w", f.path, err)
	}
	if !f.shared && len(document.Others) > 0 {
		return fmt.Errorf("read %s: it has %q beside or instead of the key mcp, which all settings are under", f.path, slices.Sorted(maps.Keys(document.Others)))
	}
	return nil
}

// LoadSettings reads the saved settings and tells which file they are in,
// empty for none. They are what could be read, and Unread is what could not.
func LoadSettings(getenv func(string) string) (Settings, string) {
	s := DefaultSettings()
	if explicit := getenv(explicitFile); explicit != "" {
		s.Unread = settingsFile{path: explicit}.read(&s)
		return s, explicit
	}
	own, ok := xdg.Env(getenv).ConfigDir(ownDir)
	shell, _ := xdg.Env(getenv).ConfigDir(shellDir)
	if !ok {
		return s, ""
	}
	var problems []error
	read := func(f settingsFile) bool {
		err := f.read(&s)
		if errors.Is(err, os.ErrNotExist) {
			return false
		}
		problems = append(problems, err)
		return true
	}
	base := settingsFile{path: filepath.Join(own, configfile.Main)}
	if read(base) {
		read(settingsFile{path: filepath.Join(own, configfile.Runtime)})
	} else if base = (settingsFile{path: filepath.Join(shell, configfile.Main), shared: true}); !read(base) {
		base.path = ""
	}
	read(settingsFile{path: filepath.Join(shell, configfile.Runtime), shared: true})
	s.Unread = errors.Join(problems...)
	return s, base.path
}

// section is the part of the shell's settings that the policy is in.
const section = "mcp"

// outlastsChat reports a call that lets a client do more than the user allowed
// it: one that changes a setting of the policy, or puts a command in the
// settings that lys runs later.
func outlastsChat(tool string, args json.RawMessage) bool {
	switch tool {
	case "config_reset_all":
		return true
	case "config_set", "config_reset":
	default:
		return false
	}
	var setting struct {
		Path  string `json:"path"`
		Value string `json:"value"`
	}
	if json.Unmarshal(args, &setting) != nil {
		return true
	}
	top, _, _ := strings.Cut(setting.Path, ".")
	if named, err := config.DefaultSetting(top); err != nil || named.Path() == section {
		return true
	}
	if tool == "config_reset" {
		return false
	}
	executes, err := config.Executes(setting.Path, config.ParseSetting(setting.Path, setting.Value))
	return err != nil || executes
}

func matchPattern(name, pattern string) bool {
	return matchUnder(name, pattern, ".")
}

// matchUnder reports whether pattern is name, or takes all that begins with
// what stands before its separator.
func matchUnder(name, pattern, separator string) bool {
	if pattern == "*" || pattern == name {
		return true
	}
	prefix, ok := strings.CutSuffix(pattern, separator+"*")
	return ok && (name == prefix || strings.HasPrefix(name, prefix+separator))
}

func matchTool(tool, pattern string) bool {
	return matchPattern(tool, pattern) || matchUnder(tool, pattern, config.MCPNounSeparator)
}

func matchAnyTool(tool string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return matchTool(tool, pattern) })
}

func matchAny(name string, patterns []string) bool {
	for _, p := range patterns {
		if matchPattern(name, p) {
			return true
		}
	}
	return false
}

// partOf is the groups that a rule for another one denies too.
var partOf = map[string]string{
	"session": "power",
	"vpn":     "network",
	"wifi":    "network",
}

func (s Settings) GroupAllowed(group string) bool {
	whole, part := partOf[group]
	return !matchAny(group, s.Deny.Groups) && (!part || !matchAny(whole, s.Deny.Groups))
}

// groupOf is the group of a tool, or of the tools that a pattern takes.
func groupOf(tool string) string {
	if i := strings.IndexAny(tool, "."+config.MCPNounSeparator); i >= 0 {
		return tool[:i]
	}
	return tool
}

func (s Settings) ToolAllowed(tool string) bool {
	return s.GroupAllowed(groupOf(tool)) && !matchAnyTool(tool, s.Deny.Tools)
}

func (s Settings) NeedsConfirm(tool string) bool {
	return s.Unread != nil || matchAnyTool(tool, s.ConfirmPatterns())
}

// unheeded tells what of the settings has no effect on the groups and the
// tools there are, empty for nothing.
func (s Settings) unheeded(groups, tools []string) locale.Text {
	if s.Unread != nil {
		return locale.Because(locale.Key("mcp-policy-unread"), s.Unread)
	}
	var none []string
	byDefault := config.DefaultsMCP().Confirm
	for _, rules := range []struct {
		patterns, names []string
		match           func(name, pattern string) bool
	}{
		{s.Deny.Groups, groups, matchPattern},
		{s.Deny.Tools, tools, matchTool},
		{s.ConfirmPatterns(), tools, matchTool},
	} {
		for _, pattern := range rules.patterns {
			heeded := groupOf(pattern) == AgentGroup || slices.ContainsFunc(rules.names, func(name string) bool { return rules.match(name, pattern) })
			if !heeded && !slices.Contains(byDefault, pattern) {
				none = append(none, strconv.Quote(pattern))
			}
		}
	}
	if none == nil {
		return nil
	}
	return locale.Say("mcp-policy-unheeded", locale.Str("patterns", strings.Join(none, ", ")))
}
