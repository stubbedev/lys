package greeter

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log"
	"math"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/ui/widget"
)

type splashFrame struct {
	frame splashframe.LastFrame
	bgrt  *splashframe.BGRT
}

func loadSplashFrame() (splashFrame, error) {
	f, err := splashframe.LoadLastFrame(splashframe.LastFramePath)
	if err != nil {
		return splashFrame{}, err
	}
	if f.Logo != splashframe.LogoFirmware {
		return splashFrame{frame: f}, nil
	}
	b, err := splashframe.LoadBGRT(splashframe.BGRTDir)
	if err != nil {
		return splashFrame{}, err
	}
	if b == nil {
		return splashFrame{}, fmt.Errorf("the splash showed the firmware's logo, but %s holds none on screen", splashframe.BGRTDir)
	}
	return splashFrame{frame: f, bgrt: b}, nil
}

type takeOver struct {
	frame splashframe.LastFrame
	bgrt  *splashframe.BGRT
	logos map[int]*render.Icon
	said  map[string]bool
	// dissolve is the one moment every surface fades in over this frame.
	dissolve *splashDissolve
}

func newTakeOver(f splashFrame) (*takeOver, error) {
	t := &takeOver{frame: f.frame, bgrt: f.bgrt, logos: map[int]*render.Icon{}, said: map[string]bool{}, dissolve: &splashDissolve{}}
	if f.bgrt != nil {
		return t, nil
	}
	for _, o := range f.frame.Outputs {
		if _, ok := t.logos[o.Scale]; ok {
			continue
		}
		icon, err := splashframe.RasterizeLogo(o.Scale, f.frame.LogoColor)
		if err != nil {
			return nil, err
		}
		t.logos[o.Scale] = icon
	}
	return t, nil
}

// shot is one surface's take-over picture: the splash's picture for the
// surface's size, the entry it came from, and whether that entry was drawn
// for a frame of another size and so scaled to this one.
type shot struct {
	picture splashframe.Picture
	from    splashframe.Output
	scaled  bool
}

// picture is the splash's picture for a frame of size on output: the
// output's own entry when the splash drew a frame of that size there, and
// otherwise the splash's entry nearest in size, scaled to the frame. An
// output the splash never drew on - one plugged in after it, or one whose
// size it changed - therefore shows the nearest thing the splash left rather
// than a fill of its own. Only a frame nothing can be drawn for is the
// documented fallback, the splash's background alone: never a cut to black.
func (t *takeOver) picture(output string, size image.Point) (shot, error) {
	if output == "" {
		return shot{}, errors.New("the greeter does not know the output the frame is on")
	}
	if len(t.frame.Outputs) == 0 {
		return shot{}, errors.New("the splash recorded no output to take over")
	}
	from, exact := t.entry(output, size)
	drawnAt := size
	if !exact {
		drawnAt = from.Size
	}
	p, err := t.pictureOf(from, drawnAt)
	if err != nil {
		return shot{}, err
	}
	if exact {
		return shot{picture: p, from: from}, nil
	}
	p = scaledPicture(p, from.Size, size)
	if p.Mark.Image == nil {
		return shot{}, fmt.Errorf("the splash's %dx%d picture on %s has nothing left once scaled to %dx%d", from.Size.X, from.Size.Y, from.Name, size.X, size.Y)
	}
	return shot{picture: p, from: from, scaled: true}, nil
}

// entry is the splash's entry for output and whether it drew a frame of size
// there. An output it never drew on, or one whose size it changed, takes the
// entry nearest in size.
func (t *takeOver) entry(output string, size image.Point) (splashframe.Output, bool) {
	if o, err := t.frame.Named(output); err == nil && o.Size == size {
		return o, true
	}
	n := nearest(t.frame.Outputs, size)
	return n, n.Size == size
}

// nearest is the splash's entry whose frame is nearest in area to size, the
// first it listed when two are as near.
func nearest(outputs []splashframe.Output, size image.Point) splashframe.Output {
	best, near := splashframe.Output{}, math.Inf(1)
	area := float64(size.X) * float64(size.Y)
	for _, o := range outputs {
		d := math.Abs(gomath.Log(float64(o.Size.X) * float64(o.Size.Y) / area))
		if d < near {
			best, near = o, d
		}
	}
	return best
}

// pictureOf is the splash's picture for a frame of size with o's scale.
func (t *takeOver) pictureOf(o splashframe.Output, size image.Point) (splashframe.Picture, error) {
	if t.bgrt != nil {
		return splashframe.Picture{Background: t.frame.Background, Mark: t.bgrt.Mark(size)}, nil
	}
	logo := t.logos[o.Scale]
	if logo == nil {
		return splashframe.Picture{}, fmt.Errorf("the splash drew scale %d, which has no logo to draw", o.Scale)
	}
	return splashframe.Picture{Background: t.frame.Background, Mark: splashframe.LysMark(size, o.Scale, logo)}, nil
}

// scaledPicture is p as the splash would have drawn it for a frame of size
// to, from the frame of size from it did draw: the logo resampled to the
// same share of the frame, so the nearest picture the splash left covers an
// output it never drew. A picture with nothing left to draw is the
// background alone.
func scaledPicture(p splashframe.Picture, from, to image.Point) splashframe.Picture {
	if from.X <= 0 || from.Y <= 0 || to.X <= 0 || to.Y <= 0 {
		return splashframe.Picture{Background: p.Background}
	}
	along := func(v, span, width int) int {
		return int(math.Round(float64(v) * float64(width) / float64(span)))
	}
	at := image.Rect(
		along(p.Mark.At.Min.X, from.X, to.X), along(p.Mark.At.Min.Y, from.Y, to.Y),
		along(p.Mark.At.Max.X, from.X, to.X), along(p.Mark.At.Max.Y, from.Y, to.Y),
	)
	if at.Dx() <= 0 || at.Dy() <= 0 || p.Mark.Image == nil {
		return splashframe.Picture{Background: p.Background}
	}
	p.Mark = splashframe.Mark{Image: render.Resample(p.Mark.Image, p.Mark.Image.Bounds(), at.Dx(), at.Dy()), At: at}
	return p
}

func (t *takeOver) fadeDuration(anims config.AnimationsConfig) time.Duration {
	if t.frame.ReducedMotion {
		return 0
	}
	return time.Duration(anims.DurationFor(config.AnimLock, config.Entering)) * time.Millisecond
}

// splashDissolve is the one moment every surface fades in over the splash's
// held frame: the greeter's form and every output's cover start their fade
// together, so no output cuts while another dissolves. A surface that is
// presented after that moment joins the fade under way, from the progress
// the others have reached, and lands with them.
type splashDissolve struct {
	mu      sync.Mutex
	started bool
	lead    *handOver
	waiting []*handOver
}

// join is a presented surface's fade: it starts with the others while the
// dissolve waits for the greeter's form, and at their progress once it is
// under way.
func (d *splashDissolve) join(h *handOver) {
	d.mu.Lock()
	if !d.started {
		d.waiting = append(d.waiting, h)
		d.mu.Unlock()
		return
	}
	p := d.lead.fade.Progress()
	d.mu.Unlock()
	h.begin(p)
}

// start begins the dissolve with window, the greeter's own form: every
// surface waiting on it starts in the same moment.
func (d *splashDissolve) start(window *handOver) {
	d.mu.Lock()
	if d.started {
		d.mu.Unlock()
		return
	}
	d.started, d.lead = true, window
	waiting := d.waiting
	d.waiting = nil
	d.mu.Unlock()
	window.begin(0)
	for _, h := range waiting {
		h.begin(0)
	}
}

type handOver struct {
	t      *takeOver
	output func() string
	root   widget.Widget
	area   *widget.DrawingArea
	fade   *widget.Revealer
	dur    time.Duration
	// pic is the picture for a surface's size and output, made once for them:
	// a fade paints it on every frame, and a surface that changes size or
	// moves to another output takes its picture again.
	pic      shot
	size     image.Point
	named    string
	resolved bool
	err      error
}

func (t *takeOver) over(content widget.Widget, anims config.AnimationsConfig, output func() string) *handOver {
	h := &handOver{t: t, output: output, dur: t.fadeDuration(anims)}
	widget.SetStyleRoot(content)
	h.area = widget.NewDrawingArea(0, 0)
	h.area.OnDraw = func(cv *render.Canvas, _ render.Rect) { h.paint(cv) }
	h.fade = widget.NewRevealer(content)
	h.fade.SetTransition(widget.RevealFade)
	h.fade.SetDuration(h.dur)
	h.fade.SetOnTransitionDone(func(revealed bool) {
		if revealed {
			h.area.SetVisible(false)
			h.say("greeter: the form faded in over the splash's frame on %s", h.output())
		}
	})
	h.root = widget.NewOverlay().Append(h.area).Append(h.fade)
	return h
}

// picture is the splash's picture for the size the surface holds and the
// output it is on, made once for them and kept.
func (h *handOver) picture(size image.Point) (shot, error) {
	name := h.output()
	if !h.resolved || h.size != size || h.named != name {
		h.size, h.named, h.resolved = size, name, true
		h.pic, h.err = h.t.picture(name, size)
	}
	return h.pic, h.err
}

func (h *handOver) paint(cv *render.Canvas) {
	full := cv.Rect()
	size := image.Pt(full.W, full.H)
	s, err := h.picture(size)
	if err != nil {
		cv.ClearDevice(full, h.t.frame.Background)
		h.say("greeter: the first frame is the splash's background without its logo: %v", err)
		return
	}
	s.picture.Draw(cv)
	if s.scaled {
		h.say("greeter: the first frame on %s takes over the splash's %dx%d picture on %s, scaled: the logo at %v on %dx%d", h.output(), s.from.Size.X, s.from.Size.Y, s.from.Name, s.picture.Mark.At, size.X, size.Y)
		return
	}
	h.say("greeter: the first frame on %s takes over the splash's: the logo at %v on %dx%d", h.output(), s.picture.Mark.At, size.X, size.Y)
}

func (h *handOver) say(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if h.t.said[line] {
		return
	}
	h.t.said[line] = true
	log.Print(line)
}

func (h *handOver) outputChanged() {
	if !h.area.Visible() {
		return
	}
	h.area.QueueDraw()
}

// present asks for the surface's fade over the splash's picture: it starts
// with every other surface's, or joins the dissolve under way.
func (h *handOver) present() { h.t.dissolve.join(h) }

// begin shows the content over the splash's picture, fading from p - how far
// the other surfaces' fades have got - over what is left of the dissolve, so
// every output lands together.
func (h *handOver) begin(p float64) {
	h.fade.SetFadeFrom(p)
	h.fade.SetDuration(time.Duration(float64(h.dur) * (1 - p)))
	h.fade.SetRevealed(true)
}

func takeOverSplash(load func() (splashFrame, error)) *takeOver {
	f, err := load()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		var t *takeOver
		if t, err = newTakeOver(f); err == nil {
			return t
		}
	}
	log.Printf("greeter: starting without the splash's last frame: %v", err)
	return nil
}
