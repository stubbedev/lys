package vtconsole

import (
	"os"

	"golang.org/x/sys/unix"
)

// The ioctls of linux/kd.h, which x/sys/unix does not carry.
const (
	kdSetMode = 0x4b3a
	kdGetMode = 0x4b3b
)

// Mode is who draws on a VT: the kernel's console, or a program.
type Mode int

const (
	// TextMode has the kernel's console draw the VT's text.
	TextMode Mode = 0x00
	// GraphicsMode keeps the kernel's console from drawing.
	GraphicsMode Mode = 0x01
)

// Terminal is an open VT.
type Terminal struct {
	*os.File
}

// Control runs f on the VT's descriptor.
func (t Terminal) Control(f func(fd int) error) error {
	raw, err := t.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := raw.Control(func(fd uintptr) { ferr = f(int(fd)) }); err != nil {
		return err
	}
	return ferr
}

// Mode is who draws on the VT.
func (t Terminal) Mode() (mode Mode, err error) {
	err = t.Control(func(fd int) error {
		v, err := unix.IoctlGetInt(fd, kdGetMode)
		mode = Mode(v)
		return err
	})
	return mode, err
}

// SetMode sets who draws on the VT.
func (t Terminal) SetMode(mode Mode) error {
	return t.Control(func(fd int) error { return unix.IoctlSetInt(fd, kdSetMode, int(mode)) })
}
