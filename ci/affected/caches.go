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
	// PackageRoot is the Go job whose entry every package job restores, ""
	// for none.
	PackageRoot string
	Stale       []CacheEntry
}

var runCacheKey = regexp.MustCompile(`^(go-[A-Za-z0-9]+-[A-Za-z0-9]+-([a-z0-9-]+))-[0-9]+-[0-9]+$`)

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

// savingComponentJobs are the ids of the components' own jobs that save a Go
// build cache.
func (cfg Config) savingComponentJobs() map[string]bool {
	ids := map[string]bool{}
	for name, c := range cfg.Components {
		for _, j := range c.Jobs {
			if j.GoCacheFrom != nil {
				continue
			}
			for _, r := range j.Runners {
				ids[componentJob(name, j, r).ID] = true
			}
		}
	}
	return ids
}

// lendGoCaches rests every component job that borrows a Go job's cache on
// what that Go job restores: its roots, and its own entry as the base.
func (cfg Config) lendGoCaches(p CachePlan) {
	for name, c := range cfg.Components {
		for _, j := range c.Jobs {
			if j.GoCacheFrom == nil {
				continue
			}
			for _, r := range j.Runners {
				lender, ok := cfg.goCacheLender(*j.GoCacheFrom, r)
				if !ok {
					continue
				}
				id := componentJob(name, j, r).ID
				p.Bases[id] = lender
				p.Roots[id] = p.Roots[lender]
			}
		}
	}
}

// goCacheLender is the Go job on r that runs t, if it owns its cache group:
// another one's entry lacks what its group's base holds.
func (cfg Config) goCacheLender(t Target, r Runner) (string, bool) {
	owners := cfg.groupOwners()
	for _, job := range cfg.GoJobs[r] {
		if id := goJobID(job, r); slices.Contains(job, t) && owners[id] == id {
			return id, true
		}
	}
	return "", false
}

// cachePlan is what the run's jobs restore, save and delete, with
// imports the components each component imports, which decide the jobs
// resting on a root of go-cache-roots.
func (cfg Config) cachePlan(entries []CacheEntry, ref, defaultRef string, imports map[string][]string) CachePlan {
	var caches []jobCache
	saved := map[string]bool{}
	replaced := superseded(entries)
	for _, e := range entries {
		m := runCacheKey.FindStringSubmatch(e.Key)
		if m == nil || replaced[e.ID] {
			continue
		}
		caches = append(caches, jobCache{e, m[2]})
		saved[m[2]] = true
	}
	jobs := cfg.goJobIDs()
	saving := cfg.savingComponentJobs()
	p := CachePlan{Save: ref == defaultRef, Fallbacks: map[string]string{}, Bases: cfg.cacheBases(), Roots: cfg.cacheRoots(imports), Stale: []CacheEntry{}}
	cfg.lendGoCaches(p)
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
			if strings.HasPrefix(c.job, goJobPrefix) && strings.HasSuffix(c.job, suffix) && (best == nil || cfg.closer(job, c, best) > 0) {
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
		if _, current := jobs[c.job]; !current && !saving[c.job] && c.Ref == ref && !pinned[c.Key] {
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

// packageCacheRoot is the Go job on the package runner whose entry every
// package job restores, "" when none runs that dist gate: the job running
// the dist gate of the component whose dist compiles the most packages of g,
// of equal reach the lesser name. Every dist compiles with the same Go and
// flags, so that entry holds nearly all of what each package job compiles,
// and a package job saves none of its own: after a change below them all,
// each would hold those packages again.
func (cfg Config) packageCacheRoot(g packageGraph) (string, error) {
	known := map[string][]string{}
	widest, reach := "", 0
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
				return "", fmt.Errorf("the packages %s's dist compiles: %w", name, err)
			}
			compiled[dir] = true
			for _, d := range deps {
				compiled[d] = true
			}
		}
		if widest == "" || len(compiled) > reach {
			widest, reach = name, len(compiled)
		}
	}
	comp := cfg.Components[widest]
	for _, job := range cfg.GoJobs[packageRunner] {
		for _, t := range job {
			if t.Component != widest || !slices.Contains(cfg.targetSuites(t, packageRunner), GoGates) {
				continue
			}
			gates := cfg.gates(comp, packageRunner)
			if t.Part > 0 {
				gates = cfg.partGates(comp, packageRunner, t.Part)
			}
			if slices.Contains(gates, "dist") {
				return goJobID(job, packageRunner), nil
			}
		}
	}
	return "", nil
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
		out[i].GoCacheRaceFloor = c.Roots[out[i].GoCacheRaceRoot][Race]
	}
	return out
}
