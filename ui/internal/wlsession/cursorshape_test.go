package wlsession

import (
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/xcursor"
)

// fakeShapeDevice records set_shape requests.
type fakeShapeDevice struct {
	shapes   []uint32
	serials  []uint32
	destroys int
}

func (f *fakeShapeDevice) SetShape(serial, shape uint32) error {
	f.serials = append(f.serials, serial)
	f.shapes = append(f.shapes, shape)
	return nil
}
func (f *fakeShapeDevice) Destroy() error { f.destroys++; return nil }

// With the shape device, a known name is one set_shape with the enter
// serial and no buffer; an unmapped name and the hidden cursor fall
// back to the theme path; losing the pointer destroys the device.
func TestCursorShapeProtocol(t *testing.T) {
	f := newSeatFixture()
	surf := &wl.Surface{}
	f.s.SetSurfaceInput(surf, &recordingHandler{})
	f.s.HandleSeatCapabilities(wl.SeatCapabilitiesEvent{Capabilities: capPointer})
	dev := &fakeShapeDevice{}
	f.s.shapeDevice = dev
	f.s.HandlePointerEnter(wl.PointerEnterEvent{Surface: surf, Serial: 42})
	if len(dev.shapes) != 1 || dev.shapes[0] != wlr.WpCursorShapeDeviceV1ShapeDefault || dev.serials[0] != 42 || f.pushes != 0 {
		t.Fatalf("enter: shapes %v serials %v pushes %d", dev.shapes, dev.serials, f.pushes)
	}
	_ = f.s.SetCursor("resize_e")
	_ = f.s.SetCursor("xterm")
	if want := []uint32{wlr.WpCursorShapeDeviceV1ShapeDefault, wlr.WpCursorShapeDeviceV1ShapeEResize, wlr.WpCursorShapeDeviceV1ShapeText}; len(dev.shapes) != 3 || dev.shapes[1] != want[1] || dev.shapes[2] != want[2] {
		t.Errorf("shapes = %v, want %v", dev.shapes, want)
	}
	_ = f.s.SetCursor("my_theme_only_shape")
	_ = f.s.SetCursor(CursorHidden)
	if len(dev.shapes) != 3 || f.pushes != 2 {
		t.Errorf("fallbacks: shapes %v pushes %d, want the theme path twice", dev.shapes, f.pushes)
	}
	f.s.HandleSeatCapabilities(wl.SeatCapabilitiesEvent{})
	if dev.destroys != 1 || f.s.shapeDevice != nil {
		t.Errorf("pointer loss: destroys %d", dev.destroys)
	}
}

// Every toolkit cursor name has a protocol shape, so window edges and
// the stock shapes never fall back to the theme where the compositor
// draws cursors.
func TestCursorShapeCoversToolkit(t *testing.T) {
	for _, name := range []string{
		effectiveCursor(""), classicArrow,
		CursorTopSide, CursorBottomSide, CursorLeftSide, CursorRightSide,
		CursorTopLeftCorner, CursorTopRightCorner, CursorBottomLeftCorner, CursorBottomRightCorner,
		"resize_n", "resize_s", "resize_e", "resize_w",
		"resize_nw", "resize_se", "resize_ne", "resize_sw",
		"resize_ns", "resize_ew", "resize_nwse", "resize_nesw",
	} {
		if _, ok := cursorShape(name); !ok {
			t.Errorf("toolkit cursor %q has no protocol shape", name)
		}
	}
}

func TestACursorIsTheShapeOfTheProtocolWithItsName(t *testing.T) {
	for i, s := range xcursor.Shapes {
		want := uint32(wlr.WpCursorShapeDeviceV1ShapeDefault + i)
		since2 := want == wlr.WpCursorShapeDeviceV1ShapeDndAsk || want == wlr.WpCursorShapeDeviceV1ShapeAllResize
		if got, ok := cursorShape(s.Name); ok == since2 || ok && got != want {
			t.Errorf("%s is %d, %t: want %d, but for a shape of version 2", s.Name, got, ok, want)
		}
	}
	for name, want := range map[string]uint32{
		"arrow": wlr.WpCursorShapeDeviceV1ShapeDefault, "left_ptr": wlr.WpCursorShapeDeviceV1ShapeDefault,
		"question_arrow": wlr.WpCursorShapeDeviceV1ShapeHelp,
		"hand1":          wlr.WpCursorShapeDeviceV1ShapePointer, "hand2": wlr.WpCursorShapeDeviceV1ShapePointer,
		"left_ptr_watch": wlr.WpCursorShapeDeviceV1ShapeProgress, "watch": wlr.WpCursorShapeDeviceV1ShapeWait,
		"cross": wlr.WpCursorShapeDeviceV1ShapeCrosshair, "xterm": wlr.WpCursorShapeDeviceV1ShapeText,
		"fleur": wlr.WpCursorShapeDeviceV1ShapeMove, "crossed_circle": wlr.WpCursorShapeDeviceV1ShapeNotAllowed,
		"closedhand": wlr.WpCursorShapeDeviceV1ShapeGrabbing,
		"resize_e":   wlr.WpCursorShapeDeviceV1ShapeEResize, "right_side": wlr.WpCursorShapeDeviceV1ShapeEResize,
		"resize_nw": wlr.WpCursorShapeDeviceV1ShapeNwResize, "top_left_corner": wlr.WpCursorShapeDeviceV1ShapeNwResize,
		"resize_ew": wlr.WpCursorShapeDeviceV1ShapeEwResize, "sb_h_double_arrow": wlr.WpCursorShapeDeviceV1ShapeEwResize,
		"resize_ns": wlr.WpCursorShapeDeviceV1ShapeNsResize, "sb_v_double_arrow": wlr.WpCursorShapeDeviceV1ShapeNsResize,
		"resize_nesw": wlr.WpCursorShapeDeviceV1ShapeNeswResize, "fd_double_arrow": wlr.WpCursorShapeDeviceV1ShapeNeswResize,
		"resize_nwse": wlr.WpCursorShapeDeviceV1ShapeNwseResize, "bd_double_arrow": wlr.WpCursorShapeDeviceV1ShapeNwseResize,
	} {
		if got, ok := cursorShape(name); !ok || got != want {
			t.Errorf("%s is %d, %t: want %d", name, got, ok, want)
		}
	}
	for _, name := range []string{"", CursorHidden, "resize_", "resize_middle", "my_theme_only_shape"} {
		if got, ok := cursorShape(name); ok {
			t.Errorf("%q is %d, want none", name, got)
		}
	}
}
