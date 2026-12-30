package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// file, below the user's configuration, and projectFile, in a project,
	// name the hooks.
	file        = "hooks.json"
	projectFile = ".agents/" + file

	maxConfig = 1 << 20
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
	in, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the hooks: %w", err)
	}
	defer func() { _ = in.Close() }()
	data, err := io.ReadAll(io.LimitReader(in, maxConfig+1))
	if err == nil && len(data) > maxConfig {
		err = fmt.Errorf("it is larger than %d bytes", maxConfig)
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
	if err := strict(data, &held); err != nil {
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

// strict reads data that has nothing in it that into does not take.
func strict(data []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("something follows the object")
	}
	return nil
}

func (c config) hook(event Event) (hook, error) {
	h := hook{config: c, event: event}
	switch {
	case len(c.Command) == 0 || c.Command[0] == "":
		return h, errors.New("it has no command, which is a list of a program and its arguments")
	case slices.ContainsFunc(c.Command, func(word string) bool { return strings.ContainsRune(word, 0) }):
		return h, errors.New("its command holds a zero byte")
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
			if program := h.Command[0]; strings.Contains(program, "/") && !filepath.IsAbs(program) {
				return nil, fmt.Errorf("read the hooks in %s: %s: write %s from the root of the file system", path, h.name(), program)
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
