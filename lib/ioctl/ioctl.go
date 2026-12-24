// Package ioctl builds the request numbers of ioctls and issues those
// that the kernel may interrupt.
package ioctl

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

// Direction is which way an ioctl's argument goes, as the calling
// program sees it.
type Direction uint8

// The directions of an argument.
const (
	None      Direction = 0
	Write     Direction = 1
	Read      Direction = 2
	ReadWrite Direction = Read | Write
)

const (
	typeShift      = 8
	sizeShift      = 16
	directionShift = 30
)

// Request is the number of the ioctl nr of the driver typ, whose
// argument of size bytes goes in direction d: the kernel's _IOC.
func Request(d Direction, typ byte, nr, size uintptr) uintptr {
	return uintptr(d)<<directionShift | size<<sizeShift | uintptr(typ)<<typeShift | nr
}

// Retry issues the ioctl req on fd with arg, issuing it again for as
// long as the kernel answers EINTR or EAGAIN. Any other failure is
// returned as its unix.Errno.
func Retry(fd int, req uintptr, arg unsafe.Pointer) error {
	for {
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
		switch errno {
		case 0:
			return nil
		case unix.EINTR, unix.EAGAIN:
			continue
		}
		return errno
	}
}
