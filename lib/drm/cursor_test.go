package drm

import (
	"testing"
	"unsafe"
)

func TestModeCursor2MatchesTheKernelLayout(t *testing.T) {
	if n := unsafe.Sizeof(modeCursor2{}); n != 36 {
		t.Errorf("struct drm_mode_cursor2 is 36 bytes, not %d", n)
	}
	if got, want := iowr(ioctlModeCursor2, unsafe.Sizeof(modeCursor2{})), uintptr(0xc02464bb); got != want {
		t.Errorf("DRM_IOCTL_MODE_CURSOR2 is %#x, want %#x", got, want)
	}
}

func TestVersionMatchesTheKernelLayout(t *testing.T) {
	if n := unsafe.Sizeof(version{}); n != 64 {
		t.Errorf("struct drm_version is 64 bytes, not %d", n)
	}
	if got, want := iowr(ioctlVersion, unsafe.Sizeof(version{})), uintptr(0xc0406400); got != want {
		t.Errorf("DRM_IOCTL_VERSION is %#x, want %#x", got, want)
	}
}
