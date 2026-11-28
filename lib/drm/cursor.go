package drm

import (
	"image"
	"unsafe"

	"github.com/stubbedev/lys/lib/intconv"
)

const (
	ioctlVersion     = 0x00
	ioctlModeCursor2 = 0xbb
	cursorMove       = 0x02
)

type modeCursor2 struct {
	flags  uint32
	crtcID uint32
	x, y   int32
	width  uint32
	height uint32
	handle uint32
	hotX   int32
	hotY   int32
}

// MoveCursor moves crtc's cursor plane so its top-left corner lands at at,
// keeping its framebuffer, with DRM_IOCTL_MODE_CURSOR2 and
// DRM_MODE_CURSOR_MOVE. hotspot is the image's hotspot, which virtual GPUs
// draw the host's pointer at.
//
// Under atomic modesetting the kernel runs the move as a plane update
// marked legacy_cursor_update. A driver with asynchronous plane updates
// (atomic_async_update) applies it at once, even while a flip is queued,
// when that flip leaves the cursor plane alone; any other driver, or a
// cursor plane a pending commit still holds, applies it as a blocking
// commit that waits for that commit first.
func (d *Device) MoveCursor(crtc uint32, at, hotspot image.Point) error {
	arg := modeCursor2{
		flags: cursorMove, crtcID: crtc,
		x: intconv.Clamp[int32](at.X), y: intconv.Clamp[int32](at.Y),
		hotX: intconv.Clamp[int32](hotspot.X), hotY: intconv.Clamp[int32](hotspot.Y),
	}
	return d.ioctl("DRM_IOCTL_MODE_CURSOR2", ioctlModeCursor2, unsafe.Pointer(&arg), unsafe.Sizeof(arg)) //nolint:gosec // the kernel reads this struct during the call
}

type version struct {
	major, minor, patch int32
	_                   int32
	nameLen             uint64
	name                *byte
	dateLen             uint64
	date                *byte
	descLen             uint64
	desc                *byte
}

// Driver is the name of the kernel driver behind the device, as
// DRM_IOCTL_VERSION reports it: "amdgpu", "i915", "vkms".
func (d *Device) Driver() (string, error) {
	var name [64]byte
	arg := version{nameLen: uint64(len(name)), name: &name[0]}
	if err := d.ioctl("DRM_IOCTL_VERSION", ioctlVersion, unsafe.Pointer(&arg), unsafe.Sizeof(arg)); err != nil { //nolint:gosec // the kernel fills this struct and name during the call
		return "", err
	}
	return string(name[:min(arg.nameLen, uint64(len(name)))]), nil
}
