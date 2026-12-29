package library

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	skills = "skills"
	// SkillFile is what makes a directory a skill.
	SkillFile = "SKILL.md"
)

// Skill tells how a kind of task is done, with files beside it.
type Skill struct {
	Name        string
	Description string
	// Hint tells which arguments it takes.
	Hint string
	// Dir is where its files are.
	Dir string
	// Project is one that the project brings, not the user.
	Project bool
	// UserOnly is one that the model is not offered, and ModelOnly one that
	// the user is not.
	UserOnly, ModelOnly bool
	Text                string
	// Problem is why it cannot be used, "" when it can.
	Problem string
}

type skillSettings struct {
	Name          string `yaml:"name"`
	Description   string `yaml:"description"`
	Hint          words  `yaml:"argument-hint"`
	UserInvocable *bool  `yaml:"user-invocable"`
	UserOnly      bool   `yaml:"disable-model-invocation"`
}

// Skills are the skills there are, those that cannot be used among them, by
// their names.
func (l Library) Skills(p Project) ([]Skill, error) {
	var out []Skill
	err := l.each(p, skills, func(at source) error {
		entries, err := fs.ReadDir(at.files, ".")
		if absent(err) {
			return nil
		}
		if err != nil {
			out = append(out, Skill{Name: at.dir, Dir: at.dir, Project: at.project, Problem: err.Error()})
			return nil
		}
		found := 0
		for _, e := range entries {
			s, ok := at.skill(e.Name())
			if !ok || slices.ContainsFunc(out, func(o Skill) bool { return o.Name == s.Name }) {
				continue
			}
			if found++; found > maxFound {
				out = append(out, Skill{Name: at.dir, Dir: at.dir, Project: at.project, Problem: fmt.Sprintf("it holds more than %d skills", maxFound)})
				return nil
			}
			out = append(out, s)
		}
		return nil
	})
	slices.SortStableFunc(out, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })
	return out, err
}

// skill is the one in the directory name, false when there is none.
func (at source) skill(name string) (Skill, bool) {
	s := Skill{Name: name, Dir: filepath.Join(at.dir, name), Project: at.project}
	var set skillSettings
	text, err := document(at.files, path.Join(name, SkillFile), &set)
	switch {
	case absent(err):
		return s, false
	case err != nil:
		s.Problem = err.Error()
	case !plain.MatchString(name):
		s.Problem = "its name is not made of letters, digits, points, - and _"
	case set.Name != "" && set.Name != name:
		s.Problem = fmt.Sprintf("it calls itself %q, which is not the name of its directory", line(set.Name, maxHint))
	case strings.TrimSpace(set.Description) == "":
		s.Problem = "it has no description"
	}
	s.Description, s.Hint, s.Text = line(set.Description, maxDescription), line(string(set.Hint), maxHint), text
	s.UserOnly, s.ModelOnly = set.UserOnly, set.UserInvocable != nil && !*set.UserInvocable
	return s, true
}

// Beside is the text of a file of a skill, named from its directory.
func (l Library) Beside(p Project, skill Skill, name string) (string, error) {
	name = path.Clean(name)
	if !fs.ValidPath(name) || name == "." {
		return "", fmt.Errorf("%q is no path below the skill", name)
	}
	var text string
	found := false
	err := l.each(p, skills, func(at source) error {
		if found || filepath.Join(at.dir, skill.Name) != skill.Dir {
			return nil
		}
		found = true
		var err error
		text, err = read(at.files, path.Join(skill.Name, name))
		return err
	})
	if err == nil && !found {
		err = fs.ErrNotExist
	}
	if err != nil {
		return "", fmt.Errorf("read %s of the skill %s: %w", name, skill.Name, err)
	}
	return text, nil
}

// maxFiles is how many files a skill may have beside its own.
const maxFiles = 1_000

// Files are the paths of the files in dir and below it, in order. It fails
// when there are too many.
func Files(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir():
			return nil
		case len(out) == maxFiles:
			return fmt.Errorf("it holds more than %d files", maxFiles)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			if info, err := os.Stat(name); err == nil && info.IsDir() {
				return nil
			}
		}
		out = append(out, name)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list the files of the skill in %s: %w", dir, err)
	}
	return out, nil
}

// Brought are the directories of the skills that the project at root brings,
// trusted or not, by where they really are.
func Brought(root string) ([]string, error) {
	var out []string
	for _, in := range shared {
		dir := filepath.Join(root, in, skills)
		entries, err := os.ReadDir(dir)
		if err != nil && !absent(err) {
			return nil, fmt.Errorf("list the skills of the project: %w", err)
		}
		for _, e := range entries {
			real, err := filepath.EvalSymlinks(filepath.Join(dir, e.Name()))
			if err != nil && !absent(err) {
				return nil, fmt.Errorf("list the skills of the project: %w", err)
			}
			if err == nil && !slices.Contains(out, real) {
				out = append(out, real)
			}
		}
	}
	return out, nil
}
