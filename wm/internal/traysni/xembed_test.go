package traysni

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

type syncLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *syncLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *syncLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

type session struct {
	t    *testing.T
	loop *loop.Loop
	comp *compositor.Compositor
	xw   *xwayland.Server
	dir  string
}

func startSession(t *testing.T, tray xwayland.Tray) *session {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	report := testenv.Report(t)
	s := &session{t: t, dir: testenv.SocketDir(t)}
	var err error
	if s.loop, err = loop.New(); err != nil {
		t.Fatal(err)
	}
	display, err := server.New(s.loop, server.Options{RuntimeDir: s.dir, Report: report})
	if err != nil {
		t.Fatal(err)
	}
	b := headless.New(s.loop, report)
	if _, err := b.AddOutput(backend.Mode{Size: image.Pt(320, 200), RefreshMHz: 60000, Preferred: true}); err != nil {
		t.Fatal(err)
	}
	spawner, err := spawn.Start()
	if err != nil {
		t.Fatal(err)
	}
	cfg := compositor.PlainConfig(testenv.Keymap(t), testenv.Font(t), report)
	cfg.Hooks.Spawner = spawner
	if s.comp, err = compositor.New(s.loop, display, b, cfg); err != nil {
		t.Fatal(err)
	}
	xlog := &syncLog{}
	s.xw, err = xwayland.Listen(s.loop, display, xwayland.Options{
		Binary: xwayland.Path(os.Getenv), Dir: s.dir, Env: os.Environ(), Log: xlog, Report: report, Listener: s.comp,
		TransferTimeout: time.Second, IdleGrace: time.Hour, Spawner: spawner, Tray: tray,
	})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.loop.Run() }()
	t.Cleanup(func() {
		if err := s.loop.Post(func() error {
			s.loop.Stop()
			return nil
		}); err == nil {
			if err := waittest.For(t, done, "the compositor loop to stop"); err != nil {
				t.Errorf("compositor loop: %v", err)
			}
		}
		err := errors.Join(s.xw.Close(), display.Close(), s.comp.Close(), spawner.Close(), testenv.CloseDriver(b.Close), s.loop.Close())
		if err != nil {
			t.Errorf("teardown: %v", err)
		}
		if t.Failed() {
			t.Logf("Xwayland output:\n%s", xlog.String())
		}
	})
	return s
}

func (s *session) windows() int {
	s.t.Helper()
	got := make(chan int, 1)
	if err := s.loop.Post(func() error {
		got <- len(s.comp.Snapshot().Windows)
		return nil
	}); err != nil {
		s.t.Fatal(err)
	}
	return waittest.For(s.t, got, "the compositor's windows")
}

type xclient struct {
	t      *testing.T
	x      *xgb.Conn
	root   xproto.Window
	atoms  map[string]xproto.Atom
	events chan xgb.Event
}

func (s *session) dialX() *xclient {
	s.t.Helper()
	conn, err := net.DialTimeout("unix", filepath.Join(s.dir, ".X11-unix", "X"+strings.TrimPrefix(s.xw.Display(), ":")), testenv.HangLimit)
	if err != nil {
		s.t.Fatal(err)
	}
	x, err := xgb.NewConnNet(conn)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(x.Close)
	c := &xclient{t: s.t, x: x, root: xproto.Setup(x).DefaultScreen(x).Root, atoms: map[string]xproto.Atom{}, events: make(chan xgb.Event, 64)}
	for _, name := range []string{"_NET_SYSTEM_TRAY_S0", "_NET_SYSTEM_TRAY_OPCODE", "_NET_SYSTEM_TRAY_VISUAL", "_XEMBED", "_XEMBED_INFO", "WM_CLASS"} {
		r, err := xproto.InternAtom(x, false, uint16(len(name)), name).Reply()
		if err != nil {
			s.t.Fatal(err)
		}
		c.atoms[name] = r.Atom
	}
	go func() {
		for {
			ev, err := x.WaitForEvent()
			if ev == nil && err == nil {
				close(c.events)
				return
			}
			if ev != nil {
				c.events <- ev
			}
		}
	}()
	return c
}

func (c *xclient) check(cks ...interface{ Check() error }) {
	c.t.Helper()
	for _, ck := range cks {
		if err := ck.Check(); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *xclient) trayOwner() xproto.Window {
	c.t.Helper()
	var owner xproto.Window
	waittest.Until(c.t, func() bool {
		r, err := xproto.GetSelectionOwner(c.x, c.atoms["_NET_SYSTEM_TRAY_S0"]).Reply()
		if err != nil {
			c.t.Fatal(err)
		}
		owner = r.Owner
		return owner != 0
	}, "lys-wm to own the system tray")
	return owner
}

func (c *xclient) argbIcon(owner xproto.Window, background uint32) xproto.Window {
	c.t.Helper()
	r, err := xproto.GetProperty(c.x, false, owner, c.atoms["_NET_SYSTEM_TRAY_VISUAL"], xproto.AtomVisualid, 0, 1).Reply()
	if err != nil || len(r.Value) != 4 {
		c.t.Fatalf("_NET_SYSTEM_TRAY_VISUAL %+v, %v", r, err)
	}
	visual := xproto.Visualid(binary.LittleEndian.Uint32(r.Value))
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	var depth byte
	for _, d := range screen.AllowedDepths {
		if slices.ContainsFunc(d.Visuals, func(v xproto.VisualInfo) bool { return v.VisualId == visual }) {
			depth = d.Depth
		}
	}
	if depth != 32 {
		c.t.Fatalf("the tray advertises visual %#x of depth %d, want the ARGB one", visual, depth)
	}
	cmap, err := xproto.NewColormapId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	icon, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	c.check(
		xproto.CreateColormapChecked(c.x, xproto.ColormapAllocNone, cmap, c.root, visual),
		xproto.CreateWindowChecked(c.x, depth, icon, c.root, 0, 0, 16, 16, 0, xproto.WindowClassInputOutput, visual,
			xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwEventMask|xproto.CwColormap,
			[]uint32{background, 0, xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskStructureNotify, uint32(cmap)}),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, c.atoms["_XEMBED_INFO"], c.atoms["_XEMBED_INFO"], 32, 2, binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 1)),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, xproto.AtomWmName, xproto.AtomString, 8, 5, []byte("Figma")),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, c.atoms["WM_CLASS"], xproto.AtomString, 8, 15, []byte("figma.exe\x00Wine\x00")),
	)
	return icon
}

func (c *xclient) dock(owner, icon xproto.Window) {
	c.t.Helper()
	ev := xproto.ClientMessageEvent{
		Format: 32, Window: icon, Type: c.atoms["_NET_SYSTEM_TRAY_OPCODE"],
		Data: xproto.ClientMessageDataUnionData32New([]uint32{xproto.TimeCurrentTime, 0, uint32(icon), 0, 0}),
	}
	c.check(xproto.SendEventChecked(c.x, false, owner, xproto.EventMaskNoEvent, string(ev.Bytes())))
}

func (c *xclient) await(what string, match func(xgb.Event) bool) xgb.Event {
	c.t.Helper()
	for {
		ev, ok := waittest.Receive(c.t, c.events, what)
		if !ok {
			c.t.Fatalf("the X connection ended waiting for %s", what)
		}
		if match(ev) {
			return ev
		}
	}
}

func TestAnXEmbedIconShowsAsAStatusNotifierItemAndTakesItsClicks(t *testing.T) {
	bus := dbustest.Session(t)
	registered := serveWatcher(t, bus)
	reports := make(chan error, 16)
	s := startSession(t, New(func(err error) { reports <- err }))
	c := s.dialX()
	owner := c.trayOwner()
	icon := c.argbIcon(owner, 0x80008000)
	c.dock(owner, icon)
	c.await("the icon reparented into the tray", func(ev xgb.Event) bool {
		e, ok := ev.(xproto.ReparentNotifyEvent)
		return ok && e.Window == icon && e.Parent != c.root
	})
	c.await("XEMBED_EMBEDDED_NOTIFY", func(ev xgb.Event) bool {
		e, ok := ev.(xproto.ClientMessageEvent)
		return ok && e.Type == c.atoms["_XEMBED"] && e.Data.Data32[1] == 0
	})
	name := waittest.For(t, registered, "the icon's item to register")
	conn := bus.Conn(t)
	item := conn.Object(name, itemPath)
	var centre []byte
	waittest.UntilShowing(t, func() bool {
		var pixmaps []pixmap
		if err := item.Call(dbusx.PropertiesInterface+".Get", 0, itemIface, "IconPixmap").Store(&pixmaps); err != nil || len(pixmaps) != 1 {
			return false
		}
		p := pixmaps[0]
		o := 4 * (int(p.Width)*int(p.Height/2) + int(p.Width/2))
		if o+4 > len(p.Data) {
			return false
		}
		centre = p.Data[o : o+4]
		return slices.Equal(centre, []byte{0x80, 0, 0xff, 0})
	}, "the icon's half-transparent green in its item", func() string { return fmt.Sprintf("% x", centre) })
	var title, id string
	if err := item.Call(dbusx.PropertiesInterface+".Get", 0, itemIface, "Title").Store(&title); err != nil || title != "Figma" {
		t.Errorf("Title %q, %v", title, err)
	}
	if err := item.Call(dbusx.PropertiesInterface+".Get", 0, itemIface, "Id").Store(&id); err != nil || id != "figma.exe" {
		t.Errorf("Id %q, %v", id, err)
	}
	for _, call := range []struct {
		method string
		args   []any
		button xproto.Button
	}{
		{"Activate", []any{int32(0), int32(0)}, 1},
		{"ContextMenu", []any{int32(0), int32(0)}, 3},
		{"Scroll", []any{int32(-120), "vertical"}, 5},
	} {
		if err := item.Call(itemIface+"."+call.method, 0, call.args...).Err; err != nil {
			t.Fatalf("%s: %v", call.method, err)
		}
		press := c.await("the "+call.method+" press", func(ev xgb.Event) bool {
			_, ok := ev.(xproto.ButtonPressEvent)
			return ok
		}).(xproto.ButtonPressEvent)
		release := c.await("the "+call.method+" release", func(ev xgb.Event) bool {
			_, ok := ev.(xproto.ButtonReleaseEvent)
			return ok
		}).(xproto.ButtonReleaseEvent)
		if press.Event != icon || press.Detail != call.button || release.Detail != call.button {
			t.Errorf("%s: press %+v release %+v, want X button %d on the icon", call.method, press, release, call.button)
		}
	}
	if n := s.windows(); n != 0 {
		t.Errorf("the compositor shows %d windows, want the tray icon and its container hidden", n)
	}
	c.check(xproto.DestroyWindowChecked(c.x, icon))
	waittest.Until(t, func() bool {
		var owner string
		return conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner) != nil
	}, "the destroyed icon's item to leave the bus")
	select {
	case err := <-reports:
		t.Errorf("reported %v", err)
	default:
	}
}
