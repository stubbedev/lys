package shell

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	defaultWait = 10 * time.Minute
	maxWait     = time.Hour
)

// The actions of the tool jobs.
const (
	actionList = tool.ActionList
	actionRead = "read"
	actionWait = "wait"
	actionStop = "stop"
)

type jobsArgs struct {
	Action  string          `json:"action" enum:"list,read,wait,stop" doc:"List the jobs, read what one wrote since you last read it, wait until one ends, or stop one."`
	Job     agentsapi.JobID `json:"job,omitempty" doc:"The job, like job-1. Waiting without one waits for the first that ends."`
	Timeout int             `json:"timeout,omitempty" doc:"How many seconds to wait at most; 600 unless given, at most 3600."`
}

type jobsAction struct {
	message string
	do      func(context.Context) string
}

// text says what is done, for job or without one.
func (a jobsAction) text(job agentsapi.JobID) string {
	if job == "" {
		return locale.Text(a.message)
	}
	return locale.Text(a.message+"-one", i18n.Str("job", string(job)))
}

func (s *shell) jobsTool() tool.Tool {
	return tool.Define(tool.Spec{
		Name: toolname.Jobs, Description: "Look after the commands that run in the background. You are told when one ends, so do not ask for it over and over.",
		Parallel: true,
	}, func(_ context.Context, args jobsArgs) (tool.Plan, error) {
		wait := cmp.Or(time.Duration(args.Timeout)*time.Second, defaultWait)
		if wait < 0 || wait > maxWait {
			return tool.Plan{}, fmt.Errorf("timeout is between 1 and %d seconds", int(maxWait.Seconds()))
		}
		if args.Action == actionList {
			args.Job = ""
		}
		var one *job
		if args.Job != "" || args.Action == actionRead || args.Action == actionStop {
			var err error
			if one, err = s.job(args.Job); err != nil {
				return tool.Plan{}, err
			}
		}
		action, ok := map[string]jobsAction{
			actionList: {"agents-jobs-list", func(context.Context) string { return s.list() }},
			actionRead: {"agents-jobs-read", func(context.Context) string { return s.read(one) }},
			actionWait: {"agents-jobs-wait", func(ctx context.Context) string { return s.wait(ctx, one, wait) }},
			actionStop: {"agents-jobs-stop", func(context.Context) string {
				s.mu.Lock()
				one.told = true
				s.mu.Unlock()
				one.command.stop()
				return s.read(one)
			}},
		}[args.Action]
		if !ok {
			return tool.Plan{}, fmt.Errorf("there is no action %q", args.Action)
		}
		return tool.Plan{Action: action.text(args.Job), Run: func(ctx context.Context, _ func(string)) (tool.Output, error) {
			text := action.do(ctx)
			return tool.Output{Text: text, Detail: agentsapi.Detail{Job: args.Job}}, context.Cause(ctx)
		}}, nil
	})
}

func (s *shell) job(id agentsapi.JobID) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, len(s.jobs))
	for i, j := range s.jobs {
		if j.ID == id {
			return j, nil
		}
		ids[i] = string(j.ID)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("there is no job %q, nor any other", id)
	}
	return nil, fmt.Errorf("there is no job %q; the jobs are %s", id, strings.Join(ids, ", "))
}

func (j *job) status() string {
	switch {
	case !j.Ended.IsZero():
		return endedWith(j.Exit)
	case j.command.terminal == nil:
		return "runs"
	}
	switch j.hidden {
	case hiddenAsked:
		return "runs and asks for a password or the like, which the user was asked to type"
	case hiddenRefused:
		return "runs and asks for a password or the like, which the user did not type; stop it unless it goes on"
	case hiddenNothing, hiddenGiven:
	}
	if j.saidHarmless() {
		return "runs on a terminal; the user says that it asks for no password, so you may type"
	}
	return "runs on a terminal"
}

func (s *shell) list() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) == 0 {
		return "There are no jobs."
	}
	var out strings.Builder
	for _, j := range s.jobs {
		fmt.Fprintf(&out, "%s %s: %s\n", j.ID, j.status(), j.Command)
	}
	return out.String()
}

// read is what a job wrote since it was last read, and how it is.
func (s *shell) read(j *job) string {
	select {
	case <-j.command.Ended():
		s.settle(j)
	default:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	text, total := j.output.since(j.read)
	j.read = total
	if text == "" {
		text = "Nothing new was written."
	}
	return joined(text, fmt.Sprintf("[%s %s.]", j.ID, j.status()))
}

// settle records the end of a job that is read before its watcher did.
func (s *shell) settle(j *job) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j.told = true
	if j.Ended.IsZero() {
		j.Ended, j.Exit = s.now().UTC(), j.command.Exit()
	}
}

// wait waits until one job ends, or without one the first that runs.
func (s *shell) wait(ctx context.Context, one *job, most time.Duration) string {
	s.mu.Lock()
	var running []*job
	for _, j := range s.jobs {
		if (one == nil && j.Ended.IsZero()) || one == j {
			running = append(running, j)
		}
	}
	s.mu.Unlock()
	if len(running) == 0 {
		return "No job runs."
	}
	ctx, cancel := context.WithTimeout(ctx, most)
	defer cancel()
	first := make(chan *job, len(running))
	for _, j := range running {
		go func() {
			select {
			case <-j.command.Ended():
				first <- j
			case <-ctx.Done():
			}
		}()
	}
	select {
	case j := <-first:
		return s.read(j)
	case <-ctx.Done():
		return fmt.Sprintf("None ended within %v.", most)
	}
}
