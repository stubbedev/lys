package hook

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/programs"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// file, below the user's configuration, and projectFile, in a project,
	// name the hooks.
	file        = "hooks.json"
	projectFile = ".agents/" + file

	// maxHooks is how many hooks one file may name.
	maxHooks = 64

	defaultPatience = 30
	maxPatience     = 600
)

// config is a hook as its file has it.
type config struct {
	Name string `json:"name,omitempty"`
	// Matcher is a regular expression that the whole name of the tool, or of
	// the kind of subagent, has to match.
	Matcher string `json:"matcher,omitempty"`
	// Command is the program and its arguments.
	Command []string `json:"command"`
	// Timeout is how many seconds it may take.
	Timeout int `json:"timeout,omitempty"`
}

// hook is one that a file names.
type hook struct {
	config
	event Event
	only  *regexp.Regexp
	// from is the file that names it.
	from string
	// project is one that the project brings, or that runs something of it.
	project bool
}

func (h hook) name() string {
	if h.Name != "" {
		return h.Name
	}
	return filepath.Base(h.Command[0])
}

func (h hook) patience() time.Duration { return time.Duration(h.Timeout) * time.Second }

// load are the hooks in the file at path. One that cannot be read is an
// error: what it was to refuse would pass otherwise.
func load(path string) ([]hook, error) {
	data, err := programs.Read(path)
	if data == nil && err == nil {
		return nil, nil
	}
	var out []hook
	if err == nil {
		out, err = parse(data)
	}
	if err != nil {
		return nil, fmt.Errorf("read the hooks in %s: %w", path, err)
	}
	for i := range out {
		out[i].from = path
	}
	return out, nil
}

func parse(data []byte) ([]hook, error) {
	var held struct {
		Hooks map[string][]config `json:"hooks"`
	}
	if err := programs.Strict(data, &held); err != nil {
		return nil, err
	}
	var out []hook
	for _, name := range slices.Sorted(maps.Keys(held.Hooks)) {
		all := held.Hooks[name]
		event := Event(name)
		if !slices.Contains(Events(), event) {
			return nil, fmt.Errorf("there is no event %q; the events are %v", name, Events())
		}
		for i, c := range all {
			h, err := c.hook(event)
			if err != nil {
				return nil, fmt.Errorf("hook %d of %s: %w", i+1, event, err)
			}
			out = append(out, h)
		}
	}
	if len(out) > maxHooks {
		return nil, fmt.Errorf("it names %d hooks, more than %d", len(out), maxHooks)
	}
	slices.SortStableFunc(out, func(a, b hook) int { return strings.Compare(string(a.event), string(b.event)) })
	return out, nil
}

func (c config) hook(event Event) (hook, error) {
	h := hook{config: c, event: event}
	if err := programs.CheckCommand(c.Command); err != nil {
		return h, err
	}
	switch {
	case c.Timeout < 0 || c.Timeout > maxPatience:
		return h, fmt.Errorf("its timeout is not between 1 and %d seconds", maxPatience)
	case c.Matcher != "" && !event.matches():
		return h, errors.New("nothing of this event is matched")
	}
	if h.Timeout == 0 {
		h.Timeout = defaultPatience
	}
	var err error
	if c.Matcher != "" {
		h.only, err = regexp.Compile("^(?:" + c.Matcher + ")$")
	}
	return h, err
}

// all are the hooks of the user of env and, where the project is trusted, its
// own, in the order their files have.
func all(env xdg.Env, place Place) ([]hook, error) {
	var out []hook
	if dir, ok := env.ConfigDir(agentsapi.Program); ok {
		path := filepath.Join(dir, file)
		own, err := load(path)
		if err != nil {
			return nil, err
		}
		for _, h := range own {
			if err := programs.CheckOwn(h.Command); err != nil {
				return nil, fmt.Errorf("read the hooks in %s: %s: %w", path, h.name(), err)
			}
			if h.project, err = h.ofProject(place); err != nil {
				return nil, err
			}
			out = append(out, h)
		}
	}
	if !place.Trusted() {
		return out, nil
	}
	theirs, err := load(filepath.Join(place.Root, projectFile))
	for _, h := range theirs {
		h.project = true
		out = append(out, h)
	}
	return out, err
}

// ofProject reports a hook of the user that runs something the project
// brings.
func (h hook) ofProject(place Place) (bool, error) {
	paths := steer.Named(place.Root, h.Command)
	if program, err := process.Find(h.Command[0], place.Root, place.Environ); err == nil {
		paths = append(paths, program)
	}
	for _, path := range paths {
		if of, err := steer.OfProject(place.Root, path); of || err != nil {
			return of, err
		}
	}
	return false, nil
}
