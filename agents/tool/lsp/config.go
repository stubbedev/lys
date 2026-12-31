package lsp

import (
	"fmt"
	"strings"

	"github.com/stubbedev/lys/agents/programs"
	"github.com/stubbedev/lys/desktop/config"
)

// Own reads the servers of the user by their names, an error when not all of
// them are known. No project names one.
type Own func() (map[string]config.AgentLanguageServer, error)

// OwnOf reads them from settings.
func OwnOf(settings *config.Service) Own {
	return config.Whole(settings, config.AgentLanguageServersPath, func(c *config.Config) map[string]config.AgentLanguageServer { return c.Agents.LanguageServers })
}

// load are the servers of the user who has own, and those that lys knows and
// they did not replace.
func load(own Own) ([]programs.LanguageServer, error) {
	named, err := own()
	if err != nil {
		return nil, fmt.Errorf("read your language servers: %w", err)
	}
	return programs.LanguageServers(named)
}

// section is the part of settings at a path of names with points between them,
// all of them for "" and nil for one that is not there.
func section(settings map[string]any, path string) any {
	switch {
	case settings == nil:
		return nil
	case path == "":
		return settings
	}
	var at any = settings
	for name := range strings.SplitSeq(path, ".") {
		held, ok := at.(map[string]any)
		if !ok {
			return nil
		}
		if at, ok = held[name]; !ok {
			return nil
		}
	}
	return at
}
