package osd

import (
	"context"
	"log"
	"math"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/keytoggles"
)

// level is a slider's dedupe key: the rounded level and
// the mute state.
type level struct {
	percent uint32
	muted   bool
	set     bool
}

func levelOf(percent float64, muted bool) level {
	return level{percent: uint32(math.Round(max(percent, 0))), muted: muted, set: true}
}

// audioEvents follows the default devices' levels, each flashed only when its rounded level
// or mute state moved.
type audioEvents struct {
	out, in level
}

func (a *audioEvents) next(ctx context.Context, src pulse.Source) []osdview.Event {
	var evs []osdview.Event
	if sink, err := src.DefaultSink(ctx); err == nil {
		d := sink.Device
		pct := d.Volume.AveragePercentage()
		if l := levelOf(pct, d.Muted); l != a.out {
			a.out = l
			evs = append(evs, osdview.Slider(d.Description, osdview.VolumeIcon(pct, d.Muted), pct, d.Muted))
		}
	}
	if source, err := src.DefaultSource(ctx); err == nil {
		d := source.Device
		pct := d.Volume.AveragePercentage()
		if l := levelOf(pct, d.Muted); l != a.in {
			a.in = l
			evs = append(evs, osdview.Slider(d.Description, osdview.MicrophoneIcon(d.Muted), pct, d.Muted))
		}
	}
	return evs
}

// brightnessEvents follows each device's brightness: the average
// over the devices whose rounded level moved, so changing one output
// shows that output's level. A device appearing is not a change.
type brightnessEvents struct{ last map[string]level }

func (b *brightnessEvents) next(ctx context.Context, src brightness.Source) (osdview.Event, bool) {
	devices, err := src.Devices(ctx)
	if err != nil {
		return osdview.Event{}, false
	}
	seen := make(map[string]level, len(devices))
	var moved []brightness.Device
	for _, d := range devices {
		l := levelOf(d.Percentage(), false)
		seen[d.Name] = l
		if prev, ok := b.last[d.Name]; ok && prev != l {
			moved = append(moved, d)
		}
	}
	b.last = seen
	pct, ok := brightness.AveragePercentage(moved)
	if !ok {
		return osdview.Event{}, false
	}
	return osdview.Slider(shelllocale.T("osd-brightness"), osdview.BrightnessIcon, pct, false), true
}

// Layouts is the compositor's keyboard layout: Layout reads the active
// one, and each tick from Subscribe is the cue to read it again.
type Layouts interface {
	Layout() (string, error)
	Subscribe(ctx context.Context) (<-chan struct{}, func(), error)
}

// layoutEvents flashes a keyboard layout switch: the layout's name
// when it differs from the last one read. An unreadable or unknown
// layout is not a switch.
type layoutEvents struct{ last string }

func (l *layoutEvents) next(src Layouts) (osdview.Event, bool) {
	name, err := src.Layout()
	if err != nil {
		log.Printf("osd: keyboard layout: %v", err)
		return osdview.Event{}, false
	}
	if name == "" || name == l.last {
		return osdview.Event{}, false
	}
	l.last = name
	return layoutEvent(name), true
}

// Tracks is the media service's track changes: each one is offered to
// the OSD, which osd.media filters.
type Tracks interface {
	TrackChanges() (<-chan mpris.TrackChange, func())
}

// LockKeys follows the lock keys: it calls fn for each key that turns
// on or off until stop, which waits for the last call.
type LockKeys func(fn func(keytoggles.Event)) (stop func(), err error)

// Sources are what the OSD follows; a nil one is skipped.
type Sources struct {
	Audio      pulse.Source
	Brightness brightness.Source
	Layouts    Layouts
	Tracks     Tracks
	LockKeys   LockKeys
}

// Watch follows s until ctx ends.
// The levels at start seed the dedupe without flashing. The lock-key
// source runs only
// while the OSD is enabled, since it holds input devices open.
func (o *Osd) Watch(ctx context.Context, s Sources) {
	if s.Tracks != nil {
		changes, stop := s.Tracks.TrackChanges()
		defer stop()
		go func() {
			for c := range changes {
				o.Show(NowPlaying(c))
			}
		}()
	}
	if s.Audio != nil {
		if ticks, stop, err := s.Audio.Subscribe(ctx); err == nil {
			defer stop()
			go func() {
				var a audioEvents
				a.next(ctx, s.Audio)
				for range ticks {
					for _, ev := range a.next(ctx, s.Audio) {
						o.Show(ev)
					}
				}
			}()
		} else {
			log.Printf("osd: s.Audio: %v", err)
		}
	}
	if s.Brightness != nil {
		if ticks, stop, err := s.Brightness.Subscribe(ctx); err == nil {
			defer stop()
			go func() {
				var b brightnessEvents
				b.next(ctx, s.Brightness)
				for range ticks {
					if ev, ok := b.next(ctx, s.Brightness); ok {
						o.Show(ev)
					}
				}
			}()
		} else {
			log.Printf("osd: brightness: %v", err)
		}
	}
	if s.Layouts != nil {
		if ticks, stop, err := s.Layouts.Subscribe(ctx); err == nil {
			if stop != nil {
				defer stop()
			}
			go func() {
				var l layoutEvents
				l.next(s.Layouts)
				for range ticks {
					if ev, ok := l.next(s.Layouts); ok {
						o.Show(ev)
					}
				}
			}()
		} else {
			log.Printf("osd: keyboard layout: %v", err)
		}
	}
	if s.LockKeys == nil {
		<-ctx.Done()
		return
	}
	o.followLockKeys(ctx, s.LockKeys)
}

// followLockKeys keeps the lock-key source running exactly while the
// OSD is enabled, until ctx ends. A source that fails to start is tried
// again the next time the OSD is enabled.
func (o *Osd) followLockKeys(ctx context.Context, locks LockKeys) {
	var stop func()
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	for {
		wanted := o.lockKeysWanted.Load()
		switch {
		case wanted && stop == nil:
			started, err := locks(func(e keytoggles.Event) { o.Show(toggleEvent(e)) })
			if err != nil {
				log.Printf("osd: lock keys: %v", err)
				break
			}
			stop = started
		case !wanted && stop != nil:
			stop()
			stop = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-o.lockKeysChanged:
		}
	}
}
