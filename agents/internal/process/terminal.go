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

// Input is how the program takes what is typed now.
func (t *Terminal) Input() (pty.Input, error) { return pty.InputOf(t.person) }

// Type types keys, unless refuses has a reason not to. It is asked right before
// they are written, with how the program takes them at that moment.
func (t *Terminal) Type(keys []byte, refuses func(pty.Input) error) error {
	return t.typeUnless(refuses, keys)
}

// Answer types a secret and Enter as Type does. The secret is left out of
// whatever the program writes from then on.
func (t *Terminal) Answer(secret string, refuses func(pty.Input) error) error {
	return t.typeUnless(refuses, []byte(secret+enter), secret)
}

func (t *Terminal) typeUnless(refuses func(pty.Input) error, keys []byte, secrets ...string) error {
	t.typing.Lock()
	defer t.typing.Unlock()
	if err := t.person.SetWriteDeadline(time.Now().Add(takesIn)); err != nil {
		return fmt.Errorf("type into the program: %w", err)
	}
	in, err := t.Input()
	if err != nil {
		return err
	}
	if err := refuses(in); err != nil {
		return err
	}
	for _, secret := range secrets {
		t.out.hide(secret)
	}
	if _, err := t.person.Write(keys); err != nil {
		return fmt.Errorf("type into the program: %w", err)
	}
	return nil
}
