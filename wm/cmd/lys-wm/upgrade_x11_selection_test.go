package main

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func (c *xsession) atom(name string) xproto.Atom {
	c.t.Helper()
	if a, ok := c.atoms[name]; ok {
		return a
	}
	r, err := xproto.InternAtom(c.x, false, uint16(len(name)), name).Reply()
	if err != nil {
		c.t.Fatal(err)
	}
	c.atoms[name] = r.Atom
	return r.Atom
}

func (c *xsession) selectionWindow() xproto.Window {
	c.t.Helper()
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	if err := xproto.CreateWindowChecked(c.x, screen.RootDepth, win, c.root, 0, 0, 40, 30, 0,
		xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel, []uint32{0xffffff}).Check(); err != nil {
		c.t.Fatal(err)
	}
	classes := []byte("owner\x00XTest\x00")
	name := []byte("owner")
	if err := errors.Join(
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atom("WM_CLASS"), xproto.AtomString, 8, uint32(len(classes)), classes).Check(),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atom("WM_NAME"), xproto.AtomString, 8, uint32(len(name)), name).Check(),
		xproto.MapWindowChecked(c.x, win).Check(),
	); err != nil {
		c.t.Fatal(err)
	}
	return win
}

// ownSelection has win own the clipboard and returns once lys-wm asked what it
// offers. lys-wm asks only while an X window has the focus, so a window that
// takes the focus sooner leaves the clipboard unoffered.
func (c *xsession) ownSelection(win xproto.Window, text []byte) {
	c.t.Helper()
	targets, utf8, sel := c.atom("TARGETS"), c.atom(mediatype.X11UTF8Text), c.atom("CLIPBOARD")
	asked := make(chan struct{}, 1)
	go func() {
		for {
			ev, xerr := c.x.WaitForEvent()
			if ev == nil && xerr == nil {
				return
			}
			e, ok := ev.(xproto.SelectionRequestEvent)
			if !ok {
				continue
			}
			if c.requests != nil {
				select {
				case c.requests <- e.Target:
				default:
				}
			}
			if c.silent && e.Target == utf8 {
				continue
			}
			reply := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: e.Property}
			switch e.Target {
			case targets:
				select {
				case asked <- struct{}{}:
				default:
				}
				list := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, uint32(targets)), uint32(utf8))
				xproto.ChangeProperty(c.x, xproto.PropModeReplace, e.Requestor, e.Property, xproto.AtomAtom, 32, 2, list)
			case utf8:
				xproto.ChangeProperty(c.x, xproto.PropModeReplace, e.Requestor, e.Property, e.Target, 8, uint32(len(text)), text)
			default:
				reply.Property = 0
			}
			xproto.SendEvent(c.x, false, e.Requestor, xproto.EventMaskNoEvent, string(reply.Bytes()))
		}
	}()
	if err := xproto.SetSelectionOwnerChecked(c.x, win, sel, xproto.TimeCurrentTime).Check(); err != nil {
		c.t.Fatal(err)
	}
	waittest.For(c.t, asked, "lys-wm to ask what the X clipboard offers")
}

func pasteWayland(t *testing.T, c *testclient.Client, cb *testclient.Clipboard, mime string) string {
	t.Helper()
	if cb.Selection == nil {
		t.Fatal("the Wayland client has no clipboard offer")
	}
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	if err := unix.SetNonblock(p[0], true); err != nil {
		t.Fatal(err)
	}
	r := os.NewFile(uintptr(p[0]), "paste")
	defer r.Close()
	if err := errors.Join(cb.Selection.Data.Receive(mime, p[1]), unix.Close(p[1]), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	if err := r.SetReadDeadline(time.Now().Add(testenv.HangLimit)); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func (c *xsession) pasteSelection(t *testing.T, selection, target string) []byte {
	t.Helper()
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	if err := xproto.CreateWindowChecked(c.x, 0, win, c.root, 0, 0, 1, 1, 0,
		xproto.WindowClassInputOnly, screen.RootVisual, 0, nil).Check(); err != nil {
		t.Fatal(err)
	}
	prop := c.atom("XSEL_DATA")
	if err := xproto.ConvertSelectionChecked(c.x, win, c.atom(selection), c.atom(target), prop, xproto.TimeCurrentTime).Check(); err != nil {
		t.Fatal(err)
	}
	for {
		ev, xerr := c.x.WaitForEvent()
		if ev == nil && xerr == nil {
			t.Fatal("the X connection closed while waiting for the selection")
		}
		n, ok := ev.(xproto.SelectionNotifyEvent)
		if !ok {
			continue
		}
		if n.Property == 0 {
			t.Fatalf("%s was refused", target)
		}
		r, err := xproto.GetProperty(c.x, true, win, prop, xproto.GetPropertyTypeAny, 0, 1<<20).Reply()
		if err != nil {
			t.Fatal(err)
		}
		return r.Value
	}
}

func TestAnUpgradeKeepsXAndWaylandClipboardPasteBothWays(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	xowner := s.xDial()
	ownerWin := xowner.selectionWindow()
	waittest.Until(t, func() bool {
		ws := s.windows()
		return len(ws) == 1 && ws[0].Title == "owner" && ws[0].Focused
	}, "the X owner window focused")
	xowner.ownSelection(ownerWin, []byte("from X after"))

	c := testclient.Connect(t, s.waylandSocket())
	seat, _ := c.Seat()
	clipboard := c.Clipboard(seat)
	window := c.Window("reader", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the Wayland window on screen", window.Shown)
	c.DispatchUntil("the X clipboard offered to Wayland", func() bool { return clipboard.Selection != nil })
	beforeOffer := clipboard.Selection

	if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	c.DispatchUntil("the X clipboard offered to Wayland after the upgrade", func() bool {
		return clipboard.Selection != nil && clipboard.Selection != beforeOffer
	})
	probe := s.xDial()
	probe.atom("CLIPBOARD")
	probe.atom("TARGETS")
	probe.atom(mediatype.X11UTF8Text)
	probe.atom("XSEL_DATA")
	probe.atom("INCR")
	if got := string(probe.pasteSelection(t, "CLIPBOARD", mediatype.X11UTF8Text)); got != "from X after" {
		t.Fatalf("after the upgrade an X client pasted as %q", got)
	}
	if got := pasteWayland(t, c, clipboard, mediatype.UTF8Text); got != "from X after" {
		t.Fatalf("after the upgrade X pasted as %q", got)
	}

	wsource := c.DataSource(map[string]string{mediatype.UTF8Text: "from Wayland after"})
	if err := errors.Join(clipboard.Device.SetSelection(wsource.Data, 0), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	c.Sync()
	reader := s.xDial()
	reader.atom("CLIPBOARD")
	reader.atom("TARGETS")
	reader.atom(mediatype.X11UTF8Text)
	reader.atom("XSEL_DATA")
	reader.atom("INCR")
	waittest.Until(t, func() bool {
		r, err := xproto.GetSelectionOwner(reader.x, reader.atoms["CLIPBOARD"]).Reply()
		return err == nil && r.Owner != 0 && r.Owner != ownerWin
	}, "the X clipboard owned for the Wayland source")
	got := make(chan []byte, 1)
	go func() { got <- reader.pasteSelection(t, "CLIPBOARD", mediatype.X11UTF8Text) }()
	c.DispatchUntil("the Wayland source to send", func() bool {
		return slices.Contains(wsource.Log, "send text/plain;charset=utf-8")
	})
	if text := string(waittest.For(t, got, "the X paste from Wayland")); text != "from Wayland after" {
		t.Fatalf("after the upgrade Wayland pasted as %q", text)
	}
}

func TestAnUpgradeIsRefusedAtTheQuiesceLimitWhenAnXSelectionTransferNeverFinishes(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	check := x.managed()
	xowner := s.xDial()
	ownerWin := xowner.selectionWindow()
	waittest.Until(t, func() bool {
		ws := s.windows()
		return len(ws) == 1 && ws[0].Title == "owner" && ws[0].Focused
	}, "the X owner window focused")
	xowner.requests = make(chan xproto.Atom, 8)
	xowner.silent = true
	utf8 := xowner.atom(mediatype.X11UTF8Text)
	xowner.ownSelection(ownerWin, []byte("never arrives"))

	c := testclient.Connect(t, s.waylandSocket())
	seat, _ := c.Seat()
	clipboard := c.Clipboard(seat)
	window := c.Window("reader", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the Wayland window on screen", window.Shown)
	c.DispatchUntil("the X clipboard offered to Wayland", func() bool { return clipboard.Selection != nil })
	var p [2]int
	if err := unix.Pipe2(p[:], unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	r := os.NewFile(uintptr(p[0]), "paste")
	defer r.Close()
	if err := errors.Join(clipboard.Selection.Data.Receive(mediatype.UTF8Text, p[1]), unix.Close(p[1]), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	var requested xproto.Atom
	waittest.Until(t, func() bool {
		for {
			select {
			case requested = <-xowner.requests:
			default:
				return requested == utf8
			}
		}
	}, "the X owner to see the selection request it never answers")

	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil || !strings.HasPrefix(result.Refused, "refused, nothing changed") || !strings.Contains(result.Refused, "selection transfer") {
		t.Fatalf("an upgrade with a stalled X transfer: refused %q, error %v, request %d\n%s", result.Refused, err, requested, s.log())
	}
	if !x.checkWindowCurrent(check) {
		t.Fatalf("the refused upgrade replaced the window manager's check window\n%s", s.log())
	}
}
