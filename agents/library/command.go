package library

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	commands = "commands"
	// maxDepth is how deep below their directory commands are looked for.
	maxDepth = 4

	// everything stands for all that the user typed after a command.
	everything = "ARGUMENTS"
)

// placeholder is where a value goes in the text of a command.
var placeholder = regexp.MustCompile(`\$([A-Z][A-Z0-9_]*)\b`)

type commandSettings struct {
	Description string `yaml:"description"`
	Hint        words  `yaml:"argument-hint"`
}

// Commands are the commands there are and the skills that the user may run,
// with their texts.
func (l Library) Commands(p Project) ([]agentsapi.Command, error) {
	var out []agentsapi.Command
	add := func(c agentsapi.Command) {
		if !slices.ContainsFunc(out, func(o agentsapi.Command) bool { return o.ID == c.ID }) {
			out = append(out, c)
		}
	}
	err := l.each(p, commands, func(at source) error {
		whose := agentsapi.CommandOfUser
		if at.project {
			whose = agentsapi.CommandOfProject
		}
		found := 0
		err := fs.WalkDir(at.files, ".", func(name string, entry fs.DirEntry, err error) error {
			switch {
			case absent(err):
				return nil
			case err != nil:
				return err
			case entry.IsDir() && strings.Count(name, "/") >= maxDepth:
				return fs.SkipDir
			case entry.IsDir() || path.Ext(name) != extension:
				return nil
			}
			if found++; found > maxFound {
				return fmt.Errorf("it holds more than %d commands", maxFound)
			}
			add(at.command(whose, name))
			return nil
		})
		if err != nil {
			add(agentsapi.Command{ID: agentsapi.CommandID(whose + at.dir), Path: at.dir, Problem: err.Error()})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	all, err := l.Skills(p)
	if err != nil {
		return nil, err
	}
	for _, s := range all {
		if !s.ModelOnly {
			add(agentsapi.Command{
				ID: agentsapi.CommandID(agentsapi.CommandOfSkill + s.Name), Description: s.Description, Hint: s.Hint,
				Path: filepath.Join(s.Dir, SkillFile), Text: s.Text, Problem: s.Problem,
			})
		}
	}
	slices.SortStableFunc(out, func(a, b agentsapi.Command) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return out, nil
}

func (at source) command(whose, name string) agentsapi.Command {
	parts := strings.Split(strings.TrimSuffix(name, extension), "/")
	c := agentsapi.Command{ID: agentsapi.CommandID(whose + strings.Join(parts, ":")), Path: filepath.Join(at.dir, name)}
	var set commandSettings
	text, err := document(at.files, name, &set)
	switch {
	case err != nil:
		c.Problem = err.Error()
	case slices.ContainsFunc(parts, func(part string) bool { return !plain.MatchString(part) }):
		c.Problem = "its name is not made of letters, digits, points, - and _"
	case text == "":
		c.Problem = "it says nothing"
	}
	c.Description, c.Hint, c.Text, c.Values = line(set.Description, maxDescription), line(string(set.Hint), maxHint), text, values(text)
	return c
}

// values are the names of what text has to be given, in order.
func values(text string) []string {
	var out []string
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		if m[1] != everything && !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// Command is the command id; its error has the code CodeNotFound when there
// is none.
func (l Library) Command(p Project, id agentsapi.CommandID) (agentsapi.Command, error) {
	all, err := l.Commands(p)
	if err != nil {
		return agentsapi.Command{}, err
	}
	i := slices.IndexFunc(all, func(c agentsapi.Command) bool { return c.ID == id })
	if i < 0 {
		return agentsapi.Command{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no command %q", id)
	}
	return all[i], nil
}

// Say is what the user says by running a command.
func (l Library) Say(p Project, req agentsapi.RunCommand) (string, error) {
	c, err := l.Command(p, req.Command)
	if err != nil {
		return "", err
	}
	if c.Problem != "" {
		return "", agentsapi.Errorf(agentsapi.CodeInvalid, "the command %s cannot be run: %s", c.ID, c.Problem)
	}
	text, err := filled(c, req)
	if err != nil {
		return "", agentsapi.Errorf(agentsapi.CodeInvalid, "run %s: %v", c.ID, err)
	}
	if name, ok := strings.CutPrefix(string(c.ID), agentsapi.CommandOfSkill); ok {
		text = fmt.Sprintf("Use the skill %s, whose files are in %s:\n\n%s", name, filepath.Dir(c.Path), text)
	}
	return text, nil
}

// filled is the text of c with its values: those given by name, and the words
// of the arguments for the others in order, the last of which gets all that is
// left.
func filled(c agentsapi.Command, req agentsapi.RunCommand) (string, error) {
	for _, name := range slices.Sorted(maps.Keys(req.Values)) {
		if !slices.Contains(c.Values, name) {
			return "", fmt.Errorf("it takes no value %s", name)
		}
	}
	given, left := map[string]string{everything: strings.TrimSpace(req.Arguments)}, strings.TrimSpace(req.Arguments)
	maps.Copy(given, req.Values)
	missing := slices.DeleteFunc(slices.Clone(c.Values), func(name string) bool { return strings.TrimSpace(given[name]) != "" })
	for i, name := range missing {
		if left == "" {
			return "", errors.New("it needs " + strings.Join(missing[i:], ", "))
		}
		if given[name] = left; i == len(missing)-1 {
			left = ""
			break
		}
		word := strings.Fields(left)[0]
		given[name], left = word, strings.TrimSpace(left[len(word):])
	}
	whole := strings.Contains(c.Text, "$"+everything)
	text := placeholder.ReplaceAllStringFunc(c.Text, func(found string) string {
		name := found[1:]
		if name != everything && !slices.Contains(c.Values, name) {
			return found
		}
		return given[name]
	})
	if left != "" && !whole {
		text += "\n\nArguments: " + left
	}
	return text, nil
}
