// Package skill is the tool that opens the skills of the user and of a
// trusted project. A skill is text; what it has the model run is approved as
// any other call is.
package skill

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
)

const (
	ruleSkill = toolname.Skill
	// maxOffered is how long the list of the skills may be that a session
	// begins with.
	maxOffered = 16_000
	// maxListed is how many files of a skill are named.
	maxListed = 50
)

type args struct {
	Name string `json:"name" doc:"The skill."`
	File string `json:"file,omitempty" doc:"A file of the skill to read, by its path from the directory of the skill. Without one the skill itself is opened."`
}

type skills struct {
	held   library.Library
	place  tool.Place
	bounds files.Bounds
}

// Kit makes the tool over what held has for the user of env. There is none in
// a session that begins without a skill.
func Kit(held library.Library, env xdg.Env) tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		s := skills{held, place, files.NewBounds(place, env)}
		all, err := s.usable()
		if err != nil || len(all) == 0 {
			return tool.Set{}, err
		}
		return tool.Set{Tools: []tool.Tool{s.tool(all)}}, nil
	}
}

func (s skills) project() library.Project {
	return library.Project{Root: s.place.Root, Trusted: s.place.Trusted()}
}

// usable are the skills that the model is offered.
func (s skills) usable() ([]library.Skill, error) {
	all, err := s.held.Skills(s.project())
	return slices.DeleteFunc(all, func(one library.Skill) bool { return one.UserOnly || one.Problem != "" }), err
}

func offered(all []library.Skill) string {
	var out strings.Builder
	for i, one := range all {
		text := fmt.Sprintf("- %s: %s\n", one.Name, one.Description)
		if out.Len()+len(text) > maxOffered {
			fmt.Fprintf(&out, "- and %d more: %s\n", len(all)-i, names(all[i:], maxOffered/4))
			break
		}
		out.WriteString(text)
	}
	return strings.TrimSpace(out.String())
}

func names(all []library.Skill, most int) string {
	var out strings.Builder
	for i, one := range all {
		if i > 0 {
			out.WriteString(", ")
		}
		if out.Len()+len(one.Name) > most {
			out.WriteString("…")
			break
		}
		out.WriteString(one.Name)
	}
	return out.String()
}

func (s skills) tool(all []library.Skill) tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Skill, Description: "Open a skill: how the user or the project wants a kind of task done. Open the one that fits before you begin such a task, and follow it. " +
			"It allows nothing by itself: what it has you run is approved as usual. The skills are:\n" + offered(all),
		Parallel: true, Repeatable: true, Public: mcp.Public{Arguments: []string{"name", "file"}},
	}, s.plan)
}

func (s skills) plan(_ context.Context, a args) (tool.Plan, error) {
	all, err := s.usable()
	if err != nil {
		return tool.Plan{}, err
	}
	i := slices.IndexFunc(all, func(one library.Skill) bool { return one.Name == a.Name })
	if i < 0 {
		return tool.Plan{}, fmt.Errorf("there is no skill %q; there are: %s", a.Name, names(all, maxOffered/4))
	}
	one := all[i]
	claim := tool.Claim{Rule: ruleSkill, Effect: op.Read}
	if a.File == "" {
		return tool.Plan{Action: locale.Text("agents-skill", i18n.Str("skill", one.Name)), Claims: []tool.Claim{claim}, Run: gives(func() (string, error) { return opened(one), nil })}, nil
	}
	if filepath.IsAbs(a.File) {
		return tool.Plan{}, errors.New("the file is named by its path from the directory of the skill")
	}
	claims := []tool.Claim{claim}
	if one.Project {
		path, err := files.Resolve(one.Dir, a.File)
		if err != nil {
			return tool.Plan{}, err
		}
		claims = append(claims, s.bounds.ReadClaim(path))
	}
	return tool.Plan{
		Action: locale.Text("agents-skill-file", i18n.Str("file", a.File), i18n.Str("skill", one.Name)), Claims: claims,
		Run: gives(func() (string, error) { return s.held.Beside(s.project(), one, a.File) }),
	}, nil
}

func gives(do func() (string, error)) func(context.Context, func(string)) (tool.Output, error) {
	return func(context.Context, func(string)) (tool.Output, error) {
		text, err := do()
		return tool.Output{Text: text}, err
	}
}

// opened is a skill as the model reads it.
func opened(one library.Skill) string {
	whose := "the user"
	if one.Project {
		whose = "the project"
	}
	text := fmt.Sprintf("The skill %s of %s, in %s:\n\n%s", one.Name, whose, one.Dir, one.Text)
	beside, err := library.Files(one.Dir)
	if err != nil {
		return text + "\n\n(" + err.Error() + ")"
	}
	shown := make([]string, 0, len(beside))
	for _, path := range beside {
		if name := files.Shown(one.Dir, path); name != library.SkillFile {
			shown = append(shown, name)
		}
	}
	if len(shown) == 0 {
		return text
	}
	if over := len(shown) - maxListed; over > 0 {
		shown = append(shown[:maxListed], fmt.Sprintf("and %d more", over))
	}
	return text + "\n\nIts other files: " + strings.Join(shown, ", ")
}
