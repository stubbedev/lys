package gpu

import (
	"encoding/binary"
	"testing"
)

// spirvBindings are the (descriptor set, binding) pairs a SPIR-V
// module decorates its variables with.
func spirvBindings(t *testing.T, code []byte) map[[2]uint32]bool {
	t.Helper()
	const (
		opDecorate        = 71
		decorBinding      = 33
		decorDescriptorSt = 34
	)
	if len(code)%4 != 0 || len(code) < 20 {
		t.Fatalf("a SPIR-V module of %d bytes", len(code))
	}
	words := make([]uint32, len(code)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(code[4*i:])
	}
	sets, bindings := map[uint32]uint32{}, map[uint32]uint32{}
	for i := 5; i < len(words); {
		n, op := int(words[i]>>16), words[i]&0xffff
		if n == 0 || i+n > len(words) {
			t.Fatalf("a malformed SPIR-V instruction at word %d", i)
		}
		if op == opDecorate && n == 4 {
			switch words[i+2] {
			case decorDescriptorSt:
				sets[words[i+1]] = words[i+3]
			case decorBinding:
				bindings[words[i+1]] = words[i+3]
			}
		}
		i += n
	}
	pairs := map[[2]uint32]bool{}
	for id, set := range sets {
		pairs[[2]uint32{set, bindings[id]}] = true
	}
	return pairs
}

// The fragment shader takes its primitive from the vertex shader as
// flat inputs, set once a primitive, rather than reading the frame's
// primitives buffer for every pixel it shades: a CPU driver gathers
// that per lane and pixel, which made a full-window cross-fade cost
// lavapipe about a second of CPU a frame (#579).
func TestThePrimitiveFragmentShaderReadsNoPrimitiveBuffer(t *testing.T) {
	prims := [2]uint32{0, 0}
	if !spirvBindings(t, primVert)[prims] {
		t.Fatal("the primitive vertex shader does not read the primitives buffer (set 0, binding 0)")
	}
	if spirvBindings(t, primFrag)[prims] {
		t.Error("the primitive fragment shader reads the primitives buffer (set 0, binding 0) for each pixel")
	}
}
