package shell

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/tooltest"
)

type host struct {
	tool.Host
	mu    sync.Mutex
	jobs  []agentsapi.Job
	notes chan string
	// secrets are those that the user is asked for.
	secrets chan wanted
}

func (h *host) JobChanged(j agentsapi.Job) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.jobs = append(h.jobs, j)
}

func (h *host) Note(text string) { h.notes <- text }

type session struct {
	*testing.T
	root    string
	scratch string
	host    *host
	tools   tool.Set
	allowed tooltest.Consents
	live    strings.Builder
}

func open(t *testing.T) *session {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &session{T: t, root: root, scratch: filepath.Join(t.TempDir(), "scratch"), host: &host{notes: make(chan string, 20), secrets: make(chan wanted, 20)}, allowed: tooltest.Consents{}}
	s.tools, err = Kit(env, time.Now)(t.Context(), tool.Place{
		Root: root, Scratch: s.scratch, Host: s.host, Trusted: func() bool { return false }, Consents: s.allowed,
		Environ: []string{"PATH=" + os.Getenv("PATH"), "GIVEN=yes", "CDPATH=/", "PAGER=less"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.tools.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

type args = map[string]any

func (s *session) call(ctx context.Context, name string, a args) (tool.Output, error) {
	s.Helper()
	found, err := s.tools.Find(name)
	if err != nil {
		s.Fatal(err)
	}
	plan, err := found.Plan(ctx, encoded(s.T, a))
	if err != nil {
		return tool.Output{}, err
	}
	return plan.Run(ctx, func(text string) { s.live.WriteString(text) })
}

func encoded(t *testing.T, a args) []byte {
	t.Helper()
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (s *session) runs(command, want string) tool.Output {
	s.Helper()
	out, err := s.call(s.Context(), "shell", args{"command": command})
	if err != nil || out.Text != want {
		s.Errorf("%q gives %q, %v, want %q", command, out.Text, err, want)
	}
	return out
}

func TestCommands(t *testing.T) {
	s := open(t)
	if err := os.MkdirAll(filepath.Join(s.root, "a dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.runs("echo one; echo two >&2", "one\ntwo")
	s.runs("true", "It ended well and wrote nothing.")
	if out := s.runs("echo x; exit 3", "x\n[It ended with exit status 3.]"); out.Detail.Exit == nil || *out.Detail.Exit != 3 {
		t.Errorf("exit %v", out.Detail.Exit)
	}
	s.runs("kill -9 $$", "[It was ended by a signal.]")
	s.runs("cat", "It ended well and wrote nothing.")
	s.runs("printf '\\033[31mred\\033[0m 1%%\\r2%%\\r\\n'", "red 2%"[4:])
	s.runs("echo $PAGER $LYS_AGENT $GIVEN $#", "cat 1 yes 0")
	s.runs("cd 'a dir' && export KEPT=\"a\nb\" LOST_NOT=1; plain=1", "[The directory is now "+s.root+"/a dir.]")
	s.runs("echo \"$KEPT$plain\"; pwd", "a\nb\n"+s.root+"/a dir")
	s.runs("unset KEPT; cd ..; exit 1", "[It ended with exit status 1.]\n[The directory is now "+s.root+".]")
	s.runs("echo \"[$KEPT]\"", "[]")
	out, err := s.call(t.Context(), "shell", args{"command": "pwd", "working_dir": "a dir"})
	if err != nil || out.Text != s.root+"/a dir\n[The directory is now "+s.root+"/a dir.]" {
		t.Errorf("with a directory %q, %v", out.Text, err)
	}
	for _, a := range []args{{"command": " "}, {"command": "a\x00b"}, {"command": "true", "working_dir": "/gone"}, {"command": "true", "background_after": -1}, {"command": "true", "background_after": 901}} {
		if out, err := s.call(t.Context(), "shell", a); err == nil {
			t.Errorf("%v gives %q", a, out.Text)
		}
	}
}

func TestWhatACommandLeavesRunningEndsWithIt(t *testing.T) {
	t.Parallel()
	s := open(t)
	s.runs("sleep 1000 & echo $! > pid", "It ended well and wrote nothing.")
	pid, err := os.ReadFile(filepath.Join(s.root, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	s.runs("while kill -0 "+strings.TrimSpace(string(pid))+" 2>/dev/null; do sleep 0.01; done", "It ended well and wrote nothing.")
}

func TestLongOutputIsCutAndKept(t *testing.T) {
	s := open(t)
	out, err := s.call(t.Context(), "shell", args{"command": "echo begin; seq 100000; echo end"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Text) > maxText+300 || !strings.HasPrefix(out.Text, "begin\n1\n") || !strings.HasSuffix(out.Text, "100000\nend") {
		t.Errorf("%d bytes", len(out.Text))
	}
	_, path, _ := strings.Cut(out.Text, "whole output is in ")
	path, _, _ = strings.Cut(path, ".]\n")
	if data, err := os.ReadFile(path); err != nil || strings.Count(string(data), "\n") != 100002 || !strings.HasPrefix(string(data), "begin\n1\n") {
		t.Errorf("the file %q holds %d bytes, %v", path, len(data), err)
	}
	if text := s.live.String(); text != string(must(os.ReadFile(path))) {
		t.Errorf("%d bytes were told live", len(text))
	}
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

func TestCancelEndsACommand(t *testing.T) {
	t.Parallel()
	s := open(t)
	for _, command := range []string{"echo out; : > ready; sleep 1000", "trap '' INT TERM; echo out; : > ready; while :; do sleep 0.05; done"} {
		ctx, cancel := context.WithCancelCause(t.Context())
		why := errors.New("why")
		go func() {
			for {
				if err := os.Remove(filepath.Join(s.root, "ready")); err == nil {
					cancel(why)
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
		if out, err := s.call(ctx, "shell", args{"command": command}); !errors.Is(err, why) || out.Text != "out\n" {
			t.Errorf("%q gives %q, %v", command, out.Text, err)
		}
	}
}

func (s *session) jobs(want string, a args) {
	s.Helper()
	out, err := s.call(s.Context(), "jobs", a)
	got := out.Text
	if err != nil {
		got = "error: " + err.Error()
	}
	if got != want {
		s.Errorf("jobs %v gives %q, want %q", a, got, want)
	}
}

func TestJobs(t *testing.T) {
	t.Parallel()
	s := open(t)
	s.jobs("There are no jobs.", args{"action": "list"})
	s.jobs("No job runs.", args{"action": "wait"})
	s.jobs(`error: there is no job "", nor any other`, args{"action": "read"})
	start := args{"command": "echo one; until [ -e go ]; do sleep 0.01; done; echo two; exit 4", "run_in_background": true}
	if out, err := s.call(t.Context(), "shell", start); err != nil || out.Detail.Job != "job-1" {
		t.Fatalf("%+v, %v", out, err)
	}
	s.jobs("job-1 runs: "+start["command"].(string)+"\n", args{"action": "list"})
	s.jobs(`error: there is no job "job-2"; the jobs are job-1`, args{"action": "read", "job": "job-2"})
	s.runs("touch go", "It ended well and wrote nothing.")
	if note := <-s.host.notes; !strings.HasSuffix(note, "ended with exit status 4. The end of its output:\none\ntwo\n") {
		t.Errorf("noted %q", note)
	}
	s.jobs("Nothing new was written.\n[job-1 ended with exit status 4.]", args{"action": "read", "job": "job-1"})
	if n := len(s.host.jobs); n != 2 || !s.host.jobs[0].Ended.IsZero() || s.host.jobs[1].Exit != 4 {
		t.Errorf("told of %+v", s.host.jobs)
	}

	if _, err := s.call(t.Context(), "shell", args{"command": "sleep 1000", "run_in_background": true}); err != nil {
		t.Fatal(err)
	}
	s.jobs("None ended within 1s.", args{"action": "wait", "timeout": 1})
	s.jobs("Nothing new was written.\n[job-2 was ended by a signal.]", args{"action": "stop", "job": "job-2"})
	if err := s.tools.StopJob("job-2"); !errors.Is(err, tool.ErrNoJob) {
		t.Errorf("stopping it again: %v", err)
	}
	s.jobs(`error: the arguments of jobs: "action" is missing`, args{})
	s.jobs(`error: there is no action "x"`, args{"action": "x"})
}

func TestACommandThatTakesLongBecomesAJob(t *testing.T) {
	t.Parallel()
	s := open(t)
	command := args{"command": "echo one; cd /; until [ -e " + s.root + "/go ]; do sleep 0.01; done; echo two", "background_after": 1}
	out, err := s.call(t.Context(), "shell", command)
	if err != nil || out.Detail.Job != "job-1" || out.Text != "one\n[It still runs, now as job-1. You are told when it ends.]" {
		t.Fatalf("%+v, %v", out, err)
	}
	s.runs("touch go; pwd", s.root)
	if note := <-s.host.notes; !strings.HasSuffix(note, "output:\ntwo\n") {
		t.Errorf("noted %q", note)
	}
}

func TestOnlySoManyJobsRunAndAllEndWithTheSession(t *testing.T) {
	s := open(t)
	sleep := args{"command": "sleep 1000", "run_in_background": true}
	for range maxJobs {
		if _, err := s.call(t.Context(), "shell", sleep); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.call(t.Context(), "shell", sleep); err == nil {
		t.Error("one more runs")
	}
	if err := s.tools.StopJob("job-1"); err != nil {
		t.Error(err)
	}
	if err := s.tools.Close(); err != nil {
		t.Error(err)
	}
	if last := s.host.jobs[len(s.host.jobs)-1]; len(s.host.jobs) != 2*maxJobs || last.Ended.IsZero() {
		t.Errorf("told of %d changes", len(s.host.jobs))
	}
	if _, err := s.call(t.Context(), "shell", args{"command": "true"}); err == nil {
		t.Error("a command runs after the end")
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"a\x1b[1;31mb\x1b[m\x1b]0;title\x07c\x1b(B": "abc",
		"10%\r20%\r\nnext":                          "20%\nnext",
		"a\x00\x08\xffb\tc":                         "a\ufffdb\tc",
	} {
		if got := clean(in); got != want {
			t.Errorf("%q reads %q, want %q", in, got, want)
		}
	}
}

func TestAnOutputFromElsewhereIsAsShortAsOneOfItsOwn(t *testing.T) {
	if got := Bounded("a\x1b[1mb\r\n"); got != "ab\n" {
		t.Errorf("a short one reads %q", got)
	}
	got := Bounded("begin " + strings.Repeat("ø", maxText) + " end")
	if len(got) > maxText+100 || !strings.HasPrefix(got, "begin ") || !strings.HasSuffix(got, " end") || !strings.Contains(got, "bytes are left out here.]") || !utf8.ValidString(got) {
		t.Errorf("a long one reads %d bytes: %.40q", len(got), got)
	}
}

func FuzzLiveOutput(f *testing.F) {
	f.Add("a\x1b[31mø\x1b[0m", 3)
	f.Fuzz(func(t *testing.T, text string, at int) {
		if at < 0 || at > len(text) || strings.ContainsAny(text, "\r") || len(text) > maxEscape {
			return
		}
		var live strings.Builder
		o := output{live: func(s string) { live.WriteString(s) }}
		for _, part := range []string{text[:at], text[at:]} {
			if n, err := o.Write([]byte(part)); n != len(part) || err != nil {
				t.Fatal(n, err)
			}
		}
		if want := clean(text); !strings.HasPrefix(want, live.String()) && !strings.Contains(want, "\ufffd") {
			t.Errorf("%q cut at %d is told as %q, want %q", text, at, live.String(), want)
		}
	})
}
