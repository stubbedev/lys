package portal

import (
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// dmabufOpen opens one of a target's captures into dmabufs.
type dmabufOpen func() (capture.DmabufCapture, error)

// castKind is how the portal casts one kind of target: what the log and
// the share list call it, which AvailableSourceTypes bit it streams as,
// where it sits among the outputs, how its shared-memory stream, its
// pointer and its dmabuf captures open, and how a restore token's kept
// one resolves to a current name.
type castKind struct {
	describe func(t sharepickeripc.Target) string
	share    string
	// windowed is whether the target is a window, which the window list
	// names and titles.
	windowed   bool
	sourceType uint32
	// place is the target's logical rectangle given its output o's, nil
	// for a target on no output.
	place      func(t sharepickeripc.Target, o outputGeometry) (x, y, width, height int32)
	openStream func(t sharepickeripc.Target, cursor capture.CursorMode) (*capture.Stream, error)
	openCursor func(t sharepickeripc.Target) (*castPointer, error)
	// openDmabuf readies the target's dmabuf captures on c, and says how
	// a layout is probed.
	openDmabuf func(c *capture.Client, t sharepickeripc.Target, cursor capture.CursorMode) (dmabufOpen, copyProbe, error)
	resolve    func(k restoreTarget, now sources) (string, error)
}

// castKinds is every kind of target the picker and a restore token name;
// a token's kind is checked against the picker's payloads as it is
// decoded.
var castKinds = [...]castKind{
	sharepickeripc.TargetOutput: {
		describe:   func(t sharepickeripc.Target) string { return "output " + t.Name },
		share:      screenshare.TargetOutput,
		sourceType: sourceMonitor,
		place: func(_ sharepickeripc.Target, o outputGeometry) (x, y, width, height int32) {
			return o.x, o.y, o.width, o.height
		},
		openStream: func(t sharepickeripc.Target, cursor capture.CursorMode) (*capture.Stream, error) {
			return capture.OpenOutputStream(t.Name, cursor)
		},
		openCursor: func(t sharepickeripc.Target) (*castPointer, error) {
			return newCastPointer(capture.OpenOutputCursor(t.Name))
		},
		openDmabuf: func(c *capture.Client, t sharepickeripc.Target, cursor capture.CursorMode) (dmabufOpen, copyProbe, error) {
			o, err := outputOf(c, t)
			return func() (capture.DmabufCapture, error) { return c.OpenOutputDmabufCapture(o, cursor) }, probeFirstFrame, err
		},
		resolve: resolveOutput,
	},
	sharepickeripc.TargetWindow: {
		describe:   func(t sharepickeripc.Target) string { return "window " + t.Name },
		share:      screenshare.TargetWindow,
		windowed:   true,
		sourceType: sourceWindow,
		openStream: func(t sharepickeripc.Target, cursor capture.CursorMode) (*capture.Stream, error) {
			return capture.OpenToplevelStream(t.Name, cursor)
		},
		openCursor: func(t sharepickeripc.Target) (*castPointer, error) {
			return newCastPointer(capture.OpenToplevelCursor(t.Name))
		},
		openDmabuf: func(c *capture.Client, t sharepickeripc.Target, cursor capture.CursorMode) (dmabufOpen, copyProbe, error) {
			w, ok := findToplevel(c, t.Name)
			if !ok {
				return nil, 0, fmt.Errorf("window '%s' is gone", t.Name)
			}
			return sessionOpener(c, w, cursor), probeImport, nil
		},
		resolve: func(k restoreTarget, now sources) (string, error) { return resolveWindow(k, now.windows) },
	},
	sharepickeripc.TargetRegion: {
		describe:   func(t sharepickeripc.Target) string { return "a region of output " + t.Name },
		share:      screenshare.TargetRegion,
		sourceType: sourceMonitor,
		place: func(t sharepickeripc.Target, o outputGeometry) (x, y, width, height int32) {
			return o.x + t.X, o.y + t.Y, t.Width, t.Height
		},
		openStream: func(t sharepickeripc.Target, cursor capture.CursorMode) (*capture.Stream, error) {
			return capture.OpenRegionStream(t.Name, regionRect(t), cursor)
		},
		openCursor: func(t sharepickeripc.Target) (*castPointer, error) {
			p, err := newCastPointer(capture.OpenOutputCursor(t.Name))
			if err != nil {
				return nil, err
			}
			r := regionRect(t)
			p.region = &r
			return p, nil
		},
		openDmabuf: func(c *capture.Client, t sharepickeripc.Target, cursor capture.CursorMode) (dmabufOpen, copyProbe, error) {
			o, err := outputOf(c, t)
			r := regionRect(t)
			return func() (capture.DmabufCapture, error) { return c.OpenRegionDmabufCapture(o, r, cursor) }, probeFirstFrame, err
		},
		resolve: resolveOutput,
	},
	sharepickeripc.TargetDynamic: {
		describe:   func(sharepickeripc.Target) string { return "the cast target" },
		share:      screenshare.TargetDynamic,
		sourceType: sourceMonitor,
		openStream: func(_ sharepickeripc.Target, cursor capture.CursorMode) (*capture.Stream, error) {
			return capture.OpenDynamicStream(cursor)
		},
		openCursor: func(sharepickeripc.Target) (*castPointer, error) { return newCastPointer(capture.OpenDynamicCursor()) },
		openDmabuf: func(c *capture.Client, _ sharepickeripc.Target, cursor capture.CursorMode) (dmabufOpen, copyProbe, error) {
			return sessionOpener(c, capture.Dynamic{}, cursor), probeImport, nil
		},
		resolve: func(k restoreTarget, _ sources) (string, error) { return k.picked.Name, nil },
	},
}

// kindOf is how t is cast.
func kindOf(t sharepickeripc.Target) castKind { return castKinds[t.Kind] }

// outputOf is the output t is on, an error once it is gone.
func outputOf(c *capture.Client, t sharepickeripc.Target) (capture.Output, error) {
	o, ok := findOutput(c, t.Name)
	if !ok {
		return capture.Output{}, fmt.Errorf("output '%s' is gone", t.Name)
	}
	return o, nil
}

// regionRect is a region target's rectangle in its output's logical
// coordinates.
func regionRect(t sharepickeripc.Target) image.Rectangle {
	return image.Rect(int(t.X), int(t.Y), int(t.X+t.Width), int(t.Y+t.Height))
}

// newCastPointer follows the pointer the cursor k reports.
func newCastPointer(k *capture.Cursor, err error) (*castPointer, error) {
	if err != nil {
		return nil, err
	}
	return &castPointer{cursor: k}, nil
}
