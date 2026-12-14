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
	Stale     []CacheEntry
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

func (cfg Config) cachePlan(entries []CacheEntry, ref, defaultRef string) CachePlan {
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
	p := CachePlan{Save: ref == defaultRef, Fallbacks: map[string]string{}, Bases: cfg.cacheBases(), Stale: []CacheEntry{}}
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
	for _, r := range runners {
		groups := map[string][]string{}
		reach := map[string]int{}
		for _, job := range cfg.GoJobs[r] {
			id := goJobID(job, r)
			group := cfg.cacheGroup(job, r)
			groups[group] = append(groups[group], id)
			reach[id] = jobReach(job)
		}
		for _, ids := range groups {
			owner := slices.MaxFunc(ids, func(a, b string) int { return cmp.Or(cmp.Compare(reach[a], reach[b]), strings.Compare(b, a)) })
			for _, id := range ids {
				if id != owner {
					bases[id] = owner
				}
			}
		}
	}
	return bases
}

// cacheGroup names what a Go job on r compiles: the suites it runs of each
// of its components, whatever their parts.
func (cfg Config) cacheGroup(job []Target, r Runner) string {
	var runs []string
	for _, t := range job {
		ss := []Suite{t.Suite}
		if t.Suite == "" {
			ss = cfg.suites(cfg.Components[t.Component], r)
		}
		for _, s := range ss {
			runs = append(runs, t.Component+":"+string(s))
		}
	}
	slices.Sort(runs)
	return strings.Join(slices.Compact(runs), " ")
}

// jobReach orders the jobs of one cache group by how much of it they
// compile: a whole component reaches all of it, and a component's last part
// every package its shards leave.
func jobReach(job []Target) int {
	reach := 0
	for _, t := range job {
		if t.Part == 0 {
			return math.MaxInt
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
	}
	return out
}
