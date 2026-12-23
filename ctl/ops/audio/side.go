package audio

import "github.com/stubbedev/lys/ctl/op"

// direction is where sound goes: out of the machine or into it.
type direction uint8

const (
	output direction = iota
	input
)

func (d direction) String() string { return [...]string{output: "output", input: "input"}[d] }

// side is which devices an operation is about: the outputs, or with
// --input the inputs.
type side struct{ Input bool }

func (s *side) param() op.Param {
	return op.Flag("input", &s.Input, "The input (microphone) instead of the output (speakers)").Short('i')
}

func (s side) direction() direction {
	if s.Input {
		return input
	}
	return output
}
