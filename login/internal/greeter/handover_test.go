package greeter

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// handOverRig is a greeter that has a login to hand over: its prompt is up and
// the compositor presents the frame it leaves at once.
func handOverRig(t *testing.T, edit func(*Init), r *rig) *rig {
	t.Helper()
	if r.timeout == nil {
		r.timeout = make(chan time.Time)
	}
	g := buildRig(t, edit, r)
	g.s.start()
	g.s.d.whenPresented = func(fn func()) error { fn(); return nil }
	// The prompt's exit plays on an animation clock no test ticks: every
	// frame the test asks the loop for lands on the transition's end.
	g.invoke = func(fn func()) {
		fn()
		g.s.prompt.Reveal.Finish()
	}
	return g
}

// recordedFrame is the hand-over frame the greeter wrote, read back as the
// session's compositor reads it.
func recordedFrame(t *testing.T, r *rig, started time.Time) splashframe.GreeterFrame {
	t.Helper()
	if r.framePath != splashframe.GreeterFramePath {
		t.Fatalf("the frame was recorded at %q, want the path the session reads: %q", r.framePath, splashframe.GreeterFramePath)
	}
	f, err := splashframe.LoadGreeterFrame(filepath.Join(r.frameDir, "greeter-frame.json"), started)
	if err != nil {
		t.Fatalf("the greeter handed over no frame the session can take: %v", err)
	}
	return f
}

// covered is the greeter's cover on an output, painted as the hand-over frame
// paints it: the picture every output shows under the window.
func covered(t *testing.T, r *rig, out splashframe.Output) *image.NRGBA {
	t.Helper()
	size := image.Pt(out.Size.X/out.Scale, out.Size.Y/out.Scale)
	data := make([]byte, render.Stride(out.Size.X)*out.Size.Y)
	cv := render.NewScaled(data, render.Stride(out.Size.X), out.Size.X, out.Size.Y, out.Scale, 1)
	cover := r.s.cover(r.s.font, r.s.sheet)
	widget.SizeWithin(cover, widget.Size{W: size.X, H: size.Y})
	cover.Arrange(render.Rect{W: size.X, H: size.Y})
	widget.PaintRoot(cv, cover)
	return render.NRGBA(data, render.Stride(out.Size.X), out.Size.X, out.Size.Y)
}

func sameImage(got, want image.Image) bool {
	size := want.Bounds().Size()
	if got.Bounds().Size() != size {
		return false
	}
	for y := range size.Y {
		for x := range size.X {
			g, w := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA), color.NRGBAModel.Convert(want.At(x, y)).(color.NRGBA)
			if g != w {
				return false
			}
		}
	}
	return true
}

func TestTheHandOverFrameHoldsTheGreetersScreenOnEveryOutput(t *testing.T) {
	r := handOverRig(t, nil, &rig{
		outputs: []image.Point{{1920, 1080}, {1280, 720}},
		frame: []splashframe.Output{
			{Name: "eDP-1", Size: image.Pt(1920, 1080), Scale: 2},
			{Name: "HDMI-A-1", Size: image.Pt(1280, 720), Scale: 1},
		},
		scale: 2,
	})
	r.s.handOver()
	f := recordedFrame(t, r, r.s.d.now())
	if len(f.Outputs) != 2 {
		t.Fatalf("the frame holds %d pictures, want one per output: %+v", len(f.Outputs), f.Outputs)
	}
	if !f.Written.Equal(r.s.d.now()) {
		t.Errorf("the frame is stamped %v, want the greeter's clock %v", f.Written, r.s.d.now())
	}
	for i, want := range r.frame {
		got := f.Outputs[i]
		if got.Name != want.Name || got.Size != want.Size || got.Scale != want.Scale {
			t.Errorf("output %d is %s %v at scale %d, want %s %v at scale %d", i, got.Name, got.Size, got.Scale, want.Name, want.Size, want.Scale)
			continue
		}
		if !sameImage(got.Picture, covered(t, r, want)) {
			t.Errorf("%s's picture is not the greeter's cover on a %dx%d frame", want.Name, want.Size.X, want.Size.Y)
		}
	}
}

func TestASecondLoginReplacesTheHandOverFrame(t *testing.T) {
	r := handOverRig(t, nil, &rig{
		outputs: []image.Point{{1920, 1080}},
		scale:   1,
	})
	r.s.handOver()
	if f := recordedFrame(t, r, r.s.d.now()); len(f.Outputs) != 1 || f.Outputs[0].Name != "Virtual-1" {
		t.Fatalf("the first login's frame is %+v, want the one output Virtual-1", f.Outputs)
	}
	// The second login, on another output at another size.
	r.frame = []splashframe.Output{{Name: "HDMI-A-1", Size: image.Pt(1024, 768), Scale: 2}}
	r.s.handOver()
	f := recordedFrame(t, r, r.s.d.now())
	if len(f.Outputs) != 1 || f.Outputs[0].Name != "HDMI-A-1" || f.Outputs[0].Size != image.Pt(1024, 768) {
		t.Errorf("the second login left %+v, want one frame for HDMI-A-1 of 1024x768", f.Outputs)
	}
	left, err := filepath.Glob(filepath.Join(r.frameDir, "greeter-frame*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 {
		t.Errorf("the second login left %v, want the record and its one picture", left)
	}
}

func TestTheFrameIsNotWrittenWhenTheSessionCuts(t *testing.T) {
	for name, edit := range map[string]func(*Init){
		"animations off": noAnimations,
		"reduced motion": func(i *Init) { i.Config.Animations.ReducedMotion = true },
		"no lock fade":   func(i *Init) { zero := config.AnimationMS(0); i.Config.Animations.Lock.EnterDuration = &zero },
	} {
		t.Run(name, func(t *testing.T) {
			r := handOverRig(t, edit, &rig{outputs: []image.Point{{1920, 1080}}, scale: 1})
			wrote := false
			r.saveFrame = func(string, splashframe.GreeterFrame) error {
				wrote = true
				return nil
			}
			r.s.handOver()
			if wrote {
				t.Errorf("%s: the greeter recorded a frame no one dissolves over", name)
			}
		})
	}
}

func TestAFrameThatCannotBeWrittenOnlyLogs(t *testing.T) {
	log := logtest.Capture(t)
	r := handOverRig(t, nil, &rig{outputs: []image.Point{{1920, 1080}}, scale: 1})
	r.saveFrame = func(string, splashframe.GreeterFrame) error {
		return errors.New("read-only file system")
	}
	r.s.handOver()
	if r.s.auth != nil {
		t.Error("the login did not go on past a frame that cannot be written")
	}
	said := log.String()
	for _, want := range []string{"read-only file system", "cuts to its own screen"} {
		if !strings.Contains(said, want) {
			t.Errorf("the log says %q, want it to say %q", said, want)
		}
	}
}

func TestNoOutputMeansNoFrameAndNoFailure(t *testing.T) {
	log := logtest.Capture(t)
	r := handOverRig(t, nil, &rig{outputs: nil, scale: 1})
	r.s.handOver()
	if r.framePath != "" {
		t.Errorf("a greeter with no output recorded a frame at %q", r.framePath)
	}
	if said := log.String(); !strings.Contains(said, "no output reports a name and a size") || !strings.Contains(said, "no frame to hand over") {
		t.Errorf("the log says %q, want it to say why the session has no frame to dissolve over", said)
	}
}

func TestHandOverOutputsAreTheOnesWithANameAndAMode(t *testing.T) {
	got := handOverOutputs([]*app.Output{
		{Name: "eDP-1", ModeW: 2880, ModeH: 1800, Scale: 2},
		{Name: "HDMI-A-1", ModeW: 1920, ModeH: 1080, Scale: 0},
		{Name: "DP-3", ModeW: 1080, ModeH: 1920, Scale: 1, Transform: 1},
		{Name: "", ModeW: 800, ModeH: 600, Scale: 1},
		{Name: "DP-4", Scale: 1},
	})
	want := []splashframe.Output{
		{Name: "eDP-1", Size: image.Pt(2880, 1800), Scale: 2},
		{Name: "HDMI-A-1", Size: image.Pt(1920, 1080), Scale: 1},
		{Name: "DP-3", Size: image.Pt(1920, 1080), Scale: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("handOverOutputs = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("output %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestTheHandOverFrameIsGoneOnceTheSessionHasTakenIt(t *testing.T) {
	r := handOverRig(t, nil, &rig{outputs: []image.Point{{1920, 1080}}, scale: 1})
	r.s.handOver()
	path := filepath.Join(r.frameDir, "greeter-frame.json")
	if _, err := splashframe.TakeGreeterFrame(path, r.s.d.now()); err != nil {
		t.Fatal(err)
	}
	left, err := filepath.Glob(filepath.Join(r.frameDir, "greeter-frame*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("%v is still there after the session took the frame", left)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the record is still there: %v", err)
	}
}
