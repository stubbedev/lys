package mcp

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/desktop/config"
)

// Settings is the user's rules for the tools.
type Settings struct {
	config.MCPConfig

	// Unread is why the saved rules are not all in effect, nil when they are.
	Unread error
}

// DefaultSettings is the rules of a user who saved none.
func DefaultSettings() Settings { return Settings{MCPConfig: config.DefaultsMCP()} }

// SettingsOf is the rules in the configuration, as they are now.
func SettingsOf(saved *config.Service) Settings {
	rules := saved.Config().MCP
	return Settings{MCPConfig: rules, Unread: errors.Join(saved.Unread(config.MCPPath), rules.Check())}
}

// policySections are what decides on what an assistant or an agent may do.
var policySections = []string{config.MCPPath, config.AgentsPath}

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
	if named, err := config.DefaultSetting(top); err != nil || slices.Contains(policySections, named.Path()) {
		return true
	}
	if tool == "config_reset" {
		return false
	}
	executes, err := config.Executes(setting.Path, config.ParseSetting(setting.Path, setting.Value))
	return err != nil || executes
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

func matchPattern(name, pattern string) bool { return matchUnder(name, pattern, ".") }

func matchTool(tool, pattern string) bool {
	return matchUnder(tool, pattern, config.MCPNounSeparator)
}

func matchAnyTool(tool string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return matchTool(tool, pattern) })
}

func matchAny(name string, patterns []string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool { return matchPattern(name, pattern) })
}

// groupOf is the group of a tool, or of the tools that a pattern takes.
func groupOf(tool string) string {
	group, _, _ := strings.Cut(tool, config.MCPNounSeparator)
	return group
}

func (s Settings) ToolAllowed(tool string) bool { return !matchAnyTool(tool, s.DenyTools) }

func (s Settings) NeedsConfirm(tool string) bool {
	return s.Unread != nil || matchAnyTool(tool, s.Confirm)
}

// unheeded tells what of the settings has no effect on the tools there are,
// empty for nothing.
func (s Settings) unheeded(tools []string) locale.Text {
	if s.Unread != nil {
		return locale.Because(locale.Key("mcp-policy-unread"), s.Unread)
	}
	var none []string
	byDefault := config.DefaultsMCP().Confirm
	for _, pattern := range slices.Concat(s.DenyTools, s.Confirm) {
		heeded := groupOf(pattern) == AgentGroup || slices.ContainsFunc(tools, func(tool string) bool { return matchTool(tool, pattern) })
		if !heeded && !slices.Contains(byDefault, pattern) {
			none = append(none, strconv.Quote(pattern))
		}
	}
	if none == nil {
		return nil
	}
	return locale.Say("mcp-policy-unheeded", locale.Str("patterns", strings.Join(none, ", ")))
}
