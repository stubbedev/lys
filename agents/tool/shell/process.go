package shell

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/posixsh"
)

// wrapper runs the command that is its argument, and leaves the directory
// and the environment it ended with on descriptor 3, for the next command.
const wrapper = `trap 's=$?; { printf "%s\0" "$PWD"; command env -0; } >&3 2>/dev/null; exit $s' EXIT
eval "shift
$1"`

const (
	// afterwards is how long what a command left running may hold its output
	// open once the command itself ended.
	afterwards = time.Second
	// killAfter is how long a command may take to heed the interrupt.
	killAfter = 3 * time.Second
	// noExit is the status of a command that a signal ended.
	noExit = -1
)

// state is what one command leaves for the next. It is never written to a
// disk, as an environment holds secrets.
type state struct {
	dir string
	env []string
}

// fixed is what every command finds in its environment: that an agent runs
// it, that nobody turns pages or sees colours, and that git leaves its index
// alone when it only looks.
var fixed = []string{
	"LYS_AGENT=1", "GIT_OPTIONAL_LOCKS=0", "PAGER=cat", "GIT_PAGER=cat", "MANPAGER=cat", "NO_COLOR=1", "TERM=dumb", "GIT_TERMINAL_PROMPT=0",
}

// private are the variables that belong to one shell and not to the next.
var private = []string{"_", "SHLVL", "PWD", "OLDPWD", "CDPATH", "BASH_ENV", "ENV"}

func environ(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, ok := strings.Cut(v, "=")
		return !ok || slices.Contains(private, name)
	})
	return append(out, fixed...)
}

func variable(env []string, name string) string {
	for _, v := range slices.Backward(env) {
		if value, ok := strings.CutPrefix(v, name+"="); ok {
			return value
		}
	}
	return ""
}

// process is a command that runs, in a process group of its own.
type process struct {
	cmd   *exec.Cmd
	state *os.File
	// ended is closed once it ended, and then exit and left are set.
	ended chan struct{}
	exit  int
	left  *state

	stopping sync.Once
}

// start runs a command, with what it writes going to out.
func start(command string, from state, out io.Writer) (*process, error) {
	fd, err := unix.MemfdCreate("shell-state", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("make room for the state of the shell: %w", err)
	}
	p := &process{
		cmd:   exec.Command(posixsh.Path, "-c", wrapper, filepath.Base(posixsh.Path), command), //nolint:gosec // The command is what the user allowed.
		state: os.NewFile(uintptr(fd), "shell-state"),
		ended: make(chan struct{}),
	}
	p.cmd.Dir, p.cmd.Env = from.dir, environ(from.env)
	p.cmd.Stdout, p.cmd.Stderr = out, out
	p.cmd.ExtraFiles = []*os.File{p.state}
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	p.cmd.WaitDelay = afterwards
	if err := p.cmd.Start(); err != nil {
		return nil, errors.Join(fmt.Errorf("start the shell: %w", err), p.state.Close())
	}
	go p.wait()
	return p, nil
}

func (p *process) wait() {
	defer close(p.ended)
	defer p.state.Close()
	_ = p.cmd.Wait()
	p.signal(unix.SIGKILL)
	p.exit = p.cmd.ProcessState.ExitCode()
	data, err := io.ReadAll(io.NewSectionReader(p.state, 0, maxState))
	if err != nil {
		return
	}
	p.left = readState(data)
}

const maxState = 8 << 20

// readState reads what the wrapper leaves, nil for a shell that was ended
// before it could.
func readState(data []byte) *state {
	fields := bytes.Split(bytes.TrimSuffix(data, []byte{0}), []byte{0})
	if len(fields) < 2 || !filepath.IsAbs(string(fields[0])) {
		return nil
	}
	s := &state{dir: string(fields[0])}
	for _, v := range fields[1:] {
		s.env = append(s.env, string(v))
	}
	return s
}

// signal reaches all that the command started and that is still in its
// group.
func (p *process) signal(s unix.Signal) { _ = unix.Kill(-p.cmd.Process.Pid, s) }

// stop ends the command and waits until it has.
func (p *process) stop() {
	p.stopping.Do(func() {
		p.signal(unix.SIGINT)
		select {
		case <-p.ended:
		case <-time.After(killAfter):
			p.signal(unix.SIGKILL)
		}
	})
	<-p.ended
}
