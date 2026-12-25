package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

type CacheEntry struct {
	ID        int64     `json:"id"`
	Key       string    `json:"key"`
	Ref       string    `json:"ref"`
	CreatedAt time.Time `json:"created_at"`
}

type CachePlan struct {
	Save      bool
	Fallbacks map[string]string
	Bases     map[string]string
	// Roots maps each Go job to the jobs whose entries it rests on, one for
	// each suite it runs that has a root.
	Roots map[string]map[Suite]string
	// PackageBases maps each packaged component to the one whose package
	// job's entry its own package job rests on, "" for that one itself.
	PackageBases map[string]string
	// PackageRoots maps each packaged component to the Go job whose entry
	// its package job rests on first, which holds the dist cache its
	// owner's package job would compile again.
	PackageRoots map[string]string
	Stale        []CacheEntry
}

var (
	runCacheKey   = regexp.MustCompile(`^(go-[A-Za-z0-9]+-[A-Za-z0-9]+-[a-z0-9-]+)-[0-9]+-[0-9]+$`)
	goJobCacheKey = regexp.MustCompile(`^go-[A-Za-z0-9]+-[A-Za-z0-9]+-(go-[a-z0-9-]+)-[0-9]+-[0-9]+$`)
)

func parseCacheEntries(data []byte) ([]CacheEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var entries []CacheEntry
	for {
		var e CacheEntry
		err := dec.Decode(&e)
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, fmt.Errorf("parse cache entry %d: %w", len(entries)+1, err)
		}
		if e.ID <= 0 || e.Key == "" || !strings.HasPrefix(e.Ref, "refs/") || e.CreatedAt.IsZero() {
			return nil, fmt.Errorf("cache entry %d (%+v) lacks its id, key, ref or creation time", len(entries)+1, e)
		}
		entries = append(entries, e)
	}
}

type jobCache struct {
	CacheEntry
	job string
}

type goJobOf struct {
	runner  Runner
	targets []Target
}

func (cfg Config) goJobIDs() map[string]goJobOf {
	ids := map[string]goJobOf{}
	for _, r := range runners {
		for _, job := range cfg.GoJobs[r] {
			ids[goJobID(job, r)] = goJobOf{r, job}
		}
	}
	return ids
}

// cachePlan is what the run's Go jobs restore, save and delete, with
// imports the components each component imports, which decide the jobs
// resting on a root of go-cache-roots.
func (cfg Config) cachePlan(entries []CacheEntry, ref, defaultRef string, imports map[string][]string) CachePlan {
	var caches []jobCache
	saved := map[string]bool{}
	replaced := superseded(entries)
	for _, e := range entries {
		m := goJobCacheKey.FindStringSubmatch(e.Key)
		if m == nil || replaced[e.ID] {
			continue
		}
		caches = append(caches, jobCache{e, m[1]})
		saved[m[1]] = true
	}
	jobs := cfg.goJobIDs()
	p := CachePlan{Save: ref == defaultRef, Fallbacks: map[string]string{}, Bases: cfg.cacheBases(), Roots: cfg.cacheRoots(imports), Stale: []CacheEntry{}}
	pinned := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(jobs)) {
		if _, based := p.Bases[id]; saved[id] || based {
			continue
		}
		job := jobs[id]
		suffix := "-" + slug(string(job.runner))
		var best *jobCache
		for i := range caches {
			c := &caches[i]
			if strings.HasSuffix(c.job, suffix) && (best == nil || cfg.closer(job, c, best) > 0) {
				best = c
			}
		}
		if best != nil {
			p.Fallbacks[id] = best.Key
			pinned[best.Key] = true
		}
	}
	if !p.Save {
		return p
	}
	stale := map[string]bool{}
	for _, c := range caches {
		if _, current := jobs[c.job]; !current && c.Ref == ref && !pinned[c.Key] {
			stale[c.Key] = true
		}
	}
	for _, e := range entries {
		if e.Ref == ref && (stale[e.Key] || replaced[e.ID]) {
			p.Stale = append(p.Stale, e)
		}
	}
	slices.SortFunc(p.Stale, func(a, b CacheEntry) int { return strings.Compare(a.Key, b.Key) })
	return p
}

// superseded is every entry a newer entry of the same job on the same ref
// replaces, of equal age the greater key: a job restores only its newest,
// so an older one left by a save whose supersede failed is dead weight
// against the 10 GB, and no job falls back to it.
func superseded(entries []CacheEntry) map[int64]bool {
	type job struct{ ref, prefix string }
	newest := map[job]CacheEntry{}
	of := map[int64]job{}
	for _, e := range entries {
		m := runCacheKey.FindStringSubmatch(e.Key)
		if m == nil {
			continue
		}
		j := job{e.Ref, m[1]}
		of[e.ID] = j
		if n, ok := newest[j]; !ok || cmp.Or(e.CreatedAt.Compare(n.CreatedAt), strings.Compare(n.Key, e.Key)) > 0 {
			newest[j] = e
		}
	}
	replaced := map[int64]bool{}
	for id, j := range of {
		if newest[j].ID != id {
			replaced[id] = true
		}
	}
	return replaced
}

// cacheBases maps each Go job to the job whose entry it restores first and
// leaves out of its own, when it shares its cache group with a job that
// reaches further: the jobs of one group compile nearly the same packages
// (settings/1 to settings/4 race the same test binary), so the group keeps
// one full entry, its owner's, and the others save only what they compiled
// beyond it.
func (cfg Config) cacheBases() map[string]string {
	bases := map[string]string{}
	for id, owner := range cfg.groupOwners() {
		if id != owner {
			bases[id] = owner
		}
	}
	return bases
}

// groupOwners maps each Go job to the owner of its cache group, the job of
// the group reaching furthest, of equal reach the lesser id; an owner maps
// to itself.
func (cfg Config) groupOwners() map[string]string {
	owners := map[string]string{}
	for _, r := range runners {
		groups := map[string][]string{}
		reach := map[string]int{}
		for _, job := range cfg.GoJobs[r] {
			id := goJobID(job, r)
			group := cfg.cacheGroup(job, r)
			groups[group] = append(groups[group], id)
			reach[id] = cfg.jobReach(job, r)
		}
		for _, ids := range groups {
			owner := slices.MaxFunc(ids, func(a, b string) int { return cmp.Or(cmp.Compare(reach[a], reach[b]), strings.Compare(b, a)) })
			for _, id := range ids {
				owners[id] = owner
			}
		}
	}
	return owners
}

// cacheRoots maps each Go job, for each suite, to the owner of the cache
// group of the first root of that suite its runner's go-cache-roots name
// that the job runs the suite of on a component importing the root's
// component: the job restores those entries before its group's base and its
// own, and leaves them out of its own. The compiled packages of a component
// every other one imports (lib's race build, desktop's gates) are in nearly
// every job's entry otherwise, and the suites share few of them, so a job
// running both rests on a root of each. The jobs of a root's own group rest
// on its owner as their base alone.
func (cfg Config) cacheRoots(imports map[string][]string) map[string]map[Suite]string {
	owners := cfg.groupOwners()
	roots := map[string]map[Suite]string{}
	for _, r := range runners {
		ownerOf := map[string]string{}
		for _, job := range cfg.GoJobs[r] {
			ownerOf[cfg.cacheGroup(job, r)] = owners[goJobID(job, r)]
		}
		for _, job := range cfg.GoJobs[r] {
			id := goJobID(job, r)
			for _, root := range cfg.GoCacheRoots[r] {
				owner := ownerOf[cfg.cacheGroup([]Target{root}, r)]
				if _, rooted := roots[id][root.Suite]; rooted || owners[id] == owner || !cfg.runsAnImporter(job, root, r, imports) {
					continue
				}
				if roots[id] == nil {
					roots[id] = map[Suite]string{}
				}
				roots[id][root.Suite] = owner
			}
		}
	}
	return roots
}

// runsAnImporter reports whether job runs root's suite on r of a component
// importing root's component.
func (cfg Config) runsAnImporter(job []Target, root Target, r Runner, imports map[string][]string) bool {
	return slices.ContainsFunc(job, func(t Target) bool {
		return slices.Contains(imports[t.Component], root.Component) && slices.Contains(cfg.targetSuites(t, r), root.Suite)
	})
}

// cacheGroup names what a Go job on r compiles: the suites it runs of each
// of its components, whatever their parts.
func (cfg Config) cacheGroup(job []Target, r Runner) string {
	var runs []string
	for _, t := range job {
		for _, s := range cfg.targetSuites(t, r) {
			runs = append(runs, t.Component+":"+string(s))
		}
	}
	slices.Sort(runs)
	return strings.Join(slices.Compact(runs), " ")
}

// targetSuites are the suites t runs on r: the one it names, or every
// suite its component has there.
func (cfg Config) targetSuites(t Target, r Runner) []Suite {
	if t.Suite != "" {
		return []Suite{t.Suite}
	}
	return cfg.suites(cfg.Components[t.Component], r)
}

// packageCacheBases maps each packaged component to the one whose package
// job holds the full entry the package jobs share, "" for that one: the
// component whose dist compiles the most packages of g, of equal reach the
// lesser name. Every dist compiles with the same Go and flags, so lys-shell's
// holds nearly all the others compile, and each other package job saves
// only what it compiles beyond it.
func (cfg Config) packageCacheBases(g packageGraph) (map[string]string, error) {
	reach := map[string]int{}
	known := map[string][]string{}
	var packaged []string
	for _, name := range slices.Sorted(maps.Keys(cfg.Components)) {
		if !cfg.Components[name].Package {
			continue
		}
		compiled := map[string]bool{}
		for _, input := range cfg.dist[name] {
			dir, isPackage := strings.CutSuffix(input, "/")
			if !isPackage {
				continue
			}
			deps, err := g.deps(dir, known)
			if err != nil {
				return nil, fmt.Errorf("the packages %s's dist compiles: %w", name, err)
			}
			compiled[dir] = true
			for _, d := range deps {
				compiled[d] = true
			}
		}
		reach[name] = len(compiled)
		packaged = append(packaged, name)
	}
	bases := map[string]string{}
	if len(packaged) == 0 {
		return bases, nil
	}
	owner := slices.MaxFunc(packaged, func(a, b string) int { return cmp.Or(cmp.Compare(reach[a], reach[b]), strings.Compare(b, a)) })
	for _, name := range packaged {
		bases[name] = owner
	}
	bases[owner] = ""
	return bases, nil
}

// packageCacheRoots maps each packaged component to the Go job on the
// package runner whose entry holds its package owner's dist cache: the job
// running the owner's gates part that runs dist. Every dist compiles the
// same binaries with the same flags as the owner's dist gate, so resting
// the package jobs on that entry keeps the package owner from saving the
// same cache again; without such a job, they rest on their package bases
// alone.
func (cfg Config) packageCacheRoots(bases map[string]string) map[string]string {
	roots := map[string]string{}
	if len(bases) == 0 {
		return roots
	}
	owner := ""
	for _, name := range slices.Sorted(maps.Keys(bases)) {
		if bases[name] == "" {
			owner = name
			break
		}
	}
	comp, ok := cfg.Components[owner]
	if !ok || !slices.Contains(comp.Gates, "dist") {
		return roots
	}
	id := ""
	for _, job := range cfg.GoJobs[packageRunner] {
		for _, t := range job {
			if t.Component != owner || !slices.Contains(cfg.targetSuites(t, packageRunner), GoGates) {
				continue
			}
			gates := cfg.gates(comp, packageRunner)
			if t.Part > 0 {
				gates = cfg.partGates(comp, packageRunner, t.Part)
			}
			if slices.Contains(gates, "dist") {
				id = goJobID(job, packageRunner)
			}
		}
	}
	if id == "" {
		return roots
	}
	for _, name := range slices.Sorted(maps.Keys(bases)) {
		roots[name] = id
	}
	return roots
}

// jobReach orders the jobs of one cache group by how much of it they
// compile: a whole component reaches all of it, a component's tests-and-build
// part every package its shards leave, and a part running only static gates
// compiles nothing beyond the packages the others already built.
func (cfg Config) jobReach(job []Target, r Runner) int {
	reach := 0
	for _, t := range job {
		if t.Part == 0 {
			return math.MaxInt
		}
		gates := cfg.partGates(cfg.Components[t.Component], r, t.Part)
		if len(gates) > 0 && !slices.ContainsFunc(gates, func(g string) bool { return !cfg.static(g) }) {
			continue
		}
		reach = max(reach, t.Part)
	}
	return reach
}

func binaryCachePush(repository, headRepository string, token bool) (bool, error) {
	if headRepository != repository {
		return false, nil
	}
	if !token {
		return false, fmt.Errorf("XILO_TOKEN is not set on a run of %s's own commits, so its build jobs cannot push what they build and every later job would build it again; set it as an Actions secret, and as a Dependabot secret for Dependabot's pull requests", repository)
	}
	return true, nil
}

type cacheOverlap struct {
	races, targets, components int
}

func (cfg Config) closer(job goJobOf, a, b *jobCache) int {
	x, y := cfg.overlap(job, a.job), cfg.overlap(job, b.job)
	return cmp.Or(cmp.Compare(x.races, y.races), cmp.Compare(x.targets, y.targets), cmp.Compare(x.components, y.components), a.CreatedAt.Compare(b.CreatedAt), strings.Compare(b.Key, a.Key))
}

func (cfg Config) overlap(job goJobOf, id string) cacheOverlap {
	padded := "-" + id + "-"
	names := func(s string) bool { return strings.Contains(padded, "-"+slug(s)+"-") }
	var o cacheOverlap
	var seen []string
	for _, t := range job.targets {
		if names(t.String()) {
			o.targets++
			if t.Suite != GoGates && slices.Contains(cfg.suites(cfg.Components[t.Component], job.runner), Race) {
				o.races++
			}
		}
		if !slices.Contains(seen, t.Component) {
			seen = append(seen, t.Component)
			if names(t.Component) {
				o.components++
			}
		}
	}
	return o
}

func withCaches(jobs []Matrix, c CachePlan) []Matrix {
	out := slices.Clone(jobs)
	for i := range out {
		out[i].GoCacheFallback = c.Fallbacks[out[i].ID]
		out[i].GoCacheBase = c.Bases[out[i].ID]
		out[i].GoCacheGatesRoot = c.Roots[out[i].ID][GoGates]
		out[i].GoCacheRaceRoot = c.Roots[out[i].ID][Race]
	}
	return out
}
