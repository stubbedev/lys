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

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/lib/posixsh"
)

// wrapper runs the command that is its argument, and leaves the directory
// and the environment it ended with on descriptor 3, for the next command.
const wrapper = `trap 's=$?; { printf "%s\0" "$PWD"; command env -0; } >&3 2>/dev/null; exit $s' EXIT
eval "shift
$1"`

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
	"LYS_AGENT=1", "GIT_OPTIONAL_LOCKS=0", "PAGER=cat", "GIT_PAGER=cat", "MANPAGER=cat", "NO_COLOR=1", "TERM=dumb",
}

// private are the variables that belong to one shell and not to the next.
var private = []string{"_", "SHLVL", "PWD", "OLDPWD", "CDPATH", "BASH_ENV", "ENV"}

// gitAsks is whether git may ask for a password on the terminal, on which a
// command without one would wait for nobody.
const gitAsks = "GIT_TERMINAL_PROMPT="

func environ(env []string) []string {
	out := slices.DeleteFunc(slices.Clone(env), func(v string) bool {
		name, _, ok := strings.Cut(v, "=")
		return !ok || slices.Contains(private, name)
	})
	return append(out, fixed...)
}

// command is a command that runs. What it left is there once it ended.
type command struct {
	*process.Group
	// terminal is that of the command, nil for none.
	terminal *process.Terminal
	left     *state
}

// start runs what text says, with what it writes going to out.
func start(text string, from state, out io.Writer) (*command, error) {
	return launch(text, from, gitAsks+"0", func(c *command, cmd *exec.Cmd, last func()) (err error) {
		cmd.Stdout, cmd.Stderr = out, out
		c.Group, err = process.Start(cmd, last)
		return err
	})
}

// startOnTerminal is start for a command that has a terminal, which it can ask
// on.
func startOnTerminal(text string, from state, out io.Writer) (*command, error) {
	return launch(text, from, gitAsks+"1", func(c *command, cmd *exec.Cmd, last func()) error {
		terminal, err := process.StartOnTerminal(cmd, screen, out, last)
		if err != nil {
			return err
		}
		c.terminal, c.Group = terminal, terminal.Group
		return nil
	})
}

func launch(text string, from state, asks string, begin func(c *command, cmd *exec.Cmd, last func()) error) (*command, error) {
	fd, err := unix.MemfdCreate("shell-state", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("make room for the state of the shell: %w", err)
	}
	left := os.NewFile(uintptr(fd), "shell-state")
	cmd := exec.Command(posixsh.Path, "-c", wrapper, filepath.Base(posixsh.Path), text) //nolint:gosec // The command is what the user allowed.
	cmd.Dir, cmd.Env = from.dir, append(environ(from.env), asks)
	cmd.ExtraFiles = []*os.File{left}
	c := &command{}
	err = begin(c, cmd, func() {
		defer left.Close()
		if data, err := io.ReadAll(io.NewSectionReader(left, 0, maxState)); err == nil {
			c.left = readState(data)
		}
	})
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start the shell: %w", err), left.Close())
	}
	return c, nil
}

func (c *command) stop() { c.Stop(c.Interrupt) }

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
