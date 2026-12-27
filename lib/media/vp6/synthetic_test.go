package vp6

import (
	"math/rand/v2"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
)

// stream is a made up video: what its frames may use.
type stream struct {
	name          string
	seed          uint64
	columns, rows int
	frames        int
	version       vp6head.Version
	profile       vp6head.Profile
	separate      bool
	huffman       bool
	deblock       bool
	// updates is how many in 256 of the probabilities each frame changes.
	updates int
	// reach is how far from a macroblock its vectors point.
	reach int32
	// calm is how many in 256 blocks have no coefficients.
	calm int
	// digest is the SHA-256 of its pictures' planes.
	digest string
}

// packets codes the stream, every frame drawn from its seed.
func (s *stream) packets() [][]byte {
	random := rand.New(rand.NewPCG(s.seed, 6))
	e := encoder{random: random}
	key := vp6head.Key{Version: s.version, Profile: s.profile, Width: s.columns * macroblockSize, Height: s.rows * macroblockSize}
	var packets [][]byte
	for n := range s.frames {
		quantizer := uint8(random.IntN(64))
		p := framePlan{
			head:     vp6head.Head{Keyframe: n == 0 || random.IntN(24) == 0, Quantizer: quantizer, Key: key},
			separate: s.separate, huffman: s.huffman,
			refresh:       random.IntN(4) == 0,
			refilter:      random.IntN(2) == 0,
			interpolation: interpolation(random.IntN(4)),
			variance:      random.Int32N(32),
			longest:       1 + random.Int32N(7),
			taps:          random.Int32N(16),
			deblock:       s.deblock && random.IntN(3) > 0,
			updates:       s.updates,
		}
		p.interpolation = min(p.interpolation, chosen)
		p.plan = func(int, int) macroblockPlan { return s.macroblock(random, quantizer) }
		packets = append(packets, e.frame(&p))
	}
	return packets
}

func (s *stream) macroblock(random *rand.Rand, quantizer uint8) macroblockPlan {
	p := macroblockPlan{mode: mode(random.IntN(modes))}
	for n := range p.four {
		p.four[n] = [4]mode{interZero, interNew, interNearest, interNear}[random.IntN(4)]
		p.vectors[n] = s.vector(random)
	}
	for n := range p.blocks {
		// The DC of a flat block of 0 is -1024/quantizer, of one of 255
		// it is 1016/quantizer.
		b := &p.blocks[n]
		if random.IntN(256) < s.calm {
			continue
		}
		b.dc = scaled(random, 700, dcQuantizers[quantizer])
		b.runOut = random.IntN(16) == 0
		for range random.IntN(1 << random.IntN(5)) {
			at := 1 + random.IntN(1<<(1+random.IntN(6))-1)
			b.ac[at] = scaled(random, 200, acQuantizers[quantizer])
			if random.IntN(200) == 0 {
				b.ac[at] = scaled(random, 8000, acQuantizers[quantizer])
			}
		}
	}
	return p
}

// scaled is a random level of up to most once multiplied by quantizer, or
// a small one.
func scaled(random *rand.Rand, most, quantizer int32) int32 {
	bound := max(1, most/quantizer) >> random.IntN(6)
	return random.Int32N(2*bound+1) - bound
}

func (s *stream) vector(random *rand.Rand) vector {
	reach := max(1, s.reach>>random.IntN(6))
	v := vector{random.Int32N(2*reach+1) - reach, random.Int32N(2*reach+1) - reach}
	switch random.IntN(5) {
	case 0:
		v.x &^= 3
	case 1:
		v.y &^= 3
	case 2:
		v.x, v.y = v.x&^3, v.y&^3
	}
	return v
}

// flash is packets as an FLV file, of flavour Flash or FlashAlpha.
func flash(flavour vp6head.Flavour, packets [][]byte) []byte {
	const (
		headerSize = 9
		videoTag   = 9
		keyframe   = 1 << 4
		inter      = 2 << 4
		interval   = 40
	)
	codec := map[vp6head.Flavour]byte{vp6head.Flash: 4, vp6head.FlashAlpha: 5}[flavour]
	file := []byte{'F', 'L', 'V', 1, 1, 0, 0, 0, headerSize, 0, 0, 0, 0}
	for n, p := range packets {
		kind := byte(inter)
		if flavour.IsKeyframeStart(p) {
			kind = keyframe
		}
		size, at := len(p)+2, n*interval
		file = append(file, videoTag, byte(size>>16), byte(size>>8), byte(size), byte(at>>16), byte(at>>8), byte(at), byte(at>>24), 0, 0, 0)
		file = append(file, kind|codec, 0)
		file = append(file, p...)
		size += 11
		file = append(file, byte(size>>24), byte(size>>16), byte(size>>8), byte(size))
	}
	return file
}
