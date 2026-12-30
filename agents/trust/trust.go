// Package trust tells what a project would have the agents run or go by, so
// that the user can read it before they trust the project. Nothing here starts
// anything.
package trust

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool/mcpserver"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// texts is what the user consents to with all that a project has the
	// agents told.
	texts = "texts"
	// maxTold is how many bytes are told of all that a project brings. What
	// goes beyond is told of by name.
	maxTold = 1 << 20
)

// Own is what the user has of what a project may bring too.
type Own struct {
	Hooks   hook.Own
	Servers mcpserver.Own
}

// OwnOf reads it from settings.
func OwnOf(settings *config.Service) Own {
	return Own{hook.OwnOf(settings), mcpserver.OwnOf(settings)}
}

// Brought is what the project at root brings, whose commands run with environ,
// beside what the user of env has by themselves.
func Brought(env xdg.Env, own Own, root string, environ []string) ([]steer.Brought, error) {
	var out []steer.Brought
	hooks, some, err := hook.New(own.Hooks).Brought(root, environ)
	if err != nil {
		return nil, err
	}
	if some {
		out = append(out, hooks)
	}
	servers, err := mcpserver.Brought(own.Servers, root)
	if err != nil {
		return nil, err
	}
	out = append(out, servers...)
	told, some, err := toldBy(library.New(env), root)
	if err != nil {
		return nil, err
	}
	if some {
		out = append(out, told)
	}
	left := maxTold
	for _, one := range out {
		for i := range one.Things {
			if left -= len(one.Things[i].Text); left < 0 {
				one.Things[i].Text = ""
			}
		}
	}
	return out, nil
}

// toldBy is what the project at root has the agents told: its commands, its
// skills and its kinds of agents. It is false for none.
func toldBy(held library.Library, root string) (steer.Brought, bool, error) {
	p := library.Project{Root: root, Trusted: true}
	commands, err := held.Commands(p)
	skills, inSkills := held.Skills(p)
	agents, inAgents := held.Agents(p)
	if err := errors.Join(err, inSkills, inAgents); err != nil {
		return steer.Brought{}, false, err
	}
	out := steer.Brought{To: texts}
	add := func(kind agentsapi.BroughtKind, name, path, description, text, problem string) {
		out.Things = append(out.Things, agentsapi.Brought{
			Kind: kind, Name: name, Path: path, Text: strings.TrimSpace(description + "\n\n" + text), Problem: problem,
		})
	}
	for _, c := range commands {
		if name, theirs := strings.CutPrefix(string(c.ID), agentsapi.CommandOfProject); theirs {
			add(agentsapi.BroughtCommand, name, c.Path, c.Description, c.Text, c.Problem)
		}
	}
	for _, s := range skills {
		if s.Project {
			add(agentsapi.BroughtSkill, s.Name, filepath.Join(s.Dir, library.SkillFile), s.Description, s.Text, s.Problem)
		}
	}
	for _, a := range agents {
		if a.Project {
			add(agentsapi.BroughtAgent, a.Name, a.Path, a.Description, a.Prompt, a.Problem)
		}
	}
	if len(out.Things) == 0 {
		return out, false, nil
	}
	var paths []string
	named := make([][2]string, len(out.Things))
	for i, one := range out.Things {
		named[i] = [2]string{one.Path, one.Problem}
		if one.Problem == "" {
			paths = append(paths, one.Path)
		}
	}
	text, err := json.Marshal(named)
	if err != nil {
		return out, false, err
	}
	out.Digest, err = steer.Digest(string(text), paths)
	return out, true, err
}
