package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const (
	eventPush     = "push"
	eventSchedule = "schedule"
	eventDispatch = "workflow_dispatch"
)

// pastRun is a run of the workflow, as GitHub's API describes it.
type pastRun struct {
	ID             int64  `json:"id"`
	Commit         string `json:"head_sha"`
	Branch         string `json:"head_branch"`
	Event          string `json:"event"`
	Conclusion     string `json:"conclusion"`
	HeadRepository struct {
		Name string `json:"full_name"`
	} `json:"head_repository"`
}

// pastJob is a job of a run, as GitHub's API describes it.
type pastJob struct {
	Name        string    `json:"name"`
	Conclusion  string    `json:"conclusion"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
}

// branch is where the runs whose results count ran: on commits of repository's
// own branch name. A pull request's run is on none, whatever its branch is
// called, since its commit was tested merged into another.
type branch struct{ repository, name string }

func (b branch) ran(r pastRun, events ...string) bool {
	return r.HeadRepository.Name == b.repository && r.Branch == b.name && slices.Contains(events, r.Event)
}

// history is what GitHub and git tell of the runs before run.
type history struct {
	branch branch
	run    int64
	runs   func() ([]pastRun, error)
	jobs   func(run int64) ([]pastJob, error)
	// inHead reports whether HEAD holds commit.
	inHead func(commit string) (bool, error)
	log    io.Writer
}

// warn shows an annotation on the run, for what makes it run more than it may
// have to.
func (h history) warn(err error, then string) {
	fmt.Fprintf(h.log, "::warning::%s: %s\n", strings.ReplaceAll(err.Error(), "\n", " "), then)
}

// maxRunsRead bounds the runs whose jobs a plan reads, a request or two each.
const maxRunsRead = 10

// standing is what the runs before this one show of HEAD.
type standing struct {
	// green is the newest commit in HEAD a whole run passed on, empty for none.
	green string
	// later are the runs of pushes after that one, the newest first.
	later []pastRun
}

// standing reads which commit passed last and the runs since. What it cannot
// read stands for nothing.
func (h history) standing() standing {
	runs, err := h.runs()
	if err != nil {
		h.warn(err, "every component is planned")
		return standing{}
	}
	var s standing
	for _, r := range runs {
		if r.ID == h.run || !h.branch.ran(r, eventPush, eventSchedule, eventDispatch) {
			continue
		}
		in, err := h.inHead(r.Commit)
		if err != nil {
			h.warn(err, fmt.Sprintf("run %d counts for nothing", r.ID))
			continue
		}
		if !in {
			continue
		}
		if r.Conclusion == jobSuccess {
			s.green = r.Commit
			return s
		}
		if h.branch.ran(r, eventPush) && len(s.later) < maxRunsRead {
			s.later = append(s.later, r)
		}
	}
	return s
}

// passed is the work that passed in one of runs and that nothing changed since
// touches, which since plans from a run's commit.
func (h history) passed(runs []pastRun, since func(commit string) (Plan, error)) passed {
	done := passed{}
	for _, r := range runs {
		jobs, err := h.jobs(r.ID)
		if err != nil {
			h.warn(err, fmt.Sprintf("what run %d passed runs again", r.ID))
			continue
		}
		changed, err := since(r.Commit)
		if err != nil {
			h.warn(err, fmt.Sprintf("what run %d passed runs again", r.ID))
			continue
		}
		done.addUnchanged(jobs, changed)
	}
	return done
}

// times is how long the job that did a piece of work took when it last passed.
type times map[unit]time.Duration

// maxRunsTimed bounds the runs whose jobs a plan reads the times of.
const maxRunsTimed = 3

// times reads them from the newest runs of the branch, a job that did several
// pieces of work counting whole for each.
func (h history) times() times {
	took := times{}
	runs, err := h.runs()
	if err != nil {
		h.warn(err, "the jobs start in the order ci/components.json lists them")
		return took
	}
	runs = slices.DeleteFunc(slices.Clone(runs), func(r pastRun) bool {
		return r.ID == h.run || !h.branch.ran(r, eventPush, eventSchedule, eventDispatch)
	})
	for _, r := range runs[:min(len(runs), maxRunsTimed)] {
		jobs, err := h.jobs(r.ID)
		if err != nil {
			h.warn(err, fmt.Sprintf("the times of run %d order no job", r.ID))
			continue
		}
		for _, job := range jobs {
			if job.Conclusion != jobSuccess {
				continue
			}
			for _, u := range unitsOf(job.Name) {
				if _, newer := took[u]; !newer {
					took[u] = job.CompletedAt.Sub(job.StartedAt)
				}
			}
		}
	}
	return took
}

// actions reads GitHub's API through get.
type actions struct {
	repository string
	workflow   string
	get        func(path string) ([]byte, error)
}

const pageSize = 100

func (a actions) runs(branch string) ([]pastRun, error) {
	var page struct {
		Runs []pastRun `json:"workflow_runs"`
	}
	path := fmt.Sprintf("repos/%s/actions/workflows/%s/runs?branch=%s&per_page=%d", a.repository, a.workflow, branch, pageSize)
	if err := a.read(path, &page); err != nil {
		return nil, err
	}
	slices.SortStableFunc(page.Runs, func(x, y pastRun) int { return cmp.Compare(y.ID, x.ID) })
	return page.Runs, nil
}

// maxJobPages bounds the requests for one run's jobs. A job past them is one
// that is not known to have passed.
const maxJobPages = 2

func (a actions) jobs(run int64) ([]pastJob, error) {
	var all []pastJob
	for page := 1; page <= maxJobPages; page++ {
		var read struct {
			Total int       `json:"total_count"`
			Jobs  []pastJob `json:"jobs"`
		}
		if err := a.read(fmt.Sprintf("repos/%s/actions/runs/%d/jobs?per_page=%d&page=%d", a.repository, run, pageSize, page), &read); err != nil {
			return nil, err
		}
		all = append(all, read.Jobs...)
		if len(all) >= read.Total {
			break
		}
	}
	return all, nil
}

func (a actions) read(path string, into any) error {
	data, err := a.get(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

// ghAPI is GitHub's answer for path, through gh and the token it finds.
func ghAPI(path string) ([]byte, error) {
	out, err := exec.Command("gh", "api", path).Output() //nolint:gosec // a read of the API of the repository the workflow names
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, fmt.Errorf("read %s of GitHub: %w", path, err)
	}
	return out, nil
}

// inHead reports whether HEAD of the repository at root holds commit.
func inHead(root, commit string) (bool, error) {
	_, err := git(root, "merge-base", "--is-ancestor", commit, "HEAD")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}
