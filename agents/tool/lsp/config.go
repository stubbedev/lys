package lsp

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/programs"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// userFile, below the user's configuration, names the servers of the user.
	// No project has such a file.
	userFile = "lsp.json"
	// maxOwn is how many it may name.
	maxOwn = 64
)

// entry is a server as the file of the user has it. Of one that lys knows
// what is left out stays as it is known.
type entry struct {
	// Command is the program and its arguments.
	Command []string `json:"command,omitempty"`
	// Languages are the ids of the languages it reads, by the ending or the
	// whole name of their files.
	Languages map[string]string `json:"languages,omitempty"`
	// Roots are the files that a project of it has at its top. A change of one
	// is asked about.
	Roots []string `json:"roots,omitempty"`
	// Options are sent as it starts, Settings once it has, by their sections.
	Options  map[string]any `json:"options,omitempty"`
	Settings map[string]any `json:"settings,omitempty"`
}

// load are the servers for the user of env: their own first, and those that
// lys knows and they did not replace.
func load(env xdg.Env) ([]kind, error) {
	dir, ok := env.ConfigDir(agentsapi.Program)
	if !ok {
		return kinds, nil
	}
	path := filepath.Join(dir, userFile)
	data, err := programs.Read(path)
	if data == nil && err == nil {
		return kinds, nil
	}
	var own []kind
	if err == nil {
		own, err = parse(data)
	}
	if err != nil {
		return nil, fmt.Errorf("read the language servers in %s: %w", path, err)
	}
	for _, k := range kinds {
		if !slices.ContainsFunc(own, func(o kind) bool { return o.name == k.name }) {
			own = append(own, k)
		}
	}
	return own, nil
}

func parse(data []byte) ([]kind, error) {
	var held struct {
		Servers map[string]entry `json:"servers"`
	}
	if err := programs.Strict(data, &held); err != nil {
		return nil, err
	}
	if len(held.Servers) > maxOwn {
		return nil, fmt.Errorf("it names %d servers, more than %d", len(held.Servers), maxOwn)
	}
	out, readBy := make([]kind, 0, len(held.Servers)+len(kinds)), map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(held.Servers)) {
		if err := programs.CheckName(name); err != nil {
			return nil, err
		}
		k, err := held.Servers[name].kind(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, file := range slices.Sorted(maps.Keys(k.languages)) {
			if other, ok := readBy[file]; ok {
				return nil, fmt.Errorf("both %s and %s read %s; leave it to one", other, name, file)
			}
			readBy[file] = name
		}
		out = append(out, k)
	}
	return out, nil
}

// kind is the server c, called name.
func (c entry) kind(name string) (kind, error) {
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
