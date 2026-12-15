package xwayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"net"
	"time"

	"github.com/stubbedev/lys/wm/internal/wire"
	"github.com/stubbedev/lys/wm/internal/xdamage"
	"github.com/stubbedev/lys/wm/internal/xres"
	"github.com/stubbedev/lys/wm/internal/xsync"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/composite"
	"github.com/stubbedev/lys/wm/third_party/xgb/xfixes"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func init() {
	xgb.Logger = log.New(io.Discard, "", 0)
}

type atom uint8

const (
	atomWMS0 atom = iota
	atomNetWMCMS0
	atomWMProtocols
	atomWMDeleteWindow
	atomWMTakeFocus
	atomWMState
	atomWMClass
	atomWMName
	atomWMHints
	atomWMNormalHints
	atomWMTransientFor
	atomWLSurfaceSerial
	atomUTF8String
	atomNetSupported
	atomNetSupportingWMCheck
	atomNetWMName
	atomNetWMPID
	atomNetActiveWindow
	atomNetClientList
	atomNetWMState
	atomNetWMStateFullscreen
	atomNetWMStateHidden
	atomWMChangeState
	atomNetWMStateModal
	atomNetWMStateDemandsAttention
	atomNetWMStateMaximizedVert
	atomNetWMStateMaximizedHorz
	atomNetClientListStacking
	atomNetWorkarea
	atomNetWMWindowType
	atomNetWMWindowTypeDialog
	atomNetWMWindowTypeUtility
	atomNetWMWindowTypeSplash
	atomNetWMWindowTypeToolbar
	atomNetWMWindowTypeMenu
	atomNetWMWindowTypePopupMenu
	atomNetWMWindowTypeDropdownMenu
	atomNetWMWindowTypeCombo
	atomNetWMWindowTypeTooltip
	atomNetWMWindowTypeNotification
	atomNetWMWindowTypeDND
	atomClipboard
	atomPrimary
	atomTargets
	atomIncr
	atomWLSelection
	atomNetFrameExtents
	atomNetRequestFrameExtents
	atomNetWMPing
	atomNetWMSyncRequest
	atomNetWMSyncRequestCounter
	atomNetWMMoveResize
	atomXdndSelection
	atomXdndAware
	atomXdndProxy
	atomXdndTypeList
	atomXdndEnter
	atomXdndPosition
	atomXdndStatus
	atomXdndLeave
	atomXdndDrop
	atomXdndFinished
	atomXdndActionCopy
	atomXdndActionMove
	atomXdndActionAsk
	atomMotifWMHints
	atomNetSystemTrayS0
	atomNetSystemTrayOpcode
	atomNetSystemTrayOrientation
	atomNetSystemTrayVisual
	atomManager
	atomXembed
	atomXembedInfo
	atomCount
)

var atomNames = [atomCount]string{
	atomWMS0:                        "WM_S0",
	atomNetWMCMS0:                   "_NET_WM_CM_S0",
	atomWMProtocols:                 "WM_PROTOCOLS",
	atomWMDeleteWindow:              "WM_DELETE_WINDOW",
	atomWMTakeFocus:                 "WM_TAKE_FOCUS",
	atomWMState:                     "WM_STATE",
	atomWMClass:                     "WM_CLASS",
	atomWMName:                      "WM_NAME",
	atomWMHints:                     "WM_HINTS",
	atomWMNormalHints:               "WM_NORMAL_HINTS",
	atomWMTransientFor:              "WM_TRANSIENT_FOR",
	atomWLSurfaceSerial:             "WL_SURFACE_SERIAL",
	atomUTF8String:                  "UTF8_STRING",
	atomNetSupported:                "_NET_SUPPORTED",
	atomNetSupportingWMCheck:        "_NET_SUPPORTING_WM_CHECK",
	atomNetWMName:                   "_NET_WM_NAME",
	atomNetWMPID:                    "_NET_WM_PID",
	atomNetActiveWindow:             "_NET_ACTIVE_WINDOW",
	atomNetClientList:               "_NET_CLIENT_LIST",
	atomNetWMState:                  "_NET_WM_STATE",
	atomNetWMStateFullscreen:        "_NET_WM_STATE_FULLSCREEN",
	atomNetWMStateHidden:            "_NET_WM_STATE_HIDDEN",
	atomWMChangeState:               "WM_CHANGE_STATE",
	atomNetWMStateModal:             "_NET_WM_STATE_MODAL",
	atomNetWMStateDemandsAttention:  "_NET_WM_STATE_DEMANDS_ATTENTION",
	atomNetWMStateMaximizedVert:     "_NET_WM_STATE_MAXIMIZED_VERT",
	atomNetWMStateMaximizedHorz:     "_NET_WM_STATE_MAXIMIZED_HORZ",
	atomNetClientListStacking:       "_NET_CLIENT_LIST_STACKING",
	atomNetWorkarea:                 "_NET_WORKAREA",
	atomNetWMWindowType:             "_NET_WM_WINDOW_TYPE",
	atomNetWMWindowTypeDialog:       "_NET_WM_WINDOW_TYPE_DIALOG",
	atomNetWMWindowTypeUtility:      "_NET_WM_WINDOW_TYPE_UTILITY",
	atomNetWMWindowTypeSplash:       "_NET_WM_WINDOW_TYPE_SPLASH",
	atomNetWMWindowTypeToolbar:      "_NET_WM_WINDOW_TYPE_TOOLBAR",
	atomNetWMWindowTypeMenu:         "_NET_WM_WINDOW_TYPE_MENU",
	atomNetWMWindowTypePopupMenu:    "_NET_WM_WINDOW_TYPE_POPUP_MENU",
	atomNetWMWindowTypeDropdownMenu: "_NET_WM_WINDOW_TYPE_DROPDOWN_MENU",
	atomNetWMWindowTypeCombo:        "_NET_WM_WINDOW_TYPE_COMBO",
	atomNetWMWindowTypeTooltip:      "_NET_WM_WINDOW_TYPE_TOOLTIP",
	atomNetWMWindowTypeNotification: "_NET_WM_WINDOW_TYPE_NOTIFICATION",
	atomNetWMWindowTypeDND:          "_NET_WM_WINDOW_TYPE_DND",
	atomClipboard:                   "CLIPBOARD",
	atomPrimary:                     "PRIMARY",
	atomTargets:                     "TARGETS",
	atomIncr:                        "INCR",
	atomWLSelection:                 "_WL_SELECTION",
	atomNetFrameExtents:             "_NET_FRAME_EXTENTS",
	atomNetRequestFrameExtents:      "_NET_REQUEST_FRAME_EXTENTS",
	atomNetWMPing:                   "_NET_WM_PING",
	atomNetWMSyncRequest:            "_NET_WM_SYNC_REQUEST",
	atomNetWMSyncRequestCounter:     "_NET_WM_SYNC_REQUEST_COUNTER",
	atomNetWMMoveResize:             "_NET_WM_MOVERESIZE",
	atomXdndSelection:               "XdndSelection",
	atomXdndAware:                   "XdndAware",
	atomXdndProxy:                   "XdndProxy",
	atomXdndTypeList:                "XdndTypeList",
	atomXdndEnter:                   "XdndEnter",
	atomXdndPosition:                "XdndPosition",
	atomXdndStatus:                  "XdndStatus",
	atomXdndLeave:                   "XdndLeave",
	atomXdndDrop:                    "XdndDrop",
	atomXdndFinished:                "XdndFinished",
	atomXdndActionCopy:              "XdndActionCopy",
	atomXdndActionMove:              "XdndActionMove",
	atomXdndActionAsk:               "XdndActionAsk",
	atomMotifWMHints:                "_MOTIF_WM_HINTS",
	atomNetSystemTrayS0:             "_NET_SYSTEM_TRAY_S0",
	atomNetSystemTrayOpcode:         "_NET_SYSTEM_TRAY_OPCODE",
	atomNetSystemTrayOrientation:    "_NET_SYSTEM_TRAY_ORIENTATION",
	atomNetSystemTrayVisual:         "_NET_SYSTEM_TRAY_VISUAL",
	atomManager:                     "MANAGER",
	atomXembed:                      "_XEMBED",
	atomXembedInfo:                  "_XEMBED_INFO",
}

func (a atom) String() string {
	return atomNames[a]
}

type atoms [atomCount]xproto.Atom

var supported = []atom{
	atomNetSupported, atomNetSupportingWMCheck, atomNetWMName, atomNetWMPID, atomNetActiveWindow, atomNetClientList, atomNetClientListStacking, atomNetWorkarea, atomNetWMState, atomNetWMStateFullscreen, atomNetWMStateHidden, atomNetWMStateModal, atomNetWMStateDemandsAttention, atomNetWMStateMaximizedVert, atomNetWMStateMaximizedHorz, atomNetWMWindowType, atomNetFrameExtents, atomNetRequestFrameExtents, atomNetWMPing, atomNetWMSyncRequest, atomNetWMSyncRequestCounter, atomNetWMMoveResize,
}

var watched = []atom{
	atomWMClass, atomWMName, atomNetWMName, atomWMHints, atomWMNormalHints, atomWMTransientFor, atomNetWMWindowType, atomNetWMState, atomWMProtocols, atomNetWMPID, atomNetWMSyncRequestCounter, atomMotifWMHints, atomXembedInfo,
}

func intern(x *xgb.Conn, names []string) ([]xproto.Atom, error) {
	cookies := make([]xproto.InternAtomCookie, len(names))
	for i, name := range names {
		cookies[i] = xproto.InternAtom(x, false, uint16(len(name)), name) //nolint:gosec // atom names are short
	}
	out := make([]xproto.Atom, len(names))
	for i, c := range cookies {
		reply, err := c.Reply()
		if err != nil {
			return nil, fmt.Errorf("intern %s: %w", names[i], err)
		}
		out[i] = reply.Atom
	}
	return out, nil
}

type xconn struct {
	x      *xgb.Conn
	atoms  atoms
	root   xproto.Window
	check  xproto.Window
	sel    xproto.Window
	proxy  xproto.Window
	tray   xproto.Window
	pixels pixelFormats
	visual xproto.Visualid
	ids    idSpace
	post   func(func(*wm) error)
	report func(error)
}

func claim(conn net.Conn) (*xconn, error) {
	x, err := xgb.NewConnNet(conn)
	if err != nil {
		return nil, fmt.Errorf("connect as the window manager: %w", err)
	}
	c := &xconn{x: x}
	if err := c.own(); err != nil {
		x.Close()
		return nil, err
	}
	return c, nil
}

const selectionOwnerEvents = uint32(xfixes.SelectionEventMaskSetSelectionOwner | xfixes.SelectionEventMaskSelectionWindowDestroy | xfixes.SelectionEventMaskSelectionClientClose)

func (c *xconn) own() error {
	x := c.x
	if err := composite.Init(x); err != nil {
		return fmt.Errorf("the Composite extension: %w", err)
	}
	if err := xfixes.Init(x); err != nil {
		return fmt.Errorf("the XFixes extension: %w", err)
	}
	if _, err := xfixes.QueryVersion(x, 5, 0).Reply(); err != nil {
		return fmt.Errorf("the XFixes version: %w", err)
	}
	if err := xsync.Init(x); err != nil {
		return err
	}
	if err := xres.Init(x); err != nil {
		return err
	}
	setup := xproto.Setup(x)
	screen := setup.DefaultScreen(x)
	c.root, c.visual = screen.Root, screen.RootVisual
	c.ids = idSpace{base: setup.ResourceIdBase, mask: setup.ResourceIdMask}
	var err error
	interned, err := intern(x, atomNames[:])
	if err != nil {
		return err
	}
	c.atoms = atoms(interned)
	if c.check, err = xproto.NewWindowId(x); err != nil {
		return fmt.Errorf("allocate the window manager's window: %w", err)
	}
	if c.sel, err = xproto.NewWindowId(x); err != nil {
		return fmt.Errorf("allocate the selection window: %w", err)
	}
	if c.proxy, err = xproto.NewWindowId(x); err != nil {
		return fmt.Errorf("allocate the drag proxy window: %w", err)
	}
	id := binary.LittleEndian.AppendUint32(nil, uint32(c.check))
	var support []byte
	for _, name := range supported {
		support = binary.LittleEndian.AppendUint32(support, uint32(c.atoms[name]))
	}
	const name = "lys-wm"
	events := uint32(xproto.EventMaskSubstructureRedirect | xproto.EventMaskSubstructureNotify | xproto.EventMaskPropertyChange)
	checks := []interface{ Check() error }{
		xproto.ChangeWindowAttributesChecked(x, c.root, xproto.CwEventMask, []uint32{events}),
		composite.RedirectSubwindowsChecked(x, c.root, composite.RedirectManual),
		xproto.CreateWindowChecked(x, 0, c.check, c.root, -100, -100, 1, 1, 0, xproto.WindowClassInputOutput, screen.RootVisual, 0, nil),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.root, c.atoms[atomNetSupportingWMCheck], xproto.AtomWindow, 32, 1, id),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.check, c.atoms[atomNetSupportingWMCheck], xproto.AtomWindow, 32, 1, id),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.check, c.atoms[atomNetWMName], c.atoms[atomUTF8String], 8, uint32(len(name)), []byte(name)),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.root, c.atoms[atomNetSupported], xproto.AtomAtom, 32, uint32(len(supported)), support), //nolint:gosec // a short constant list
		xproto.SetSelectionOwnerChecked(x, c.check, c.atoms[atomWMS0], xproto.TimeCurrentTime),
		xproto.SetSelectionOwnerChecked(x, c.check, c.atoms[atomNetWMCMS0], xproto.TimeCurrentTime),
		xproto.CreateWindowChecked(x, 0, c.sel, c.root, -100, -100, 1, 1, 0, xproto.WindowClassInputOnly, screen.RootVisual, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}),
		xfixes.SelectSelectionInputChecked(x, c.sel, c.atoms[atomClipboard], selectionOwnerEvents),
		xfixes.SelectSelectionInputChecked(x, c.sel, c.atoms[atomPrimary], selectionOwnerEvents),
		xfixes.SelectSelectionInputChecked(x, c.sel, c.atoms[atomXdndSelection], selectionOwnerEvents),
		xproto.CreateWindowChecked(x, 0, c.proxy, c.root, 0, 0, proxySize, proxySize, 0, xproto.WindowClassInputOnly, screen.RootVisual, xproto.CwOverrideRedirect, []uint32{1}),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.proxy, c.atoms[atomXdndAware], xproto.AtomAtom, 32, 1, binary.LittleEndian.AppendUint32(nil, xdndVersion)),
	}
	if err := checkAll(checks); err != nil {
		return fmt.Errorf("become the window manager: %w", err)
	}
	return nil
}

func (c *xconn) ownTray() error {
	x := c.x
	setup := xproto.Setup(x)
	screen := setup.DefaultScreen(x)
	if err := xdamage.Init(x); err != nil {
		return err
	}
	c.pixels = newPixelFormats(setup, screen)
	var err error
	if c.tray, err = xproto.NewWindowId(x); err != nil {
		return fmt.Errorf("allocate the system tray's window: %w", err)
	}
	checks := []interface{ Check() error }{
		xproto.CreateWindowChecked(x, 0, c.tray, c.root, -100, -100, 1, 1, 0, xproto.WindowClassInputOnly, screen.RootVisual, 0, nil),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.tray, c.atoms[atomNetSystemTrayOrientation], xproto.AtomCardinal, 32, 1, binary.LittleEndian.AppendUint32(nil, trayOrientationHorz)),
		xproto.ChangePropertyChecked(x, xproto.PropModeReplace, c.tray, c.atoms[atomNetSystemTrayVisual], xproto.AtomVisualid, 32, 1, binary.LittleEndian.AppendUint32(nil, uint32(trayVisual(screen)))),
		xfixes.SelectSelectionInputChecked(x, c.tray, c.atoms[atomNetSystemTrayS0], selectionOwnerEvents),
	}
	if err := checkAll(checks); err != nil {
		return fmt.Errorf("become the system tray: %w", err)
	}
	claimTray(x, c.root, c.tray, &c.atoms)
	return nil
}

func checkAll(checks []interface{ Check() error }) error {
	errs := make([]error, 0, len(checks))
	for _, ck := range checks {
		errs = append(errs, ck.Check())
	}
	return errors.Join(errs...)
}

func (c *xconn) adoptWindows() error {
	x := c.x
	xproto.GrabServer(x)
	defer xproto.UngrabServer(x)
	tree, err := xproto.QueryTree(x, c.root).Reply()
	if err != nil {
		return fmt.Errorf("list the windows Xwayland has: %w", err)
	}
	var foreign []xproto.Window
	for _, w := range tree.Children {
		if c.ids.foreign(w) {
			foreign = append(foreign, w)
		}
	}
	attrs := make([]xproto.GetWindowAttributesCookie, len(foreign))
	geoms := make([]xproto.GetGeometryCookie, len(foreign))
	for i, w := range foreign {
		attrs[i] = xproto.GetWindowAttributes(x, w)
		geoms[i] = xproto.GetGeometry(x, xproto.Drawable(w))
	}
	for i, w := range foreign {
		a, aerr := attrs[i].Reply()
		g, gerr := geoms[i].Reply()
		if err := errors.Join(aerr, gerr); err != nil {
			return fmt.Errorf("read window %#x: %w", w, err)
		}
		xproto.ChangeWindowAttributes(x, w, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
		raw, ok := c.props(w)
		if !ok {
			return fmt.Errorf("read the properties of window %#x", w)
		}
		rect, override := rectOf(g.X, g.Y, g.Width, g.Height), a.OverrideRedirect
		c.post(func(m *wm) error { return m.created(w, rect, override, raw) })
		if a.MapState != xproto.MapStateUnmapped {
			c.post(func(m *wm) error { return m.remapping(w) })
			xproto.UnmapWindow(x, w)
		}
	}
	for _, name := range []atom{atomClipboard, atomPrimary} {
		r, err := xproto.GetSelectionOwner(x, c.atoms[name]).Reply()
		if err != nil {
			return fmt.Errorf("read the owner of %v: %w", name, err)
		}
		if c.ids.foreign(r.Owner) {
			selection, owner := c.atoms[name], r.Owner
			c.post(func(m *wm) error { return m.selectionOwned(selection, owner, xproto.TimeCurrentTime) })
		}
	}
	return nil
}

func rectOf(x, y int16, w, h uint16) image.Rectangle {
	return image.Rect(int(x), int(y), int(x)+int(w), int(y)+int(h))
}

func (c *xconn) run() {
	for {
		ev, xerr := c.x.WaitForEvent()
		switch {
		case ev == nil && xerr == nil:
			return
		case xerr != nil:
			if !goneError(xerr) {
				c.report(fmt.Errorf("xwayland: X error: %w", xerr))
			}
		default:
			c.handle(ev)
		}
	}
}

const opcodeSetInputFocus = 42

func goneError(err xgb.Error) bool {
	switch e := err.(type) {
	case xproto.WindowError, xsync.Error, xdamage.Error:
		return true
	case xproto.MatchError:
		return e.MajorOpcode == opcodeSetInputFocus
	}
	return false
}

func (c *xconn) handle(ev xgb.Event) {
	switch e := ev.(type) {
	case xsync.AlarmNotify:
		c.post(func(m *wm) error { return m.alarmed(e) })
	case xproto.CreateNotifyEvent:
		rect := rectOf(e.X, e.Y, e.Width, e.Height)
		var raw rawProps
		if c.ids.foreign(e.Window) {
			xproto.ChangeWindowAttributes(c.x, e.Window, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
			raw, _ = c.props(e.Window)
		}
		c.post(func(m *wm) error { return m.created(e.Window, rect, e.OverrideRedirect, raw) })
	case xproto.ReparentNotifyEvent:
		c.post(func(m *wm) error { return m.trayReparented(e.Window, e.Parent) })
	case xproto.EnterNotifyEvent:
		if e.Detail != xproto.NotifyDetailInferior {
			c.post(func(m *wm) error { return m.trayEntered(e.Event) })
		}
	case xproto.LeaveNotifyEvent:
		if e.Detail != xproto.NotifyDetailInferior {
			c.post(func(m *wm) error { return m.trayLeft(e.Event) })
		}
	case xdamage.Notify:
		c.painted(e)
	case xproto.DestroyNotifyEvent:
		c.post(func(m *wm) error { return m.destroyed(e.Window) })
	case xproto.MapRequestEvent:
		if p, ok := c.props(e.Window); ok {
			c.post(func(m *wm) error { return m.mapRequested(e.Window, p) })
		}
	case xproto.MapNotifyEvent:
		if p, ok := c.props(e.Window); ok {
			c.post(func(m *wm) error { return m.mapped(e.Window, p, e.OverrideRedirect) })
		}
	case xproto.UnmapNotifyEvent:
		c.post(func(m *wm) error { return m.unmapped(e.Window) })
	case xproto.ConfigureNotifyEvent:
		rect := rectOf(e.X, e.Y, e.Width, e.Height)
		c.post(func(m *wm) error { return m.configured(e.Window, rect) })
	case xproto.ConfigureRequestEvent:
		rect := rectOf(e.X, e.Y, e.Width, e.Height)
		c.post(func(m *wm) error { return m.configureRequested(e.Window, rect, e.ValueMask) })
	case xproto.PropertyNotifyEvent:
		c.property(e)
	case xproto.ClientMessageEvent:
		c.message(e)
	case xfixes.SelectionNotifyEvent:
		c.post(func(m *wm) error { return m.selectionOwned(e.Selection, e.Owner, e.SelectionTimestamp) })
	case xproto.SelectionNotifyEvent:
		c.converted(e)
	case xproto.SelectionRequestEvent:
		c.post(func(m *wm) error { return m.requested(e) })
	}
}

func (c *xconn) property(e xproto.PropertyNotifyEvent) {
	switch {
	case e.Window == c.sel && e.State == xproto.PropertyNewValue && e.Atom == c.atoms[atomWLSelection]:
		if r, ok := c.read(e.Window, e.Atom, false); ok {
			c.post(func(m *wm) error { return m.chunk(r.Type, r.Value) })
		}
		return
	case e.State == xproto.PropertyDelete:
		c.post(func(m *wm) error { return m.propertyDeleted(e.Window, e.Atom) })
	}
	a, ok := c.watched(e.Atom)
	if !ok {
		return
	}
	var value []byte
	if e.State != xproto.PropertyDelete {
		if value, ok = c.value(e.Window, a); !ok {
			return
		}
	}
	c.post(func(m *wm) error { return m.propertyChanged(e.Window, a, value) })
}

func (c *xconn) read(win xproto.Window, property xproto.Atom, del bool) (*xproto.GetPropertyReply, bool) {
	r, err := xproto.GetProperty(c.x, del, win, property, xproto.GetPropertyTypeAny, 0, maxSelection/4+1).Reply()
	if err != nil {
		c.report(fmt.Errorf("xwayland: read the selection property: %w", err))
		return nil, false
	}
	return r, true
}

func (c *xconn) converted(e xproto.SelectionNotifyEvent) {
	if e.Requestor != c.sel {
		return
	}
	if e.Target == c.atoms[atomTargets] {
		offered := map[string]xproto.Atom{}
		if e.Property != 0 {
			if r, ok := c.read(c.sel, e.Property, true); ok {
				offered = c.mimes(r.Value)
			}
		}
		c.post(func(m *wm) error { return m.targetsOffered(e.Selection, offered) })
		return
	}
	if e.Property == 0 {
		c.post(func(m *wm) error { return m.converted(e.Target, 0, nil, false) })
		return
	}
	r, ok := c.read(c.sel, e.Property, false)
	c.post(func(m *wm) error {
		if !ok {
			return m.converted(e.Target, 0, nil, false)
		}
		return m.converted(e.Target, r.Type, r.Value, true)
	})
}

func (c *xconn) mimes(value []byte) map[string]xproto.Atom {
	list, err := atomList(value, atomTargets)
	if err != nil {
		c.report(fmt.Errorf("xwayland: the X selection's targets: %w", err))
		return nil
	}
	return c.named(list)
}

func (c *xconn) named(list []xproto.Atom) map[string]xproto.Atom {
	cookies := make([]xproto.GetAtomNameCookie, len(list))
	for i, a := range list {
		cookies[i] = xproto.GetAtomName(c.x, a)
	}
	out := make(map[string]xproto.Atom, len(list))
	for i, ck := range cookies {
		r, err := ck.Reply()
		if err != nil {
			c.report(fmt.Errorf("xwayland: name of target atom %d: %w", list[i], err))
			continue
		}
		if mime, ok := mimeOf(r.Name); ok {
			out[mime] = list[i]
		}
	}
	return out
}

func (c *xconn) watched(x xproto.Atom) (atom, bool) {
	for _, a := range watched {
		if c.atoms[a] == x {
			return a, true
		}
	}
	return 0, false
}

func (c *xconn) message(e xproto.ClientMessageEvent) {
	d := e.Data.Data32
	switch e.Type {
	case c.atoms[atomWLSurfaceSerial]:
		serial := wire.Join(d[1], d[0])
		c.post(func(m *wm) error { return m.serialSet(e.Window, serial) })
	case c.atoms[atomNetWMState]:
		c.post(func(m *wm) error { return m.stateRequested(e.Window, d[0], xproto.Atom(d[1]), xproto.Atom(d[2])) })
	case c.atoms[atomNetWMMoveResize]:
		c.post(func(m *wm) error { return m.moveResizeRequested(e.Window, d[2], d[3]) })
	case c.atoms[atomNetActiveWindow]:
		c.post(func(m *wm) error { return m.activeRequested(e.Window) })
	case c.atoms[atomWMChangeState]:
		c.post(func(m *wm) error { return m.iconifyRequested(e.Window, d[0]) })
	case c.atoms[atomWMProtocols]:
		if xproto.Atom(d[0]) == c.atoms[atomNetWMPing] {
			c.post(func(m *wm) error { return m.pong(xproto.Window(d[2]), d[1]) })
		}
	case c.atoms[atomNetSystemTrayOpcode]:
		if c.tray != 0 && d[1] == trayRequestDock {
			c.readDock(xproto.Window(d[2]))
		}
	case c.atoms[atomNetRequestFrameExtents]:
		c.post(func(m *wm) error {
			m.frameless(e.Window)
			return nil
		})
	case c.atoms[atomXdndStatus]:
		c.post(func(m *wm) error { return m.dndStatus(xproto.Window(d[0]), d[1]&1 != 0, xproto.Atom(d[4])) })
	case c.atoms[atomXdndFinished]:
		c.post(func(m *wm) error { return m.dndFinished(xproto.Window(d[0]), d[1]&1 != 0) })
	case c.atoms[atomXdndEnter]:
		if e.Window == c.proxy {
			c.dndEnter(d)
		}
	case c.atoms[atomXdndPosition]:
		if e.Window == c.proxy {
			at := time.Duration(d[3]) * time.Millisecond
			c.post(func(m *wm) error { return m.dndInPosition(xproto.Window(d[0]), at, xproto.Atom(d[4])) })
		}
	case c.atoms[atomXdndLeave]:
		if e.Window == c.proxy {
			c.post(func(m *wm) error { return m.dndInLeave(xproto.Window(d[0])) })
		}
	case c.atoms[atomXdndDrop]:
		if e.Window == c.proxy {
			c.post(func(m *wm) error { return m.dndInDrop(xproto.Window(d[0])) })
		}
	}
}

type rawProps map[atom][]byte

const maxProperty = 2048

func (c *xconn) props(win xproto.Window) (rawProps, bool) {
	cookies := make([]xproto.GetPropertyCookie, len(watched))
	for i, a := range watched {
		cookies[i] = xproto.GetProperty(c.x, false, win, c.atoms[a], xproto.GetPropertyTypeAny, 0, maxProperty)
	}
	values := make(rawProps, len(watched))
	for i, ck := range cookies {
		v, ok := c.reply(win, watched[i], ck)
		if !ok {
			return nil, false
		}
		if v != nil {
			values[watched[i]] = v
		}
	}
	return values, true
}

func (c *xconn) value(win xproto.Window, a atom) ([]byte, bool) {
	return c.reply(win, a, xproto.GetProperty(c.x, false, win, c.atoms[a], xproto.GetPropertyTypeAny, 0, maxProperty))
}

func (c *xconn) reply(win xproto.Window, a atom, ck xproto.GetPropertyCookie) ([]byte, bool) {
	reply, err := ck.Reply()
	if err != nil {
		if _, gone := errors.AsType[xproto.WindowError](err); gone {
			return nil, false
		}
		c.report(fmt.Errorf("xwayland: read %v of window %#x: %w", a, win, err))
		return nil, true
	}
	if reply.ValueLen == 0 {
		return nil, true
	}
	return reply.Value, true
}

func atomList(data []byte, what atom) ([]xproto.Atom, error) {
	v, err := cardinals(data, what, 0)
	if err != nil {
		return nil, err
	}
	out := make([]xproto.Atom, len(v))
	for i, a := range v {
		out[i] = xproto.Atom(a)
	}
	return out, nil
}

func parseProps(values rawProps) (props, error) {
	var p props
	var errs []error
	p.hints = Hints{Input: true}
	if v, ok := values[atomWMClass]; ok {
		var err error
		p.class, err = parseClass(v)
		errs = append(errs, err)
	}
	switch {
	case values[atomNetWMName] != nil:
		var err error
		p.title, err = parseUTF8(values[atomNetWMName])
		errs = append(errs, err)
	case values[atomWMName] != nil:
		p.title = latin1(values[atomWMName])
	}
	if v, ok := values[atomWMHints]; ok {
		var err error
		p.hints, err = parseHints(v)
		errs = append(errs, err)
	}
	if v, ok := values[atomWMNormalHints]; ok {
		var err error
		p.size, err = parseSizeHints(v)
		errs = append(errs, err)
	}
	if v, ok := values[atomWMTransientFor]; ok {
		w, err := cardinals(v, atomWMTransientFor, 1)
		if err == nil {
			p.transient = xproto.Window(w[0])
		}
		errs = append(errs, err)
	}
	if v, ok := values[atomNetWMSyncRequestCounter]; ok {
		counter, err := cardinals(v, atomNetWMSyncRequestCounter, 1)
		if err == nil {
			p.syncCounter = xsync.Counter(counter[0])
		}
		errs = append(errs, err)
	}
	if v, ok := values[atomMotifWMHints]; ok {
		hints, err := cardinals(v, atomMotifWMHints, 3)
		if err == nil && hints[0]&motifDecorations != 0 && hints[2] == 0 {
			p.undecorated = true
		}
		errs = append(errs, err)
	}
	if v, ok := values[atomXembedInfo]; ok {
		info, err := cardinals(v, atomXembedInfo, 2)
		if err == nil {
			p.embedHidden = info[1]&xembedMapped == 0
		}
		errs = append(errs, err)
	}
	if v, ok := values[atomNetWMPID]; ok {
		pid, err := cardinals(v, atomNetWMPID, 1)
		if err == nil {
			p.pid = pid[0]
		}
		errs = append(errs, err)
	}
	for _, l := range []struct {
		name atom
		dst  *[]xproto.Atom
	}{{atomNetWMWindowType, &p.types}, {atomNetWMState, &p.states}, {atomWMProtocols, &p.protocols}} {
		if v, ok := values[l.name]; ok {
			var err error
			*l.dst, err = atomList(v, l.name)
			errs = append(errs, err)
		}
	}
	return p, errors.Join(errs...)
}

const motifDecorations = 1 << 1
