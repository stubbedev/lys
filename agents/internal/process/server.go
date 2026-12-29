package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// Command is a program to start.
type Command struct {
	// Path is the program itself, as Find gives it.
	Path string
	Args []string
	Dir  string
	Env  []string
}

// Server is a program that is spoken with over its input and output.
type Server interface {
	io.Reader
	io.Writer
	// Said is the end of what it wrote to its error output.
	Said() string
	// Close ends it with all that it started. It may ask by itself first:
	// the end of its input tells it to end.
	io.Closer
}

// Starter starts a server.
type Starter func(Command) (Server, error)

// maxSaid is how much of the end of an error output is kept.
const maxSaid = 4 << 10

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	kept []byte
}

func (t *tail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, data[max(0, len(data)-maxSaid):]...)
	if over := len(t.kept) - maxSaid; over > 0 {
		t.kept = append(t.kept[:0], t.kept[over:]...)
	}
	return len(data), nil
}

func (t *tail) text() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(string(t.kept), ""))
}

type server struct {
	group *Group
	in    io.WriteCloser
	out   *os.File
	said  tail
}

// StartServer is the Starter of real programs.
func StartServer(c Command) (Server, error) {
	out, theirs, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", c.Path, err)
	}
	cmd := exec.Command(c.Path, c.Args...) //nolint:gosec // The user allowed the program.
	cmd.Dir, cmd.Env, cmd.Stdout = c.Dir, c.Env, theirs
	s := &server{out: out}
	cmd.Stderr = &s.said
	s.in, err = cmd.StdinPipe()
	if err == nil {
		s.group, err = Start(cmd, func() {})
	}
	err = errors.Join(err, theirs.Close())
	if err != nil {
		return nil, errors.Join(fmt.Errorf("start %s: %w", c.Path, err), out.Close())
	}
	return s, nil
}

func (s *server) Read(p []byte) (int, error)  { return s.out.Read(p) }
func (s *server) Write(p []byte) (int, error) { return s.in.Write(p) }
func (s *server) Said() string                { return s.said.text() }

func (s *server) Close() error {
	s.group.Stop(func() { _ = s.in.Close() })
	return s.out.Close()
}
