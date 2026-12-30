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

	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/programs"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/desktop/config"
)

const (
	// projectFile names the hooks of a project.
	projectFile = ".agents/hooks.json"

	// maxHooks is how many hooks a project, or the user, may name.
	maxHooks = 64

	defaultPatience = 30
	maxPatience     = 600
)

// entry is a hook as the file of a project has it.
type entry struct {
	Name string `json:"name,omitempty"`
	// Matcher is a regular expression that the whole name of the tool, or of
	// the kind of subagent, has to match.
	Matcher string `json:"matcher,omitempty"`
	// Command is the program and its arguments.
	Command []string `json:"command"`
	// Timeout is how many seconds it may take.
	Timeout int `json:"timeout,omitempty"`
}

// hook is one that the user or a project names.
type hook struct {
	entry
	event config.AgentHookEvent
	only  *regexp.Regexp
	// from is where it is named.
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

// load are the hooks in the file of a project at path. One that cannot be read is an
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
		Hooks map[string][]entry `json:"hooks"`
	}
	if err := programs.Strict(data, &held); err != nil {
		return nil, err
	}
	var out []hook
	for _, name := range slices.Sorted(maps.Keys(held.Hooks)) {
		all := held.Hooks[name]
		event := config.AgentHookEvent(name)
		if !slices.Contains(config.AgentHookEvents(), event) {
			return nil, fmt.Errorf("there is no event %q; the events are %v", name, config.AgentHookEvents())
		}
		for i, c := range all {
			h, err := c.hook(event)
			if err != nil {
				return nil, fmt.Errorf("hook %d of %s: %w", i+1, event, err)
			}
			out = append(out, h)
		}
	}
	if err := few(len(out)); err != nil {
		return nil, err
	}
	slices.SortStableFunc(out, func(a, b hook) int { return strings.Compare(string(a.event), string(b.event)) })
	return out, nil
}

func few(hooks int) error {
	if hooks > maxHooks {
		return fmt.Errorf("it names %d hooks, more than %d", hooks, maxHooks)
	}
	return nil
}

func (c entry) hook(event config.AgentHookEvent) (hook, error) {
	h := hook{entry: c, event: event}
	if err := programs.CheckCommand(c.Command); err != nil {
		return h, err
	}
	switch {
	case c.Timeout < 0 || c.Timeout > maxPatience:
		return h, fmt.Errorf("its timeout is not between 1 and %d seconds", maxPatience)
	case c.Matcher != "" && !matched(event):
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

// users are the hooks that the user named.
func users(own Own, place Place) ([]hook, error) {
	named, err := own()
	if err == nil {
		err = few(len(named))
	}
	if err != nil {
		return nil, fmt.Errorf("read your hooks: %w", err)
	}
	out := make([]hook, len(named))
	for i, n := range named {
		h, err := entry{Name: n.Name, Matcher: n.Matcher, Command: n.Command, Timeout: int(n.TimeoutSeconds)}.hook(n.Event)
		if err == nil {
			err = programs.CheckOwn(n.Command)
		}
		if err == nil {
			h.project, err = h.ofProject(place)
		}
		if err != nil {
			return nil, fmt.Errorf("read %s[%d]: %w", config.AgentHooksPath, i, err)
		}
		h.from = config.AgentHooksPath
		out[i] = h
	}
	return out, nil
}

// all are the hooks of the user and, where the project is trusted, its own, in
// the order they are named in.
func all(own Own, place Place) ([]hook, error) {
	out, err := users(own, place)
	if err != nil {
		return nil, err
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
