// Package shell is the tools that run commands and look after those that go
// on in the background.
package shell

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	defaultPatience = time.Minute
	maxPatience     = 15 * time.Minute
	// maxJobs is how many commands may go on in the background at once.
	maxJobs = 8
	// maxNoted is how much of its output the model is told of a job that
	// ended.
	maxNoted = 2_000
)

// Kit makes the tools; now is the clock that jobs are dated by.
func Kit(env xdg.Env, now func() time.Time) tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		s := &shell{place: place, bounds: files.NewBounds(place, env), now: now, state: state{dir: place.Root, env: place.Environ}}
		return tool.Set{Tools: []tool.Tool{s.command(), s.typeTool(), s.jobsTool()}, Jobs: []tool.Jobs{s}, Closers: []io.Closer{s}}, nil
	}
}

type job struct {
	agentsapi.Job
	// dir is where it was started, and claims what it was allowed for.
	dir     string
	claims  []tool.Claim
	command *command
	output  *output
	// hidden is how it stands with what it reads without showing it.
	hidden hidden
	// read is how much of the output the model has read.
	read int64
	// told is a job whose end the model knows.
	told bool
}

type shell struct {
	place  tool.Place
	bounds files.Bounds
	now    func() time.Time

	mu     sync.Mutex
	state  state
	jobs   []*job
	files  int
	closed bool
	// watched are the jobs whose end is waited for, and the commands on a
	// terminal.
	watched sync.WaitGroup
}

type commandArgs struct {
	Command    string `json:"command" doc:"The command, for the POSIX shell. It reads nothing unless it has a terminal."`
	Dir        string `json:"working_dir,omitempty" doc:"The directory to run it in; where the last command ended unless given."`
	Terminal   bool   `json:"in_terminal,omitempty" doc:"Run it on a terminal, for a program that asks something or wants one. It returns once the program writes nothing for a second, and what still runs is a job that you type into with the tool type."`
	Background bool   `json:"run_in_background,omitempty" doc:"Return at once and let it go on as a job: for servers and long builds."`
	Patience   int    `json:"background_after,omitempty" doc:"After how many seconds a command that still runs becomes a job; 60 unless given, at most 900."`
}

func (s *shell) command() tool.Tool {
	return tool.Define(tool.Spec{
		Name: ruleShell, Description: "Run a command. The directory and the exported variables stay for the next one; nothing else of the shell does. " +
			"The first one starts in the project's folder, so no cd is needed to get there. " +
			"To look into files take read and search, not cat, head or grep. " +
			"What it leaves running is ended with it, unless it runs in the background. Long output is cut in the middle and kept whole in a file. " +
			"Simple commands that only read run without asking the user. " +
			"On a terminal the user types passwords themselves, when a program asks for one. A program that edits its line itself, as many interpreters do, does not show what is typed either: turn that off, like bash --noediting, or give it a script.",
	}, func(ctx context.Context, args commandArgs) (tool.Plan, error) {
		if strings.TrimSpace(args.Command) == "" {
			return tool.Plan{}, errors.New("the command is empty")
		}
		if strings.ContainsRune(args.Command, 0) {
			return tool.Plan{}, errors.New("the command holds a zero byte")
		}
		patience := cmp.Or(time.Duration(args.Patience)*time.Second, defaultPatience)
		if patience < 0 || patience > maxPatience {
			return tool.Plan{}, fmt.Errorf("background_after is between 1 and %d seconds", int(maxPatience.Seconds()))
		}
		s.mu.Lock()
		from := s.state
		s.mu.Unlock()
		if args.Dir != "" {
			dir, err := files.Resolve(from.dir, args.Dir)
			if err != nil {
				return tool.Plan{}, fmt.Errorf("working_dir: %w", err)
			}
			from.dir = dir
		}
		if info, err := os.Stat(from.dir); err != nil || !info.IsDir() {
			return tool.Plan{}, fmt.Errorf("there is no directory %s; give another working_dir", from.dir)
		}
		command := i18n.Str("command", args.Command)
		action := locale.Text("agents-run", command)
		if from.dir != s.place.Root {
			action = locale.Text("agents-run-in", command, i18n.Str("dir", files.Shown(s.place.Root, from.dir)))
		}
		at := place{Bounds: s.bounds, dir: from.dir, path: process.Variable(from.env, "PATH"), trusted: s.place.Trusted()}
		scripts, err := s.scripts(ctx, args.Command, at)
		if err != nil {
			return tool.Plan{}, err
		}
		wanted := order{text: args.Command, from: from, claims: judge(args.Command, at), starts: start}
		if args.Terminal {
			wanted.starts = startOnTerminal
		}
		plan := scripted(tool.Plan{Action: action, Command: args.Command, Claims: wanted.claims, Run: func(ctx context.Context, live func(string)) (tool.Output, error) {
			if args.Background {
				return s.launch(wanted)
			}
			return s.run(ctx, wanted, patience, live)
		}}, scripts)
		note := strings.TrimSpace(strings.TrimPrefix(plan.Action, action))
		plan.Shows = func(context.Context) (agentsapi.Detail, error) {
			return agentsapi.Detail{Command: args.Command, Dir: from.dir, Note: note}, nil
		}
		return plan, nil
	})
}

// order is a command that is to run.
type order struct {
	text   string
	from   state
	claims []tool.Claim
	starts func(text string, from state, out io.Writer) (*command, error)
}

func (s *shell) begin(o order, live func(string)) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("the session has ended")
	}
	s.files++
	out := &output{path: filepath.Join(s.place.Scratch, fmt.Sprintf("command-%d.log", s.files)), live: live}
	p, err := o.starts(o.text, o.from, out)
	if err != nil {
		return nil, err
	}
	j := &job{Job: agentsapi.Job{Command: o.text, Started: s.now().UTC()}, dir: o.from.dir, claims: o.claims, command: p, output: out}
	if p.terminal != nil {
		s.watched.Go(func() { s.mind(j) })
	}
	return j, nil
}

func (s *shell) running() int {
	n := 0
	for _, j := range s.jobs {
		if j.Ended.IsZero() {
			n++
		}
	}
	return n
}

// enlist makes a command that runs a job.
func (s *shell) enlist(j *job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running() >= maxJobs {
		return fmt.Errorf("%d jobs run in the background already; stop one of them first", maxJobs)
	}
	j.output.quiet()
	j.ID = agentsapi.JobID(fmt.Sprintf("job-%d", len(s.jobs)+1))
	s.jobs = append(s.jobs, j)
	s.place.Host.JobChanged(j.Job)
	s.watched.Go(func() { s.watch(j) })
	return nil
}

// watch tells of a job that ended, once.
func (s *shell) watch(j *job) {
	<-j.command.Ended()
	j.output.close()
	s.mu.Lock()
	defer s.mu.Unlock()
	j.Ended, j.Exit = s.now().UTC(), j.command.Exit()
	s.place.Host.JobChanged(j.Job)
	if j.told || s.closed {
		return
	}
	j.told = true
	text, total := j.output.since(j.read)
	j.read = total
	if over := len(text) - maxNoted; over > 0 {
		text = "…" + strings.ToValidUTF8(text[over:], "")
	}
	s.place.Host.Note(fmt.Sprintf("%s (%s) %s. The end of its output:\n%s", j.ID, j.Command, endedWith(j.Exit), text))
}

func endedWith(exit int) string {
	if exit == process.Signalled {
		return "was ended by a signal"
	}
	return fmt.Sprintf("ended with exit status %d", exit)
}

func (s *shell) launch(o order) (tool.Output, error) {
	j, err := s.begin(o, nil)
	if err != nil {
		return tool.Output{}, err
	}
	if err := s.enlist(j); err != nil {
		j.command.stop()
		return tool.Output{}, err
	}
	return tool.Output{Text: fmt.Sprintf("It runs as %s. You are told when it ends.", j.ID), Detail: agentsapi.Detail{Job: j.ID}}, nil
}

func (s *shell) run(ctx context.Context, o order, patience time.Duration, live func(string)) (tool.Output, error) {
	j, err := s.begin(o, live)
	if err != nil {
		return tool.Output{}, err
	}
	timer := time.NewTimer(patience)
	defer timer.Stop()
	var rests <-chan struct{}
	if j.command.terminal != nil {
		looking, stop := context.WithCancel(ctx)
		defer stop()
		rests = s.rests(looking, j)
	}
	select {
	case <-j.command.Ended():
	case <-ctx.Done():
		j.command.stop()
		text, _ := j.output.since(0)
		j.output.close()
		return tool.Output{Text: text}, context.Cause(ctx)
	case <-rests:
		return s.goesOn(j)
	case <-timer.C:
		return s.goesOn(j)
	}
	j.output.close()
	text, _ := j.output.since(0)
	exit := j.command.Exit()
	var notes []string
	if exit != 0 {
		notes = append(notes, "[It "+endedWith(exit)+".]")
	}
	if left := j.command.left; left != nil {
		s.mu.Lock()
		if left.dir != s.state.dir {
			notes = append(notes, "[The directory is now "+left.dir+".]")
		}
		s.state = *left
		s.mu.Unlock()
	}
	if text == "" && len(notes) == 0 {
		text = "It ended well and wrote nothing."
	}
	return tool.Output{Text: joined(text, notes...), Detail: agentsapi.Detail{Exit: &exit}}, nil
}

// goesOn has a command that still runs go on as a job.
func (s *shell) goesOn(j *job) (tool.Output, error) {
	if err := s.enlist(j); err != nil {
		j.command.stop()
		text, _ := j.output.since(0)
		j.output.close()
		return tool.Output{Text: text}, fmt.Errorf("it was ended as it still ran: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	text, total := j.output.since(j.read)
	j.read = max(j.read, total)
	how := "still runs, now as " + string(j.ID)
	if j.command.terminal != nil {
		how = j.status() + ", as " + string(j.ID)
	}
	return tool.Output{Text: joined(text, "[It "+how+". You are told when it ends.]"), Detail: agentsapi.Detail{Job: j.ID}}, nil
}

func joined(text string, notes ...string) string {
	if text != "" {
		notes = append([]string{strings.TrimSuffix(text, "\n")}, notes...)
	}
	return strings.Join(notes, "\n")
}

// Close implements io.Closer: the jobs end with the session.
func (s *shell) Close() error {
	s.mu.Lock()
	s.closed = true
	jobs := slices.Clone(s.jobs)
	s.mu.Unlock()
	var all sync.WaitGroup
	for _, j := range jobs {
		all.Go(j.command.stop)
	}
	all.Wait()
	s.watched.Wait()
	return nil
}

// Stop implements tool.Jobs.
func (s *shell) Stop(id agentsapi.JobID) error {
	j, err := s.job(id)
	if err != nil || s.finished(j) {
		return tool.ErrNoJob
	}
	j.command.stop()
	return nil
}

func (s *shell) finished(j *job) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !j.Ended.IsZero()
}
