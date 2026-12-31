package programs

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
)

// CheckMCPServers refuses servers of the user among which one cannot be.
func CheckMCPServers(named map[string]config.AgentMCPServer) error {
	if err := Few("servers", len(named)); err != nil {
		return err
	}
	names := slices.Sorted(maps.Keys(named))
	for _, name := range names {
		err := CheckName(name)
		if len(named[name].Command) > 0 && named[name].URL != "" {
			err = errors.Join(err, errors.New("it has a command and a url; a server has one of them"))
		}
		if err != nil {
			return fmt.Errorf("%s.%s: %w", config.AgentMCPServersPath, name, err)
		}
	}
	return ApartInRules(names)
}

// ApartInRules refuses MCP servers of which a rule means two.
func ApartInRules(names []string) error {
	byRule := make(map[string]string, len(names))
	for _, name := range names {
		rule := RulePart(name)
		if other, ok := byRule[rule]; ok {
			return fmt.Errorf("the MCP servers %q and %q are the same to a rule; rename one", other, name)
		}
		byRule[rule] = name
	}
	return nil
}

// RulePart is the name of an MCP server in a rule, where _ is what parts the
// server from its tool.
func RulePart(name string) string { return strings.ReplaceAll(strings.ToLower(name), "_", "-") }
