package drm

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/render"
)

const (
	testedOverlays    = 16
	propColorEncoding = "COLOR_ENCODING"
	propColorRange    = "COLOR_RANGE"
	nvidiaDriver      = "nvidia"
)

var (
	colorEncodings = map[gpu.Coefficients]string{gpu.BT601: "ITU-R BT.601 YCbCr", gpu.BT709: "ITU-R BT.709 YCbCr", gpu.BT2020: "ITU-R BT.2020 YCbCr"}
	colorRanges    = map[gpu.Range]string{gpu.LimitedRange: "YCbCr limited range", gpu.FullRange: "YCbCr full range"}
)

type planeYUV struct {
	encoding, rng uint64
	set           bool
}

type overlayUse struct {
	client  *clientFB
	test    overlayTest
	release func() error
}

type overlayShape struct {
	plane  uint32
	buffer gpu.FormatModifier
	size   image.Point
	src    render.FRect
	dst    image.Point
	yuv    planeYUV
}

type overlayTest struct {
	shape overlayShape
	fb    uint32
	at    backend.Placement
}

type overlaySet [backend.MaxOverlayPlanes]overlayTest

type (
	overlayShapes     [backend.MaxOverlayPlanes]overlayShape
	overlayPlacements [backend.MaxOverlayPlanes]backend.Placement
)

type verdict[P comparable] struct {
	passed    bool
	refusedAt P
}

type verdicts[K, P comparable] map[K]verdict[P]

func (v verdicts[K, P]) lookup(k K, at P) (passed, seen bool) {
	got, ok := v[k]
	if !ok || !got.passed && got.refusedAt != at {
		return false, false
	}
	return got.passed, true
}

func (v *verdicts[K, P]) remember(k K, at P, passed bool) {
	if *v == nil || len(*v) >= testedOverlays {
		*v = verdicts[K, P]{}
	}
	got := verdict[P]{passed: passed}
	if !passed {
		got.refusedAt = at
	}
	(*v)[k] = got
}

type overlayUses [backend.MaxOverlayPlanes]*overlayUse

func (u *overlayUses) set() overlaySet {
	var s overlaySet
	for i, use := range u {
		if use != nil {
			s[i] = use.test
		}
	}
	return s
}

func (s *overlaySet) shapes() overlayShapes {
	var shapes overlayShapes
	for i, t := range s {
		shapes[i] = t.shape
	}
	return shapes
}

func (s *overlaySet) placements() overlayPlacements {
	var at overlayPlacements
	for i, t := range s {
		at[i] = t.at
	}
	return at
}

type overlayFlip struct {
	err     error
	changed bool
}

func (o *Output) overlaysUsable() bool {
	return len(o.overlays) > 0 && o.enabled && o.lit && o.power == powerOn && !o.b.paused && o.kms == kmsFlip && !o.inFlight() && o.drawing == nil && o.front != nil
}

func (o *Output) OverlayPlanes() int {
	return len(o.overlays)
}

func (o *Output) OverlayTarget() gpu.ScanoutTarget {
	var formats []gpu.FormatModifier
	for _, p := range o.overlays {
		for _, f := range p.clients {
			if !slices.Contains(formats, f) {
				formats = append(formats, f)
			}
		}
	}
	slices.SortFunc(formats, func(a, b gpu.FormatModifier) int {
		return cmp.Or(cmp.Compare(a.Format, b.Format), cmp.Compare(a.Modifier, b.Modifier))
	})
	return gpu.ScanoutTarget{Device: o.b.number, Formats: formats}
}

func (o *Output) layerTest(i int, l backend.Overlay) (overlayTest, *clientFB, bool) {
	p := o.overlays[i]
	if !l.At.Valid(l.Buffer.Size, modeOf(o.mode).Size) || !slices.Contains(p.clients, gpu.FormatModifier{Format: l.Buffer.Format, Modifier: l.Buffer.Modifier}) {
		return overlayTest{}, nil, false
	}
	yuv, err := o.overlayYUV(p, l.Buffer)
	if err != nil {
		return overlayTest{}, nil, false
	}
	cf, err := o.b.clientFB(l.Key, l.Buffer)
	if err != nil {
		return overlayTest{}, nil, false
	}
	shape := overlayShape{plane: p.id, buffer: gpu.FormatModifier{Format: l.Buffer.Format, Modifier: l.Buffer.Modifier}, size: l.Buffer.Size, src: l.At.Src, dst: l.At.Dst.Size(), yuv: yuv}
	return overlayTest{shape: shape, fb: cf.fb, at: l.At}, cf, true
}

func (o *Output) TestOverlays(layers []backend.Overlay) uint {
	if !o.overlaysUsable() {
		return 0
	}
	spent := false
	var set overlaySet
	var taken []int
	for i, l := range layers[:min(len(layers), len(o.overlays))] {
		t, _, ok := o.layerTest(i, l)
		if !ok {
			continue
		}
		passed, seen := o.overlayTested.lookup(t.shape, t.at)
		if !seen {
			if spent {
				continue
			}
			spent = true
			var alone overlaySet
			alone[i] = t
			passed = o.testOverlays(alone)
			o.overlayTested.remember(t.shape, t.at, passed)
		}
		if passed {
			set[i] = t
			taken = append(taken, i)
		}
	}
	for len(taken) > 1 {
		passed, seen := o.overlaySets.lookup(set.shapes(), set.placements())
		if !seen && !spent {
			spent = true
			passed = o.testOverlays(set)
			o.overlaySets.remember(set.shapes(), set.placements(), passed)
			seen = true
		}
		if seen && passed {
			break
		}
		last := taken[len(taken)-1]
		set[last], taken = overlayTest{}, taken[:len(taken)-1]
	}
	var mask uint
	for _, i := range taken {
		mask |= 1 << i
	}
	return mask
}

func (o *Output) testOverlays(set overlaySet) bool {
	o.b.req.Reset()
	for i, t := range set {
		if t.fb != 0 {
			o.placeOverlay(o.overlays[i], t)
		}
	}
	return o.test(planeFlags) == nil
}

func (o *Output) overlayYUV(p *plane, d gpu.DMABUF) (planeYUV, error) {
	if !d.Format.YUV() {
		return planeYUV{}, nil
	}
	y := d.YUV
	if y.Coefficients == gpu.CoefficientsUnspecified {
		y = gpu.DefaultYUV(d.Size)
		if o.b.driver == nvidiaDriver {
			y.Range = gpu.FullRange
		}
	}
	encoding, err := p.enum(o.b.dev, propColorEncoding, colorEncodings[y.Coefficients])
	if err != nil {
		return planeYUV{}, err
	}
	rng, err := p.enum(o.b.dev, propColorRange, colorRanges[y.Range])
	if err != nil {
		return planeYUV{}, err
	}
	return planeYUV{encoding: encoding, rng: rng, set: true}, nil
}

func (p *plane) enum(dev device, name, value string) (uint64, error) {
	prop, ok := p.props[name]
	if !ok {
		return 0, fmt.Errorf("drm: plane %d has no %s property", p.id, name)
	}
	info, err := dev.PropertyInfo(prop.ID)
	if err != nil {
		return 0, fmt.Errorf("drm: the %s property of plane %d: %w", name, p.id, err)
	}
	v, ok := info.Enums[value]
	if !ok {
		return 0, fmt.Errorf("drm: the %s property of plane %d has no %q", name, p.id, value)
	}
	return v, nil
}

func (o *Output) placeOverlay(p *plane, t overlayTest) {
	r := &o.b.req
	p.set(r, "FB_ID", uint64(t.fb))
	p.set(r, "CRTC_ID", uint64(o.crtc.id))
	p.setRects(r, t.at.Src, t.at.Dst)
	if yuv := t.shape.yuv; yuv.set {
		p.set(r, propColorEncoding, yuv.encoding)
		p.set(r, propColorRange, yuv.rng)
	}
}

func (o *Output) SetOverlays(layers []backend.Overlay) error {
	if len(layers) > len(o.overlays) {
		return fmt.Errorf("drm: %d overlays on %s, which has %d overlay planes", len(layers), o.Name(), len(o.overlays))
	}
	var next overlayUses
	for i, l := range layers {
		if l.Key == nil {
			continue
		}
		t, cf, ok := o.layerTest(i, l)
		if !ok {
			return fmt.Errorf("drm: overlay plane %d of %s cannot show a %v %v buffer at %+v", o.overlays[i].id, o.Name(), l.Buffer.Format, l.Buffer.Modifier, l.At)
		}
		next[i] = &overlayUse{client: cf, test: t, release: l.Release}
	}
	err := o.dropUnsent()
	o.overlayNext = next
	return err
}

func (o *Output) dropUnsent() error {
	var errs []error
	for i, u := range o.overlayNext {
		if u != nil && u != o.overlayShown[i] && u != o.overlayQueued[i] {
			errs = append(errs, u.release())
		}
	}
	o.overlayNext = o.overlayShown
	return errors.Join(errs...)
}

func (o *Output) addOverlay() {
	r := &o.b.req
	for i, p := range o.overlays {
		next := o.overlayNext[i]
		switch {
		case next == o.overlayShown[i]:
		case next != nil:
			o.placeOverlay(p, next.test)
		default:
			p.set(r, "FB_ID", 0)
			p.set(r, "CRTC_ID", 0)
		}
	}
}

func (o *Output) sentOverlay() {
	if o.overlayNext == o.overlayShown {
		return
	}
	o.overlayQueued = o.overlayNext
	for i, u := range o.overlayQueued {
		if u != nil && u != o.overlayShown[i] {
			u.client.shown++
		}
	}
}

func (o *Output) FlipOverlays() (backend.OverlayFlip, error) {
	if !o.overlaysUsable() {
		return backend.OverlaysNotFlipped, nil
	}
	r := &o.b.req
	r.Reset()
	o.addOverlay()
	if err := o.b.dev.Commit(r, planeFlags, uint64(o.crtc.id)); err != nil {
		if refused(err) {
			return backend.OverlaysRefused, o.overlayRefused()
		}
		return backend.OverlaysNotFlipped, fmt.Errorf("drm: flip the overlays of %s: %w", o.Name(), err)
	}
	o.sentOverlay()
	o.inflight = kernelFlip
	return backend.OverlaysFlipped, nil
}

func (o *Output) overlayFlipped() overlayFlip {
	if o.overlayQueued == o.overlayShown {
		return overlayFlip{}
	}
	var errs []error
	for i, old := range o.overlayShown {
		if old != nil && old != o.overlayQueued[i] {
			old.client.leave()
			errs = append(errs, old.release())
		}
	}
	o.overlayShown = o.overlayQueued
	return overlayFlip{err: errors.Join(errs...), changed: true}
}

func (o *Output) dropOverlays() error {
	errs := []error{o.dropUnsent()}
	for i := range o.overlays {
		shown, queued := o.overlayShown[i], o.overlayQueued[i]
		if shown != nil {
			shown.client.leave()
			errs = append(errs, shown.release())
		}
		if queued != nil && queued != shown {
			queued.client.leave()
			errs = append(errs, queued.release())
		}
	}
	o.overlayShown, o.overlayQueued, o.overlayNext = overlayUses{}, overlayUses{}, overlayUses{}
	return errors.Join(errs...)
}

func (o *Output) overlayRefused() error {
	if o.overlayNext == o.overlayShown {
		return nil
	}
	set := o.overlayNext.set()
	if layers := slices.DeleteFunc(slices.Clone(set[:]), func(t overlayTest) bool { return t.fb == 0 }); len(layers) == 1 {
		o.overlayTested.remember(layers[0].shape, layers[0].at, false)
	} else {
		o.overlaySets.remember(set.shapes(), set.placements(), false)
	}
	return o.dropUnsent()
}
