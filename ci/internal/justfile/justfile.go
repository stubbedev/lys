// Package justfile reads the parts of a component's justfile the CI
// tools plan and package by: its recipes, a recipe's body, and what its
// dist recipe builds through packaging/justfile.
package justfile

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// recipeLine is a recipe's first line: its name, then its parameters
// and dependencies up to its colon.
var recipeLine = regexp.MustCompile(`(?m)^@?([a-z][a-z0-9_-]*)([^\n]*?):(?:[ \t]|$)`)

// Recipes are the names of a justfile's recipes, not its assignments.
func Recipes(justfile string) []string {
	var recipes []string
	for _, m := range recipeLine.FindAllStringSubmatch(justfile, -1) {
		if rest := strings.TrimSpace(m[2]); !strings.HasPrefix(rest, ":=") && !strings.Contains(rest, " := ") {
			recipes = append(recipes, m[1])
		}
	}
	return recipes
}

// RecipeBody is the indented lines of recipe, "" for no such recipe.
func RecipeBody(justfile, recipe string) string {
	var body strings.Builder
	in := false
	for line := range strings.Lines(justfile) {
		if m := recipeLine.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, " ") {
			in = m[1] == recipe
			continue
		}
		if in && line != "\n" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			in = false
		}
		if in {
			body.WriteString(line)
		}
	}
	return body.String()
}

// interpolation is a just expression in a recipe line, one argument
// wherever it stands.
var interpolation = regexp.MustCompile(`\{\{[^}]*\}\}`)

// builder is how a packaging recipe a dist recipe builds Go packages
// with takes them: after its output directory, and after an environment
// file before that when it builds in one.
type builder struct{ env bool }

// builders are the packaging recipes that build Go packages: go-build,
// and go-build-in, which takes an environment file first.
var builders = map[string]builder{"go-build": {}, "go-build-in": {env: true}}

// Dist is what a component's dist recipe builds, as paths under the
// repository, sorted: the directory of each Go package a packaging
// builder builds, and each environment file it builds in.
type Dist struct {
	Packages []string
	Envs     []string
}

// ReadDist reads the dist recipe of component name's justfile.
func ReadDist(name, justfile string) (Dist, error) {
	body := RecipeBody(justfile, "dist")
	if body == "" {
		return Dist{}, fmt.Errorf("%s is packaged, but %s/justfile has no dist recipe", name, name)
	}
	var d Dist
	for line := range strings.Lines(body) {
		fields := strings.Fields(interpolation.ReplaceAllString(line, "interpolated"))
		at := slices.IndexFunc(fields, func(f string) bool { _, ok := builders[f]; return ok })
		if at < 0 {
			continue
		}
		b := builders[fields[at]]
		args := fields[at+1:]
		if b.env {
			if len(args) == 0 {
				return Dist{}, fmt.Errorf("%s/justfile's dist recipe runs %s with no environment file: %q", name, fields[at], strings.TrimSpace(line))
			}
			env, err := repositoryPath(name, args[0])
			if err != nil {
				return Dist{}, err
			}
			d.Envs = append(d.Envs, env)
			args = args[1:]
		}
		if len(args) < 2 {
			return Dist{}, fmt.Errorf("%s/justfile's dist recipe runs %s with no package: %q", name, fields[at], strings.TrimSpace(line))
		}
		for _, arg := range args[1:] {
			dir, err := repositoryPath(name, arg)
			if err != nil {
				return Dist{}, err
			}
			d.Packages = append(d.Packages, dir)
		}
	}
	if len(d.Packages) == 0 {
		return Dist{}, fmt.Errorf("%s is packaged, but %s/justfile's dist recipe builds no Go package through %s", name, name, strings.Join(slices.Sorted(maps.Keys(builders)), " or "))
	}
	slices.Sort(d.Packages)
	slices.Sort(d.Envs)
	d.Packages, d.Envs = slices.Compact(d.Packages), slices.Compact(d.Envs)
	return d, nil
}

// repositoryPath is arg, a path relative to component name's directory,
// as a path under the repository.
func repositoryPath(name, arg string) (string, error) {
	if !strings.HasPrefix(arg, "./") && !strings.HasPrefix(arg, "../") {
		return "", fmt.Errorf("%s/justfile's dist recipe builds %q, which is no path relative to %s/", name, arg, name)
	}
	p := path.Join(name, arg)
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", fmt.Errorf("%s/justfile's dist recipe builds %q, which is outside the repository", name, arg)
	}
	return p, nil
}
