package ioctl_test

import (
	"errors"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/ioctl"
)

func pipe(t *testing.T) (r, w int) {
	t.Helper()
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = unix.Close(p[0]), unix.Close(p[1]) })
	return p[0], p[1]
}

func TestRequestsAreTheKernelsNumbers(t *testing.T) {
	for name, c := range map[string]struct{ got, want uintptr }{
		"BLKGETSIZE":        {ioctl.Request(ioctl.None, 0x12, 96, 0), unix.BLKGETSIZE},
		"RNDGETENTCNT":      {ioctl.Request(ioctl.Read, 'R', 0, 4), unix.RNDGETENTCNT},
		"FS_IOC_SETFLAGS":   {ioctl.Request(ioctl.Write, 'f', 2, 8), unix.FS_IOC_SETFLAGS},
		"FICLONERANGE":      {ioctl.Request(ioctl.Write, 0x94, 13, 32), unix.FICLONERANGE},
		"UDMABUF_CREATE":    {ioctl.Request(ioctl.Write, 'u', 0x42, 24), 0x40187542},
		"DRM_IOCTL_VERSION": {ioctl.Request(ioctl.ReadWrite, 'd', 0, 64), 0xc0406400},
	} {
		if c.got != c.want {
			t.Errorf("%s is %#x, want %#x", name, c.got, c.want)
		}
	}
}

func TestRetryFillsTheArgumentOfAnIoctlThatSucceeds(t *testing.T) {
	r, w := pipe(t)
	if _, err := unix.Write(w, []byte("lys")); err != nil {
		t.Fatal(err)
	}
	var queued int32
	if err := ioctl.Retry(r, unix.TIOCINQ, unsafe.Pointer(&queued)); err != nil {
		t.Fatal(err)
	}
	if queued != 3 {
		t.Fatalf("TIOCINQ read %d queued bytes, want 3", queued)
	}
}

func TestRetryReturnsTheErrnoOfAnIoctlThatFails(t *testing.T) {
	r, _ := pipe(t)
	var size uint64
	err := ioctl.Retry(r, unix.BLKGETSIZE64, unsafe.Pointer(&size))
	var errno unix.Errno
	if !errors.As(err, &errno) || errno != unix.ENOTTY {
		t.Fatalf("a block ioctl on a pipe gave %v, want ENOTTY", err)
	}
}
