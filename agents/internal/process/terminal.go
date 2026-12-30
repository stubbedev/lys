package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/pty"
)

// takesIn is how long a program may take to make room for what is typed.
const takesIn = 5 * time.Second

// enter is what the key Enter sends.
const enter = "\r"

var (
	// ErrHidden is that a program does not show what is typed, as when it asks
	// for a password, so that nobody but the user may type.
	ErrHidden = errors.New("the program does not show what is typed into it, so only the user may type")
	// ErrShown is that a program shows what is typed, or would: a secret would
	// stand in its output.
	ErrShown = errors.New("the program shows what is typed into it again, so no secret is given to it")
)

// Terminal is a program that runs on a terminal of its own.
type Terminal struct {
	*Group
	person *os.File
	out    *veil

	// typing is held while what the terminal shows is looked at and typed into.
	typing sync.Mutex
}

// StartOnTerminal starts cmd as Start does, on a new terminal of a size, with
// what it writes there going to out. The terminal is closed when the program
// ended, before last is called.
func StartOnTerminal(cmd *exec.Cmd, size unix.Winsize, out io.Writer, last func()) (*Terminal, error) {
	both, err := pty.Open(pty.Device)
	if err != nil {
		return nil, err
	}
	if err := pty.Resize(both.Person, size); err != nil {
		return nil, errors.Join(err, both.Close())
	}
	t := &Terminal{person: both.Person, out: &veil{out: out}}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = both.Program, both.Program, both.Program
	read := make(chan struct{})
	t.Group, err = start(cmd, syscall.SysProcAttr{Setsid: true, Setctty: true}, func() {
		_ = t.person.SetReadDeadline(time.Now().Add(afterwards))
		<-read
		_ = t.person.Close()
		t.out.lift()
		last()
	})
	if err != nil {
		return nil, errors.Join(err, both.Close())
	}
	go func() {
		defer close(read)
		_, _ = io.Copy(t.out, t.person)
	}()
	if err := both.Program.Close(); err != nil {
		t.Stop(t.Interrupt)
		return nil, fmt.Errorf("leave the terminal to the program: %w", err)
	}
	return t, nil
}

// Shows reports whether what is typed shows. A program that asks for a password
// has it not.
func (t *Terminal) Shows() (bool, error) { return pty.Echoes(t.person) }

// Type types keys, unless the program does not show them.
func (t *Terminal) Type(keys []byte) error { return t.typeWhile(true, ErrHidden, keys) }

// Answer types a secret and Enter, only while the program does not show it. The
// secret is left out of whatever the program writes from then on.
func (t *Terminal) Answer(secret string) error {
	return t.typeWhile(false, ErrShown, []byte(secret+enter), secret)
}

func (t *Terminal) typeWhile(shows bool, otherwise error, keys []byte, secrets ...string) error {
	t.typing.Lock()
	defer t.typing.Unlock()
	now, err := t.Shows()
	if err != nil {
		return err
	}
	if now != shows {
		return otherwise
	}
	for _, secret := range secrets {
		t.out.hide(secret)
	}
	if err := t.person.SetWriteDeadline(time.Now().Add(takesIn)); err != nil {
		return fmt.Errorf("type into the program: %w", err)
	}
	if _, err := t.person.Write(keys); err != nil {
		return fmt.Errorf("type into the program: %w", err)
	}
	return nil
}
