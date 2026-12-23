package backlighttest

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/stubbedev/lys/desktop/service/backlight"
)

// Source is a backlight.Source over devices in memory, which ticks after
// every change.
type Source struct {
	ticks *backlight.Broadcast

	mu      sync.Mutex
	devices []backlight.Device
	refusal error
	writes  []Write
}

// Write is one level that was set.
type Write struct {
	Device  string
	Percent float64
}

// NewSource is a source of devices.
func NewSource(devices ...backlight.Device) *Source {
	return &Source{ticks: backlight.NewBroadcast(), devices: devices}
}

// Devices implements backlight.Source.
func (s *Source) Devices(context.Context) ([]backlight.Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.devices), nil
}

// Subscribe implements backlight.Source.
func (s *Source) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	return s.ticks.Subscribe(ctx)
}

// Set implements backlight.Source.
func (s *Source) Set(_ context.Context, name string, percent float64) error {
	defer s.ticks.Tick()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refusal != nil {
		return s.refusal
	}
	for i, d := range s.devices {
		if d.Name == name {
			s.devices[i].Brightness = backlight.RawLevel(percent, d.Max)
			s.writes = append(s.writes, Write{Device: name, Percent: percent})
			return nil
		}
	}
	return fmt.Errorf("no device %s", name)
}

// Refuse has every later Set fail with err.
func (s *Source) Refuse(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusal = err
}

// Replug replaces the devices.
func (s *Source) Replug(devices ...backlight.Device) {
	s.mu.Lock()
	s.devices = devices
	s.mu.Unlock()
	s.ticks.Tick()
}

// Raw is each device's level in raw units, by name.
func (s *Source) Raw() map[string]uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	levels := make(map[string]uint32, len(s.devices))
	for _, d := range s.devices {
		levels[d.Name] = d.Brightness
	}
	return levels
}

// Writes is every level that was set, in order.
func (s *Source) Writes() []Write {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.writes)
}
