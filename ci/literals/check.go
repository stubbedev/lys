package main

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// shortest is the length from which on a constant's value is unlikely to be
// another's by chance.
const shortest = 4

// finding is a value that is spelled where a constant should be imported, or
// declared.
type finding struct {
	value string
	// owners are the packages that export it as a constant.
	owners []spelling
	// at is the places to change, by package.
	at map[string][]position
}

func dirs(all []spelling) []string {
	var out []string
	for _, s := range all {
		out = append(out, s.at.dir())
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func without(all []spelling, drop func(spelling) bool) []spelling {
	return slices.DeleteFunc(slices.Clone(all), drop)
}

// judge is what is wrong with how value is spelled, if anything is.
func judge(value string, all []spelling) (finding, bool) {
	code := without(all, func(s spelling) bool { return s.test })
	constants := without(code, func(s spelling) bool { return s.constant == "" })
	owners := without(constants, func(s spelling) bool { return !s.importable })
	wrong := constants
	if named.MatchString(value) {
		wrong = all
		if len(owners) == 0 && len(dirs(code)) < 2 {
			return finding{}, false
		}
	} else if len(value) < shortest || len(dirs(constants)) < 2 {
		return finding{}, false
	}
	if owned := dirs(owners); len(owned) == 1 {
		wrong = without(wrong, func(s spelling) bool { return s.at == owners[0].at || s.test && s.at.dir() == owned[0] })
	}
	f := finding{value: value, owners: owners, at: map[string][]position{}}
	for _, s := range wrong {
		f.at[s.at.dir()] = append(f.at[s.at.dir()], s.at)
	}
	return f, len(wrong) > 0
}

func judgeAll(found spellings) map[string]finding {
	out := map[string]finding{}
	for value, all := range found {
		if f, ok := judge(value, all); ok {
			out[value] = f
		}
	}
	return out
}

// visible reports whether the package in dir may import the one in owner.
func visible(owner, dir string) bool {
	above, _, internal := strings.Cut("/"+owner+"/", "/internal/")
	return !internal || strings.HasPrefix("/"+dir+"/", above+"/")
}

// advice is what to do about the value in the package dir.
func (f finding) advice(dir string) string {
	owned := dirs(f.owners)
	switch len(owned) {
	case 0:
		return fmt.Sprintf("%q is written out in several packages and exported by none: declare it once, in the package that owns it, and import it", f.value)
	case 1:
		name := path.Base(owned[0]) + "." + f.owners[0].constant
		if owned[0] == dir {
			return fmt.Sprintf("%q is %s", f.value, f.owners[0].constant)
		}
		if !visible(owned[0], dir) {
			return fmt.Sprintf("%q is %s of %s, which %s cannot import: move the constant where both can", f.value, name, owned[0], dir)
		}
		return fmt.Sprintf("%q is %s of %s: import it", f.value, name, owned[0])
	default:
		return fmt.Sprintf("%q is exported by %s: keep one", f.value, strings.Join(owned, " and "))
	}
}

// check is what disagrees between the findings and the lists.
func check(findings map[string]finding, allowed allowlist, old backlog) []string {
	var problems []string
	for _, value := range slices.Sorted(maps.Keys(allowed)) {
		for _, dir := range allowed[value].Packages {
			if len(findings[value].at[dir]) == 0 {
				problems = append(problems, fmt.Sprintf("%s: %q needs no entry for %s: delete it", allowlistFile, value, dir))
			}
		}
	}
	for _, value := range slices.Sorted(maps.Keys(findings)) {
		f := findings[value]
		for _, dir := range slices.Sorted(maps.Keys(f.at)) {
			if slices.Contains(allowed[value].Packages, dir) || len(f.at[dir]) <= old[value][dir] {
				continue
			}
			for _, at := range slices.SortedFunc(slices.Values(f.at[dir]), func(a, b position) int {
				return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
			}) {
				problems = append(problems, fmt.Sprintf("%s: %s", at, f.advice(dir)))
			}
		}
	}
	for _, value := range slices.Sorted(maps.Keys(old)) {
		for _, dir := range slices.Sorted(maps.Keys(old[value])) {
			if listed, left := old[value][dir], len(findings[value].at[dir]); left < listed {
				problems = append(problems, fmt.Sprintf("%s: %q in %s is down from %d to %d: %s", backlogFile, value, dir, listed, left, shrinkCommand))
			}
		}
	}
	return problems
}
