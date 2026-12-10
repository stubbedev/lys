package harness

import (
	"encoding/binary"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	xIdleGrace  = time.Minute
	xIdleChecks = 5
)

func startXwaylandIdle(t *testing.T) *Harness {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	report := func(err error) { t.Errorf("xwayland reported: %v", err) }
	return start(t, setup{open: softBackend, configure: func(*compositor.Config) {}, traced: true, xwayland: report, xIdle: xIdleGrace}, small)
}

type xIdleState struct {
	pid    int
	checks int
	idle   bool
}

func (h *Harness) xIdle() xIdleState {
	h.t.Helper()
	var st xIdleState
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		st.pid = h.xwayland.Pid()
		st.checks, st.idle = h.xwayland.Idle()
		return nil
	})
	return st
}

func (h *Harness) xCheck() xIdleState {
	h.t.Helper()
	before := h.xIdle()
	if before.pid == 0 {
		return before
	}
	h.Advance(xIdleGrace)
	var st xIdleState
	h.Eventually("Xwayland checked for X clients once more, or stopped", func(*headless.Backend, *compositor.Compositor) bool {
		st.pid = h.xwayland.Pid()
		st.checks, st.idle = h.xwayland.Idle()
		return st.pid != before.pid || st.checks > before.checks
	})
	return st
}

type xPrepared struct {
	blocking []xwayland.Client
	err      error
	kept     bool
}

func (h *Harness) xPrepare() xPrepared {
	h.t.Helper()
	answered := make(chan xPrepared, 1)
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		return h.xwayland.PrepareHandover(func(blocking []xwayland.Client, err error) error {
			kept := err == nil && len(blocking) == 0 && h.xwayland.Pid() != 0
			answered <- xPrepared{blocking, err, kept}
			if !kept {
				return nil
			}
			return h.xwayland.HandoverFailed()
		})
	})
	return waittest.For(h.t, answered, "Xwayland stopped, kept for the handover, or the X clients that refuse it named")
}

func (h *Harness) xHandover(what string) xPrepared {
	h.t.Helper()
	var got xPrepared
	waittest.Until(h.t, func() bool {
		got = h.xPrepare()
		return got.err == nil || !strings.Contains(got.err.Error(), "is starting")
	}, what)
	if got.err != nil {
		h.t.Fatalf("%s: %v", what, got.err)
	}
	return got
}

func (c *xclient) hidden(class string, pid uint32) xproto.Window {
	c.t.Helper()
	c.intern("_NET_WM_PID")
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	value := []byte(class + "\x00" + class + "\x00")
	for _, ck := range []interface{ Check() error }{
		xproto.CreateWindowChecked(c.x, screen.RootDepth, win, c.root, 0, 0, 10, 10, 0, xproto.WindowClassInputOutput, screen.RootVisual, 0, nil),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atoms["WM_CLASS"], xproto.AtomString, 8, uint32(len(value)), value),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atoms["_NET_WM_PID"], xproto.AtomCardinal, 32, 1, binary.LittleEndian.AppendUint32(nil, pid)),
	} {
		if err := ck.Check(); err != nil {
			c.t.Fatal(err)
		}
	}
	return win
}

func (c *xclient) destroy(win xproto.Window) {
	c.t.Helper()
	if err := xproto.DestroyWindowChecked(c.x, win).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func TestAWindowlessXClientKeepsXwaylandUntilItLeavesThenXwaylandStopsAfterItsGraceAndTheNextXClientStartsItAgain(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	bell := xDial(t, h)
	if got := h.xHandover("Xwayland kept for its windowless client"); !got.kept || len(got.blocking) != 0 {
		t.Fatalf("a handover with only a windowless client connected: %+v, want Xwayland kept and no client refusing it", got)
	}
	pid := h.xIdle().pid
	for i := range xIdleChecks {
		if st := h.xCheck(); st.pid != pid || st.idle {
			t.Fatalf("check %d with a windowless client connected: Xwayland pid %d idle %v, want pid %d serving it", i+1, st.pid, st.idle, pid)
		}
	}

	bell.x.Close()
	var idled bool
	for range xIdleChecks {
		st := h.xCheck()
		if st.pid == 0 {
			break
		}
		if st.pid != pid {
			t.Fatalf("Xwayland pid %d, want %d until it stops", st.pid, pid)
		}
		idled = idled || st.idle
	}
	if st := h.xIdle(); st.pid != 0 || !idled {
		t.Fatalf("Xwayland pid %d after %d checks without a client, seen idle first %v; want it stopped one check after it was first found idle", st.pid, xIdleChecks, idled)
	}

	again := xDial(t, h)
	h.Eventually("Xwayland started again by the next X client", func(*headless.Backend, *compositor.Compositor) bool {
		return h.xwayland.Running() && h.xwayland.Pid() != 0
	})
	if restarted := h.xIdle().pid; restarted == pid {
		t.Fatalf("Xwayland kept pid %d across its stop", pid)
	}
	win := again.window(image.Rect(0, 0, 40, 30), 0x00ff00, false, map[string][]byte{"WM_CLASS": []byte("again\x00Again\x00")})
	h.Eventually("the restarted Xwayland's window managed", func(_ *headless.Backend, c *compositor.Compositor) bool {
		return len(windowsOf(c)) == 1
	})
	again.destroy(win)
}

func TestAHandoverNamesOnlyTheXClientsWithAWindowKeepsXwaylandForWindowlessOnesAndStopsItOnceNoneIsLeft(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	hiding := xDial(t, h)
	hiding.hidden("Hidden", 4242)
	bell := xDial(t, h)
	self := int32(os.Getpid())
	want := []xwayland.Client{{Pid: self, Window: true, Class: xwayland.Class{Instance: "Hidden", Class: "Hidden"}}}
	var got xPrepared
	waittest.Until(t, func() bool {
		got = h.xHandover("the clients named")
		return slices.Equal(got.blocking, want)
	}, "the client with an unmapped window named, and the windowless one not")
	if got.kept {
		t.Fatalf("a handover with a windowed X client kept Xwayland: %+v", got)
	}
	pid := h.xIdle().pid
	if st := h.xIdle(); st.pid != pid || pid == 0 {
		t.Fatalf("Xwayland pid %d after naming its clients, want %d still running", st.pid, pid)
	}

	hiding.x.Close()
	waittest.Until(t, func() bool {
		got = h.xHandover("the windowless client left")
		return got.kept
	}, "Xwayland kept for the handover once only the windowless client was left")
	if len(got.blocking) != 0 {
		t.Fatalf("a windowless client refuses the handover: %+v", got)
	}
	if st := h.xIdle(); st.pid != pid {
		t.Fatalf("Xwayland pid %d with a windowless client left, want %d", st.pid, pid)
	}
	if st := h.xCheck(); st.pid != pid || st.idle {
		t.Fatalf("the idle check after a failed handover: Xwayland pid %d idle %v, want pid %d serving its client", st.pid, st.idle, pid)
	}

	bell.x.Close()
	waittest.Until(t, func() bool {
		got = h.xHandover("no client left")
		return !got.kept && len(got.blocking) == 0
	}, "Xwayland stopped once no client was left")
	if st := h.xIdle(); st.pid != 0 {
		t.Fatalf("Xwayland pid %d after it was stopped, want none", st.pid)
	}
	if got := h.xHandover("a stopped Xwayland"); got.kept || len(got.blocking) != 0 {
		t.Fatalf("a stopped Xwayland: %+v", got)
	}

	xDial(t, h)
	h.Eventually("the next X client started Xwayland again", func(*headless.Backend, *compositor.Compositor) bool {
		return h.xwayland.Running() && h.xwayland.Pid() != pid
	})
}
