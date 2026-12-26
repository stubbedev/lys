// Package dmabufwl builds zwp_linux_buffer_params_v1 objects from
// dmabuf descriptions, the step every linux-dmabuf import shares, and
// reads the compositor's linux-dmabuf feedback, default and per surface.
package dmabufwl

import (
	"math"

	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/wlr"
)

// Params validates b and returns params carrying its planes, ready for
// create or create_immed.
func Params(mgr *wlr.ZwpDmabufV1, b dmabuf.Buffer) (*wlr.ZwpBufferParamsV1, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	params := mgr.CreateParams()
	hi, lo := uint32(b.Modifier>>32), uint32(b.Modifier&math.MaxUint32)
	for i, p := range b.Planes {
		params.Add(uintptr(p.FD), uint32(i), p.Offset, p.Stride, hi, lo)
	}
	return params, nil
}
