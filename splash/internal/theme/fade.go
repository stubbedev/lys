package theme

import (
	"image"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/splash/internal/kms"
)

type FadeKind uint8

const (
	FadeIn FadeKind = iota + 1
	Crossfade
	FadeOut
)

type Fade struct {
	Kind FadeKind
	Left time.Duration
	Logo bool
}

const (
	IntroFade     = 300 * time.Millisecond
	CrossfadeFade = time.Second / 6
	LeaveFade     = 300 * time.Millisecond
)

func (s State) Fading() bool {
	return s.Fade.Left > 0
}

func (s State) AdvanceFade(d time.Duration) State {
	s.Fade.Left = max(s.Fade.Left-d, 0)
	return s
}

type scene struct {
	prompt    PromptKind
	text      string
	message   string
	updating  bool
	indicator indicator
}

func (s State) scene() scene {
	return scene{prompt: s.Prompt.Kind, text: s.Prompt.Text, message: s.Message, updating: s.Updating, indicator: indicatorOf(s)}
}

func (r *Renderer) Intro(s State) State {
	if r.theme.ReducedMotion {
		return s
	}
	s.Fade = Fade{Kind: FadeIn, Left: IntroFade, Logo: r.bgrt == nil}
	return s
}

func (r *Renderer) Crossfade(from, to State) State {
	if r.theme.ReducedMotion || from.Hidden || to.Hidden || to.Leaving || from.scene() == to.scene() {
		return to
	}
	to.Fade = Fade{Kind: Crossfade, Left: CrossfadeFade, Logo: to.Fading() && to.Fade.Logo}
	return to
}

func (r *Renderer) Leave(s State) State {
	if s.Leaving {
		return s
	}
	logo := s.Fading() && s.Fade.Logo
	s.Leaving, s.Fade = true, Fade{}
	if r.theme.ReducedMotion || s.Hidden {
		return s
	}
	s.Fade = Fade{Kind: FadeOut, Left: LeaveFade, Logo: logo}
	return s
}

func (s State) Returned() State {
	s.Leaving, s.Fade = false, Fade{}
	return s
}

const blendOne = 1 << 24

func blendStep(from, to time.Duration) (num, den int) {
	switch {
	case to == 0:
		return 1, 1
	case to < from:
		left := float64(to) / float64(from)
		cube := float64(left * left * left)
		return int(math.Round(float64((1 - cube) * blendOne))), blendOne
	}
	return 0, 1
}

func (r *Renderer) fade(f kms.Frame, cv *render.Canvas, l layout, prev, cur State) (kms.Damage, error) {
	var damage kms.Damage
	num, den := blendStep(prev.Fade.Left, cur.Fade.Left)
	if num == 0 {
		return damage, nil
	}
	regions := [2]image.Rectangle{l.Group}
	if prev.Fade.Logo || cur.Fade.Logo {
		regions[1] = l.Logo
	}
	for _, at := range regions {
		at = at.Intersect(image.Rectangle{Max: f.Size})
		if at.Empty() {
			continue
		}
		var shown []byte
		if num != den {
			shown = r.save(f, at)
		}
		if err := r.paint(cv, l, at, cur); err != nil {
			return kms.Damage{}, err
		}
		if shown != nil {
			blend(f, at, shown, num, den)
		}
		damage.Add(at)
	}
	return damage, nil
}

func (r *Renderer) save(f kms.Frame, at image.Rectangle) []byte {
	row := at.Dx() * kms.BytesPerPixel
	n := row * at.Dy()
	if cap(r.scratch) < n {
		r.scratch = make([]byte, n)
	}
	buf := r.scratch[:n]
	for y := range at.Dy() {
		copy(buf[y*row:][:row], f.Pix[(at.Min.Y+y)*f.Stride+at.Min.X*kms.BytesPerPixel:])
	}
	return buf
}

func (r *Renderer) paint(cv *render.Canvas, l layout, at image.Rectangle, s State) error {
	clip := cv.PushClip(rect(at))
	defer cv.PopClip(clip)
	r.clear(cv, at)
	if err := r.logo(cv, l); err != nil {
		return err
	}
	r.group(cv, l, s)
	return nil
}

func blend(f kms.Frame, at image.Rectangle, shown []byte, num, den int) {
	row := at.Dx() * kms.BytesPerPixel
	for y := range at.Dy() {
		dst := f.Pix[(at.Min.Y+y)*f.Stride+at.Min.X*kms.BytesPerPixel:][:row]
		from := shown[y*row:][:row]
		for i, target := range dst {
			dst[i] = uint8(int(from[i]) + (int(target)-int(from[i]))*num/den) //nolint:gosec // a point between two bytes is a byte
		}
	}
}
