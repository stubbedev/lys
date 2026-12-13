package daemon

import (
	"errors"
	"image"
	"slices"
	"time"

	"github.com/stubbedev/lys/splash/internal/theme"
)

// drawnScreen is what a screen shows and how its failing frames are retried: a
// zero wait means its last frame reached the display.
type drawnScreen struct {
	state   theme.State
	size    image.Point
	scale   int
	logo    image.Rectangle
	wait    time.Duration
	retryAt time.Time
}

// redraw brings every screen to the state. A screen that fails to draw stays
// at the state it shows, so the next redraw takes it the whole way.
func (d *daemon) redraw() error {
	screens := d.display.Screens()
	if d.details || len(screens) == 0 && !d.display.AwaitingNative() {
		d.stale, d.settled = false, d.state
		return d.redrawText()
	}
	var errs []error
	d.term.toGraphics()
	if !slices.Equal(screens, d.screens) {
		d.screens = screens
		for s := range d.drawn {
			if !slices.Contains(screens, s) {
				delete(d.drawn, s)
			}
		}
	}
	d.stale, d.settled = false, d.state
	for _, s := range screens {
		if err := d.drawScreen(s); err != nil {
			errs = append(errs, err)
		}
	}
	d.nextRetry()
	return errors.Join(errs...)
}

func (d *daemon) drawScreen(s Screen) error {
	if !d.logoReady(s.Scale()) {
		return nil
	}
	shown, known := d.drawn[s]
	if shown.wait > 0 && d.cfg.Clock.Now().Before(shown.retryAt) {
		return nil
	}
	from := &shown.state
	if !known {
		from = nil
	}
	f := s.Frame()
	damage, err := d.renderer.Draw(f, s.Scale(), from, d.state)
	if err != nil {
		d.stale = true
		return err
	}
	shown.state, shown.size, shown.scale = d.state, f.Size, s.Scale()
	if known && shown.wait == 0 && damage.Empty() {
		d.drawn[s] = shown
		return nil
	}
	err = s.Present(damage)
	if err == nil {
		shown.wait = 0
		if logo := d.renderer.Logo(f.Size, shown.scale); logo != shown.logo {
			shown.logo = logo
			d.cfg.Log.Info("placed the logo", "output", s.Name(), "at", logo, "size", f.Size)
		}
		d.drawn[s] = shown
		return nil
	}
	if d.presentFailed(s, shown) {
		return err
	}
	return nil
}

// presentFailed puts off s's next frame and says whether this failure is news:
// only the first of a run of them is worth a log record.
func (d *daemon) presentFailed(s Screen, shown drawnScreen) bool {
	first := shown.wait == 0
	shown.wait = min(max(2*shown.wait, firstPresentRetry), lastPresentRetry)
	shown.retryAt = d.cfg.Clock.Now().Add(shown.wait)
	d.drawn[s] = shown
	return first
}

func (d *daemon) nextRetry() {
	var next time.Time
	for _, s := range d.screens {
		if shown := d.drawn[s]; shown.wait > 0 {
			next = earliest(next, shown.retryAt)
		}
	}
	d.frames.retryBy(next)
}

func (d *daemon) redrawText() error {
	if d.term.vt == nil {
		return nil
	}
	clear(d.drawn)
	return d.term.showText(d.state, d.details)
}

// rasterizedLogo is the logo for a scale, ready or failed.
type rasterizedLogo struct {
	scale int
	logo  *theme.LogoRaster
	err   error
}

// logoReady says a screen at scale can be drawn whole now. Otherwise the logo is
// on its way, and the screen shows nothing rather than half a frame until it comes,
// milliseconds later: a screen just lit has shown nothing yet. A logo that failed
// is left to Draw, which reports it.
func (d *daemon) logoReady(scale int) bool {
	if !d.logos.looping || !d.renderer.NeedsLogo(scale) {
		return true
	}
	ready, ask := d.logos.request(scale)
	if !ask {
		return ready
	}
	color := d.renderer.LogoColor()
	go func() {
		logo, err := d.cfg.RasterizeLogo(scale, color)
		d.post(event{logo: &rasterizedLogo{scale: scale, logo: logo, err: err}})
	}()
	return false
}

func (d *daemon) logoRasterized(l *rasterizedLogo) error {
	d.stale = true
	d.logos.arrived(l.scale, l.err != nil)
	if l.err != nil {
		return l.err
	}
	d.renderer.AddLogo(l.logo)
	return nil
}
