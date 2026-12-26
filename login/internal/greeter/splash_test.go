package greeter

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func splashRig(t *testing.T, edit func(*Init), f splashFrame) *rig {
	t.Helper()
	return buildRig(t, edit, &rig{outputs: []image.Point{{1920, 1080}}, timeout: make(chan time.Time), scale: 1, splash: &f, output: "Virtual-1"})
}

var splashLogoColor = render.RGB(0xe0, 0x94, 0x7a)

func lysFrame(size image.Point, scale int) splashFrame {
	return splashFrame{frame: splashframe.LastFrame{
		Background: render.RGB(0, 0, 0),
		Logo:       splashframe.LogoLys,
		LogoColor:  splashLogoColor,
		Outputs:    []splashframe.Output{{Name: "Virtual-1", Size: size, Scale: scale}},
	}}
}

func painted(r *rig, size image.Point) []byte {
	data := make([]byte, render.Stride(size.X)*size.Y)
	paintInto(r.s.root, size, data)
	return data
}

func pictureOf(p splashframe.Picture, size image.Point) []byte {
	data := make([]byte, render.Stride(size.X)*size.Y)
	p.Draw(render.NewScaled(data, render.Stride(size.X), size.X, size.Y, render.DeviceScale{Num: 1, Denom: 1}))
	return data
}

func ink(data []byte, size image.Point, bg render.Color) image.Rectangle {
	var box image.Rectangle
	b := []byte{bg.B(), bg.G(), bg.R(), bg.A()}
	alt := []byte{bg.R(), bg.G(), bg.B(), bg.A()}
	for y := range size.Y {
		for x := range size.X {
			px := data[y*render.Stride(size.X)+4*x:][:4]
			if !bytes.Equal(px, b) && !bytes.Equal(px, alt) {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

func TestTheGreetersFirstFramePutsTheLogoWhereTheSplashLeftIt(t *testing.T) {
	for _, tc := range []struct {
		size  image.Point
		scale int
	}{{image.Pt(800, 600), 1}, {image.Pt(1600, 1200), 2}, {image.Pt(1280, 800), 1}} {
		r := splashRig(t, nil, lysFrame(tc.size, tc.scale))
		if r.s.over == nil {
			t.Fatal("a splash's last frame made no take-over")
		}
		first := painted(r, tc.size)
		icon, err := splashframe.RasterizeLogo(tc.scale, splashLogoColor)
		if err != nil {
			t.Fatal(err)
		}
		want := pictureOf(splashframe.Picture{Background: render.RGB(0, 0, 0), Mark: splashframe.LysMark(tc.size, tc.scale, icon)}, tc.size)
		if !bytes.Equal(first, want) {
			t.Errorf("%v at scale %d: the first frame differs from the splash's last picture", tc.size, tc.scale)
		}
		at := splashframe.LysLogo(tc.size, tc.scale)
		got := ink(first, tc.size, render.RGB(0, 0, 0))
		if got.Empty() || !got.In(at) {
			t.Errorf("%v at scale %d: the logo's ink lies at %v, want inside the splash's logo box %v", tc.size, tc.scale, got, at)
		}
		if splash := ink(want, tc.size, render.RGB(0, 0, 0)); got != splash {
			t.Errorf("%v at scale %d: the logo's ink lies at %v, the splash's at %v", tc.size, tc.scale, got, splash)
		}
	}
}

func TestTheGreetersFirstFrameDrawsTheLogoInTheRecordedColour(t *testing.T) {
	size := image.Pt(800, 600)
	accent := render.RGB(0x7a, 0xa2, 0xf7)
	f := lysFrame(size, 1)
	f.frame.LogoColor = accent
	first := painted(splashRig(t, nil, f), size)
	picture := func(c render.Color) []byte {
		icon, err := splashframe.RasterizeLogo(1, c)
		if err != nil {
			t.Fatal(err)
		}
		return pictureOf(splashframe.Picture{Background: f.frame.Background, Mark: splashframe.LysMark(size, 1, icon)}, size)
	}
	if !bytes.Equal(first, picture(accent)) {
		t.Error("the first frame's logo is not in the colour the splash recorded")
	}
	if bytes.Equal(first, picture(splashLogoColor)) {
		t.Error("the first frame's logo is in a colour the splash did not record")
	}
}

func TestTheGreeterReproducesTheFirmwaresLogo(t *testing.T) {
	size := image.Pt(1024, 768)
	logo := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for i := range logo.Pix {
		logo.Pix[i] = 0xc0
	}
	logo.Set(0, 0, color.RGBA{0xff, 0, 0, 0xff})
	b := &splashframe.BGRT{Image: logo, Offset: image.Pt(480, 300)}
	f := lysFrame(size, 1)
	f.frame.Logo, f.bgrt = splashframe.LogoFirmware, b
	r := splashRig(t, nil, f)
	if got, want := painted(r, size), pictureOf(splashframe.Picture{Background: render.RGB(0, 0, 0), Mark: b.Mark(size)}, size); !bytes.Equal(got, want) {
		t.Error("the first frame is not the firmware's logo where the splash placed it")
	}
}

func TestTheGreetersUIFadesInOverTheSplashOnceShown(t *testing.T) {
	size := image.Pt(800, 600)
	plain := newRig(t, nil)
	r := splashRig(t, nil, lysFrame(size, 1))
	r.s.start()
	before := painted(r, size)
	if r.s.over.fade.Revealed() {
		t.Fatal("the greeter's UI shows before its first frame is presented")
	}
	r.s.markPresented()
	if !r.s.over.fade.Revealed() {
		t.Fatal("the greeter's UI did not start fading in once its first frame was presented")
	}
	if want := time.Duration(config.Defaults().Animations.DurationFor(config.AnimLock, config.Entering)) * time.Millisecond; want <= 0 {
		t.Fatalf("the default lock reveal lasts %v", want)
	}
	r.s.over.fade.Finish()
	if r.s.over.area.Visible() {
		t.Error("the splash's picture is still painted under the greeter once the fade landed")
	}
	plain.s.start()
	if got, want := painted(r, size), painted(plain, size); !bytes.Equal(got, want) {
		t.Error("once faded in, the greeter differs from one without a splash to take over")
	}
	if bytes.Equal(before, painted(r, size)) {
		t.Error("the fade changed nothing")
	}
}

func TestTheGreetersUIFadesInOnlyOnceTheRendererSettled(t *testing.T) {
	r := splashRig(t, nil, lysFrame(image.Pt(800, 600), 1))
	r.keyboard, r.treeFocus = true, true
	var opening []func()
	r.rendering = &opening
	r.s.start()
	r.s.markPresented()
	if r.s.over.fade.Revealed() || r.focused != nil {
		t.Fatalf("the greeter's UI started fading in (%v), focus on %T, while the renderer was still opening", r.s.over.fade.Revealed(), r.focused)
	}
	if len(opening) != 1 {
		t.Fatalf("%d entrances wait for the renderer, want the fade alone", len(opening))
	}
	opening[0]()
	if !r.s.over.fade.Revealed() || r.focused != r.s.prompt.Username {
		t.Errorf("once the renderer settled the greeter's UI is revealed: %v, focus on %T; want the fade started and the username field focused", r.s.over.fade.Revealed(), r.focused)
	}
}

func TestTheGreeterSaysOnceWhenItsFormHasFadedInOverTheSplash(t *testing.T) {
	const faded = "greeter: the form faded in over the splash's frame on Virtual-1"
	logs := logtest.Capture(t)
	r := splashRig(t, nil, lysFrame(image.Pt(800, 600), 1))
	r.s.start()
	r.s.markPresented()
	if strings.Contains(logs.String(), "faded in") {
		t.Fatalf("the greeter said its form faded in while the fade runs: %q", logs.String())
	}
	r.s.over.fade.Finish()
	r.s.over.fade.Finish()
	if n := strings.Count(logs.String(), faded); n != 1 {
		t.Errorf("the greeter said %d times that its form faded in, want once: %q", n, logs.String())
	}
}

func TestTheUsernameFieldTakesTheKeyboardOnceTheGreeterFadesInOverTheSplash(t *testing.T) {
	r := splashRig(t, nil, lysFrame(image.Pt(800, 600), 1))
	r.keyboard, r.treeFocus = true, true
	r.s.start()
	if r.focused != nil || len(r.focusAsked) != 0 {
		t.Fatalf("%T holds the focus, and focus was asked for %v, inside the greeter's UI before it shows", r.focused, r.focusAsked)
	}
	r.s.markPresented()
	if r.focused != r.s.prompt.Username {
		t.Fatalf("once the greeter's UI fades in, %T holds the focus, not the username field", r.focused)
	}
}

func TestTheSplashsReducedMotionCutsToTheGreeter(t *testing.T) {
	size := image.Pt(800, 600)
	f := lysFrame(size, 1)
	f.frame.ReducedMotion = true
	r := splashRig(t, nil, f)
	first := painted(r, size)
	if ink(first, size, render.RGB(0, 0, 0)).Empty() {
		t.Fatal("with reduced motion the first frame lost the splash's logo")
	}
	r.s.markPresented()
	if r.s.over.fade.Progress() != 1 || r.s.over.area.Visible() {
		t.Errorf("with reduced motion the greeter fades: progress %v", r.s.over.fade.Progress())
	}
}

func TestDisabledAnimationsCutToTheGreeter(t *testing.T) {
	r := splashRig(t, func(i *Init) { i.Config.Animations.Enabled = false }, lysFrame(image.Pt(800, 600), 1))
	r.s.markPresented()
	if r.s.over.fade.Progress() != 1 {
		t.Errorf("with animations off the greeter fades: progress %v", r.s.over.fade.Progress())
	}
}

func TestWithoutASplashTheGreeterStartsAsBefore(t *testing.T) {
	plain := newRig(t, nil)
	if plain.s.over != nil {
		t.Error("no splash record made a take-over")
	}
	for name, load := range map[string]func() (splashFrame, error){
		"a record that does not read":    func() (splashFrame, error) { return splashFrame{}, errors.New("splashframe: bad record") },
		"a firmware logo gone from BGRT": func() (splashFrame, error) { return splashFrame{}, errors.New("no BGRT") },
		"no record":                      func() (splashFrame, error) { return splashFrame{}, fs.ErrNotExist },
	} {
		if takeOverSplash(load) != nil {
			t.Errorf("%s made a take-over", name)
		}
	}
}

func TestAFrameOfASizeTheSplashNeverDrewShowsTheNearestPictureScaled(t *testing.T) {
	drawn := image.Pt(1920, 1080)
	f := lysFrame(drawn, 1)
	f.frame.Background = render.RGB(0x10, 0x20, 0x30)
	r := splashRig(t, nil, f)
	size := image.Pt(960, 540)
	first := painted(r, size)
	got := ink(first, size, f.frame.Background)
	if got.Empty() {
		t.Fatal("a frame of a size the splash never drew shows the background alone: a cut while the other outputs dissolve")
	}
	// Half the frame the splash drew, so the logo keeps its share of it.
	logo := splashframe.LysLogo(drawn, 1)
	want := image.Rect(logo.Min.X/2, logo.Min.Y/2, logo.Max.X/2, logo.Max.Y/2)
	if !got.In(want.Inset(-2)) {
		t.Errorf("the logo's ink lies at %v, want inside %v, the splash's logo box on the frame it drew, halved", got, want)
	}
}

func TestAnOutputTheRecordLacksTakesTheSplashsNearestPicture(t *testing.T) {
	tall, wide := image.Pt(1600, 1200), image.Pt(1920, 1080)
	f := splashFrame{frame: splashframe.LastFrame{
		Background: render.RGB(0, 0, 0),
		Logo:       splashframe.LogoLys,
		LogoColor:  splashLogoColor,
		Outputs: []splashframe.Output{
			{Name: "DP-1", Size: tall, Scale: 2},
			{Name: "DP-2", Size: wide, Scale: 1},
		},
	}}
	for _, tc := range []struct {
		size  image.Point
		scale int
	}{{tall, 2}, {wide, 1}} {
		r := buildRig(t, nil, &rig{outputs: []image.Point{tc.size}, timeout: make(chan time.Time), scale: 1, splash: &f, output: "HDMI-A-1"})
		if !bytes.Equal(painted(r, tc.size), lysPicture(t, tc.size, tc.scale)) {
			t.Errorf("on an output of %v the first frame is not the splash's nearest picture, its scale %d one", tc.size, tc.scale)
		}
	}
}

func TestAnOutputWhoseSizeTheSplashChangedShowsItsNearestPictureScaled(t *testing.T) {
	size := image.Pt(1600, 1200)
	r := splashRig(t, nil, twoOutputFrame(size))
	first := painted(r, image.Pt(800, 600))
	if ink(first, image.Pt(800, 600), render.RGB(0, 0, 0)).Empty() {
		t.Fatal("an output resized since the splash drew it shows the background alone")
	}
}

func TestATakeOverWithNothingToDrawIsTheSplashsBackgroundWithoutAFlash(t *testing.T) {
	bg := render.RGB(0x10, 0x20, 0x30)
	size := image.Pt(800, 600)
	for name, ruin := range map[string]func(*takeOver){
		"a logo it never rasterized": func(tk *takeOver) { tk.logos = map[int]*render.Icon{} },
		"no output recorded":         func(tk *takeOver) { tk.frame.Outputs = nil },
	} {
		logs := logtest.Capture(t)
		f := lysFrame(size, 1)
		f.frame.Background = bg
		r := splashRig(t, nil, f)
		ruin(r.s.splash)
		if box := ink(painted(r, size), size, bg); !box.Empty() {
			t.Errorf("%s: the fallback shows %v besides the splash's background", name, box)
		}
		if !strings.Contains(logs.String(), "the splash's background without its logo") {
			t.Errorf("%s: the log %q does not name the fallback", name, logs.String())
		}
	}
}

func TestAWindowThatDoesNotKnowItsOutputFallsBackToTheSplashsBackground(t *testing.T) {
	size := image.Pt(1600, 1200)
	logs := logtest.Capture(t)
	r := splashRig(t, nil, twoOutputFrame(size))
	r.output = ""
	if box := ink(painted(r, size), size, render.RGB(0, 0, 0)); !box.Empty() {
		t.Errorf("with no output to take over the frame shows %v besides the splash's background", box)
	}
	if !strings.Contains(logs.String(), "does not know the output") {
		t.Errorf("the log %q does not say the output is unknown", logs.String())
	}
}

func twoOutputFrame(size image.Point) splashFrame {
	return splashFrame{frame: splashframe.LastFrame{
		Background: render.RGB(0, 0, 0),
		Logo:       splashframe.LogoLys,
		LogoColor:  splashLogoColor,
		Outputs: []splashframe.Output{
			{Name: "DP-1", Size: size, Scale: 1},
			{Name: "DP-2", Size: size, Scale: 2},
		},
	}}
}

func lysPicture(t *testing.T, size image.Point, scale int) []byte {
	t.Helper()
	icon, err := splashframe.RasterizeLogo(scale, splashLogoColor)
	if err != nil {
		t.Fatal(err)
	}
	return pictureOf(splashframe.Picture{Background: render.RGB(0, 0, 0), Mark: splashframe.LysMark(size, scale, icon)}, size)
}

func paintedRoot(w widget.Widget, size image.Point) []byte {
	data := make([]byte, render.Stride(size.X)*size.Y)
	paintInto(w, size, data)
	return data
}

func TestSameSizeOutputsAtDifferentScalesEachGetTheirOwnPicture(t *testing.T) {
	size := image.Pt(1600, 1200)
	for _, tc := range []struct {
		output string
		scale  int
	}{{"DP-1", 1}, {"DP-2", 2}} {
		r := splashRig(t, nil, twoOutputFrame(size))
		r.output = tc.output
		if !bytes.Equal(painted(r, size), lysPicture(t, size, tc.scale)) {
			t.Errorf("on %s the first frame is not the splash's scale %d picture", tc.output, tc.scale)
		}
	}
}

func TestTheWindowsOutputSettlingRedrawsThePicture(t *testing.T) {
	size := image.Pt(1600, 1200)
	logs := logtest.Capture(t)
	r := splashRig(t, nil, twoOutputFrame(size))
	r.output = "HDMI-A-1"
	painted(r, size)
	r.output = "DP-2"
	r.s.outputChanged()
	if !bytes.Equal(painted(r, size), lysPicture(t, size, 2)) {
		t.Error("once the window is known to be on DP-2 its frame is not DP-2's picture")
	}
	if !strings.Contains(logs.String(), "on DP-2 takes over") {
		t.Errorf("the log %q does not report the picture on DP-2", logs.String())
	}
	r.s.markPresented()
	r.s.over.fade.Finish()
	r.output = "DP-1"
	logs.Reset()
	r.s.outputChanged()
	if logs.String() != "" {
		t.Errorf("an output change after the fade landed redrew the hand-over: %q", logs.String())
	}
}

func TestEveryCoverTakesOverItsOutputsSplashPictureAndFadesInWithTheForm(t *testing.T) {
	size := image.Pt(1600, 1200)
	r := splashRig(t, nil, twoOutputFrame(size))
	face := treetest.Font(t)
	var roots []widget.Widget
	var fades []*widget.Revealer
	for _, tc := range []struct {
		output string
		scale  int
	}{{"DP-1", 1}, {"DP-2", 2}} {
		out := &app.Output{Name: tc.output}
		cfg := r.s.handOverCoverOn(out, face, nil)
		if cfg.Output != out || cfg.Layer != app.LayerBackground {
			t.Errorf("%s: the hand-over cover is not the cover on its output", tc.output)
		}
		before := paintedRoot(cfg.Root, size)
		if !bytes.Equal(before, lysPicture(t, size, tc.scale)) {
			t.Errorf("%s: the cover's first frame is not the splash's scale %d picture", tc.output, tc.scale)
		}
		if cfg.OnPresented == nil {
			t.Fatalf("%s: the cover never starts its fade", tc.output)
		}
		cfg.OnPresented()
		f := treetest.All[*widget.Revealer](cfg.Root)
		if len(f) == 0 {
			t.Fatalf("%s: the cover has no fade", tc.output)
		}
		if f[0].Revealed() {
			t.Fatalf("%s: the cover faded in before the greeter's form did, so the outputs dissolve one after another", tc.output)
		}
		roots, fades = append(roots, cfg.Root), append(fades, f[0])
	}
	r.s.markPresented()
	for i, fade := range fades {
		if !fade.Revealed() || fade.Progress() != r.s.over.fade.Progress() {
			t.Errorf("cover %d: revealed %v at %v, the form at %v; every cover starts its dissolve with the form", i, fade.Revealed(), fade.Progress(), r.s.over.fade.Progress())
		}
	}
	fades[0].Finish()
	after := paintedRoot(roots[0], size)
	plain := paintedRoot(r.s.coverOn(&app.Output{Name: "DP-1"}, face, nil).Root, size)
	if !bytes.Equal(after, plain) {
		t.Error("once faded in, the cover differs from a plain cover")
	}
}

func TestAnOutputThatAppearsLaterJoinsTheDissolveUnderWay(t *testing.T) {
	size := image.Pt(1600, 1200)
	r := splashRig(t, nil, twoOutputFrame(size))
	clock := anim.NewClock(time.Now)
	defer widget.Host(r.s.root, clock)()
	r.s.start()
	r.s.markPresented()
	painted(r, size)
	widget.AttachAnimations(clock)
	d := time.Duration(config.Defaults().Animations.DurationFor(config.AnimLock, config.Entering)) * time.Millisecond
	if d <= 0 {
		t.Fatalf("the default lock fade lasts %v", d)
	}
	clock.Tick(time.Now().Add(d / 2))
	lead := r.s.over.fade.Progress()
	if lead < 0.3 || lead > 0.8 {
		t.Fatalf("half way through the dissolve the form shows at %v", lead)
	}
	cfg := r.s.handOverCoverOn(&app.Output{Name: "DP-3"}, treetest.Font(t), nil)
	cfg.OnPresented()
	f := treetest.All[*widget.Revealer](cfg.Root)
	if len(f) == 0 {
		t.Fatal("the late cover has no fade")
	}
	if got := f[0].Progress(); got != lead {
		t.Errorf("an output that appears mid-dissolve starts at %v, the others at %v", got, lead)
	}
	defer widget.Host(cfg.Root, clock)()
	paintedRoot(cfg.Root, size)
	widget.AttachAnimations(clock)
	clock.Tick(time.Now().Add(d))
	if got, others := f[0].Progress(), r.s.over.fade.Progress(); got != 1 || others != 1 {
		t.Errorf("the late output is at %v when the others are at %v: they must land together", got, others)
	}
	// An output that appears once the dissolve has landed shows the cover
	// alone: there is no picture left to fade from.
	late := r.s.splash.over(widget.NewBox(widget.Column, 0, 0), config.Defaults().Animations, func() string { return "DP-4" })
	late.present()
	if !late.fade.Revealed() || late.fade.Progress() != 1 || late.area.Visible() {
		t.Errorf("an output plugged in after the dissolve shows the splash's picture, revealed %v at %v", late.fade.Revealed(), late.fade.Progress())
	}
}

func TestReducedMotionCutsEveryCoverWithTheForm(t *testing.T) {
	size := image.Pt(1600, 1200)
	f := twoOutputFrame(size)
	f.frame.ReducedMotion = true
	r := splashRig(t, nil, f)
	var fades []*widget.Revealer
	for _, name := range []string{"DP-1", "DP-2"} {
		cfg := r.s.handOverCoverOn(&app.Output{Name: name}, treetest.Font(t), nil)
		cfg.OnPresented()
		fade := treetest.All[*widget.Revealer](cfg.Root)
		if len(fade) == 0 {
			t.Fatalf("%s: the cover has no fade", name)
		}
		if fade[0].Revealed() {
			t.Errorf("%s: with reduced motion the cover cut before the greeter's form did", name)
		}
		fades = append(fades, fade[0])
	}
	r.s.markPresented()
	for i, fade := range fades {
		if fade.Progress() != 1 {
			t.Errorf("cover %d: with reduced motion the cover fades: progress %v", i, fade.Progress())
		}
	}
}

func TestWithoutASplashACoverIsPlain(t *testing.T) {
	r := newRig(t, nil)
	cfg := r.s.handOverCoverOn(&app.Output{Name: "DP-1"}, treetest.Font(t), nil)
	if cfg.OnPresented != nil || len(treetest.All[*widget.Revealer](cfg.Root)) != 0 {
		t.Error("with no splash to take over, a cover still hands over")
	}
}

func TestTheWindowsOutputIsTheOneItIsOnElseTheOneItAskedFor(t *testing.T) {
	if got := windowOutput(nil, &app.Output{Name: "DP-2"}); got != "DP-2" {
		t.Errorf("before the window shows: %q, want the output it asked to be fullscreen on", got)
	}
	if got := windowOutput(nil, nil); got != "" {
		t.Errorf("with no output to ask for: %q", got)
	}
	if got := homeOutput(nil); got != nil {
		t.Errorf("home among no outputs: %+v", got)
	}
	first, second := &app.Output{Name: "DP-1"}, &app.Output{Name: "DP-2"}
	if got := homeOutput([]*app.Output{first, second}); got != first {
		t.Errorf("home: %+v, want the first output", got)
	}
}

func TestTheHandOverIsAnnouncedOnceForAnOutputThatDoesNotChange(t *testing.T) {
	size := image.Pt(1600, 1200)
	logs := logtest.Capture(t)
	r := splashRig(t, nil, twoOutputFrame(size))
	r.output = "DP-2"
	painted(r, size)
	r.s.outputChanged()
	painted(r, size)
	r.s.outputChanged()
	painted(r, size)
	if n := strings.Count(logs.String(), "takes over"); n != 1 {
		t.Errorf("three paints on an unchanged DP-2 announced the take-over %d times, want once: %q", n, logs.String())
	}
	r.output = "DP-1"
	r.s.outputChanged()
	painted(r, size)
	if !strings.Contains(logs.String(), "on DP-1 takes over") {
		t.Errorf("a move to DP-1 was not announced: %q", logs.String())
	}
	r.output = "DP-2"
	r.s.outputChanged()
	painted(r, size)
	if n := strings.Count(logs.String(), "on DP-2 takes over"); n != 1 {
		t.Errorf("settling back on DP-2 announced its picture %d times in all, want once: %q", n, logs.String())
	}
}

func TestAPictureShownByTheWindowAndACoverIsAnnouncedOnce(t *testing.T) {
	size := image.Pt(1600, 1200)
	logs := logtest.Capture(t)
	r := splashRig(t, nil, twoOutputFrame(size))
	r.output = "DP-2"
	painted(r, size)
	cover := r.s.splash.over(widget.NewBox(widget.Column, 0, 0), config.Defaults().Animations, func() string { return "DP-2" })
	cover.paint(render.New(make([]byte, render.Stride(size.X)*size.Y), render.Stride(size.X), size.X, size.Y))
	if n := strings.Count(logs.String(), "on DP-2 takes over"); n != 1 {
		t.Errorf("the window and a cover on DP-2 announced the take-over %d times, want once: %q", n, logs.String())
	}
}

func TestTheGreeterTakingTheSplashOverStylesItsButtonsAsTheGreeterAfterALogout(t *testing.T) {
	size := image.Pt(1920, 1080)
	boot := splashRig(t, nil, lysFrame(size, 1))
	later := newRig(t, nil)
	type look struct {
		radii      render.Corners
		background render.Color
		color      render.Color
	}
	looks := func(r *rig) []look {
		widget.SetStyleRoot(r.s.root)
		r.s.start()
		r.s.markPresented()
		if r.s.over != nil {
			r.s.over.fade.Finish()
		}
		painted(r, size)
		var got []look
		for _, class := range []string{"lock-power-button", "lock-a11y-button"} {
			for _, b := range treetest.WithClass(r.s.root, class) {
				got = append(got, look{widget.CornerRadii(b), widget.StyleBackground(b), widget.CascadeColor(b)})
			}
		}
		return got
	}
	want := looks(later)
	if len(want) == 0 {
		t.Fatal("the greeter after a logout shows no action buttons")
	}
	for i, w := range want {
		if w.radii == (render.Corners{}) {
			t.Errorf("action button %d of the greeter after a logout is square", i)
		}
	}
	got := looks(boot)
	if len(got) != len(want) {
		t.Fatalf("the boot greeter shows %d action buttons, the greeter after a logout %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("action button %d of the boot greeter looks %+v, after a logout %+v", i, got[i], want[i])
		}
	}
}
