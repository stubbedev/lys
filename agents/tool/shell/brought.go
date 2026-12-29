package shell

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
)

// ruleSkill is a script that a skill of the project brings.
const ruleSkill = "skill_script"

// brought are those of the skills, directories, that command runs something
// of. Of one that its text does not tell, which is asked about each time,
// there are none.
func brought(command string, at place, skills []string) []string {
	programs, err := parse(command)
	if err != nil || len(skills) == 0 {
		return nil
	}
	var out []string
	for i, p := range programs {
		if len(p.words) == 0 {
			continue
		}
		name := p.words[0].text
		if name == "cd" {
			dir, ok := changed(programs, i, at.dir)
			if !ok {
				return nil
			}
			at.dir = dir
			continue
		}
		if claim, ok := at.program(p.words); !ok || claim.Effect == op.Read {
			continue
		}
		if _, writes := writers[name]; writes {
			continue
		}
		touched := append(at.existing(p.words[1:]), at.dir)
		if path, ok := resolve(at.dir, name); ok && strings.Contains(name, "/") {
			touched = append(touched, path)
		}
		for _, skill := range skills {
			if !slices.Contains(out, skill) && slices.ContainsFunc(touched, func(path string) bool { return files.Within(skill, path) }) {
				out = append(out, skill)
			}
		}
	}
	return out
}

// script is what a command runs of a skill of the project: the user is asked
// again whenever a file of that skill is another.
type script struct {
	steer.Start
	skill string
}

func (s *shell) scripts(ctx context.Context, command string, at place) ([]script, error) {
	skills, err := library.Brought(s.place.Root)
	if err != nil {
		return nil, err
	}
	var out []script
	for _, dir := range brought(command, at, skills) {
		start, err := steer.Plan(ctx, s.place.Consents, ruleSkill+" "+files.Shown(s.place.Root, dir), func() (string, error) {
			paths, err := library.Files(dir)
			if err != nil {
				return "", err
			}
			return steer.Digest(dir, paths)
		})
		if err != nil {
			return nil, err
		}
		out = append(out, script{start, filepath.Base(dir)})
	}
	return out, nil
}

// scripted is plan as the user is asked about it when it runs scripts.
func scripted(plan tool.Plan, scripts []script) tool.Plan {
	for _, one := range scripts {
		plan.Claims = append(plan.Claims, one.Claim(ruleSkill))
		if !one.Known {
			plan.Action += "\n" + locale.Text("agents-skill-script", i18n.Str("skill", one.skill))
		}
	}
	if len(scripts) == 0 {
		return plan
	}
	run := plan.Run
	plan.Run = func(ctx context.Context, live func(string)) (tool.Output, error) {
		for _, one := range scripts {
			if err := one.Allowed(ctx); err != nil {
				return tool.Output{}, err
			}
		}
		return run(ctx, live)
	}
	return plan
}
