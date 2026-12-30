package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func noAPI(path string) ([]byte, error) {
	return nil, fmt.Errorf("no request for %s is expected", path)
}

func passedUnits(units ...unit) passed {
	done := passed{}
	for _, u := range units {
		done[u] = true
	}
	return done
}

func names(jobs []Matrix) []string {
	out := make([]string, len(jobs))
	for i, m := range jobs {
		out[i] = m.Name
	}
	return out
}

func TestAJobIsTheWorkItsNameLists(t *testing.T) {
	for job, want := range map[string][]unit{
		"job / Go wm/1:race lib (x86_64)":       {"job / Go wm/1:race (x86_64)", "job / Go lib (x86_64)"},
		"build / lib ui (aarch64)":              {"build / lib (aarch64)", "build / ui (aarch64)"},
		"package / login wm (x86_64)":           {"package / login (x86_64)", "package / wm (x86_64)"},
		"job / ui / GPU (x86_64)":               {"job / ui / GPU (x86_64)"},
		"wm / build / wm (x86_64)":              {"wm / build / wm (x86_64)"},
		"wm / run / wm-vm-a + wm-vm-b (x86_64)": {"wm / run / wm-vm-a + wm-vm-b (x86_64)"},
		"job / Go wm/1:race wm/2:ra...":         {"job / Go wm/1:race wm/2:ra..."},
		"plan":                                  {"plan"},
	} {
		if got := unitsOf(job); !slices.Equal(got, want) {
			t.Errorf("unitsOf(%q) = %q, want %q", job, got, want)
		}
	}
}

func TestOnlyASuccessOfWorkNothingTouchedSinceCounts(t *testing.T) {
	since := plan(testConfig, []string{"ui"}, nil, nil)
	done := passed{}
	done.addUnchanged([]pastJob{
		{Name: "job / Go ui/1 ui/2 lib:race (x86_64)", Conclusion: "success"},
		{Name: "job / Go lib:gates (x86_64)", Conclusion: "failure"},
		{Name: "job / Go lib:gates ui:gates (aarch64)", Conclusion: "cancelled"},
		{Name: "build / lib ui (x86_64)", Conclusion: "skipped"},
		{Name: "build / lib ui (aarch64)", Conclusion: ""},
		{Name: "job / ui / GPU (x86_64)", Conclusion: "success"},
		{Name: "wm / run / wm-vm (x86_64)", Conclusion: "success"},
	}, since)
	if want := passedUnits("job / Go lib:race (x86_64)", "wm / run / wm-vm (x86_64)"); !maps.Equal(done, want) {
		t.Errorf("counts %v, want %v", done, want)
	}
}

func TestAPlanLeavesOutWhatPassedAndKeepsWhatTheRestNeeds(t *testing.T) {
	all := []string{"lib", "login", "ui", "wm"}
	full := plan(testConfig, all, everything, nil)

	t.Run("everything passed", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(full.units()...))
		if got := slices.Concat(p.Caches, p.Shells, p.Builds, p.Jobs); len(got)+len(p.Lanes)+len(p.Packages) != 0 {
			t.Errorf("plans %+v, want nothing", p)
		}
	})
	t.Run("one target of a Go job is left", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(without(full.units(), []unit{"job / Go ui/2 (x86_64)"})...))
		want := goJob([]Target{target("ui/1"), target("ui/2"), target("lib:race")}, []Target{target("ui/2")}, X86_64)
		if !slices.Equal(p.Jobs, []Matrix{want}) || want.Run != "just gates ui/2" {
			t.Errorf("jobs %+v, want %+v", p.Jobs, want)
		}
		if got := names(slices.Concat(p.Caches, p.Shells, p.Builds)); !slices.Equal(got, []string{"Go build caches (x86_64)", "dev shells (x86_64)"}) || p.Shells[0].Run != "just build-shells ui" {
			t.Errorf("feeds the job with %+v %+v %+v, want its dev shell and the caches of its runner", p.Caches, p.Shells, p.Builds)
		}
	})
	t.Run("a VM job is left", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(without(full.units(), []unit{"wm / run / wm-vm (x86_64)"})...))
		if len(p.Lanes) != 1 || p.Lanes[0].Build.Name != "wm (x86_64)" || !slices.Equal(names(p.Lanes[0].Jobs), []string{"wm-vm (x86_64)"}) || len(p.Jobs) != 0 {
			t.Errorf("plans %+v, want wm's build and that job", p)
		}
	})
	t.Run("a lane's build is left", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(without(full.units(), []unit{"wm / build / wm (x86_64)"})...))
		if len(p.Lanes) != 1 || len(p.Lanes[0].Jobs) != 0 || p.Lanes[0].Jobs == nil {
			t.Errorf("plans %+v, want wm's build alone, with an empty list of jobs", p.Lanes)
		}
	})
	t.Run("a further job is left", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(without(full.units(), []unit{"job / ui / GPU (x86_64)"})...))
		if !slices.Equal(names(p.Jobs), []string{"ui / GPU (x86_64)"}) || !slices.Equal(names(p.Builds), []string{"ui (x86_64)"}) {
			t.Errorf("plans %v and the builds %v, want the job and its component's build", names(p.Jobs), names(p.Builds))
		}
	})
	t.Run("a package is left", func(t *testing.T) {
		p := plan(testConfig, all, everything, passedUnits(without(full.units(), []unit{"package / login (x86_64)"})...))
		if !slices.Equal(p.Packages, []string{"login"}) || len(p.Jobs) != 0 || len(p.Shells) != 1 || p.Shells[0].Run != "just build-shells login" {
			t.Errorf("plans %+v, want login's package and its dev shell", p)
		}
	})
}

func pushed(id int64, commit, conclusion string) pastRun {
	r := pastRun{ID: id, Commit: commit, Branch: "main", Event: eventPush, Conclusion: conclusion}
	r.HeadRepository.Name = ownRepository
	return r
}

func on(r pastRun, event, branch, repository string) pastRun {
	r.Event, r.Branch, r.HeadRepository.Name = event, branch, repository
	return r
}

func testHistory(log io.Writer, runs ...pastRun) history {
	return history{
		branch: branch{repository: ownRepository, name: "main"},
		run:    100,
		runs:   func() ([]pastRun, error) { return runs, nil },
		jobs:   func(run int64) ([]pastJob, error) { return nil, fmt.Errorf("run %d has no jobs", run) },
		inHead: func(commit string) (bool, error) {
			if commit == "unknown" {
				return false, errors.New("git does not know the commit")
			}
			return commit != "elsewhere", nil
		},
		log: log,
	}
}

func TestTheRunsThatCountAreThoseOfTheBranchSinceItsLastGreenOne(t *testing.T) {
	var log strings.Builder
	h := testHistory(&log,
		pushed(100, "head", ""),
		pushed(99, "i", "cancelled"),
		on(pushed(98, "h", "success"), "pull_request", "main", ownRepository),
		on(pushed(97, "g", "success"), eventPush, "main", forkRepository),
		on(pushed(96, "f", "success"), eventPush, "other", ownRepository),
		on(pushed(95, "e", "failure"), eventSchedule, "main", ownRepository),
		pushed(94, "elsewhere", "success"),
		pushed(93, "unknown", "success"),
		pushed(92, "d", "failure"),
		on(pushed(91, "c", "success"), eventSchedule, "main", ownRepository),
		pushed(90, "b", "failure"),
	)
	got := h.standing()
	if want := (standing{green: "c", later: []pastRun{pushed(99, "i", "cancelled"), pushed(92, "d", "failure")}}); !reflect.DeepEqual(got, want) {
		t.Errorf("standing %+v, want %+v", got, want)
	}
	if !strings.Contains(log.String(), "::warning::git does not know the commit: run 93 counts for nothing") {
		t.Errorf("the log is %q, want a warning of the commit git does not know", log.String())
	}
}

func TestOnlySoManyRunsAreRead(t *testing.T) {
	var runs []pastRun
	for i := range int64(2 * maxRunsRead) {
		runs = append(runs, pushed(90-i, "a", "failure"))
	}
	if got := testHistory(io.Discard, append(runs, pushed(1, "green", "success"))...).standing(); len(got.later) != maxRunsRead || got.later[0].ID != 90 || got.green != "green" {
		t.Errorf("reads %d runs from %d on, after %q", len(got.later), got.later[0].ID, got.green)
	}
}

func TestWhatDoesNotReadRunsAgainAndSaysSo(t *testing.T) {
	var log strings.Builder
	h := testHistory(&log)
	h.runs = func() ([]pastRun, error) { return nil, errors.New("HTTP 502\nbad gateway") }
	if got := h.standing(); got.green != "" || len(got.later) != 0 {
		t.Errorf("unreadable runs stand for %+v", got)
	}
	jobs := map[int64][]pastJob{2: {{Name: "job / Go lib:gates (x86_64)", Conclusion: "success"}}, 3: {{Name: "job / Go lib:race (x86_64)", Conclusion: "success"}}}
	h.jobs = func(run int64) ([]pastJob, error) {
		if jobs[run] == nil {
			return nil, errors.New("HTTP 500")
		}
		return jobs[run], nil
	}
	got := h.passed([]pastRun{pushed(3, "bad", "failure"), pushed(2, "a", "failure"), pushed(1, "b", "failure")}, func(commit string) (Plan, error) {
		if commit == "bad" {
			return Plan{}, errors.New("no diff")
		}
		return plan(testConfig, []string{"ui"}, nil, nil), nil
	})
	if want := passedUnits("job / Go lib:gates (x86_64)"); !maps.Equal(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
	for _, want := range []string{"::warning::HTTP 502 bad gateway: every component is planned\n", "::warning::HTTP 500: what run 1 passed runs again\n", "::warning::no diff: what run 3 passed runs again\n"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("the log %q lacks %q", log.String(), want)
		}
	}
}

func took(name, conclusion string, minutes int) pastJob {
	start := time.Date(2026, time.December, 30, 15, 0, 0, 0, time.UTC)
	return pastJob{Name: name, Conclusion: conclusion, StartedAt: start, CompletedAt: start.Add(time.Duration(minutes) * time.Minute)}
}

func TestTheTimesAreThoseOfTheNewestRunsThatPassedTheWork(t *testing.T) {
	var log strings.Builder
	h := testHistory(&log, pushed(100, "h", ""), on(pushed(9, "g", ""), "pull_request", "main", ownRepository), pushed(8, "f", ""), pushed(7, "e", ""), pushed(6, "d", ""), pushed(5, "c", ""))
	jobs := map[int64][]pastJob{
		100: {took("this run", "success", 1)},
		9:   {took("a pull request", "success", 1)},
		8:   {took("job / Go ui/1 ui/2 (x86_64)", "success", 4), took("job / Go lib:race (x86_64)", "failure", 1)},
		6:   {took("job / Go ui/1 (x86_64)", "success", 9), took("job / Go lib:race (x86_64)", "success", 5)},
		5:   {took("past the bound", "success", 1)},
	}
	h.jobs = func(run int64) ([]pastJob, error) {
		if jobs[run] == nil {
			return nil, errors.New("HTTP 500")
		}
		return jobs[run], nil
	}
	want := times{"job / Go ui/1 (x86_64)": 4 * time.Minute, "job / Go ui/2 (x86_64)": 4 * time.Minute, "job / Go lib:race (x86_64)": 5 * time.Minute}
	if got := h.times(); !maps.Equal(got, want) {
		t.Errorf("times %v, want %v", got, want)
	}
	if want := "::warning::HTTP 500: the times of run 7 order no job\n"; log.String() != want {
		t.Errorf("the log is %q, want %q", log.String(), want)
	}
	h.runs = func() ([]pastRun, error) { return nil, errors.New("HTTP 502") }
	if got := h.times(); len(got) != 0 || !strings.Contains(log.String(), "HTTP 502") {
		t.Errorf("runs that do not read time %v, and the log is %q", got, log.String())
	}
}

func TestTheLongestJobAndTheLaneWithTheLongestStartFirst(t *testing.T) {
	p := Plan{
		Jobs: []Matrix{{Name: "Go lib (x86_64)"}, {Name: "ui / GPU (x86_64)"}, {Name: "Go wm/1 wm/2 (x86_64)"}, {Name: "Go new (x86_64)"}, {Name: "Go ui (x86_64)"}},
		Lanes: []Lane{
			{Name: "login", Jobs: []Matrix{{Name: "short"}, {Name: "long"}}},
			{Name: "splash", Build: Matrix{Name: "splash"}},
			{Name: "wm", Jobs: []Matrix{{Name: "longest"}}},
		},
	}
	got := p.longestFirst(times{
		"job / Go lib (x86_64)": 2, "job / ui / GPU (x86_64)": 3, "job / Go wm/1 (x86_64)": 1, "job / Go wm/2 (x86_64)": 5, "job / Go ui (x86_64)": 2,
		"login / run / short": 1, "login / run / long": 6, "splash / build / splash": 2, "wm / run / longest": 7,
	})
	if want := []string{"Go new (x86_64)", "Go wm/1 wm/2 (x86_64)", "ui / GPU (x86_64)", "Go lib (x86_64)", "Go ui (x86_64)"}; !slices.Equal(names(got.Jobs), want) {
		t.Errorf("jobs %q, want %q", names(got.Jobs), want)
	}
	if got.Lanes[0].Name != "wm" || got.Lanes[1].Name != "login" || got.Lanes[2].Name != "splash" || !slices.Equal(names(got.Lanes[1].Jobs), []string{"long", "short"}) {
		t.Errorf("lanes %+v, want wm, login with its long job first, splash", got.Lanes)
	}
	if again := p.longestFirst(nil); !reflect.DeepEqual(again, p) {
		t.Errorf("without times the plan is %+v, want %+v as it was", again, p)
	}
}

func TestAPastRunIsReadOnce(t *testing.T) {
	asked := map[int64]int{}
	read := once(func(run int64) (int64, error) { asked[run]++; return 2 * run, nil })
	for _, run := range []int64{1, 2, 1} {
		if got, err := read(run); got != 2*run || err != nil {
			t.Errorf("read(%d) = %d, %v", run, got, err)
		}
	}
	if want := map[int64]int{1: 1, 2: 1}; !maps.Equal(asked, want) {
		t.Errorf("asked %v, want %v", asked, want)
	}
}

func TestTheAPIIsReadPageByPageAndNoFurtherThanTheBound(t *testing.T) {
	var paths []string
	total := 3
	a := actions{repository: ownRepository, workflow: "ci.yml", get: func(path string) ([]byte, error) {
		paths = append(paths, path)
		if strings.Contains(path, "/workflows/") {
			return []byte(`{"workflow_runs":[{"id":4,"head_sha":"a","head_branch":"main","event":"push","conclusion":null,"head_repository":{"full_name":"stubbedev/lys"}},{"id":7}]}`), nil
		}
		return fmt.Appendf(nil, `{"total_count":%d,"jobs":[{"name":"n","conclusion":null,"started_at":"2026-12-30T15:28:01Z","completed_at":null},{"name":"m","conclusion":"success"}]}`, total), nil
	}}
	runs, err := a.runs("main")
	if err != nil || len(runs) != 2 || runs[0].ID != 7 || !reflect.DeepEqual(runs[1], pushed(4, "a", "")) {
		t.Errorf("runs = %+v, %v", runs, err)
	}
	for _, tc := range []struct{ total, want int }{{2, 2}, {3, 4}, {1000, 2 * maxJobPages}} {
		total = tc.total
		if jobs, err := a.jobs(4); err != nil || len(jobs) != tc.want {
			t.Errorf("%d jobs read as %d, %v, want %d", tc.total, len(jobs), err, tc.want)
		}
	}
	if want := "repos/stubbedev/lys/actions/runs/4/jobs?per_page=100&page=2"; !slices.Contains(paths, want) {
		t.Errorf("requests %q, want %q", paths, want)
	}
	a.get = func(string) ([]byte, error) { return []byte("<html>"), nil }
	if _, err := a.jobs(4); err == nil || !strings.Contains(err.Error(), "parse repos/stubbedev/lys/actions/runs/4/jobs") {
		t.Errorf("an answer that is no JSON reads as %v", err)
	}
}

func TestSincePassedIsForAPushToTheDefaultBranchAlone(t *testing.T) {
	flags := func(ref string, more ...string) []string {
		return append([]string{"-github", "-caches", "c.json", "-cache-ref", ref, "-default-ref", mainRef, "-repository", ownRepository, "-head-repository", ownRepository, "-cache-token"}, more...)
	}
	since := []string{"-since-passed", "-workflow", "ci.yml", "-run-id", "7"}
	for _, args := range [][]string{
		flags("refs/pull/7/merge", since...),
		flags(mainRef, append([]string{"-all"}, since...)...),
		flags(mainRef, append([]string{"-base", "HEAD"}, since...)...),
	} {
		if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "-since-passed plans a push") {
			t.Errorf("run(%v) = %v, want it refused", args, err)
		}
	}
	for _, args := range [][]string{since, flags(mainRef, "-since-passed"), flags(mainRef, since[:3]...), flags(mainRef, since[3:]...)} {
		if err := run(args, io.Discard, noEnv, noAPI); err == nil || !strings.Contains(err.Error(), "-workflow and -run-id go together") {
			t.Errorf("run(%v) = %v, want the flags refused apart", args, err)
		}
	}
}
