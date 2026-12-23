package pulse

import (
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
)

// Interface is the audio service's interface.
const Interface = "dev.stubbe.lys.Audio1"

// Address is where the shell serves the audio service.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.AudioPath, Interface: Interface}

// DeviceState is an output or an input as Audio1 tells it.
type DeviceState struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Port        string   `json:"port"`
	State       RunState `json:"state"`
	// Volume is in percent, over 100 for a device that amplifies.
	Volume  float64 `json:"volume"`
	Muted   bool    `json:"muted"`
	Default bool    `json:"default"`
}

// IsDefault reports the device that is used unless another is named.
func (d DeviceState) IsDefault() bool { return d.Default }

// StreamState is the sound one application plays or records.
type StreamState struct {
	ID uint32 `json:"id"`
	// Direction is the kind of device it is on, and Device the name of it.
	Direction DeviceType `json:"direction"`
	App       string     `json:"app"`
	Device    string     `json:"device"`
	Volume    float64    `json:"volume"`
	Muted     bool       `json:"muted"`
}

// CardEntry is a sound card, with the profiles that can be chosen now.
type CardEntry struct {
	Index       uint32   `json:"index"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Active      string   `json:"active"`
	Profiles    []string `json:"profiles"`
}

var (
	outputs = listOf("Outputs", DeviceState.check)
	inputs  = listOf("Inputs", DeviceState.check)
	streams = listOf("Streams", StreamState.check)
	cards   = listOf("Cards", func(CardEntry) error { return nil })
)

// listOf is the property name, a list of Ts that check accepts.
func listOf[T any](name string, check func(T) error) dbusx.Property[[]T, []T] {
	return dbusx.Property[[]T, []T]{
		Name:   name,
		Encode: func(rows []T) []T { return rows },
		Decode: func(rows []T) ([]T, error) {
			for _, row := range rows {
				if err := check(row); err != nil {
					return nil, err
				}
			}
			return rows, nil
		},
	}
}

func (d DeviceState) check() error {
	if !slices.Contains([]RunState{StateRunning, StateIdle, StateSuspended, StateOffline}, d.State) {
		return fmt.Errorf("the device %s is in the unknown state %q", d.Name, d.State)
	}
	return nil
}

func (s StreamState) check() error {
	if s.Direction != DeviceOutput && s.Direction != DeviceInput {
		return fmt.Errorf("the stream %d has the unknown direction %q", s.ID, s.Direction)
	}
	return nil
}

// id is the one number of k: the server counts playback and record
// streams apart.
func (k StreamKey) id() uint32 { return k.Index<<1 | uint32(k.Type) }

func streamKey(id uint32) StreamKey { return StreamKey{Index: id >> 1, Type: StreamType(id & 1)} }
