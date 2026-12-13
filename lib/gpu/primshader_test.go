package gpu

import (
	"encoding/binary"
	"testing"

	"github.com/stubbedev/lys/lib/render"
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

// spirvInstructions is how many instructions a SPIR-V module holds.
func spirvInstructions(t *testing.T, code []byte) int {
	t.Helper()
	n := 0
	for i := 20; i < len(code); n++ {
		words := int(binary.LittleEndian.Uint32(code[i:]) >> 16)
		if words == 0 || i+4*words > len(code) {
			t.Fatalf("a malformed SPIR-V instruction at byte %d", i)
		}
		i += 4 * words
	}
	return n
}

// The fragment shader of one kind holds that kind's code alone: a
// small part of the shader of every kind, whose other kinds a CPU
// driver would run on each pixel and compile with every pipeline.
func TestAOneKindFragmentShaderHoldsItsKindAlone(t *testing.T) {
	all := spirvInstructions(t, primFrag)
	for _, kind := range primKinds[1:] {
		code := primFragCode(kind)
		if n := spirvInstructions(t, code); 8*n > all {
			t.Errorf("the fragment shader of kind %d holds %d instructions, more than an eighth of the %d of every kind's", kind, n, all)
		}
		if spirvBindings(t, code)[[2]uint32{0, 0}] {
			t.Errorf("the fragment shader of kind %d reads the primitives buffer for each pixel", kind)
		}
	}
}

// A draw of one kind takes the pipeline specialized to it through its
// pipe where there is one, and a draw of several kinds, or of a kind
// with none, the pipe's of every kind.
func TestADrawOfOneKindTakesItsKindsPipeline(t *testing.T) {
	for _, c := range []struct {
		pp   pipe
		kind uint32
		want uint32
	}{
		{pipeOver, kindCrossFadeOver, kindCrossFadeOver},
		{pipeReplace, kindCrossFade, kindCrossFade},
		{pipeOver, kindRect, kindRect},
		{pipeReplace, kindRect, kindRect},
		{pipeOver, kindTexture, kindTexture},
		{pipeReplace, kindCrossFadeOver, kindAny},
		{pipeOver, kindCrossFade, kindAny},
		{pipeOver, kindMask, kindAny},
		{pipeReplace, kindAny, kindAny},
	} {
		spec := primSpecs[primSpec(c.pp, c.kind)]
		if spec.pipe != c.pp || spec.kind != c.want {
			t.Errorf("a draw of kind %d through pipe %d takes the pipeline of pipe %d and kind %d, want kind %d", c.kind, c.pp, spec.pipe, spec.kind, c.want)
		}
	}
	for i, spec := range primSpecs {
		if got := primSpec(spec.pipe, spec.kind); got != i {
			t.Errorf("primSpecs %d (pipe %d, kind %d) is not the pipeline its draws take: %d", i, spec.pipe, spec.kind, got)
		}
	}
}

// A frame's draws of one kind keep that kind, a draw that joins prims
// of several kinds, which other kinds still do, is of every kind, and a
// cross-fade draws alone, through the pipeline of its kind.
func TestAFrameDrawsEachRunOfOneKindAsItsKind(t *testing.T) {
	d := openDevice(t)
	const w, h = 64, 48
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	whole := rec.Rect()
	rec.Clear(whole, render.RGBA(16, 18, 24, 255))
	var pages [2]*render.Layer
	for i := range pages {
		pages[i] = rec.Layer(nil, whole)
		pages[i].Canvas().FillRect(render.Rect{X: 4 + 20*i, Y: 4, W: 30, H: 30}, render.RGBA(200, uint8(40+100*i), 50, 255))
	}
	rec.FillRect(render.Rect{X: 2, Y: 2, W: 10, H: 10}, render.RGBA(90, 90, 90, 200))
	rec.FillRect(render.Rect{X: 20, Y: 2, W: 10, H: 10}, render.RGBA(90, 90, 90, 200))
	rec.RoundedRect(render.Rect{X: 40, Y: 2, W: 10, H: 10}, 3, render.RGBA(90, 90, 90, 200))
	rec.CompositeCrossFade(pages[0], pages[1], whole, 0.4)
	pages[0].CrossFade(pages[1], whole, 0.6)
	rec.DrawLayer(pages[0], whole, render.BlendNormal)
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if err := d.ensureScratch(w, h); err != nil {
		t.Fatal(err)
	}
	if err := d.takeFrameBuffers(); err != nil {
		t.Fatal(err)
	}
	f := &d.frame
	f.d, f.target, f.scale, f.err = d, tg, render.DeviceScale{Num: 1, Denom: 1}, nil
	f.clear()
	f.stats.reset()
	rec.Recording().Play(f)
	defer f.clear()
	if f.err != nil {
		t.Fatal(f.err)
	}
	draws, mixed := map[uint32]int{}, 0
	for _, st := range f.steps {
		if st.kind != stepDraw {
			continue
		}
		prims := f.prims[st.first : st.first+st.count]
		kinds := map[uint32]bool{}
		for _, p := range prims {
			kinds[p.info[0]] = true
		}
		switch {
		case len(kinds) > 1 && st.only != kindAny:
			t.Errorf("a draw of kinds %v is of kind %d alone", kinds, st.only)
		case len(kinds) == 1 && st.only != prims[0].info[0]:
			t.Errorf("a draw of kind %d alone is of kind %d", prims[0].info[0], st.only)
		}
		if st.only == kindAny {
			mixed++
		}
		draws[st.only]++
	}
	if draws[kindCrossFadeOver] != 1 || draws[kindCrossFade] != 1 || draws[kindTexture] != 1 || mixed != 1 {
		t.Errorf("draws by kind %v, want one of each cross-fade alone, the layer's, and one of the rects and the rounded rect together", draws)
	}
}
