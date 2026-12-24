package audio

import (
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/service/pulse"
)

// side is which devices an operation is about: the outputs, or with
// --input the inputs. An app is on one of them too.
type side struct{ Input bool }

func (s *side) param() op.Param {
	return op.Flag("input", &s.Input, locale.Key("audio-param-input")).Short('i')
}

func (s side) kind() pulse.DeviceType {
	if s.Input {
		return pulse.DeviceInput
	}
	return pulse.DeviceOutput
}
