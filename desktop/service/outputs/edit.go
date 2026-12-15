package outputs

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
)

// Edit is a change of one head's setting, given the head as it is.
type Edit func(h Head, s Setting) Setting

// Scale sets the head's scale.
func Scale(scale float64) Edit {
	return func(_ Head, s Setting) Setting {
		s.Scale = scale
		return s
	}
}

// Rotate sets the head's transform.
func Rotate(t Transform) Edit {
	return func(_ Head, s Setting) Setting {
		s.Transform = t
		return s
	}
}

// TurnOn enables the head; one that has no mode yet takes its preferred
// mode, or its first, and a scale of 1 unless it has one.
func TurnOn() Edit {
	return func(h Head, s Setting) Setting {
		s.Enabled = true
		if s.Mode.Width > 0 || len(h.Modes) == 0 {
			return s
		}
		s.Mode = h.Modes[max(0, slices.IndexFunc(h.Modes, func(m Mode) bool { return m.Preferred }))]
		s.Scale = cmp.Or(s.Scale, 1)
		return s
	}
}

// TurnOff disables the head.
func TurnOff() Edit {
	return func(_ Head, s Setting) Setting {
		s.Enabled = false
		return s
	}
}

// Edited is the layout the heads have now with edit made to the head
// named name. It fails for a name no head has, and with
// wmipc.ErrNoOutputLit for a layout in which no head is on that lys-wm
// does not say mirrors another, so it refuses before anything is sent,
// even while the heads still list an output lys-wm has made a mirror.
func (v View) Edited(name string, edit Edit) ([]Setting, error) {
	i := slices.IndexFunc(v.Heads, func(h Head) bool { return h.Name == name })
	if i < 0 {
		return nil, errNoOutput(name)
	}
	out := Settings(v.Heads)
	out[i] = edit(v.Heads[i], out[i])
	if !slices.ContainsFunc(out, func(s Setting) bool { return s.Enabled && !v.mirrors(s.Name) }) {
		return nil, fmt.Errorf("outputs: %s: %w", name, wmipc.ErrNoOutputLit)
	}
	return out, nil
}

func (v View) mirrors(name string) bool {
	return slices.ContainsFunc(v.Outputs, func(o wmipc.Output) bool { return o.Name == name && o.MirrorOf != "" })
}

func errNoOutput(name string) error {
	return fmt.Errorf("outputs: no output %s", name)
}
