package dialoghost

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/ui/widget"
)

// framePrompt is a password dialog of kind, the owner's animations on
// and the shell's stylesheet over it, mapped at its natural size in a
// frame driver at scale num/120, its entry focused through a router
// and the dialog settled open.
type framePrompt struct {
	hs     *harness
	d      *treetest.Frames
	router *widget.Router
	entry  *widget.Entry
}

// promptKinds are the dialogs a password is typed into: polkit's
// authentication and the secret service's unlock.
var promptKinds = []string{"polkit", "secret"}

func newFramePrompt(t *testing.T, mode treetest.DrawMode, num int, kind string) *framePrompt {
	t.Helper()
	hs := newHarness(t, nil)
	hs.cfg.Animations.Enabled = true
	hs.h.d.Sheet = apptheme.New(hs.cfg).Sheet
	switch kind {
	case "polkit":
		hs.authenticate(authStep())
		t.Cleanup(func() { hs.h.Dismiss(authHandle) })
	case "secret":
		const handle = "/r/secret"
		go hs.h.Password(portaldialogs.Caller{Handle: handle, AppID: secretbus.Program}, portaldialogs.PasswordRequest{Title: "Unlock the login keyring", Body: "An application wants a secret from the locked keyring."})
		t.Cleanup(func() { hs.h.Dismiss(handle) })
	default:
		t.Fatalf("no prompt %q", kind)
	}
	c := hs.open(t)
	f := &framePrompt{hs: hs, d: treetest.NewFrames(mode), entry: authEntry(t, c)}
	hs.do(func() {
		size := widget.SizeWithinAsChild(c.Root, widget.Size{W: 1920, H: 1200})
		f.d.Start(t, c.Root, size.W, size.H, num, render.Color(0))
		f.router = &widget.Router{Root: c.Root}
		if err := f.router.SetFocus(f.entry); err != nil {
			t.Fatal(err)
		}
	})
	f.settle(t, 120)
	return f
}

func (f *framePrompt) frame(t *testing.T) treetest.FrameStat {
	t.Helper()
	var st treetest.FrameStat
	f.hs.do(func() { st = f.d.Frame(t) })
	return st
}

func (f *framePrompt) settle(t *testing.T, n int) {
	t.Helper()
	for range n {
		f.frame(t)
	}
}

// typing types n characters, perFrame of them before each frame, and
// draws the frames.
func (f *framePrompt) typing(t *testing.T, name string, n, perFrame int) treetest.Scenario {
	t.Helper()
	s := treetest.Scenario{Name: name}
	for i := 0; i < n; i += perFrame {
		f.hs.do(func() {
			for range perFrame {
				f.router.Type('x')
			}
		})
		s.Frames = append(s.Frames, f.frame(t))
	}
	return s
}

// TestPromptFrameCostReport measures typing a password into polkit's
// and the secret service's dialogs, a key a frame and three keys a
// frame, at scale 1.5 and 1, on the CPU and on Vulkan when LYS_TEST_GPU
// names a device. It runs only when LYS_FRAMECOST is set: the times are
// for reading, not for gating.
func TestPromptFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, kind := range promptKinds {
				f := newFramePrompt(t, mode, size.Num, kind)
				tag := size.Tag(mode) + " " + kind
				t.Log(tag, f.typing(t, "a key a frame", 24, 1))
				f.hs.do(func() { f.entry.SetText("") })
				f.settle(t, 2)
				t.Log(tag, f.typing(t, "three keys a frame", 36, 3))
				t.Log(tag, treetest.Scenario{Name: "at rest", Frames: []treetest.FrameStat{f.frame(t), f.frame(t), f.frame(t)}})
			}
		}
	}
}
