package wlsession

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/xcursor"
)

// cursor-shape-v1: when the compositor offers it, cursors are its to
// draw - a shape name per pointer enter, no theme lookup, no buffer,
// animation compositor-side. The client theme path stays the fallback
// for compositors without it, a hidden cursor, and names the protocol
// does not carry.

// shapeAPI is the shape device's request side; tests substitute a
// recorder.
type shapeAPI interface {
	SetShape(serial, shape uint32) error
	Destroy() error
}

// cursorShapeVersion is the version the manager is bound at, whose shapes end
// at zoom-out: dnd-ask and all-resize came with version 2.
const cursorShapeVersion = 1

// classicArrow is the one name of the vocabulary that xcursor.Shapes lacks.
const classicArrow = "arrow"

var boundShapes = xcursor.Shapes[:wlr.WpCursorShapeDeviceV1ShapeZoomOut]

// cursorShape is the protocol's value of the cursor called name: by a CSS name,
// by the toolkit's resize_* spelling of one, or by a classic xcursor name.
// Several shapes share a classic name, which is of the first that has it as its
// closest one, else of the first that has it at all.
func cursorShape(name string) (uint32, bool) {
	if name == classicArrow {
		name = xcursor.ShapeDefault
	}
	if edge, ok := strings.CutPrefix(name, "resize_"); ok {
		name = edge + "-resize"
	}
	for _, called := range [...]func(xcursor.Shape) bool{
		func(s xcursor.Shape) bool { return s.Name == name },
		func(s xcursor.Shape) bool { return s.Legacy[0] == name },
		func(s xcursor.Shape) bool { return slices.Contains(s.Legacy, name) },
	} {
		if i := slices.IndexFunc(boundShapes, called); i >= 0 {
			return wlr.WpCursorShapeDeviceV1ShapeDefault + intconv.Must[uint32](i), true
		}
	}
	return 0, false
}

// bindCursorShapeManager binds the shape manager global, unless
// LYS_UI_NO_CURSOR_SHAPE=1 keeps cursors on the client theme (debugging
// a compositor's cursors, and the headless test of the fallback).
func (s *Session) bindCursorShapeManager(ev wl.RegistryGlobalEvent) {
	if s.noCursorShape {
		debug.Log("shell", "cursor-shape-v1 disabled by LYS_UI_NO_CURSOR_SHAPE")
		return
	}
	ctx := s.registry.Context()
	mgr := wlr.NewWpCursorShapeManagerV1(ctx)
	if !s.bindOptional(ev, cursorShapeVersion, mgr) {
		return
	}
	s.shapeMgr = mgr
	debug.Log("shell", "cursor-shape-v1 bound")
	s.ensureCursorShape()
}

// ensureCursorShape gets the pointer's shape device once both the
// manager and the pointer exist.
func (s *Session) ensureCursorShape() {
	if s.shapeMgr == nil || s.pointer == nil || s.shapeDevice != nil {
		return
	}
	raw, ok := s.pointer.(interface{ wlPointer() *wl.Pointer })
	if !ok || raw.wlPointer() == nil {
		return
	}
	if dev, err := s.shapeMgr.GetPointer(raw.wlPointer()); err == nil {
		s.shapeDevice = dev
	}
}

// dropCursorShape destroys the shape device with its pointer.
func (s *Session) dropCursorShape() {
	if s.shapeDevice != nil {
		_ = s.shapeDevice.Destroy()
		s.shapeDevice = nil
	}
}

// applyShapeLocked shows desired through the shape device; false when
// the protocol cannot (no device, a hidden cursor, an unmapped name),
// leaving the client theme path to draw it.
func (s *Session) applyShapeLocked(desired string) bool {
	if s.shapeDevice == nil || desired == CursorHidden {
		return false
	}
	shape, ok := cursorShape(effectiveCursor(desired))
	if !ok {
		return false
	}
	if err := s.shapeDevice.SetShape(s.pointerEnterSerial, shape); err != nil {
		return false
	}
	debug.Log("input", "cursor shape %q -> %d", desired, shape)
	return true
}
