// Package kbdlight is the one owner of the keyboard backlights: they are
// off while the session is idle or the room is bright, and otherwise back
// at the level each had when they went off.
package kbdlight

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

// Level is one keyboard backlight's raw brightness, and the highest it
// takes.
type Level struct {
	Name string
	Raw  uint32
	Max  uint32
}

// ErrNoBacklight is a keyboard backlight that is not there (any more).
var ErrNoBacklight = errors.New("kbdlight: no such keyboard backlight")

// LEDs reads and sets the keyboard backlights.
type LEDs interface {
	Levels(ctx context.Context) ([]Level, error)
	Set(ctx context.Context, name string, raw uint32) error
}

// Reason is why the keyboard backlights are off.
type Reason uint8

// The reasons.
const (
	Inactive Reason = 1 << iota
	Bright
)

// Light turns the keyboard backlights off while any reason holds and puts
// back the levels it found once none does.
type Light struct {
	leds LEDs

	mu      sync.Mutex
	reasons Reason
	kept    []Level
}

// New is a light over leds with every backlight on.
func New(leds LEDs) *Light { return &Light{leds: leds} }

// Hold turns the backlights off for reason, or lets go of it.
func (l *Light) Hold(ctx context.Context, reason Reason, on bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	was := l.reasons
	if on {
		l.reasons |= reason
	} else {
		l.reasons &^= reason
	}
	switch {
	case was == 0 && l.reasons != 0:
		return l.off(ctx)
	case was != 0 && l.reasons == 0:
		return l.restore(ctx)
	}
	return nil
}

func (l *Light) off(ctx context.Context) error {
	levels, err := l.leds.Levels(ctx)
	if err != nil {
		return fmt.Errorf("kbdlight: read the keyboard backlights: %w", err)
	}
	l.kept = levels
	var errs []error
	for _, lv := range levels {
		if lv.Raw == 0 {
			continue
		}
		if err := l.leds.Set(ctx, lv.Name, 0); err != nil {
			errs = append(errs, fmt.Errorf("kbdlight: turn %s off: %w", lv.Name, err))
		}
	}
	return errors.Join(errs...)
}

func (l *Light) restore(ctx context.Context) error {
	kept := l.kept
	l.kept = nil
	var errs []error
	for _, lv := range kept {
		if lv.Raw == 0 {
			continue
		}
		if err := l.leds.Set(ctx, lv.Name, lv.Raw); err != nil {
			errs = append(errs, fmt.Errorf("kbdlight: turn %s back on at %d: %w", lv.Name, lv.Raw, err))
		}
	}
	return errors.Join(errs...)
}

// Levels are the keyboard backlights at the levels the user set: while a
// reason holds them off, the levels they come back at.
func (l *Light) Levels(ctx context.Context) ([]Level, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	levels, err := l.leds.Levels(ctx)
	if err != nil {
		return nil, fmt.Errorf("kbdlight: read the keyboard backlights: %w", err)
	}
	if l.reasons == 0 {
		return levels, nil
	}
	for i, lv := range levels {
		if at := slices.IndexFunc(l.kept, func(k Level) bool { return k.Name == lv.Name }); at >= 0 {
			levels[i].Raw = l.kept[at].Raw
		}
	}
	return levels, nil
}

// Set puts the keyboard backlight name at raw, which is at most its Max.
// While a reason holds the backlights off, it is the level the backlight
// comes back at. A backlight that is not there is ErrNoBacklight.
func (l *Light) Set(ctx context.Context, name string, raw uint32) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	levels, err := l.leds.Levels(ctx)
	if err != nil {
		return fmt.Errorf("kbdlight: read the keyboard backlights: %w", err)
	}
	at := slices.IndexFunc(levels, func(lv Level) bool { return lv.Name == name })
	if at < 0 {
		return fmt.Errorf("%w: %s", ErrNoBacklight, name)
	}
	if top := levels[at].Max; raw > top {
		return fmt.Errorf("kbdlight: %s takes levels 0-%d, not %d", name, top, raw)
	}
	if l.reasons == 0 {
		if err := l.leds.Set(ctx, name, raw); err != nil {
			return fmt.Errorf("kbdlight: set %s to %d: %w", name, raw, err)
		}
		return nil
	}
	kept := Level{Name: name, Raw: raw, Max: levels[at].Max}
	if i := slices.IndexFunc(l.kept, func(k Level) bool { return k.Name == name }); i >= 0 {
		l.kept[i] = kept
	} else {
		l.kept = append(l.kept, kept)
	}
	return nil
}
