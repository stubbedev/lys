package mime

import (
	"path/filepath"
	"slices"
	"strings"
)

type globIndex struct {
	all      []glob
	folded   tails
	verbatim tails
	complex  []int
}

type tails struct {
	globs   map[string][]int
	longest int
}

func indexGlobs(all []glob) globIndex {
	ix := globIndex{all: all, folded: tails{globs: map[string][]int{}}, verbatim: tails{globs: map[string][]int{}}}
	for i, g := range all {
		tail, ok := literalTail(g.pattern)
		switch {
		case !ok:
			ix.complex = append(ix.complex, i)
		case g.caseSensitive:
			ix.verbatim.add(tail, i)
		default:
			ix.folded.add(tail, i)
		}
	}
	return ix
}

func literalTail(pattern string) (string, bool) {
	tail, ok := strings.CutPrefix(pattern, "*")
	return tail, ok && !strings.ContainsAny(tail, `*?[\`)
}

func (t *tails) add(tail string, i int) {
	t.globs[tail] = append(t.globs[tail], i)
	t.longest = max(t.longest, len(tail))
}

func (t tails) appendMatching(hits []int, name string) []int {
	for start := max(0, len(name)-t.longest); start <= len(name); start++ {
		hits = append(hits, t.globs[name[start:]]...)
	}
	return hits
}

func (ix globIndex) matching(name string) []int {
	lower := strings.ToLower(name)
	hits := ix.folded.appendMatching(nil, lower)
	hits = ix.verbatim.appendMatching(hits, name)
	for _, i := range ix.complex {
		candidate := lower
		if ix.all[i].caseSensitive {
			candidate = name
		}
		if ok, _ := filepath.Match(ix.all[i].pattern, candidate); ok {
			hits = append(hits, i)
		}
	}
	slices.Sort(hits)
	return hits
}
