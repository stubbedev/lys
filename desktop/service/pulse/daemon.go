package pulse

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/pulse/native"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// announcePace keeps a volume drag, which changes the lists with every
	// frame, to ten signals a second.
	announcePace = 100 * time.Millisecond
	callTimeout  = 5 * time.Second
)

// Daemon serves the audio service on the session bus.
type Daemon struct {
	svc  *Service
	pace time.Duration

	// publishing keeps an older reading of svc from replacing a newer one.
	publishing sync.Mutex
	outputs    *dbusx.Published[[]DeviceState, []DeviceState]
	inputs     *dbusx.Published[[]DeviceState, []DeviceState]
	streams    *dbusx.Published[[]StreamState, []StreamState]
	cards      *dbusx.Published[[]CardEntry, []CardEntry]
}

// NewDaemon wraps the service for export.
func NewDaemon(svc *Service) *Daemon { return newDaemon(svc, announcePace) }

func newDaemon(svc *Service, pace time.Duration) *Daemon {
	return &Daemon{
		svc: svc, pace: pace,
		outputs: dbusx.NewPublished(outputs, []DeviceState{}),
		inputs:  dbusx.NewPublished(inputs, []DeviceState{}),
		streams: dbusx.NewPublished(streams, []StreamState{}),
		cards:   dbusx.NewPublished(cards, []CardEntry{}),
	}
}

// Export serves the object and announces its properties on conn until the
// returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	changes, stop, err := d.svc.Subscribe(context.Background())
	if err != nil {
		return nil, err
	}
	d.publish()
	unexport, err := dbusx.Export(conn, Address.Path, dbusx.Interface{
		Name:      Address.Interface,
		Methods:   methods{d: d},
		Published: []dbusx.PublishedProperty{d.outputs, d.inputs, d.streams, d.cards},
		Pace:      d.pace,
	})
	if err != nil {
		stop()
		return nil, err
	}
	var following sync.WaitGroup
	following.Go(func() {
		for range changes {
			d.publish()
		}
	})
	return func() {
		stop()
		following.Wait()
		unexport()
	}, nil
}

func (d *Daemon) publish() {
	d.publishing.Lock()
	defer d.publishing.Unlock()
	now := d.svc.told()
	dbusx.Publish(d.outputs.To(now.outputs), d.inputs.To(now.inputs), d.streams.To(now.streams), d.cards.To(now.cards))
}

// told is what the daemon tells of a Service at one moment.
type told struct {
	outputs, inputs []DeviceState
	streams         []StreamState
	cards           []CardEntry
}

func (s *Service) told() told {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return told{
		outputs: deviceStates(s.outputs, s.defaultSink),
		inputs:  deviceStates(s.inputs, s.defaultSource),
		streams: s.streamStatesLocked(),
		cards:   cardEntries(s.cards),
	}
}

func deviceStates[T interface{ base() Device }](devices map[uint32]T, used string) []DeviceState {
	states := make([]DeviceState, 0, len(devices))
	for _, index := range slices.Sorted(maps.Keys(devices)) {
		d := devices[index].base()
		states = append(states, DeviceState{
			Name: d.Name, Description: d.Description, Port: d.ActivePort, State: d.State,
			Volume: d.Volume.AveragePercentage(), Muted: d.Muted, Default: d.Name == used,
		})
	}
	return states
}

func (s *Service) streamStatesLocked() []StreamState {
	states := make([]StreamState, 0, len(s.streams))
	for key, st := range s.streams {
		device, _ := s.deviceNameLocked(DeviceKey{Index: st.DeviceIndex, Type: key.Type.deviceType()})
		states = append(states, StreamState{
			ID: key.id(), Direction: key.Type.deviceType(), App: cmp.Or(st.ApplicationName, st.Binary, st.Name),
			Device: device, Volume: st.Volume.AveragePercentage(), Muted: st.Muted,
		})
	}
	slices.SortFunc(states, func(a, b StreamState) int { return cmp.Compare(a.ID, b.ID) })
	return states
}

func cardEntries(cards map[native.CardIndex]native.CardInfo) []CardEntry {
	entries := make([]CardEntry, 0, len(cards))
	for _, index := range slices.Sorted(maps.Keys(cards)) {
		c := cards[index]
		e := CardEntry{Index: uint32(index), Name: c.Name, Description: cmp.Or(c.Props["device.description"], c.Name), Active: c.ActiveProfile, Profiles: []string{}}
		for _, p := range c.Profiles {
			if p.Available {
				e.Profiles = append(e.Profiles, p.Name)
			}
		}
		entries = append(entries, e)
	}
	return entries
}

// unknownError names something the service does not have.
type unknownError string

func (e unknownError) Error() string { return string(e) }

func (unknownError) Unwrap() error { return dbusx.ErrNotFound }

// named is the device called name, the default one of t for "".
func (s *Service) named(t DeviceType, name string) (Device, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.currentLocked(); err != nil {
		return Device{}, err
	}
	var found Device
	var ok bool
	if t == DeviceInput {
		var d InputDevice
		d, ok = findByName(s.inputs, cmp.Or(name, s.defaultSource))
		found = d.Device
	} else {
		var d OutputDevice
		d, ok = findByName(s.outputs, cmp.Or(name, s.defaultSink))
		found = d.Device
	}
	switch {
	case ok:
		return found, nil
	case name == "":
		return Device{}, unknownError(fmt.Sprintf("there is no default %s", t))
	default:
		return Device{}, unknownError(fmt.Sprintf("no %s is called %q", t, name))
	}
}

func (s *Service) streamWith(id uint32) (AudioStream, error) {
	if _, err := s.current(); err != nil {
		return AudioStream{}, err
	}
	st, err := s.AudioStream(streamKey(id))
	if err != nil {
		return AudioStream{}, unknownError(fmt.Sprintf("no stream has the id %d", id))
	}
	return st, nil
}

// methods are the methods of Audio1. One answers once the properties
// tell what it changed.
type methods struct{ d *Daemon }

// change runs do, then has the properties tell what it did to the object
// of the server at index.
func (m methods) change(what native.Facility, index uint32, do func(context.Context) error) *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := do(ctx); err != nil {
		if errors.Is(err, native.ErrNoEntity) {
			err = unknownError(err.Error())
		}
		return dbusx.Refuse(err)
	}
	m.d.svc.refresh(ctx, what, index)
	m.d.publish()
	return nil
}

func (k DeviceKey) facility() native.Facility {
	if k.Type == DeviceInput {
		return native.FacilitySource
	}
	return native.FacilitySink
}

func (k StreamKey) facility() native.Facility {
	if k.Type == StreamRecord {
		return native.FacilitySourceOutput
	}
	return native.FacilitySinkInput
}

func (m methods) setVolume(t DeviceType, name string, percent func(now float64) float64) (float64, *dbus.Error) {
	d, err := m.d.svc.named(t, name)
	if err != nil {
		return 0, dbusx.Refuse(err)
	}
	next, derr := level(percent(d.Volume.AveragePercentage()))
	if derr != nil {
		return 0, derr
	}
	return next, m.change(d.Key.facility(), d.Key.Index, func(ctx context.Context) error {
		return m.d.svc.SetDeviceVolume(ctx, d.Key, VolumeFromPercentage(next, d.Volume.Channels()))
	})
}

func level(percent float64) (float64, *dbus.Error) {
	if math.IsNaN(percent) {
		return 0, dbusx.InvalidArgs("the volume is not a number")
	}
	return clampPercent(percent), nil
}

func to(percent float64) func(float64) float64 { return func(float64) float64 { return percent } }

func by(points float64) func(float64) float64 {
	return func(now float64) float64 { return now + points }
}

func (m methods) setMuted(t DeviceType, name string, muted func(now bool) bool) (bool, *dbus.Error) {
	d, err := m.d.svc.named(t, name)
	if err != nil {
		return false, dbusx.Refuse(err)
	}
	next := muted(d.Muted)
	return next, m.change(d.Key.facility(), d.Key.Index, func(ctx context.Context) error { return m.d.svc.SetDeviceMute(ctx, d.Key, next) })
}

func always(muted bool) func(bool) bool { return func(bool) bool { return muted } }

func opposite(muted bool) bool { return !muted }

func (m methods) setDefault(t DeviceType, name string) *dbus.Error {
	d, err := m.d.svc.named(t, name)
	if err != nil {
		return dbusx.Refuse(err)
	}
	return m.change(native.FacilityServer, 0, func(ctx context.Context) error { return m.d.svc.SetDefault(ctx, d.Key) })
}

// SetOutputVolume sets the volume of an output and returns what it became.
func (m methods) SetOutputVolume(output string, percent float64) (float64, *dbus.Error) {
	return m.setVolume(DeviceOutput, output, to(percent))
}

// AdjustOutputVolume moves the volume of an output by some points.
func (m methods) AdjustOutputVolume(output string, points float64) (float64, *dbus.Error) {
	return m.setVolume(DeviceOutput, output, by(points))
}

// SetOutputMuted mutes or unmutes an output.
func (m methods) SetOutputMuted(output string, muted bool) *dbus.Error {
	_, err := m.setMuted(DeviceOutput, output, always(muted))
	return err
}

// ToggleOutputMuted mutes an output or unmutes it, and returns which.
func (m methods) ToggleOutputMuted(output string) (bool, *dbus.Error) {
	return m.setMuted(DeviceOutput, output, opposite)
}

// SetDefaultOutput makes an output the default.
func (m methods) SetDefaultOutput(output string) *dbus.Error {
	return m.setDefault(DeviceOutput, output)
}

// SetInputVolume sets the volume of an input and returns what it became.
func (m methods) SetInputVolume(input string, percent float64) (float64, *dbus.Error) {
	return m.setVolume(DeviceInput, input, to(percent))
}

// AdjustInputVolume moves the volume of an input by some points.
func (m methods) AdjustInputVolume(input string, points float64) (float64, *dbus.Error) {
	return m.setVolume(DeviceInput, input, by(points))
}

// SetInputMuted mutes or unmutes an input.
func (m methods) SetInputMuted(input string, muted bool) *dbus.Error {
	_, err := m.setMuted(DeviceInput, input, always(muted))
	return err
}

// ToggleInputMuted mutes an input or unmutes it, and returns which.
func (m methods) ToggleInputMuted(input string) (bool, *dbus.Error) {
	return m.setMuted(DeviceInput, input, opposite)
}

// SetDefaultInput makes an input the default.
func (m methods) SetDefaultInput(input string) *dbus.Error {
	return m.setDefault(DeviceInput, input)
}

func (m methods) changeStream(id uint32, do func(context.Context, AudioStream) error) *dbus.Error {
	st, err := m.d.svc.streamWith(id)
	if err != nil {
		return dbusx.Refuse(err)
	}
	return m.change(st.Key.facility(), st.Key.Index, func(ctx context.Context) error { return do(ctx, st) })
}

// SetStreamVolume sets the volume of a stream and returns what it became.
func (m methods) SetStreamVolume(id uint32, percent float64) (float64, *dbus.Error) {
	next, derr := level(percent)
	if derr != nil {
		return 0, derr
	}
	return next, m.changeStream(id, func(ctx context.Context, st AudioStream) error {
		if !st.VolumeWritable {
			return fmt.Errorf("the volume of stream %d cannot be set: %w", id, dbusx.ErrUnavailable)
		}
		return m.d.svc.SetStreamVolume(ctx, st.Key, VolumeFromPercentage(next, st.Volume.Channels()))
	})
}

// SetStreamMuted mutes or unmutes a stream.
func (m methods) SetStreamMuted(id uint32, muted bool) *dbus.Error {
	return m.changeStream(id, func(ctx context.Context, st AudioStream) error { return m.d.svc.SetStreamMute(ctx, st.Key, muted) })
}

// MoveStream moves a stream to another device of its direction.
func (m methods) MoveStream(id uint32, device string) *dbus.Error {
	return m.changeStream(id, func(ctx context.Context, st AudioStream) error {
		d, err := m.d.svc.named(st.Key.Type.deviceType(), device)
		if err != nil {
			return err
		}
		return m.d.svc.MoveStream(ctx, st.Key, d.Key)
	})
}

// SetCardProfile switches a card to another of its profiles.
func (m methods) SetCardProfile(card uint32, profile string) *dbus.Error {
	index := native.CardIndex(card)
	return m.change(native.FacilityCard, card, func(ctx context.Context) error {
		if err := m.d.svc.requireProfile(index, profile); err != nil {
			return err
		}
		return m.d.svc.SetCardProfile(ctx, index, profile)
	})
}

func (s *Service) requireProfile(index native.CardIndex, profile string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.currentLocked(); err != nil {
		return err
	}
	card, ok := s.cards[index]
	switch {
	case !ok:
		return unknownError(fmt.Sprintf("no card has the index %d", index))
	case !slices.ContainsFunc(card.Profiles, func(p native.CardProfile) bool { return p.Name == profile }):
		return unknownError(fmt.Sprintf("the card %s has no profile %q", card.Name, profile))
	}
	return nil
}
