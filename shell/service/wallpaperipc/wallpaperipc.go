// Package wallpaperipc is dev.stubbe.lys.Wallpaper1: the wallpaper of every
// output, and the cycle that changes them, for another process.
package wallpaperipc

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
)

// Interface is the wallpaper service's interface.
const Interface = "dev.stubbe.lys.Wallpaper1"

// Address is where the shell serves the wallpaper service. A call to it may
// start the shell; reading and following its state does not.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.WallpaperPath, Interface: Interface, Activatable: true}

// ColorsExtracted is the signal the service sends from Address each
// time an extraction finished.
var ColorsExtracted = dbusx.NewSignal[struct{}](Interface, "ColorsExtracted")

// OutputState is the wallpaper that is set on an output.
type OutputState struct {
	Name string `json:"name"`
	// Path is "" for an output that none was set on, which shows the
	// built-in wallpaper.
	Path string                `json:"path"`
	Fit  wallpapermode.FitMode `json:"fit"`
}

// Cycling is what changes the wallpapers.
type Cycling struct {
	Directory string `json:"directory"`
	// Interval has no unit in JSON: who writes one adds it under a name
	// that says the unit.
	Interval time.Duration             `json:"-"`
	Order    wallpapermode.CyclingMode `json:"order"`
}

// State is the wallpapers that are set.
type State struct {
	// Outputs are the connected ones, by name.
	Outputs []OutputState
	// Cycling is nil while nothing changes the wallpapers.
	Cycling *Cycling
	// ThemingOutput is the output whose wallpaper the colors come from, ""
	// for the first by name. One that is not connected may be chosen.
	ThemingOutput string
}

// Output is the connected output of that name.
func (s State) Output(name string) (OutputState, error) {
	i := slices.IndexFunc(s.Outputs, func(o OutputState) bool { return o.Name == name })
	if i < 0 {
		return OutputState{}, &UnknownOutputError{Name: name}
	}
	return s.Outputs[i], nil
}

// UnknownOutputError is an output that is not connected.
type UnknownOutputError struct{ Name string }

func (e *UnknownOutputError) Error() string { return fmt.Sprintf("no output is called %q", e.Name) }

func (e *UnknownOutputError) Unwrap() error { return dbusx.ErrNotFound }

type sentOutput struct{ Name, Path, Fit string }

type sentCycling struct {
	Running   bool
	Directory string
	Seconds   uint32
	Order     string
}

func wholeSeconds(d time.Duration) uint32 {
	return uint32(min(max(d/time.Second, 0), math.MaxUint32))
}

var (
	outputs = dbusx.Property[[]OutputState, []sentOutput]{
		Name: "Outputs",
		Encode: func(outputs []OutputState) []sentOutput {
			sent := make([]sentOutput, len(outputs))
			for i, o := range outputs {
				sent[i] = sentOutput{Name: o.Name, Path: o.Path, Fit: string(o.Fit)}
			}
			return sent
		},
		Decode: func(sent []sentOutput) ([]OutputState, error) {
			outputs := make([]OutputState, len(sent))
			for i, o := range sent {
				outputs[i] = OutputState{Name: o.Name, Path: o.Path}
				if err := outputs[i].Fit.UnmarshalText([]byte(o.Fit)); err != nil {
					return nil, fmt.Errorf("the output %s: %w", o.Name, err)
				}
			}
			return outputs, nil
		},
	}
	cycling = dbusx.Property[*Cycling, sentCycling]{
		Name: "Cycling",
		Encode: func(c *Cycling) sentCycling {
			if c == nil {
				return sentCycling{}
			}
			return sentCycling{Running: true, Directory: c.Directory, Seconds: wholeSeconds(c.Interval), Order: string(c.Order)}
		},
		Decode: func(sent sentCycling) (*Cycling, error) {
			if !sent.Running {
				return nil, nil //nolint:nilnil // nothing is cycling, as State says it
			}
			c := &Cycling{Directory: sent.Directory, Interval: time.Duration(sent.Seconds) * time.Second}
			if err := c.Order.UnmarshalText([]byte(sent.Order)); err != nil {
				return nil, err
			}
			return c, nil
		},
	}
	themingOutput = dbusx.Plain[string]("ThemingOutput")
)

var state = dbusx.Record[State](func(s *State) []dbusx.Followed {
	return []dbusx.Followed{
		dbusx.OnProperty(outputs, func(all []OutputState) { s.Outputs = all }),
		dbusx.OnProperty(cycling, func(c *Cycling) { s.Cycling = c }),
		dbusx.OnProperty(themingOutput, func(name string) { s.ThemingOutput = name }),
	}
})
