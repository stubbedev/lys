package main

import (
	"regexp"
	"strings"
)

// The jobs of ci.yml that call the reusable workflows, which GitHub shows
// before the name of each job of theirs.
const (
	buildStage   = "build"
	jobStage     = "job"
	packageStage = "package"
	laneRunStage = "run"
)

// goJobName begins the name of every Go job, before its targets.
const goJobName = "Go "

// unit is a piece of a run's work that passes or fails by itself, named as
// GitHub shows a job doing it alone: "job / Go wm/2:race (x86_64)".
type unit string

func shown(name string, stages ...string) string {
	return strings.Join(append(stages, name), " / ")
}

var severalUnits = regexp.MustCompile(`^(` + buildStage + ` / |` + jobStage + ` / ` + goJobName + `|` + packageStage + ` / )(.+) (\([^()]+\))$`)

// unitsOf is the work of the job GitHub shows as job: each target of a Go job,
// each component of a shared build or a package job, and any other job whole.
func unitsOf(job string) []unit {
	parts := severalUnits.FindStringSubmatch(job)
	if parts == nil {
		return []unit{unit(job)}
	}
	names := strings.Fields(parts[2])
	units := make([]unit, len(names))
	for i, name := range names {
		units[i] = unit(parts[1] + name + " " + parts[3])
	}
	return units
}

// passed is the work that need not run again.
type passed map[unit]bool

func (done passed) holds(name string, r Runner, stages ...string) bool {
	return done[unit(shown(onRunner(name, r), stages...))]
}

// units is every piece of work p holds that a run's result can stand for: all
// of it but the caches and the dev shells, which only feed the rest.
func (p Plan) units() []unit {
	var units []unit
	add := func(jobs []Matrix, stages ...string) {
		for _, m := range jobs {
			units = append(units, unitsOf(shown(m.Name, stages...))...)
		}
	}
	add(p.Builds, buildStage)
	add(p.Jobs, jobStage)
	for _, l := range p.Lanes {
		add([]Matrix{l.Build}, l.Name, buildStage)
		add(l.Jobs, l.Name, laneRunStage)
	}
	for _, name := range p.Packages {
		units = append(units, unit(shown(onRunner(name, packageRunner), packageStage)))
	}
	return units
}

const jobSuccess = "success"

// addUnchanged adds to done the work the jobs of a run passed, but what since
// holds, the plan of everything that changed after that run's commit. A job
// that was skipped, failed, was cancelled or has not ended shows nothing.
func (done passed) addUnchanged(jobs []pastJob, since Plan) {
	changed := passed{}
	for _, u := range since.units() {
		changed[u] = true
	}
	for _, job := range jobs {
		if job.Conclusion != jobSuccess {
			continue
		}
		for _, u := range unitsOf(job.Name) {
			if !changed[u] {
				done[u] = true
			}
		}
	}
}
