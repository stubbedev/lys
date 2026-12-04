package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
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
	Stale     []CacheEntry
}

var goJobCacheKey = regexp.MustCompile(`^go-[A-Za-z0-9]+-[A-Za-z0-9]+-(go-[a-z0-9-]+)-[0-9]+-[0-9]+$`)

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
	for _, e := range entries {
		m := goJobCacheKey.FindStringSubmatch(e.Key)
		if m == nil {
			continue
		}
		caches = append(caches, jobCache{e, m[1]})
		saved[m[1]] = true
	}
	jobs := cfg.goJobIDs()
	p := CachePlan{Save: ref == defaultRef, Fallbacks: map[string]string{}, Stale: []CacheEntry{}}
	pinned := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(jobs)) {
		if saved[id] {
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
	for _, c := range caches {
		if _, current := jobs[c.job]; !current && c.Ref == ref && !pinned[c.Key] {
			p.Stale = append(p.Stale, c.CacheEntry)
		}
	}
	slices.SortFunc(p.Stale, func(a, b CacheEntry) int { return strings.Compare(a.Key, b.Key) })
	return p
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

func withFallbacks(jobs []Matrix, fallbacks map[string]string) []Matrix {
	out := slices.Clone(jobs)
	for i := range out {
		out[i].GoCacheFallback = fallbacks[out[i].ID]
	}
	return out
}
