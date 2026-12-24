package output

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/desktop/identity"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/autobrightness"
	"github.com/stubbedev/lys/power/powerbus"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
)

// backlights is what the operations need of the outputs' brightness.
type backlights interface {
	// Levels is the level of each output that can be dimmed.
	Levels(context.Context) ([]brightnessipc.Level, error)
	// Set changes output, "" for the focused one, and returns its new level.
	Set(ctx context.Context, output string, change brightnessipc.Change) (float64, error)
}

func onBrightness1(c *dial.Connections) op.Service[backlights] {
	return dial.Session(c, dial.Identity{Name: "the brightness service", Provider: identity.Name},
		func(conn *dbus.Conn) backlights { return brightnessipc.NewClient(conn) })
}

// autoBrightness is what the operations need of the automatic brightness.
type autoBrightness interface{ Resume(context.Context) error }

func onAutoBrightness1(c *dial.Connections) op.Service[autoBrightness] {
	return dial.Session(c, dial.Identity{Name: "automatic brightness", Provider: powerbus.Program},
		func(conn *dbus.Conn) autoBrightness { return autobrightness.NewClient(conn) })
}

// nightLight is what the operations need of the night light.
type nightLight interface {
	Status(context.Context) (nightlightipc.Status, error)
	SetEnabled(ctx context.Context, on bool) error
	Preview(ctx context.Context, kelvin uint32) error
}

func onNightlight1(c *dial.Connections) op.Service[nightLight] {
	return dial.Session(c, dial.Identity{Name: "the night light", Provider: identity.Name},
		func(conn *dbus.Conn) nightLight { return nightlightipc.NewClient(conn) })
}

// Brightness is how bright an output is, in percent.
type Brightness struct {
	Brightness int `json:"brightness"`
}

func (b Brightness) view() op.Document { return op.Answer(op.Percent(b.Brightness)) }

type brightnessParams struct {
	Level  *op.Level
	Output *string
}

func setBrightness(on op.Service[backlights], from op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[backlights, brightnessParams, Brightness]{
		Verb: "brightness", Effect: op.Write, Public: true,
		Summary: "Print or set how bright an output is",
		Help:    "Without LEVEL the brightness is printed. A change stops at the lowest level that the config of lys-shell allows, and the level it reached is printed.",
		Examples: []op.Example{
			{Args: "50", Does: "set the focused output to 50%"},
			{Args: "+10", Does: "raise it by 10 points"},
			{Args: "-10 --output DP-1", Does: "lower another one by 10 points"},
		},
		Params: func(p *brightnessParams) []op.Param {
			return []op.Param{
				op.OptionalArg("level", &p.Level, "The level from 0 to 100, or a step such as +5 or -10"),
				op.Flag("output", &p.Output, orFocused).Short('o').Completing(op.CompletingFrom(on, dimmable)),
			}
		},
		Run: func(ctx context.Context, b backlights, p brightnessParams) (Brightness, error) {
			percent, err := changeBrightness(ctx, b, from, p)
			return Brightness{Brightness: int(math.Round(percent))}, err
		},
		View: Brightness.view,
	})
}

func dimmable(ctx context.Context, b backlights) ([]op.Candidate, error) {
	levels, err := b.Levels(ctx)
	candidates := make([]op.Candidate, len(levels))
	for i, level := range levels {
		candidates[i] = op.Candidate{Value: level.Output, Help: op.Percent(level.Percent).Text}
	}
	return candidates, err
}

func changeBrightness(ctx context.Context, b backlights, from op.Service[outputs], p brightnessParams) (float64, error) {
	if p.Level == nil {
		return readBrightness(ctx, b, from, p.Output)
	}
	change := brightnessipc.Absolute
	if p.Level.Relative {
		change = brightnessipc.Step
	}
	changed, err := change(p.Level.Percent)
	if err != nil {
		return 0, err
	}
	var output string
	if p.Output != nil {
		output = *p.Output
	}
	return b.Set(ctx, output, changed)
}

func readBrightness(ctx context.Context, b backlights, from op.Service[outputs], name *string) (float64, error) {
	levels, err := b.Levels(ctx)
	if err != nil {
		return 0, err
	}
	if name == nil {
		output, err := focusedOutput(ctx, from)
		if err != nil {
			return 0, err
		}
		name = &output
	}
	i := slices.IndexFunc(levels, func(l brightnessipc.Level) bool { return l.Output == *name })
	if i < 0 {
		return 0, fmt.Errorf("no output that can be dimmed is called %q", *name)
	}
	return levels[i].Percent, nil
}

// focusedOutput asks lys-wm, since the levels do not say which output has
// the focus. Its failure is not one of the brightness service, whose kind
// and name the error would get.
func focusedOutput(ctx context.Context, from op.Service[outputs]) (string, error) {
	compositor, err := from.Dial(ctx)
	if err == nil {
		var output string
		if output, err = nameOfFocused(ctx, compositor); err == nil {
			return output, nil
		}
	}
	return "", op.Errorf(op.Failed, "which output has the focus is not known, so name one: %w", err)
}

func nameOfFocused(ctx context.Context, compositor outputs) (string, error) {
	output, err := action.FindOutput(ctx, compositor, nil)
	return output.Name, err
}

func resumeAutoBrightness(on op.Service[autoBrightness]) op.Operation {
	return op.New(on, op.Spec[autoBrightness, op.None, op.None]{
		Verb: "resume-auto-brightness", Effect: op.Write, Public: true,
		Summary: "Let the light in the room set the brightness again",
		Help:    "Automatic brightness pauses when the brightness is changed by hand.",
		Run: func(ctx context.Context, a autoBrightness, _ op.None) (op.None, error) {
			return op.None{}, a.Resume(ctx)
		},
		View: op.Done,
	})
}

// NightLight is whether the night light is on, and the colour temperature
// it shows then.
type NightLight struct {
	On bool `json:"night_light"`
	// Temperature is left out while it is off.
	Temperature uint32 `json:"temperature_kelvin,omitzero"`
}

func (n NightLight) view() op.Document {
	return op.Answer(switched.Value(n.On), op.If(n.On, op.Text(fmt.Sprintf("%dK", n.Temperature))))
}

type nightLightParams struct{ State *op.Switch }

func setNightLight(on op.Service[nightLight]) op.Operation {
	return op.New(on, op.Spec[nightLight, nightLightParams, NightLight]{
		Verb: "night-light", Effect: op.Write, Public: true,
		Summary:  "Print or set whether the outputs show warmer colours for the night",
		Help:     "Without STATE it is printed, with the colour temperature while it is on. A schedule turns it on or off again at its next change.",
		Examples: []op.Example{{Args: "toggle", Does: "turn it on, or off when it is on"}},
		Params: func(p *nightLightParams) []op.Param {
			return []op.Param{switched.Param(&p.State, "Turn it on or off, or switch between the two")}
		},
		Run:  changeNightLight,
		View: NightLight.view,
	})
}

func changeNightLight(ctx context.Context, n nightLight, p nightLightParams) (NightLight, error) {
	if p.State != nil {
		if _, err := switched.Change(ctx, p.State, func(ctx context.Context) (bool, error) {
			now, err := n.Status(ctx)
			return now.Enabled, err
		}, n.SetEnabled); err != nil {
			return NightLight{}, err
		}
	}
	now, err := n.Status(ctx)
	return NightLight{On: now.Enabled, Temperature: now.Temperature}, err
}

type previewParams struct{ Kelvin uint32 }

func previewNightLight(on op.Service[nightLight]) op.Operation {
	return op.New(on, op.Spec[nightLight, previewParams, op.None]{
		Verb: "preview-night-light", Effect: op.Write, Public: true,
		Summary:  fmt.Sprintf("Show a colour temperature for %d seconds", nightlightipc.PreviewLength/time.Second),
		Help:     "Afterwards the outputs show what they did before, the night light when it is on.",
		Examples: []op.Example{{Args: "3000", Does: "see how warm 3000 kelvin is"}},
		Params: func(p *previewParams) []op.Param {
			return []op.Param{op.Arg("kelvin", &p.Kelvin, fmt.Sprintf("The colour temperature, from %d, the warmest, to %d", nightlightipc.MinTemp, nightlightipc.MaxTemp))}
		},
		Run: func(ctx context.Context, n nightLight, p previewParams) (op.None, error) {
			return op.None{}, n.Preview(ctx, p.Kelvin)
		},
		View: op.Done,
	})
}
