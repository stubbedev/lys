// Package filmgrain is dav1d 1.5.3's src/filmgrain_tmpl.c: the film grain
// synthesis of AV1, which generates the grain templates from the AV1
// pseudo-random generator and adds scaled grain to the luma and chroma rows
// of a picture, generic over the pixel type.
package filmgrain

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// The grain template's size and the block the grain is applied in.
const (
	GrainWidth  = 82
	GrainHeight = 73
	BlockSize   = 32
)

const (
	subGrainWidth  = 44
	subGrainHeight = 38
)

// Grain is one row of a grain template. dav1d stores its entries as int8 in
// 8-bit pictures, but no value there leaves int8's range, so every bitdepth
// shares int16.
type Grain = [GrainWidth]int16

// GenerateGrainYFunc is dav1d's generate_grain_y_fn: it fills the
// GrainHeight rows of buf with the luma grain template of data.
type GenerateGrainYFunc func(buf []Grain, data *levels.FilmGrainData, bitdepthMax int)

// GenerateGrainUVFunc is dav1d's generate_grain_uv_fn: it fills buf with
// the template of chroma plane uv (0 for U, 1 for V), correlated with the
// luma template bufY.
type GenerateGrainUVFunc func(buf, bufY []Grain, data *levels.FilmGrainData, uv, bitdepthMax int)

// FgyFunc is dav1d's fgy_32x32xn_fn: it adds grain to the bh (at most
// BlockSize) luma rows of a block row rowNum, pw pixels wide, from src to
// dst. scaling has 256 entries for 8-bit pictures and 4096 above; stride is
// in pixels and a multiple of BlockSize.
type FgyFunc[P levels.Pixel] func(dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum, bitdepthMax int)

// FguvFunc is dav1d's fguv_32x32xn_fn: FgyFunc for chroma plane uvPl,
// whose noise depends on the co-located luma rows at luma. isID says the
// picture's matrix coefficients are the identity.
type FguvFunc[P levels.Pixel] func(dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum int, luma []P, lumaStride int,
	uvPl int, isID bool, bitdepthMax int)

// Context is dav1d's Dav1dFilmGrainDSPContext; the chroma functions are
// indexed by layout minus one: 4:2:0, 4:2:2, 4:4:4.
type Context[P levels.Pixel] struct {
	GenerateGrainY  GenerateGrainYFunc
	GenerateGrainUV [3]GenerateGrainUVFunc
	Fgy32x32xn      FgyFunc[P]
	Fguv32x32xn     [3]FguvFunc[P]
}

// Init is dav1d_film_grain_dsp_init.
func Init[P levels.Pixel](c *Context[P]) {
	c.GenerateGrainY = generateGrainY
	c.GenerateGrainUV[levels.PixelLayoutI420-1] = generateGrainUV420
	c.GenerateGrainUV[levels.PixelLayoutI422-1] = generateGrainUV422
	c.GenerateGrainUV[levels.PixelLayoutI444-1] = generateGrainUV444
	c.Fgy32x32xn = fgy32x32xn[P]
	c.Fguv32x32xn[levels.PixelLayoutI420-1] = fguv32x32xn420[P]
	c.Fguv32x32xn[levels.PixelLayoutI422-1] = fguv32x32xn422[P]
	c.Fguv32x32xn[levels.PixelLayoutI444-1] = fguv32x32xn444[P]
}

func getRandomNumber(bits int, state *uint32) int {
	r := *state
	bit := ((r >> 0) ^ (r >> 1) ^ (r >> 3) ^ (r >> 12)) & 1
	*state = (r >> 1) | (bit << 15)
	return int((*state >> (16 - bits)) & (1<<bits - 1))
}

func round2(x int, shift uint) int {
	return (x + (1<<shift)>>1) >> shift
}

func iclip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func bitdepthMin8(bitdepthMax int) int {
	return bits.Len(uint(bitdepthMax)) - 8
}

func grainRange(bitdepthMax int) (int, int) {
	ctr := 128 << bitdepthMin8(bitdepthMax)
	return -ctr, ctr - 1
}

func generateGrainY(buf []Grain, data *levels.FilmGrainData, bitdepthMax int) {
	seed := data.Seed
	shift := uint(4 - bitdepthMin8(bitdepthMax) + data.GrainScaleShift)
	grainMin, grainMax := grainRange(bitdepthMax)

	for y := range GrainHeight {
		for x := range GrainWidth {
			value := getRandomNumber(11, &seed)
			buf[y][x] = int16(round2(int(gaussianSequence[value]), shift))
		}
	}

	const arPad = 3
	arLag := data.ArCoeffLag
	for y := arPad; y < GrainHeight; y++ {
		for x := arPad; x < GrainWidth-arPad; x++ {
			coeff := data.ArCoeffsY[:]
			sum := 0
		lag:
			for dy := -arLag; dy <= 0; dy++ {
				for dx := -arLag; dx <= arLag; dx++ {
					if dx == 0 && dy == 0 {
						break lag
					}
					sum += int(coeff[0]) * int(buf[y+dy][x+dx])
					coeff = coeff[1:]
				}
			}
			grain := int(buf[y][x]) + round2(sum, uint(data.ArCoeffShift))
			buf[y][x] = int16(iclip(grain, grainMin, grainMax))
		}
	}
}

func generateGrainUV(buf, bufY []Grain, data *levels.FilmGrainData, uv, subx, suby, bitdepthMax int) {
	seed := data.Seed
	if uv != 0 {
		seed ^= 0x49d8
	} else {
		seed ^= 0xb524
	}
	shift := uint(4 - bitdepthMin8(bitdepthMax) + data.GrainScaleShift)
	grainMin, grainMax := grainRange(bitdepthMax)

	chromaW, chromaH := GrainWidth, GrainHeight
	if subx != 0 {
		chromaW = subGrainWidth
	}
	if suby != 0 {
		chromaH = subGrainHeight
	}

	for y := range chromaH {
		for x := range chromaW {
			value := getRandomNumber(11, &seed)
			buf[y][x] = int16(round2(int(gaussianSequence[value]), shift))
		}
	}

	const arPad = 3
	arLag := data.ArCoeffLag
	for y := arPad; y < chromaH; y++ {
		for x := arPad; x < chromaW-arPad; x++ {
			coeff := data.ArCoeffsUV[uv][:]
			sum := 0
		lag:
			for dy := -arLag; dy <= 0; dy++ {
				for dx := -arLag; dx <= arLag; dx++ {
					if dx == 0 && dy == 0 {
						if data.NumYPoints == 0 {
							break lag
						}
						luma := 0
						lumaX := ((x - arPad) << subx) + arPad
						lumaY := ((y - arPad) << suby) + arPad
						for i := 0; i <= suby; i++ {
							for j := 0; j <= subx; j++ {
								luma += int(bufY[lumaY+i][lumaX+j])
							}
						}
						luma = round2(luma, uint(subx+suby))
						sum += luma * int(coeff[0])
						break lag
					}
					sum += int(coeff[0]) * int(buf[y+dy][x+dx])
					coeff = coeff[1:]
				}
			}
			grain := int(buf[y][x]) + round2(sum, uint(data.ArCoeffShift))
			buf[y][x] = int16(iclip(grain, grainMin, grainMax))
		}
	}
}

func generateGrainUV420(buf, bufY []Grain, data *levels.FilmGrainData, uv, bitdepthMax int) {
	generateGrainUV(buf, bufY, data, uv, 1, 1, bitdepthMax)
}

func generateGrainUV422(buf, bufY []Grain, data *levels.FilmGrainData, uv, bitdepthMax int) {
	generateGrainUV(buf, bufY, data, uv, 1, 0, bitdepthMax)
}

func generateGrainUV444(buf, bufY []Grain, data *levels.FilmGrainData, uv, bitdepthMax int) {
	generateGrainUV(buf, bufY, data, uv, 0, 0, bitdepthMax)
}

type lutOrigins struct{ x, y [2][2]int }

func newLUTOrigins(offsets *[2][2]int, subx, suby int) lutOrigins {
	var o lutOrigins
	for bx := range 2 {
		for by := range 2 {
			randval := offsets[bx][by]
			o.x[bx][by] = 3 + (2>>subx)*(3+(randval>>4)) + (BlockSize>>subx)*bx
			o.y[bx][by] = 3 + (2>>suby)*(3+(randval&0xF)) + (BlockSize>>suby)*by
		}
	}
	return o
}

func (o *lutOrigins) sample(grainLUT []Grain, bx, by, x, y int) int {
	return int(grainLUT[o.y[bx][by]+y][o.x[bx][by]+x])
}

func rowSeeds(data *levels.FilmGrainData, rowNum int) (seed [2]uint32, rows int) {
	rows = 1
	if data.OverlapFlag && rowNum > 0 {
		rows = 2
	}
	for i := range rows {
		seed[i] = data.Seed
		seed[i] ^= uint32(((rowNum-i)*37+178)&0xFF) << 8
		seed[i] ^= uint32(((rowNum-i)*173)+105) & 0xFF
	}
	return seed, rows
}

var overlapWeights = [2][2]int{{27, 17}, {17, 27}}

func fgy32x32xn[P levels.Pixel](dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum, bitdepthMax int,
) {
	seed, rows := rowSeeds(data, rowNum)
	bdm8 := bitdepthMin8(bitdepthMax)
	grainMin, grainMax := grainRange(bitdepthMax)
	minValue, maxValue := 0, bitdepthMax
	if data.ClipToRestrictedRange {
		minValue, maxValue = 16<<bdm8, 235<<bdm8
	}
	scalingShift := uint(data.ScalingShift)
	noiseRound := (1 << scalingShift) >> 1
	w := &overlapWeights

	var offsets [2][2]int
	for bx := 0; bx < pw; bx += BlockSize {
		bw := min(BlockSize, pw-bx)
		if data.OverlapFlag && bx != 0 {
			for i := range rows {
				offsets[1][i] = offsets[0][i]
			}
		}
		for i := range rows {
			offsets[0][i] = getRandomNumber(8, &seed[i])
		}
		ystart, xstart := 0, 0
		if data.OverlapFlag && rowNum != 0 {
			ystart = min(2, bh)
		}
		if data.OverlapFlag && bx != 0 {
			xstart = min(2, bw)
		}

		addNoise := func(x, y, grain int) {
			i := y*stride + x + bx
			s := int(src[i])
			noise := round2(int(scaling[s])*grain, scalingShift)
			dst[i] = P(iclip(s+noise, minValue, maxValue))
		}

		o := newLUTOrigins(&offsets, 0, 0)
		offx, offy := o.x[0][0], o.y[0][0]
		for y := ystart; y < bh; y++ {
			grain := grainLUT[offy+y][offx+xstart : offx+bw]
			s := src[y*stride+bx+xstart:][:len(grain)]
			d := dst[y*stride+bx+xstart:][:len(grain)]
			for x, g := range grain {
				v := int(s[x])
				noise := (int(scaling[v])*int(g) + noiseRound) >> scalingShift
				d[x] = P(min(max(v+noise, minValue), maxValue))
			}
			for x := range xstart {
				grain := o.sample(grainLUT, 0, 0, x, y)
				old := o.sample(grainLUT, 1, 0, x, y)
				grain = round2(old*w[x][0]+grain*w[x][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
		}

		for y := range ystart {
			for x := xstart; x < bw; x++ {
				grain := o.sample(grainLUT, 0, 0, x, y)
				old := o.sample(grainLUT, 0, 1, x, y)
				grain = round2(old*w[y][0]+grain*w[y][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
			for x := range xstart {
				top := o.sample(grainLUT, 0, 1, x, y)
				old := o.sample(grainLUT, 1, 1, x, y)
				top = round2(old*w[x][0]+top*w[x][1], 5)
				top = iclip(top, grainMin, grainMax)

				grain := o.sample(grainLUT, 0, 0, x, y)
				old = o.sample(grainLUT, 1, 0, x, y)
				grain = round2(old*w[x][0]+grain*w[x][1], 5)
				grain = iclip(grain, grainMin, grainMax)

				grain = round2(top*w[y][0]+grain*w[y][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
		}
	}
}

var overlapWeightsUV = [2][2][2]int{
	{{27, 17}, {17, 27}},
	{{23, 22}},
}

func fguv32x32xn[P levels.Pixel](dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum int, luma []P, lumaStride int,
	uv int, isID bool, sx, sy, bitdepthMax int,
) {
	seed, rows := rowSeeds(data, rowNum)
	bdm8 := bitdepthMin8(bitdepthMax)
	grainMin, grainMax := grainRange(bitdepthMax)
	minValue, maxValue := 0, bitdepthMax
	if data.ClipToRestrictedRange {
		minValue, maxValue = 16<<bdm8, 240<<bdm8
		if isID {
			maxValue = 235 << bdm8
		}
	}
	scalingShift := uint(data.ScalingShift)
	noiseRound := (1 << scalingShift) >> 1
	w := &overlapWeightsUV
	uvLumaMult, uvMult := data.UVLumaMult[uv], data.UVMult[uv]
	uvOffset := data.UVOffset[uv] * (1 << bdm8)

	var offsets [2][2]int
	for bx := 0; bx < pw; bx += BlockSize >> sx {
		bw := min(BlockSize>>sx, pw-bx)
		if data.OverlapFlag && bx != 0 {
			for i := range rows {
				offsets[1][i] = offsets[0][i]
			}
		}
		for i := range rows {
			offsets[0][i] = getRandomNumber(8, &seed[i])
		}
		ystart, xstart := 0, 0
		if data.OverlapFlag && rowNum != 0 {
			ystart = min(2>>sy, bh)
		}
		if data.OverlapFlag && bx != 0 {
			xstart = min(2>>sx, bw)
		}

		addNoise := func(x, y, grain int) {
			lx := (bx + x) << sx
			ly := y << sy
			l := luma[ly*lumaStride+lx:]
			avg := int(l[0])
			if sx != 0 {
				avg = (avg + int(l[1]) + 1) >> 1
			}
			i := y*stride + bx + x
			s := int(src[i])
			val := avg
			if !data.ChromaScalingFromLuma {
				combined := avg*uvLumaMult + s*uvMult
				val = iclip((combined>>6)+uvOffset, 0, bitdepthMax)
			}
			noise := round2(int(scaling[val])*grain, scalingShift)
			dst[i] = P(iclip(s+noise, minValue, maxValue))
		}

		o := newLUTOrigins(&offsets, sx, sy)
		offx, offy := o.x[0][0], o.y[0][0]
		for y := ystart; y < bh; y++ {
			grain := grainLUT[offy+y][offx+xstart : offx+bw]
			s := src[y*stride+bx+xstart:][:len(grain)]
			d := dst[y*stride+bx+xstart:][:len(grain)]
			l := luma[(y<<sy)*lumaStride+(bx+xstart)<<sx:]
			for x, g := range grain {
				var avg int
				if sx != 0 {
					lx := x << 1
					avg = (int(l[lx]) + int(l[lx+1]) + 1) >> 1
				} else {
					avg = int(l[x])
				}
				v := int(s[x])
				val := avg
				if !data.ChromaScalingFromLuma {
					val = min(max((avg*uvLumaMult+v*uvMult)>>6+uvOffset, 0), bitdepthMax)
				}
				noise := (int(scaling[val])*int(g) + noiseRound) >> scalingShift
				d[x] = P(min(max(v+noise, minValue), maxValue))
			}
			for x := range xstart {
				grain := o.sample(grainLUT, 0, 0, x, y)
				old := o.sample(grainLUT, 1, 0, x, y)
				grain = round2(old*w[sx][x][0]+grain*w[sx][x][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
		}

		for y := range ystart {
			for x := xstart; x < bw; x++ {
				grain := o.sample(grainLUT, 0, 0, x, y)
				old := o.sample(grainLUT, 0, 1, x, y)
				grain = round2(old*w[sy][y][0]+grain*w[sy][y][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
			for x := range xstart {
				top := o.sample(grainLUT, 0, 1, x, y)
				old := o.sample(grainLUT, 1, 1, x, y)
				top = round2(old*w[sx][x][0]+top*w[sx][x][1], 5)
				top = iclip(top, grainMin, grainMax)

				grain := o.sample(grainLUT, 0, 0, x, y)
				old = o.sample(grainLUT, 1, 0, x, y)
				grain = round2(old*w[sx][x][0]+grain*w[sx][x][1], 5)
				grain = iclip(grain, grainMin, grainMax)

				grain = round2(top*w[sy][y][0]+grain*w[sy][y][1], 5)
				addNoise(x, y, iclip(grain, grainMin, grainMax))
			}
		}
	}
}

func fguv32x32xn420[P levels.Pixel](dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum int, luma []P, lumaStride int,
	uvPl int, isID bool, bitdepthMax int,
) {
	fguv32x32xn(dst, src, stride, data, pw, scaling, grainLUT, bh, rowNum, luma, lumaStride, uvPl, isID, 1, 1, bitdepthMax)
}

func fguv32x32xn422[P levels.Pixel](dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum int, luma []P, lumaStride int,
	uvPl int, isID bool, bitdepthMax int,
) {
	fguv32x32xn(dst, src, stride, data, pw, scaling, grainLUT, bh, rowNum, luma, lumaStride, uvPl, isID, 1, 0, bitdepthMax)
}

func fguv32x32xn444[P levels.Pixel](dst, src []P, stride int, data *levels.FilmGrainData, pw int,
	scaling []uint8, grainLUT []Grain, bh, rowNum int, luma []P, lumaStride int,
	uvPl int, isID bool, bitdepthMax int,
) {
	fguv32x32xn(dst, src, stride, data, pw, scaling, grainLUT, bh, rowNum, luma, lumaStride, uvPl, isID, 0, 0, bitdepthMax)
}
