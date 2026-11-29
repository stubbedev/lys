package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/filmgrain"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// fgScratch is the grain and scaling tables dav1d_apply_grain keeps on its
// stack.
type fgScratch struct {
	grainLut [3][filmgrain.GrainHeight + 1]filmgrain.Grain
	scaling  [3][4096]uint8
}

func generateScaling(bitdepth int, wide bool, points [][2]uint8, scaling []uint8) {
	shiftX := 0
	scalingSize := 256
	if wide {
		shiftX = bitdepth - 8
		scalingSize = 1 << bitdepth
	}
	scaling = scaling[:scalingSize]
	num := len(points)
	if num == 0 {
		clear(scaling)
		return
	}
	fill(scaling[:int(points[0][0])<<shiftX], points[0][1])
	for i := 0; i < num-1; i++ {
		bx, by := int(points[i][0]), int(points[i][1])
		ex, ey := int(points[i+1][0]), int(points[i+1][1])
		dx, dy := ex-bx, ey-by
		delta := dy * ((0x10000 + (dx >> 1)) / dx)
		for x, dd := 0, 0x8000; x < dx; x, dd = x+1, dd+delta {
			scaling[(bx+x)<<shiftX] = uint8(by + (dd >> 16))
		}
	}
	n := int(points[num-1][0]) << shiftX
	fill(scaling[n:], points[num-1][1])
	if !wide {
		return
	}
	pad := 1 << shiftX
	rnd := pad >> 1
	for i := 0; i < num-1; i++ {
		bx := int(points[i][0]) << shiftX
		ex := int(points[i+1][0]) << shiftX
		dx := ex - bx
		for x := 0; x < dx; x += pad {
			rng := int(scaling[bx+x+pad]) - int(scaling[bx+x])
			for n, r := 1, rnd; n < pad; n++ {
				r += rng
				scaling[bx+x+n] = uint8(int(scaling[bx+x]) + (r >> shiftX))
			}
		}
	}
}

// applyGrain is dav1d_apply_grain: out becomes in with film grain.
func applyGrain[P levels.Pixel](dsp *dspContext[P], out, in *picture[P]) {
	data := &out.frameHdr.FilmGrain.Data
	bdMax := 1<<out.bpc - 1
	wide := isWide[P]()
	var s fgScratch
	fg := &dsp.fg
	fg.GenerateGrainY(s.grainLut[0][:], data, bdMax)
	if data.NumUVPoints[0] != 0 || data.ChromaScalingFromLuma {
		fg.GenerateGrainUV[in.layout-1](s.grainLut[1][:], s.grainLut[0][:], data, 0, bdMax)
	}
	if data.NumUVPoints[1] != 0 || data.ChromaScalingFromLuma {
		fg.GenerateGrainUV[in.layout-1](s.grainLut[2][:], s.grainLut[0][:], data, 1, bdMax)
	}
	if data.NumYPoints != 0 || data.ChromaScalingFromLuma {
		generateScaling(in.bpc, wide, data.YPoints[:data.NumYPoints], s.scaling[0][:])
	}
	if data.NumUVPoints[0] != 0 {
		generateScaling(in.bpc, wide, data.UVPoints[0][:data.NumUVPoints[0]], s.scaling[1][:])
	}
	if data.NumUVPoints[1] != 0 {
		generateScaling(in.bpc, wide, data.UVPoints[1][:data.NumUVPoints[1]], s.scaling[2][:])
	}
	if data.NumYPoints == 0 {
		copy(out.data[0][:out.h*out.stride[0]], in.data[0])
	}
	ssY := b2i(in.layout == levels.PixelLayoutI420)
	ssX := b2i(in.layout != levels.PixelLayoutI444)
	if in.layout != levels.PixelLayoutI400 && !data.ChromaScalingFromLuma {
		sz := ((out.h + ssY) >> ssY) * out.stride[1]
		if data.NumUVPoints[0] == 0 {
			copy(out.data[1][:sz], in.data[1])
		}
		if data.NumUVPoints[1] == 0 {
			copy(out.data[2][:sz], in.data[2])
		}
	}
	scalingN := 256
	if wide {
		scalingN = 4096
	}
	const bs = filmgrain.BlockSize
	rows := (out.h + bs - 1) / bs
	cpw := (out.w + ssX) >> ssX
	isID := out.seqHdr.Mtrx == levels.MCIdentity
	for row := range rows {
		lumaOff := row * bs * in.stride[0]
		if data.NumYPoints != 0 {
			bh := min(out.h-row*bs, bs)
			fg.Fgy32x32xn(out.data[0][row*bs*out.stride[0]:], in.data[0][lumaOff:], out.stride[0], data, out.w,
				s.scaling[0][:scalingN], s.grainLut[0][:], bh, row, bdMax)
		}
		if data.NumUVPoints[0] == 0 && data.NumUVPoints[1] == 0 && !data.ChromaScalingFromLuma {
			continue
		}
		bh := (min(out.h-row*bs, bs) + ssY) >> ssY
		if out.w&ssX != 0 {
			o := lumaOff
			for range bh {
				in.data[0][o+out.w] = in.data[0][o+out.w-1]
				o += in.stride[0] << ssY
			}
		}
		uvOff := row * bs * out.stride[1] >> ssY
		for pl := range 2 {
			scaling := s.scaling[1+pl][:scalingN]
			if data.ChromaScalingFromLuma {
				scaling = s.scaling[0][:scalingN]
			} else if data.NumUVPoints[pl] == 0 {
				continue
			}
			fg.Fguv32x32xn[in.layout-1](out.data[1+pl][uvOff:], in.data[1+pl][uvOff:], in.stride[1], data, cpw,
				scaling, s.grainLut[1+pl][:], bh, row, in.data[0][lumaOff:], in.stride[0], pl, isID, bdMax)
		}
	}
}
