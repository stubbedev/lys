package helper

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

// SocketPath is where polkit 127's socket-activated helper listens
// (polkit-agent-helper.socket).
const SocketPath = "/run/polkit/agent-helper.socket"

// Transport is where the helper is found: Socket is tried first, and
// only when nothing exists at it is the first of Programs that exists,
// the setuid polkit-agent-helper-1, run instead. A socket that exists
// but refuses the connection fails the attempt, as does a program that
// exists but cannot run: falling back would hide what is broken.
type Transport struct {
	Socket   string
	Programs []string
}

// link is the conversation's channel to one helper.
type link interface {
	io.Reader
	io.Writer
	// abort stops the helper mid-conversation.
	abort()
	// finish releases the helper once it stopped talking, and returns
	// how it ended: nil, or the exit status of a helper process.
	finish() error
}

// Session is one PAM conversation through the helper. Read Events until
// it closes; the last event is Success or Failure. The responses written
// with Respond are never kept.
type Session struct {
	link   link
	events chan Event
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once
	write  sync.Mutex
}

// Start connects to the helper and asks it to authenticate user for the
// polkit cookie.
func Start(ctx context.Context, t Transport, user, cookie string) (*Session, error) {
	if strings.ContainsAny(user, "\n\x00") || strings.ContainsAny(cookie, "\n\x00") || user == "" || cookie == "" {
		return nil, fmt.Errorf("helper for user %q: user and cookie must be non-empty single lines", user)
	}
	l, err := dial(ctx, t, user)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(l, cookie+"\n"); err != nil {
		l.abort()
		return nil, errors.Join(fmt.Errorf("send cookie to helper: %w", err), l.finish())
	}
	s := &Session{link: l, events: make(chan Event), stop: make(chan struct{}), done: make(chan struct{})}
	go s.read()
	return s, nil
}

func dial(ctx context.Context, t Transport, user string) (link, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", t.Socket)
	switch {
	case err == nil:
		s := newSocketLink(conn)
		if _, err := io.WriteString(conn, user+"\n"); err != nil {
			return nil, errors.Join(fmt.Errorf("send user to helper socket %s: %w", t.Socket, err), s.finish())
		}
		return s, nil
	case errors.Is(err, syscall.ENOENT):
		return spawnFirst(t.Programs, user)
	default:
		return nil, fmt.Errorf("connect to helper socket %s: %w", t.Socket, err)
	}
}

// Events delivers the conversation, closing after the verdict.
func (s *Session) Events() <-chan Event { return s.events }

// Respond answers the current prompt. A response holding a newline
// would be read by the helper as more than one answer, so it is refused.
func (s *Session) Respond(response string) error {
	if strings.ContainsAny(response, "\n\x00") {
		return errors.New("helper response holds a newline or NUL")
	}
	s.write.Lock()
	defer s.write.Unlock()
	if _, err := io.WriteString(s.link, response+"\n"); err != nil {
		return fmt.Errorf("answer helper: %w", err)
	}
	return nil
}

// Cancel stops the conversation, closing the socket or killing the
// helper, and returns once the helper is released and Events closed. It
// may be called after the verdict and more than once.
func (s *Session) Cancel() {
	s.once.Do(func() {
		close(s.stop)
		s.link.abort()
	})
	<-s.done
}

func (s *Session) read() {
	defer close(s.done)
	defer close(s.events)
	lines := bufio.NewScanner(s.link)
	for lines.Scan() {
		ev, err := ParseLine(lines.Text())
		if err != nil {
			s.link.abort()
			s.end(Failure{Cause: err})
			return
		}
		switch ev := ev.(type) {
		case Success, Failure:
			s.end(ev)
			return
		case Diagnostic:
			ev.log()
			continue
		}
		if !s.send(ev) {
			_ = s.link.finish()
			return
		}
	}
	cause := s.link.finish()
	if err := lines.Err(); err != nil {
		cause = errors.Join(fmt.Errorf("read helper: %w", err), cause)
	}
	if cause == nil {
		cause = errors.New("helper closed the conversation without a verdict")
	}
	s.send(Failure{Cause: cause})
}

// end delivers a verdict once the helper is released, so a Failure
// carries how the helper ended.
func (s *Session) end(verdict Event) {
	if err := s.link.finish(); err != nil {
		if f, ok := verdict.(Failure); ok {
			verdict = Failure{Cause: errors.Join(f.Cause, err)}
		}
	}
	s.send(verdict)
}

func (s *Session) send(ev Event) bool {
	select {
	case s.events <- ev:
		return true
	case <-s.stop:
		return false
	}
}

type socketLink struct {
	conn  net.Conn
	close func() error
}

func newSocketLink(conn net.Conn) *socketLink {
	return &socketLink{conn: conn, close: sync.OnceValue(func() error {
		if err := conn.Close(); err != nil {
			return fmt.Errorf("close helper socket: %w", err)
		}
		return nil
	})}
}

func (l *socketLink) Read(p []byte) (int, error)  { return l.conn.Read(p) }
func (l *socketLink) Write(p []byte) (int, error) { return l.conn.Write(p) }

// abort leaves the error of the close to finish, which every abort is
// followed by.
func (l *socketLink) abort()        { _ = l.close() }
func (l *socketLink) finish() error { return l.close() }

type processLink struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	logged <-chan struct{}
	wait   sync.Once
	exit   error
}

func spawnFirst(programs []string, user string) (*processLink, error) {
	for _, program := range programs {
		l, err := spawn(program, user)
		if errors.Is(err, syscall.ENOENT) {
			continue
		}
		return l, err
	}
	return nil, fmt.Errorf("start helper: no helper socket and none of %q exists", programs)
}

func spawn(program, user string) (*processLink, error) {
	cmd := exec.Command(program, user) //nolint:gosec // the helper path is fixed at build time
	diagnostics, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("helper %s stderr: %w", program, err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("helper %s stdin: %w", program, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("helper %s stdout: %w", program, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start helper %s: %w", program, err)
	}
	logged := make(chan struct{})
	go logDiagnostics(diagnostics, logged)
	return &processLink{cmd: cmd, stdin: stdin, stdout: stdout, logged: logged}, nil
}

func (l *processLink) Read(p []byte) (int, error)  { return l.stdout.Read(p) }
func (l *processLink) Write(p []byte) (int, error) { return l.stdin.Write(p) }

func (l *processLink) abort() {
	_ = l.stdin.Close()
	if err := l.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		slog.Warn("polkit agent helper: stop it, which now ends only by itself", "helper", l.cmd.Path, "err", err)
	}
}

func (l *processLink) finish() error {
	l.wait.Do(func() {
		_ = l.stdin.Close()
		<-l.logged
		if err := l.cmd.Wait(); err != nil {
			l.exit = fmt.Errorf("helper %s: %w", l.cmd.Path, err)
		}
	})
	return l.exit
}

func (d Diagnostic) log() { slog.Warn("polkit agent helper", "message", d.Text) }

func logDiagnostics(r io.Reader, done chan<- struct{}) {
	defer close(done)
	lines := bufio.NewReaderSize(r, bufio.MaxScanTokenSize)
	for {
		line, err := lines.ReadSlice('\n')
		if text := bytes.TrimSuffix(line, []byte("\n")); len(text) > 0 {
			Diagnostic{Text: strings.TrimPrefix(string(text), diagnostic)}.log()
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
	}
}
