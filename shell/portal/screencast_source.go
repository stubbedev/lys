package portal

import (
	"slices"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// Source types of ScreenCast (the AvailableSourceTypes bits). Virtual,
// a new output the desktop extends onto, is offered only where lys-wm
// makes virtual outputs.
const (
	sourceMonitor uint32 = 1
	sourceWindow  uint32 = 2
	sourceVirtual uint32 = 4

	pickedSources = sourceMonitor | sourceWindow
)

// cursorMode is a ScreenCast cursor mode, one AvailableCursorModes bit:
// the pointer left out, painted into the frames, or carried beside them
// as a cursor meta.
type cursorMode uint32

const (
	cursorHidden   cursorMode = 1
	cursorEmbedded cursorMode = 2
	cursorMetadata cursorMode = 4

	availableCursorModes = cursorHidden | cursorEmbedded | cursorMetadata
)

// painted is whether the compositor paints the pointer into the frames
// of a stream in mode m.
func (m cursorMode) painted() capture.CursorMode {
	if m == cursorEmbedded {
		return capture.CursorPainted
	}
	return capture.CursorHidden
}

// parseCursorMode is the one mode a cursor_mode option names; false for
// none, several, or one not offered.
func parseCursorMode(v uint32) (cursorMode, bool) {
	switch m := cursorMode(v); m {
	case cursorHidden, cursorEmbedded, cursorMetadata:
		return m, true
	}
	return 0, false
}

// pickerSources is what the share picker offers for the source types:
// a monitor is a whole output, a region of one, or the compositor's cast
// target where it offers one.
func pickerSources(types uint32, dynamic bool) sharepickeripc.Sources {
	var s sharepickeripc.Sources
	if types&sourceMonitor != 0 {
		s |= sharepickeripc.SourceOutputs | sharepickeripc.SourceRegions
		if dynamic {
			s |= sharepickeripc.SourceDynamic
		}
	}
	if types&sourceWindow != 0 {
		s |= sharepickeripc.SourceWindows
	}
	return s
}

// sourceTypeOf is the target's AvailableSourceTypes bit: a region and
// the cast target stream as a monitor.
func sourceTypeOf(t sharepickeripc.Target) uint32 { return kindOf(t).sourceType }

// targetGeometry is the target's place in the compositor's logical
// space: an output's, or a region's within its output; false for a
// window, whose place the capture does not know, the cast target, which
// moves, or an output not listed.
func targetGeometry(t sharepickeripc.Target, outputs []outputGeometry) (x, y, width, height int32, ok bool) {
	place := kindOf(t).place
	if place == nil {
		return 0, 0, 0, 0, false
	}
	i := slices.IndexFunc(outputs, func(o outputGeometry) bool { return o.name == t.Name })
	if i < 0 {
		return 0, 0, 0, 0, false
	}
	x, y, width, height = place(t, outputs[i])
	return x, y, width, height, true
}

// effectiveFPS clamps the requested rate to the output's refresh
// (unknown for a window or an output reporting none: unclamped). A
// refresh below 1 Hz still allows 1 frame per second, so a requested
// rate never clamps to 0; a requested 0 is passed on for the producer
// to refuse.
func effectiveFPS(requested uint32, refreshMHz int32) uint32 {
	if refreshMHz <= 0 {
		return requested
	}
	return min(requested, max(uint32(refreshMHz)/1000, 1))
}
