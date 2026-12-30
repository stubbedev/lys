package lockview

import (
	"image"
	"image/draw"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/windowtest"
	"github.com/stubbedev/lys/lib/render"
)

func clockFormat(t *testing.T, format string) config.StrftimeFormat {
	t.Helper()
	var f config.StrftimeFormat
	if err := f.UnmarshalConfig(format); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTheLockSaysOfAnEventWhatItWasAllowedTo(t *testing.T) {
	now := time.Date(2026, 11, 28, 9, 41, 0, 0, time.UTC)
	standup := Event{Start: now.Add(6 * time.Hour), Title: "Standup"}
	says := func(at string) string { return shelllocale.T("lock-next-event", i18n.Str("time", at)) }
	for name, c := range map[string]struct {
		event  Event
		shown  config.LockEvent
		format string
		want   string
	}{
		"nothing":             {standup, config.LockEventNothing, "%H:%M", ""},
		"the time":            {standup, config.LockEventTime, "%H:%M", says("15:41")},
		"the time of twelve":  {standup, config.LockEventTime, "%-I:%M", says("3:41 PM")},
		"the title":           {standup, config.LockEventTitle, "%H:%M", "15:41 · Standup"},
		"one without a title": {Event{Start: standup.Start}, config.LockEventTitle, "%H:%M", says("15:41")},
		"one that begins now": {Event{Start: now, Title: "Standup"}, config.LockEventTitle, "%H:%M", ""},
		"one of tomorrow":     {Event{Start: now.Add(20 * time.Hour), Title: "Standup"}, config.LockEventTitle, "%H:%M", ""},
	} {
		if got := c.event.Text(c.shown, clockFormat(t, c.format), now); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestTheLockWritesTheTimeInTheLanguageOfTheDesktop(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 41, 0, 0, time.UTC)
	c := config.LoginConfig{ClockFormat: clockFormat(t, "%a %H:%M"), DateFormat: clockFormat(t, "%A, %-d. %B")}
	for lang, want := range map[string][2]string{
		"en-US": {"Sat 15:41", "Saturday, 28. November"},
		"de":    {"Sa 15:41", "Samstag, 28. November"},
		"es":    {"sáb 15:41", "Sábado, 28. noviembre"},
	} {
		t.Run(lang, func(t *testing.T) {
			i18ntest.Speak(t, lang, i18ntest.Messages{T: &shelllocale.Desktop, Assets: shelllocale.Assets()})
			if clock, date := TimeTexts(c, now); clock != want[0] || date != want[1] {
				t.Errorf("the lock says %q, %q; want %q", clock, date, want)
			}
		})
	}
}

func TestTheEventLineStandsUnderTheClock(t *testing.T) {
	treetest.BundledIcons(t)
	line := NewEventLine(treetest.Font(t))
	if line.Root.Visible() {
		t.Error("a new line shows before an event")
	}
	media := NewMediaRow(treetest.Font(t), func() {}, func() {})
	media.Set(Track{Title: "Blue in Green", Artist: "Miles Davis", Playing: true, CanPlayPause: true, CanNext: true}, true)
	s := glassSurfaceWith(t, wallpaper(800, 500), false, "09:41", LockRows{Event: line.Root, Status: media.Root})
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, s.Root, shotW, shotH, render.FractionalDenom, render.Color(0xff000000))
	d.Settle(t, 6)
	clock, alone := s.Prompt.Clock.Bounds(), media.Root.Bounds()
	middle := func(r render.Rect) int { return 2*r.X + r.W }
	now := time.Date(2026, 11, 28, 9, 41, 0, 0, time.UTC)
	review := Event{Start: now.Add(49 * time.Minute), Title: "Design review"}
	for shown, name := range map[config.LockEvent]string{config.LockEventTitle: "lock-event", config.LockEventTime: "lock-event-time"} {
		line.Set(review.Text(shown, clockFormat(t, "%H:%M"), now))
		d.Settle(t, 6)
		at, playing := line.Root.Bounds(), media.Root.Bounds()
		if at.Empty() || at.Y < clock.Y+clock.H || at.Y-clock.Y-clock.H >= playing.Y-at.Y-at.H {
			t.Errorf("%s: the event lies at %+v, not nearer to the clock at %+v than to the track at %+v", name, at, clock, playing)
		}
		if off := middle(at) - middle(clock); off < -2 || off > 2 {
			t.Errorf("%s: the event at %+v is not centered on the clock at %+v", name, at, clock)
		}
		if playing.X != alone.X || playing.W != alone.W {
			t.Errorf("%s: the track lies at %+v, and at %+v without an event", name, playing, alone)
		}
		picture := image.NewNRGBA(image.Rect(0, 0, shotW, shotH))
		draw.Draw(picture, picture.Bounds(), shot(s.Root, render.DeviceScale{Num: 1, Denom: 1}), image.Point{}, draw.Src)
		windowtest.Goldens{}.Keep(t, picture, name)
	}
	line.Set("")
	if line.Root.Visible() {
		t.Error("the line stays with nothing to say")
	}
}
