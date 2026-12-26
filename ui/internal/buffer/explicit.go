package buffer

import (
	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
)

// Timeline is a dmabuf buffer's explicit synchronization: the compositor
// samples it once Acquire signals, and it is the client's again once Release
// does, wp_linux_drm_syncobj_surface_v1's points on one timeline of its own.
// wl_buffer.release means nothing for such a buffer: Release, through the
// renderer's watch, frees it.
type Timeline struct {
	WL               *wlr.WpDrmSyncobjTimelineV1
	Syncobj          drm.Syncobj
	Released         func()
	Acquire, Release uint64
	close            func()
}

// NewTimeline is a timeline over wl, dropped by close when its buffer goes.
func NewTimeline(wl *wlr.WpDrmSyncobjTimelineV1, s drm.Syncobj, close func()) *Timeline {
	return &Timeline{WL: wl, Syncobj: s, close: close}
}

// Next moves the timeline on to a frame's points and returns them.
func (t *Timeline) Next() (acquire, release uint64) {
	t.Acquire, t.Release = t.Release+1, t.Release+2
	return t.Acquire, t.Release
}

// SurfaceSync is one surface's wp_linux_drm_syncobj_surface_v1, made with
// its first explicitly synchronized buffer and destroyed before the surface
// takes one that is not, as the compositor would refuse it then.
type SurfaceSync struct {
	obj *wlr.WpDrmSyncobjSurfaceV1
}

// Points sets b's acquire and release points on surf for the commit that
// attaches b, as the protocol requires of every commit attaching a buffer.
func (s *SurfaceSync) Points(mgr *wlr.WpDrmSyncobjManagerV1, surf *wl.Surface, b *Buffer) {
	t := b.Timeline
	if t == nil {
		s.Close()
		return
	}
	if s.obj == nil {
		s.obj = mgr.GetSurface(surf)
	}
	hi, lo := split(t.Acquire)
	s.obj.SetAcquirePoint(t.WL, hi, lo)
	hi, lo = split(t.Release)
	s.obj.SetReleasePoint(t.WL, hi, lo)
}

func split(point uint64) (hi, lo uint32) {
	return uint32(point >> 32), uint32(point & 0xffffffff)
}

// Close destroys the surface's object, if it has one.
func (s *SurfaceSync) Close() {
	if s.obj == nil {
		return
	}
	s.obj.Destroy()
	s.obj = nil
}
