package console

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/vtconsole"
	"github.com/stubbedev/lys/splash/internal/theme"
)

type fakeTTY struct {
	mode    vtconsole.Mode
	kbMode  int
	termios unix.Termios
	closed  bool
	locks   byte
	failSet map[string]error
	calls   []string
	out     bytes.Buffer
	in      []byte
	hungUp  bool
}

// opens opens each of ttys in turn, and fails past the last.
func opens(ttys ...*fakeTTY) func() (terminal, error) {
	return func() (terminal, error) {
		if len(ttys) == 0 {
			return nil, errGone
		}
		t := ttys[0]
		ttys = ttys[1:]
		return t, nil
	}
}

var errGone = errors.New("the VT is gone")

// answer is what a call that would do err answers, on a hung up terminal EIO.
func (f *fakeTTY) answer(err error) error {
	if f.hungUp {
		return unix.EIO
	}
	return err
}

func newFakeTTY() *fakeTTY {
	t := &fakeTTY{mode: vtconsole.TextMode, kbMode: 0x01, failSet: map[string]error{}}
	t.termios.Lflag = unix.ICANON | unix.ECHO | unix.ISIG
	t.termios.Iflag = unix.IXON | unix.ICRNL
	return t
}

func (f *fakeTTY) Name() string { return "/dev/tty1" }

func (f *fakeTTY) Read(b []byte) (int, error) {
	if f.hungUp {
		return 0, io.EOF
	}
	if len(f.in) == 0 {
		return 0, os.ErrClosed
	}
	n := copy(b, f.in)
	f.in = f.in[n:]
	return n, nil
}

func (f *fakeTTY) Write(b []byte) (int, error) {
	if f.hungUp {
		return 0, unix.EIO
	}
	return f.out.Write(b)
}

func (f *fakeTTY) Mode() (vtconsole.Mode, error) { return f.mode, f.answer(nil) }
func (f *fakeTTY) KeyboardMode() (int, error)    { return f.kbMode, f.answer(nil) }
func (f *fakeTTY) LockFlags() (byte, error) {
	f.calls = append(f.calls, "lockflags")
	return f.locks, f.answer(nil)
}

func (f *fakeTTY) Winsize() (unix.Winsize, error) {
	return unix.Winsize{Row: 25, Col: 80}, f.answer(nil)
}

func (f *fakeTTY) Termios() (unix.Termios, error) {
	return f.termios, f.answer(nil)
}

func (f *fakeTTY) Close() error {
	f.calls = append(f.calls, "close")
	f.closed = true
	return nil
}

func (f *fakeTTY) set(name string) error {
	f.calls = append(f.calls, name)
	return f.answer(f.failSet[name])
}

func (f *fakeTTY) SetMode(m vtconsole.Mode) error {
	if err := f.set("mode"); err != nil {
		return err
	}
	f.mode = m
	return nil
}

func (f *fakeTTY) SetKeyboardMode(m int) error {
	if err := f.set("kbmode"); err != nil {
		return err
	}
	f.kbMode = m
	return nil
}

func (f *fakeTTY) SetTermios(t unix.Termios) error {
	if err := f.set("termios"); err != nil {
		return err
	}
	f.termios = t
	return nil
}

func TestTakeOverAndRestore(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	before := f.termios
	v, err := takeOver(opens(f))
	if err != nil {
		t.Fatal(err)
	}
	if f.kbMode != kUnicode || f.termios.Lflag&(unix.ICANON|unix.ECHO|unix.ISIG) != 0 || f.termios.Cc[unix.VMIN] != 1 {
		t.Fatalf("after takeOver: kbmode %d, lflag %#x", f.kbMode, f.termios.Lflag)
	}
	if err := v.Graphics(); err != nil || f.mode != vtconsole.GraphicsMode {
		t.Fatalf("Graphics: mode %d, %v", f.mode, err)
	}
	if err := v.Restore(); err != nil {
		t.Fatal(err)
	}
	if f.mode != vtconsole.TextMode || f.kbMode != 0x01 || f.termios != before || !f.closed {
		t.Errorf("after Restore: mode %d, kbmode %d, termios restored %v, closed %v", f.mode, f.kbMode, f.termios == before, f.closed)
	}
	calls := len(f.calls)
	if err := v.Restore(); err != nil || len(f.calls) != calls {
		t.Errorf("a second Restore acted: %v, calls %v", err, f.calls[calls:])
	}
}

func TestReclaimAfterAReset(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	v, err := takeOver(opens(f))
	if err != nil {
		t.Fatal(err)
	}
	raw, kb := f.termios, f.kbMode
	f.termios.Lflag |= unix.ICANON | unix.ECHO
	f.kbMode = 0x01
	if err := v.Reclaim(); err != nil {
		t.Fatal(err)
	}
	if f.termios != raw || f.kbMode != kb {
		t.Errorf("after Reclaim: lflag %#x, kbmode %d; want %#x and %d", f.termios.Lflag, f.kbMode, raw.Lflag, kb)
	}
	f.failSet["termios"] = unix.EIO
	if err := v.Reclaim(); !errors.Is(err, unix.EIO) || !strings.Contains(err.Error(), "/dev/tty1") {
		t.Errorf("a failed Reclaim = %v, want EIO naming /dev/tty1", err)
	}
}

func TestLeaveKeepsGraphics(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	v, err := takeOver(opens(f))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Graphics(); err != nil {
		t.Fatal(err)
	}
	if err := v.Leave(); err != nil {
		t.Fatal(err)
	}
	if f.mode != vtconsole.GraphicsMode || f.kbMode != 0x01 || !f.closed {
		t.Errorf("after Leave: mode %d, kbmode %d, closed %v", f.mode, f.kbMode, f.closed)
	}
	if err := v.Restore(); err != nil || f.mode != vtconsole.GraphicsMode {
		t.Errorf("Restore after Leave acted: mode %d, %v", f.mode, err)
	}
}

func TestFailedRestoreNamesTheVT(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	v, err := takeOver(opens(f))
	if err != nil {
		t.Fatal(err)
	}
	f.failSet["mode"] = unix.EIO
	f.failSet["kbmode"] = unix.EIO
	err = v.Restore()
	if !errors.Is(err, unix.EIO) || !strings.Contains(err.Error(), "/dev/tty1") {
		t.Fatalf("Restore = %v, want EIO naming /dev/tty1", err)
	}
	if !f.closed || f.calls[len(f.calls)-1] != "close" {
		t.Errorf("a failed restore did not go on to close: %v", f.calls)
	}
}

func TestTakeOverUndoesWhenTheKeyboardRefuses(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	before := f.termios
	f.failSet["kbmode"] = unix.EPERM
	if _, err := takeOver(opens(f)); !errors.Is(err, unix.EPERM) {
		t.Fatalf("takeOver = %v, want EPERM", err)
	}
	if f.termios != before || !f.closed {
		t.Errorf("a failed takeOver left the terminal raw (%v) or open (%v)", f.termios != before, !f.closed)
	}
}

// usesOfAVT is everything the daemon does to a VT it has.
var usesOfAVT = map[string]func(*VT) error{
	"read": func(v *VT) error {
		b := make([]byte, 8)
		n, err := v.Read(b)
		if err == nil && string(b[:n]) != "key" {
			return fmt.Errorf("read %q", b[:n])
		}
		return err
	},
	"write": func(v *VT) error {
		n, err := v.Write([]byte("text"))
		if err == nil && n != len("text") {
			return fmt.Errorf("wrote %d bytes", n)
		}
		return err
	},
	"take over": (*VT).TakeOverConsole,
	"graphics":  (*VT).Graphics,
	"reclaim":   (*VT).Reclaim,
	"rows": func(v *VT) error {
		_, err := v.Rows()
		return err
	},
	"caps lock": func(v *VT) error {
		_, err := v.CapsLock()
		return err
	},
}

func graphicsVT(t *testing.T, ttys ...*fakeTTY) *VT {
	t.Helper()
	v, err := takeOver(opens(ttys...))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Graphics(); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAVTHungUpIsOpenedAgainAsItWas(t *testing.T) {
	t.Parallel()
	for name, use := range usesOfAVT {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, second := newFakeTTY(), newFakeTTY()
			second.in = []byte("key")
			before := first.termios
			v := graphicsVT(t, first, second)
			raw := first.termios
			first.hungUp = true
			if err := use(v); err != nil {
				t.Fatalf("on a VT that was hung up: %v", err)
			}
			if !first.closed || second.closed {
				t.Errorf("the hung up terminal is closed %v, the new one %v", first.closed, second.closed)
			}
			if second.termios != raw || second.kbMode != kUnicode || second.mode != vtconsole.GraphicsMode {
				t.Errorf("opened again: lflag %#x, kbmode %d, mode %d; want it raw, in unicode and graphics mode", second.termios.Lflag, second.kbMode, second.mode)
			}
			if err := v.Restore(); err != nil {
				t.Fatal(err)
			}
			if second.termios != before || second.kbMode != 0x01 || second.mode != vtconsole.TextMode || !second.closed {
				t.Errorf("after Restore: lflag %#x, kbmode %d, mode %d, closed %v; want it as the splash found it", second.termios.Lflag, second.kbMode, second.mode, second.closed)
			}
		})
	}
}

func TestAVTThatCannotBeOpenedAgainFailsWithBothErrors(t *testing.T) {
	t.Parallel()
	for name, use := range usesOfAVT {
		f := newFakeTTY()
		v := graphicsVT(t, f)
		f.hungUp = true
		if err := use(v); !hungUp(err) || !errors.Is(err, errGone) || !strings.Contains(err.Error(), "/dev/tty1") {
			t.Errorf("%s = %v, want the hangup and why /dev/tty1 did not open", name, err)
		}
	}
}

func TestOnlyAVTInUseThatWasHungUpIsOpenedAgain(t *testing.T) {
	t.Parallel()
	refused, unused := newFakeTTY(), newFakeTTY()
	v := graphicsVT(t, refused, unused)
	refused.failSet["mode"] = unix.EPERM
	if err := v.Text(); !errors.Is(err, unix.EPERM) || refused.closed {
		t.Errorf("a refused mode = %v, closed %v; want EPERM on the same terminal", err, refused.closed)
	}
	released := newFakeTTY()
	v = graphicsVT(t, released, unused)
	if err := v.Restore(); err != nil {
		t.Fatal(err)
	}
	released.hungUp = true
	if _, err := v.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("reading a VT given back = %v, want the end of its input", err)
	}
	if len(unused.calls) != 0 {
		t.Errorf("a VT that needed no other terminal used one: %v", unused.calls)
	}
}

func TestOpenActiveWithoutVTs(t *testing.T) {
	t.Parallel()
	if _, err := OpenActive(Paths{Sysfs: t.TempDir(), Dev: t.TempDir()}); !errors.Is(err, ErrNoVT) {
		t.Errorf("OpenActive without tty0 = %v, want ErrNoVT", err)
	}
	sys := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sys, "tty0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sys, "tty0", "active"), []byte("../../etc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenActive(Paths{Sysfs: sys, Dev: t.TempDir()}); err == nil || errors.Is(err, ErrNoVT) {
		t.Errorf("OpenActive of a bogus active VT = %v", err)
	}
}

func TestTextView(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	v := TextView{W: &out}
	steps := []struct {
		state theme.State
		want  string
	}{
		{theme.State{Message: "Starting"}, "Starting\r\n"},
		{theme.State{Message: "Starting", Phase: 4}, ""},
		{theme.State{Message: "Starting", Progress: theme.Progress{}.Toward(10)}, ""},
		{theme.State{Message: "Starting", Progress: theme.Progress{}.Toward(11)}, ""},
		{theme.State{Message: "Starting", Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:", Shown: "••"}}, vtconsole.EraseLine + "Disk: "},
		{theme.State{Message: "Starting", Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:", Shown: "•••"}}, vtconsole.EraseLine + "Disk: "},
		{theme.State{Message: "Unlocking", Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:", Shown: "•••"}}, vtconsole.EraseLine + "Unlocking\r\n" + vtconsole.EraseLine + "Disk: "},
		{theme.State{Message: "Unlocking"}, "\r\n"},
		{theme.State{Message: "Unlocking", Prompt: theme.Prompt{Kind: theme.QuestionPrompt, Text: "Go?", Shown: "ye"}}, vtconsole.EraseLine + "Go? ye"},
		{theme.State{Message: "Unlocking", Updating: true, Progress: theme.Progress{}.Toward(40), Prompt: theme.Prompt{Kind: theme.QuestionPrompt, Text: "Go?", Shown: "ye"}}, vtconsole.EraseLine + "40%\r\n" + vtconsole.EraseLine + "Go? ye"},
		{theme.State{Message: "Unlocking", Hints: theme.Hints{Keymap: "de"}}, "\r\n"},
		{theme.State{Message: "Unlocking", Hints: theme.Hints{Keymap: "de"}, Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:"}}, vtconsole.EraseLine + "Disk: [de] "},
		{theme.State{Message: "Unlocking", Hints: theme.Hints{Keymap: "de", CapsLock: true}, Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:"}}, vtconsole.EraseLine + "Disk: [de] (Caps Lock is on) "},
		{theme.State{Message: "Unlocking", Hints: theme.Hints{Keymap: "de", CapsLock: true}, Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:"}}, ""},
		{theme.State{Message: "Unlocking", Hints: theme.Hints{Keymap: "de"}, Prompt: theme.Prompt{Kind: theme.PasswordPrompt, Text: "Disk:"}}, vtconsole.EraseLine + "Disk: [de] "},
	}
	var prev *theme.State
	for i, s := range steps {
		out.Reset()
		if err := v.Show(prev, s.state); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); got != s.want {
			t.Errorf("step %d wrote %q, want %q", i, got, s.want)
		}
		prev = &steps[i].state
	}
	if strings.Contains(out.String(), "•") {
		t.Error("the text view echoed password bullets")
	}
}

func TestCapsLockReadsTheLockFlag(t *testing.T) {
	t.Parallel()
	f := newFakeTTY()
	v, err := takeOver(opens(f))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		flags byte
		want  bool
	}{{0, false}, {kCapsLock, true}, {0x03, false}, {0x07, true}} {
		f.locks = tc.flags
		if on, err := v.CapsLock(); err != nil || on != tc.want {
			t.Errorf("flags %#x: CapsLock = %v, %v; want %v", tc.flags, on, err, tc.want)
		}
	}
}
