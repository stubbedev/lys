package vp6

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
)

var errTruncated = errors.New("truncated")

// resize makes room for frames of the key's size.
func (d *Decoder) resize(key vp6head.Key) {
	if f := d.frames[0]; f != nil && f[0].width == key.Width && f[0].height == key.Height {
		return
	}
	for i := range d.frames {
		d.frames[i] = newFrame(key.Width, key.Height, d.flavour == vp6head.BottomUp)
	}
	d.golden, d.previous = nil, nil
	columns, rows := key.Width/macroblockSize, key.Height/macroblockSize
	d.motions = newMotionField(columns, rows)
	d.dcs = newDCField(columns)
}

// spare is a frame that is not a reference.
func (d *Decoder) spare() *frame {
	for _, f := range d.frames {
		if f != d.golden && f != d.previous {
			return f
		}
	}
	panic("vp6: three frames for two references")
}

// readHeader reads the coded part of the header (section 9): whether the
// frame becomes the golden one, and whether its coefficients are Huffman
// codes.
func (s *state) readHeader(r *boolReader, head *vp6head.Head) (refresh, huffman bool) {
	const scalingBits = 2
	key := head.Key
	p := &s.predictor
	p.limit = filterLimits[head.Quantizer]
	advanced := key.Profile == vp6head.Advanced
	filters := advanced
	if head.Keyframe {
		r.number(scalingBits)
		refresh = true
		*p = predictor{limit: p.limit, taps: int32(len(bicubic)) - 1}
	} else {
		refresh = r.flag()
		p.deblock = false
		if advanced {
			if p.deblock = r.flag(); p.deblock {
				r.flag()
			}
			filters = key.Version == vp6head.VP62 && r.flag()
		}
	}
	if filters {
		p.readFilter(r, key.Version)
	}
	return refresh, r.flag()
}

// longestVector is the longest component of a vector that the bicubic
// filter is chosen for where a frame sets no bound (section 11.4).
const longestVector = (127>>1 + 1) << 2

// readFilter reads how blocks are interpolated.
func (p *predictor) readFilter(r *boolReader, version vp6head.Version) {
	if r.flag() {
		p.interpolation = chosen
		p.variance = r.number(5)
		if version != vp6head.VP62 {
			p.variance <<= 5
		}
		p.longest = longestVector
		if n := r.number(3); n > 0 {
			p.longest = 2 << n
		}
	} else {
		p.interpolation = bilinearOnly
		if r.flag() {
			p.interpolation = bicubicOnly
		}
	}
	if version == vp6head.VP62 {
		p.taps = r.number(4)
	}
}

// frame decodes the frame of head into f, and reports whether it becomes
// the golden one.
func (d *Decoder) frame(f *frame, head *vp6head.Head) (refresh bool, err error) {
	d.next = d.state
	d.first = newBoolReader(head.First)
	r := &d.first
	refresh, huffman := d.next.readHeader(r, head)
	if huffman && head.Second == nil {
		return false, errors.New("coefficients in Huffman codes without a partition of their own")
	}
	if head.Keyframe {
		d.next.modes, d.next.vectors = baselineModes, defaultVectors
	} else {
		r.readModeUpdates(&d.next.modes)
		r.readVectorUpdates(&d.next.vectors)
		for a := range d.trees {
			for m := range d.trees[a] {
				d.trees[a][m].set(&d.next.modes[a], mode(m))
			}
		}
	}
	model := &d.next.coefficients
	model.readUpdates(r, head.Keyframe)
	if r.overrun() {
		return false, fmt.Errorf("the header past its partition of %d bytes: %w", len(head.First), errTruncated)
	}
	m := macroblocks{
		d: d, f: f, r: r, keyframe: head.Keyframe,
		scan:       model.scan(),
		quantizers: [2]int32{dcQuantizers[head.Quantizer], acQuantizers[head.Quantizer]},
	}
	if huffman {
		m.huffman = &d.huffman
		m.huffman.reset(head.Second, model)
	} else {
		if head.Second != nil {
			d.second = newBoolReader(head.Second)
			r = &d.second
		}
		d.bool = boolCoefficients{r: r, model: model, dc: model.dcContexts()}
	}
	if err := m.decode(); err != nil {
		d.coeffs = coefficients{}
		return false, err
	}
	return refresh, nil
}
