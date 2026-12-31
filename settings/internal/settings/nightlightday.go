package settings

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/tzdb"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/nightlight"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	daySamples = 24 * 12
	dayStripH  = 14
	dayStripW  = 160
	dayNowW    = 2
)

// timeZonePlace is the place of the machine's time zone, which the
// night light's schedule follows when none is pinned.
func timeZonePlace() (geo.Coordinates, error) { return nightlight.Locate(tzdb.System) }

// nightDaylight is the days the night light's schedule follows: its
// custom hours, or the sun at the pinned place or the time zone's;
// nil with the words saying why there is none, and the error
// behind them when there is one.
func nightDaylight(k *kit, cfg config.NightlightConfig) (nightlight.Daylight, string, error) {
	t := locale.T()
	if cfg.Schedule == config.NightlightScheduleCustom {
		return nightlight.HoursOf(cfg.CustomHours.Hours()), "", nil
	}
	if place, pinned := cfg.Location.Pinned(); pinned {
		return nightlight.SunAt(place.Coordinates()), "", nil
	}
	at, err := k.nightLocation()
	switch {
	case errors.Is(err, tzdb.ErrNoCoordinates):
		return nil, t.Get("settings-nightlight-day-no-location"), nil
	case err != nil:
		return nil, t.Get("settings-nightlight-day-unreadable"), err
	}
	return nightlight.SunAt(at), "", nil
}

// tint is white as s shows it.
func tint(s nightlight.Setting) render.Color {
	m := s.Matrix()
	return render.RGB(channel(m[0]), channel(m[4]), channel(m[8]))
}

// nightlightDay is the schedule's day: a strip from midnight to
// midnight tinted as the night light tints white through it, a mark at
// now, and when the day starts and ends in words.
type nightlightDay struct {
	onBox
	k     *kit
	strip *dayStrip
	text  *inlineState
}

func nightlightDayPreview(k *kit) widget.Widget {
	d := &nightlightDay{k: k, strip: &dayStrip{Base: widget.NewBase()}}
	d.root = rootBox{widget.NewBox(widget.Column, widget.Current().Spacing/2, widget.Current().Padding), owned{d}}
	d.root.SetAccessibleName(locale.T().Get("settings-nightlight-day"))
	d.text = k.inlineState()
	d.root.Append(d.strip, false)
	d.root.Append(d.text.widget(), false)
	d.configChanged()
	return d.widget()
}

func (d *nightlightDay) configChanged() {
	cfg := d.k.store.config(nightlightPath).Nightlight
	d.root.SetVisible(cfg.AutoSchedule)
	if !cfg.AutoSchedule {
		return
	}
	text, tints, now, err := nightDay(d.k, cfg, d.k.clock.Now())
	if now != d.strip.now || !slices.Equal(tints, d.strip.tints) {
		d.strip.tints, d.strip.now = tints, now
		d.strip.Invalidate()
	}
	d.strip.SetVisible(tints != nil)
	d.text.Note(text, err)
}

// nightDay is the day at now under cfg's schedule: its words, the tint
// at each of daySamples moments from midnight to midnight, and how far
// through the day now is; no tints when the schedule has no days. With
// an error the words say what could not be shown, the error why.
func nightDay(k *kit, cfg config.NightlightConfig, now time.Time) (string, []render.Color, float64, error) {
	t := locale.T()
	night, err := nightlight.NewSetting(cfg.Temperature, cfg.Gamma)
	if err != nil {
		return t.Get("settings-nightlight-day-failed"), nil, 0, err
	}
	days, why, err := nightDaylight(k, cfg)
	if days == nil {
		return why, nil, 0, err
	}
	midnight := dayOf(now)
	length := midnight.AddDate(0, 0, 1).Sub(midnight)
	transition := cfg.TransitionDuration.Transition()
	tints := make([]render.Color, daySamples)
	for i := range tints {
		at := midnight.Add(length * time.Duration(i) / (daySamples - 1))
		tints[i] = tint(nightlight.TargetAt(at, days, transition, night).Setting)
	}
	through := float64(now.Sub(midnight)) / float64(length)
	day := nightlight.DayAt(now, days)
	switch day.Polar {
	case nightlight.PhaseDay:
		return t.Get("settings-nightlight-day-polar-day"), tints, through, nil
	case nightlight.PhaseNight:
		return t.Get("settings-nightlight-day-polar-night"), tints, through, nil
	}
	names := k.host.timeLocale()
	start, err := timeOfDayText(names, k.store, day.Start, now)
	if err != nil {
		return t.Get("settings-nightlight-day-failed"), nil, 0, fmt.Errorf("the night light's day: %w", err)
	}
	end, err := timeOfDayText(names, k.store, day.End, now)
	if err != nil {
		return t.Get("settings-nightlight-day-failed"), nil, 0, fmt.Errorf("the night light's day: %w", err)
	}
	return t.Get("settings-nightlight-day-times", i18n.Str("start", start), i18n.Str("end", end)), tints, through, nil
}

// dayStrip paints a day's tints left to right with a mark at now.
type dayStrip struct {
	widget.Base
	tints []render.Color
	now   float64
}

func (s *dayStrip) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.FixedSizes(dayStripW)
	}
	return widget.FixedSizes(dayStripH)
}

func (s *dayStrip) HitTest(widget.Point) widget.Widget { return nil }

func (s *dayStrip) Paint(cv *render.Canvas) {
	if len(s.tints) == 0 {
		return
	}
	r := s.Bounds()
	stops := make([]render.GradientStop, len(s.tints))
	for i, c := range s.tints {
		stops[i] = render.GradientStop{Pos: float64(i) / float64(len(s.tints)-1), Color: c}
	}
	radii := render.UniformCorners(r.H / 2)
	cv.PaintGradient(r, radii, render.Linear(90, stops...))
	th := widget.Current()
	cv.RoundedBorder(r, radii, render.UniformInsets(1), th.Border)
	x := r.X + int(float64(r.W)*s.now) - dayNowW/2
	cv.FillRect(render.Rect{X: x, Y: r.Y, W: dayNowW, H: r.H}, th.Text)
}
