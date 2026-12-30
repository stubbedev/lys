package lsp

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/programs"
	"github.com/stubbedev/lys/desktop/config"
)

// maxOwn is how many servers the user may name.
const maxOwn = 64

// Own reads the servers of the user by their names, an error when not all of
// them are known. No project names one.
type Own func() (map[string]config.AgentLanguageServer, error)

// OwnOf reads them from settings.
func OwnOf(settings *config.Service) Own {
	return config.Whole(settings, config.AgentLanguageServersPath, func(c *config.Config) map[string]config.AgentLanguageServer { return c.Agents.LanguageServers })
}

// load are the servers of the user who has own, and those that lys knows and
// they did not replace.
func load(own Own) ([]kind, error) {
	named, err := own()
	if err != nil {
		return nil, fmt.Errorf("read your language servers: %w", err)
	}
	if len(named) > maxOwn {
		return nil, fmt.Errorf("%s names %d servers, more than %d", config.AgentLanguageServersPath, len(named), maxOwn)
	}
	out, readBy := make([]kind, 0, len(named)+len(kinds)), map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(named)) {
		k, err := kindOfUser(name, named[name])
		if err := errors.Join(programs.CheckName(name), err); err != nil {
			return nil, fmt.Errorf("read %s.%s: %w", config.AgentLanguageServersPath, name, err)
		}
		for _, file := range slices.Sorted(maps.Keys(k.languages)) {
			if other, ok := readBy[file]; ok {
				return nil, fmt.Errorf("both %s and %s of %s read %s; leave it to one", other, name, config.AgentLanguageServersPath, file)
			}
			readBy[file] = name
		}
		out = append(out, k)
	}
	for _, k := range kinds {
		if _, replaced := named[k.name]; !replaced {
			out = append(out, k)
		}
	}
	return out, nil
}

// kindOfUser is the server c of the user, called name. Of one that lys knows
// what is left out stays as it is known.
func kindOfUser(name string, c config.AgentLanguageServer) (kind, error) {
	k := kind{name: name}
	if i := slices.IndexFunc(kinds, func(k kind) bool { return k.name == name }); i >= 0 {
		k = kinds[i]
	}
	k.own = true
	if c.Command != nil {
		k.command = c.Command
	}
	if c.Languages != nil {
		k.languages = make(map[string]string, len(c.Languages))
		for file, id := range c.Languages {
			if file == "" || id == "" || strings.ContainsRune(file, filepath.Separator) {
				return k, fmt.Errorf("%q: %q is no ending or name of a file with its language", file, id)
			}
			k.languages[lookedUp(file)] = id
		}
	}
	if c.Roots != nil {
		for _, file := range c.Roots {
			if !filepath.IsLocal(file) {
				return k, fmt.Errorf("the root %q is no file in a project", file)
			}
		}
		k.roots, k.steers = c.Roots, slices.Concat(k.steers, c.Roots)
	}
	if c.Options != nil {
		k.options = c.Options
	}
	if c.Settings != nil {
		k.settings = c.Settings
	}
	if len(k.languages) == 0 {
		return k, errors.New("it reads no languages")
	}
	if err := programs.CheckCommand(k.command); err != nil {
		return k, err
	}
	return k, programs.CheckOwn(k.command)
}

// lookedUp is file as it is looked up: an ending in small letters, or a whole
// name.
func lookedUp(file string) string {
	if strings.HasPrefix(file, ".") && strings.Count(file, ".") == 1 {
		return strings.ToLower(file)
	}
	return file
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
