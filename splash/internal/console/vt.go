// Package console owns the virtual terminal while the splash shows: it keeps
// the kernel's text off the splash, reads keys already mapped by the
// console's keymap, and shows the splash as text when there is no graphical
// output.
package console

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/vtconsole"
)

const (
	kdGetKBMode = 0x4b44
	kdSetKBMode = 0x4b45
	kdGKBLED    = 0x4b64

	kUnicode  = 0x03
	kCapsLock = 0x04
)

// Paths are where the VTs are found.
type Paths struct {
	Sysfs string
	Dev   string
}

// SystemPaths are the kernel's: /sys/class/tty and /dev.
var SystemPaths = Paths{Sysfs: kernfs.Classes + "/" + kernfs.TTY, Dev: kernfs.Dev}

// ErrNoVT is what OpenActive wraps on a kernel without virtual terminals.
var ErrNoVT = errors.New("console: the kernel has no virtual terminals")

// terminal is the VT's device, its modes and its termios.
type terminal interface {
	Name() string
	Read(b []byte) (int, error)
	Write(b []byte) (int, error)
	Close() error
	Mode() (vtconsole.Mode, error)
	SetMode(mode vtconsole.Mode) error
	KeyboardMode() (int, error)
	SetKeyboardMode(mode int) error
	Termios() (unix.Termios, error)
	SetTermios(t unix.Termios) error
	Winsize() (unix.Winsize, error)
	LockFlags() (byte, error)
}

type device struct {
	vtconsole.Terminal
}

func (d device) ioctlGet(req uint) (v int, err error) {
	err = d.Control(func(fd int) (err error) {
		v, err = unix.IoctlGetInt(fd, req)
		return err
	})
	return v, err
}

func (d device) ioctlSet(req uint, value int) error {
	return d.Control(func(fd int) error { return unix.IoctlSetInt(fd, req, value) })
}

func (d device) KeyboardMode() (int, error)     { return d.ioctlGet(kdGetKBMode) }
func (d device) SetKeyboardMode(mode int) error { return d.ioctlSet(kdSetKBMode, mode) }

func (d device) LockFlags() (byte, error) {
	var flags uint32
	err := d.Control(func(fd int) (err error) {
		flags, err = unix.IoctlGetUint32(fd, kdGKBLED)
		return err
	})
	var b [4]byte
	binary.NativeEndian.PutUint32(b[:], flags)
	return b[0], err
}

func (d device) Termios() (t unix.Termios, err error) {
	err = d.Control(func(fd int) error {
		got, err := unix.IoctlGetTermios(fd, unix.TCGETS)
		if err == nil {
			t = *got
		}
		return err
	})
	return t, err
}

func (d device) Winsize() (w unix.Winsize, err error) {
	err = d.Control(func(fd int) error {
		got, err := unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)
		if err == nil {
			w = *got
		}
		return err
	})
	return w, err
}

func (d device) SetTermios(t unix.Termios) error {
	return d.Control(func(fd int) error { return unix.IoctlSetTermios(fd, unix.TCSETS, &t) })
}

// VT is the active virtual terminal, taken over: graphics mode keeps the
// kernel's text off the splash, and its keyboard reads characters one at a
// time without echo.
//
// The kernel hangs the terminal up when a session on it ends, as the
// greeter's does at a reboot, and every descriptor open then is dead from
// then on. What finds the VT hung up opens it again and goes on there.
type VT struct {
	name    string
	open    func() (terminal, error)
	mode    vtconsole.Mode
	kbMode  int
	termios unix.Termios
	raw     unix.Termios

	mu       sync.Mutex
	t        terminal
	shown    vtconsole.Mode
	released bool
	closed   bool
}

// OpenActive opens the active VT and takes it over. On a kernel without
// VTs it fails with an error wrapping ErrNoVT.
func OpenActive(p Paths) (*VT, error) {
	active, err := os.ReadFile(filepath.Join(p.Sysfs, "tty0", "active"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: no %s", ErrNoVT, filepath.Join(p.Sysfs, "tty0"))
	}
	if err != nil {
		return nil, fmt.Errorf("console: the active VT: %w", err)
	}
	name := strings.TrimSpace(string(active))
	if !strings.HasPrefix(name, "tty") || strings.ContainsRune(name, '/') {
		return nil, fmt.Errorf("console: the active VT is %q, not a ttyN", name)
	}
	path := filepath.Join(p.Dev, name)
	return takeOver(func() (terminal, error) {
		fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		if err != nil {
			return nil, fmt.Errorf("console: open %s: %w", path, err)
		}
		return device{vtconsole.Terminal{File: os.NewFile(uintptr(fd), path)}}, nil
	})
}

func takeOver(open func() (terminal, error)) (*VT, error) {
	t, err := open()
	if err != nil {
		return nil, err
	}
	v := &VT{name: t.Name(), open: open, t: t}
	if err := v.readSettings(); err != nil {
		return nil, errors.Join(err, t.Close())
	}
	if err := v.Reclaim(); err != nil {
		return nil, errors.Join(err, v.Restore())
	}
	return v, nil
}

// readSettings notes how the VT was found, for Restore.
func (v *VT) readSettings() (err error) {
	if v.mode, err = v.t.Mode(); err != nil {
		return v.fail("read the display mode", err)
	}
	if v.kbMode, err = v.t.KeyboardMode(); err != nil {
		return v.fail("read the keyboard mode", err)
	}
	if v.termios, err = v.t.Termios(); err != nil {
		return v.fail("read the terminal settings", err)
	}
	v.shown = v.mode
	v.raw = v.termios
	v.raw.Lflag &^= unix.ICANON | unix.ECHO | unix.ECHONL | unix.ISIG | unix.IEXTEN
	v.raw.Iflag &^= unix.IXON | unix.ISTRIP | unix.INLCR | unix.IGNCR
	v.raw.Cc[unix.VMIN], v.raw.Cc[unix.VTIME] = 1, 0
	return nil
}

// hungUp reports whether err is what a terminal the kernel hung up answers:
// the end of the input to a read, and EIO to everything else. A raw terminal
// has no other end.
func hungUp(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, unix.EIO)
}

func (v *VT) terminal() terminal {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.t
}

// use runs op on the VT, and again on the VT opened anew where op found it
// hung up.
func (v *VT) use(op func(terminal) error) error {
	t := v.terminal()
	err := op(t)
	if err == nil {
		return nil
	}
	if err := v.renew(t, err); err != nil {
		return err
	}
	return op(v.terminal())
}

// renew replaces t, on which failed happened, with the VT opened anew and set
// as t was. It gives failed back when t was not hung up, or the VT was given
// back; another caller may have replaced t already.
func (v *VT) renew(t terminal, failed error) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.t != t {
		return nil
	}
	if v.closed || !hungUp(failed) {
		return failed
	}
	fresh, err := v.open()
	if err != nil {
		return errors.Join(failed, err)
	}
	if err := errors.Join(v.claim(fresh), fresh.SetMode(v.shown)); err != nil {
		return errors.Join(failed, fmt.Errorf("set it up again: %w", err), fresh.Close())
	}
	v.t = fresh
	if err := t.Close(); err != nil {
		return fmt.Errorf("close it hung up: %w", err)
	}
	return nil
}

// claim makes t raw and its keyboard unicode.
func (v *VT) claim(t terminal) error {
	if err := t.SetTermios(v.raw); err != nil {
		return v.fail("make the terminal raw", err)
	}
	if err := t.SetKeyboardMode(kUnicode); err != nil {
		return v.fail("set the keyboard to unicode", err)
	}
	return nil
}

// Reclaim makes the terminal raw and the keyboard unicode again, for when
// another process reset the VT under the splash: systemd resets the
// console's terminal when it starts in the real root, which with the
// console on a VT leaves the splash reading whole lines.
func (v *VT) Reclaim() error {
	return v.use(v.claim)
}

func (v *VT) fail(what string, err error) error {
	return fmt.Errorf("console: %s of %s: %w", what, v.name, err)
}

// Name is the VT's device path.
func (v *VT) Name() string {
	return v.name
}

// Graphics switches the VT to graphics mode, so the kernel draws no text
// over the splash.
func (v *VT) Graphics() error {
	return v.show(vtconsole.GraphicsMode, "switch to graphics mode")
}

// Text switches the VT back to text mode, for boot messages or the text
// splash, keeping the keyboard the splash's.
func (v *VT) Text() error {
	return v.show(vtconsole.TextMode, "switch to text mode")
}

func (v *VT) show(mode vtconsole.Mode, what string) error {
	if err := v.use(func(t terminal) error { return t.SetMode(mode) }); err != nil {
		return v.fail(what, err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.shown = mode
	return nil
}

// TakeOverConsole has a framebuffer console whose takeover the kernel deferred
// take over the VTs, which the VT has to be on screen for.
func (v *VT) TakeOverConsole() error {
	if err := v.use(func(t terminal) error { return vtconsole.TakeOver(t) }); err != nil {
		return v.fail("have the framebuffer console take over", err)
	}
	return nil
}

// Rows is how many lines of text the VT shows.
func (v *VT) Rows() (int, error) {
	var w unix.Winsize
	if err := v.use(func(t terminal) (err error) {
		w, err = t.Winsize()
		return err
	}); err != nil {
		return 0, v.fail("read the size", err)
	}
	return int(w.Row), nil
}

func (v *VT) CapsLock() (bool, error) {
	var flags byte
	if err := v.use(func(t terminal) (err error) {
		flags, err = t.LockFlags()
		return err
	}); err != nil {
		return false, v.fail("read the keyboard's lock flags", err)
	}
	return flags&kCapsLock != 0, nil
}

// Read reads keyboard input, blocking until there is some.
func (v *VT) Read(b []byte) (int, error) {
	for {
		t := v.terminal()
		n, err := t.Read(b)
		if err == nil {
			return n, nil
		}
		if err := v.renew(t, err); err != nil {
			return n, fmt.Errorf("console: read %s: %w", v.name, err)
		}
	}
}

// Write writes text to the VT.
func (v *VT) Write(b []byte) (n int, err error) {
	if err := v.use(func(t terminal) error {
		wrote, err := t.Write(b[n:])
		n += wrote
		return err
	}); err != nil {
		return n, fmt.Errorf("console: write %s: %w", v.name, err)
	}
	return n, nil
}

// Restore gives the VT back as it was: its display mode, keyboard mode and
// terminal settings, then closes it, which also ends a blocked Read. Only
// the first Restore or Leave acts.
func (v *VT) Restore() error {
	return v.release(v.restoreDisplayMode)
}

// Leave gives the keyboard and terminal settings back but keeps graphics
// mode, so the kernel's console does not draw over a frame the splash
// leaves on screen, and closes the VT. Only the first Restore or Leave
// acts.
func (v *VT) Leave() error {
	return v.release(func() error { return nil })
}

func (v *VT) restoreDisplayMode() error {
	if err := v.use(func(t terminal) error { return t.SetMode(v.mode) }); err != nil {
		return v.fail(fmt.Sprintf("restore display mode %d", v.mode), err)
	}
	return nil
}

func (v *VT) release(displayMode func() error) error {
	v.mu.Lock()
	released := v.released
	v.released = true
	v.mu.Unlock()
	if released {
		return nil
	}
	var errs []error
	if err := v.use(func(t terminal) error { return t.SetTermios(v.termios) }); err != nil {
		errs = append(errs, v.fail("restore the terminal settings", err))
	}
	if err := v.use(func(t terminal) error { return t.SetKeyboardMode(v.kbMode) }); err != nil {
		errs = append(errs, v.fail(fmt.Sprintf("restore keyboard mode %d", v.kbMode), err))
	}
	if err := displayMode(); err != nil {
		errs = append(errs, err)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	v.closed = true
	if err := v.t.Close(); err != nil {
		errs = append(errs, v.fail("close", err))
	}
	return errors.Join(errs...)
}
