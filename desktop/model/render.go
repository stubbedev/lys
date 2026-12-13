package model

import (
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/parallel"
	"github.com/stubbedev/lys/lib/third_party/gomath"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// The view a model is drawn in: seen from in front, to the right and
// above, through a lens of fieldOfView degrees, framed with a margin of
// that share of the long side, each pixel the mean of samples x samples
// samples.
const (
	viewAzimuth   = 30
	viewElevation = 25
	fieldOfView   = 30
	frameMargin   = 0.04
	samples       = 2
)

// The light a model is drawn in, in the camera's space (x right, y up,
// z ahead): an even ambient share, a key light from the upper left
// behind the camera and a weaker fill from the right.
var (
	ambientLight = 0.3
	keyLight     = vec3{-0.45, 0.65, -0.6}.normalized()
	keyShare     = 0.7
	fillLight    = vec3{0.7, 0.05, -0.7}.normalized()
	fillShare    = 0.2
)

// Render draws m framed whole as view turns the camera about it, its
// longer side longSide pixels, on a transparent ground: z-buffered, each
// triangle lit by its normals smoothly where its vertices have them,
// else flat by its own, in its material's colour times its vertices'
// and its texture's, from either side.
func Render(m *Mesh, longSide int, view dochelper.ModelView) (*image.NRGBA, error) {
	if longSide < 1 {
		return nil, fmt.Errorf("model: drawing at %d pixels", longSide)
	}
	cam, err := frame(m, longSide, view)
	if err != nil {
		return nil, err
	}
	sw, sh := cam.size.X*samples, cam.size.Y*samples
	c := &canvas{w: sw, h: sh, depth: make([]float32, sw*sh), color: make([]uint32, sw*sh)}
	seen := make([]screenVertex, len(m.pos))
	for i := range m.pos {
		seen[i] = cam.screen(m, i)
	}
	bands := c.bin(m, seen)
	parallel.Each(len(bands), func() func(int) {
		return func(b int) {
			lo := b * bandRows
			for _, t := range bands[b] {
				c.draw(m, cam, seen, m.tris[t], lo, min(lo+bandRows, sh)-1)
			}
		}
	})
	return c.resolve(cam.size), nil
}

// bandRows are the rows of samples one goroutine draws at a time.
const bandRows = 32

// bin is, for each band of bandRows rows of samples, the triangles of m
// that reach it, in order, so each band draws as the whole would.
func (c *canvas) bin(m *Mesh, seen []screenVertex) [][]uint32 {
	bands := make([][]uint32, (c.h+bandRows-1)/bandRows)
	for i, t := range m.tris {
		a, b, d := seen[t.v[0]].y, seen[t.v[1]].y, seen[t.v[2]].y
		lo, hi := c.span(min(a, b, d), max(a, b, d), c.h)
		for band := lo / bandRows; band <= hi/bandRows; band++ {
			bands[band] = append(bands[band], uint32(i))
		}
	}
	return bands
}

// camera is where a model is seen from: its eye, its axes in the
// model's space (up fixed so the model's up is the camera's), how
// projected points map to samples, and the picture's size.
type camera struct {
	upFix              xform
	eye                vec3
	right, up, forward vec3
	scale, ox, oy      float64
	size               image.Point
	key, fill          vec3
}

// maxElevation is the furthest above or below its middle the camera
// looks at a model from, in degrees: short of straight down, where the
// camera's up would be lost.
const maxElevation = 89

// frame is the camera that frames m whole in a picture whose longer side
// is longSide pixels, view's yaw turning it about the model's up axis
// from viewAzimuth and its pitch raising it from viewElevation, within
// maxElevation.
func frame(m *Mesh, longSide int, view dochelper.ModelView) (camera, error) {
	c := camera{upFix: identity}
	if m.up == ZUp {
		c.upFix = turn(0, -90)
	}
	lo, hi := vec3{math.Inf(1), math.Inf(1), math.Inf(1)}, vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.pos {
		q := c.upFix.point(v64(p))
		for k := range 3 {
			lo[k], hi[k] = math.Min(lo[k], q[k]), math.Max(hi[k], q[k])
		}
	}
	center := lo.add(hi).scale(0.5)
	var radius float64
	for _, p := range m.pos {
		radius = math.Max(radius, c.upFix.point(v64(p)).sub(center).length())
	}
	if radius == 0 || math.IsInf(radius, 0) || math.IsNaN(radius) {
		return c, fmt.Errorf("%w: a model of no extent", ErrEmpty)
	}
	elevation := math.Max(-maxElevation, math.Min(maxElevation, viewElevation+view.Pitch))
	az, el := math.Mod(viewAzimuth+view.Yaw, 360)*math.Pi/180, elevation*math.Pi/180
	sinAz, cosAz := gomath.Sincos(az)
	sinEl, cosEl := gomath.Sincos(el)
	toEye := vec3{sinAz * cosEl, sinEl, cosAz * cosEl}
	c.eye = center.add(toEye.scale(radius / gomath.Sin(fieldOfView*math.Pi/360)))
	c.forward = toEye.scale(-1)
	c.right = c.forward.cross(vec3{0, 1, 0}).normalized()
	c.up = c.right.cross(c.forward)
	c.key, c.fill = c.toModel(keyLight), c.toModel(fillLight)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range m.pos {
		x, y, _ := c.project(v64(p))
		minX, maxX, minY, maxY = math.Min(minX, x), math.Max(maxX, x), math.Min(minY, y), math.Max(maxY, y)
	}
	w, h := maxX-minX, maxY-minY
	if !(math.Max(w, h) > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) {
		return c, fmt.Errorf("%w: a model seen as a point", ErrEmpty)
	}
	long := float64(longSide)
	c.scale = long * (1 - 2*frameMargin) / math.Max(w, h)
	c.size = image.Pt(max(int(float64(w*c.scale)+float64(2*frameMargin*long)+0.5), longSide/8, 1), max(int(float64(h*c.scale)+float64(2*frameMargin*long)+0.5), longSide/8, 1))
	c.size = image.Pt(min(c.size.X, longSide), min(c.size.Y, longSide))
	c.ox = float64((float64(c.size.X)-float64(w*c.scale))/2) - float64(minX*c.scale)
	c.oy = float64((float64(c.size.Y)-float64(h*c.scale))/2) - float64(minY*c.scale)
	return c, nil
}

// toModel is the direction d of the camera's space in the model's.
func (c camera) toModel(d vec3) vec3 {
	return c.right.scale(d[0]).add(c.up.scale(d[1])).add(c.forward.scale(d[2]))
}

// project is p seen through the lens, x and y over the distance ahead,
// and that distance.
func (c camera) project(p vec3) (x, y, z float64) {
	d := c.upFix.point(p).sub(c.eye)
	z = d.dot(c.forward)
	return d.dot(c.right) / z, d.dot(c.up) / z, z
}

// subBits are the fractional bits of a sample position.
const subBits = 8

// canvas is the samples a model is drawn into: each one's nearness (one
// over its distance, 0 for none drawn) and its sRGB colour.
type canvas struct {
	w, h  int
	depth []float32
	color []uint32
}

// screenVertex is a vertex as the camera sees it: its position in
// samples, fixed point, its nearness, and its normal with the model's up
// fixed.
type screenVertex struct {
	x, y int64
	invZ float64
	n    [3]float32
}

// screen is m's vertex i as the camera sees it.
func (c camera) screen(m *Mesh, i int) screenVertex {
	x, y, z := c.project(v64(m.pos[i]))
	return screenVertex{
		x:    int64(math.Round((float64(x*c.scale) + c.ox) * samples * (1 << subBits))),
		y:    int64(math.Round((float64(c.size.Y) - (float64(y*c.scale) + c.oy)) * samples * (1 << subBits))),
		invZ: 1 / z,
		n:    f32(c.upFix.normal(v64(m.normal[i]))),
	}
}

// corner is a triangle's corner as drawn: its vertex as seen, and what
// it carries.
type corner struct {
	screenVertex
	n   vec3
	col rgb
	uv  [2]float32
}

// draw draws the triangle t of m, its vertices as seen, in the rows of
// samples from rowLo to rowHi.
func (c *canvas) draw(m *Mesh, cam camera, seen []screenVertex, t triangle, rowLo, rowHi int) {
	var cs [3]corner
	smooth := true
	for i, v := range t.v {
		cs[i] = corner{screenVertex: seen[v], n: v64(seen[v].n), col: m.color[v], uv: m.uv[v]}
		smooth = smooth && cs[i].n != (vec3{})
	}
	area := edge(cs[0], cs[1], cs[2].x, cs[2].y)
	if area == 0 {
		return
	}
	if area < 0 {
		cs[1], cs[2], area = cs[2], cs[1], -area
	}
	p0 := cam.upFix.point(v64(m.pos[t.v[0]]))
	face := cam.upFix.point(v64(m.pos[t.v[1]])).sub(p0).cross(cam.upFix.point(v64(m.pos[t.v[2]])).sub(p0)).normalized()
	toEye := cam.eye.sub(p0)
	mat := m.mats[t.mat]
	var tex *image.NRGBA
	if mat.texture >= 0 {
		tex = m.textures[mat.texture]
	}
	minX, maxX := c.span(min(cs[0].x, cs[1].x, cs[2].x), max(cs[0].x, cs[1].x, cs[2].x), c.w)
	minY, maxY := c.span(min(cs[0].y, cs[1].y, cs[2].y), max(cs[0].y, cs[1].y, cs[2].y), c.h)
	minY, maxY = max(minY, rowLo), min(maxY, rowHi)
	for sy := minY; sy <= maxY; sy++ {
		py := int64(sy)<<subBits + 1<<(subBits-1)
		for sx := minX; sx <= maxX; sx++ {
			px := int64(sx)<<subBits + 1<<(subBits-1)
			w0, w1, w2 := edge(cs[1], cs[2], px, py), edge(cs[2], cs[0], px, py), edge(cs[0], cs[1], px, py)
			if !inside(w0, cs[1], cs[2]) || !inside(w1, cs[2], cs[0]) || !inside(w2, cs[0], cs[1]) {
				continue
			}
			b := [3]float64{float64(w0) / float64(area), float64(w1) / float64(area), float64(w2) / float64(area)}
			invZ := float64(b[0]*cs[0].invZ) + float64(b[1]*cs[1].invZ) + float64(b[2]*cs[2].invZ)
			i := sy*c.w + sx
			if float32(invZ) <= c.depth[i] {
				continue
			}
			c.depth[i] = float32(invZ)
			for k := range b {
				b[k] *= cs[k].invZ / invZ
			}
			n := face
			if smooth {
				n = cs[0].n.scale(b[0]).add(cs[1].n.scale(b[1])).add(cs[2].n.scale(b[2])).normalized()
			}
			if n.dot(toEye) < 0 {
				n = n.scale(-1)
			}
			light := ambientLight + float64(keyShare*math.Max(0, n.dot(cam.key))) + float64(fillShare*math.Max(0, n.dot(cam.fill)))
			col := mat.color
			for k := range 3 {
				col[k] *= float32(float32(b[0])*cs[0].col[k]) + float32(float32(b[1])*cs[1].col[k]) + float32(float32(b[2])*cs[2].col[k])
			}
			if tex != nil {
				u := float64(float64(cs[0].uv[0])*b[0]) + float64(float64(cs[1].uv[0])*b[1]) + float64(float64(cs[2].uv[0])*b[2])
				v := float64(float64(cs[0].uv[1])*b[0]) + float64(float64(cs[1].uv[1])*b[1]) + float64(float64(cs[2].uv[1])*b[2])
				s := sample(tex, u, v)
				for k := range 3 {
					col[k] *= s[k]
				}
			}
			c.color[i] = 0xff000000 | uint32(encode(float64(col[0])*light))<<16 | uint32(encode(float64(col[1])*light))<<8 | uint32(encode(float64(col[2])*light))
		}
	}
}

// span is the samples from lo to hi, fixed point, within 0 to n-1.
func (c *canvas) span(lo, hi int64, n int) (int, int) {
	return int(max(lo>>subBits, 0)), int(min(hi>>subBits, int64(n-1)))
}

// edge is twice the signed area of the triangle a, b, p.
func edge(a, b corner, px, py int64) int64 {
	return (b.x-a.x)*(py-a.y) - (b.y-a.y)*(px-a.x)
}

// inside reports whether a sample of edge value w lies within the edge
// from a to b: within, or on it where it is a top or left edge, so a
// sample on an edge two triangles share is drawn once.
func inside(w int64, a, b corner) bool {
	if w != 0 {
		return w > 0
	}
	dy, dx := b.y-a.y, b.x-a.x
	return dy < 0 || (dy == 0 && dx > 0)
}

// resolve is the picture of size the samples make: each pixel the mean
// of its samples drawn, as opaque as the share of them drawn.
func (c *canvas) resolve(size image.Point) *image.NRGBA {
	img := image.NewNRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			var r, g, b, n uint32
			for dy := range samples {
				row := (y*samples + dy) * c.w
				for dx := range samples {
					s := c.color[row+x*samples+dx]
					if s == 0 {
						continue
					}
					r, g, b, n = r+s>>16&0xff, g+s>>8&0xff, b+s&0xff, n+1
				}
			}
			if n == 0 {
				continue
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2] = uint8((r+n/2)/n), uint8((g+n/2)/n), uint8((b+n/2)/n) //nolint:gosec // a mean of bytes
			img.Pix[o+3] = uint8((n*255 + samples*samples/2) / (samples * samples))
		}
	}
	return img
}

// encodeTable is linear light to sRGB, by a 12-bit index.
var encodeTable = func() [4096]uint8 {
	var t [4096]uint8
	for i := range t {
		v := float64(i) / 4095
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = float64(1.055*gomath.Pow(v, 1/2.4)) - 0.055
		}
		t[i] = uint8(math.Round(v * 255))
	}
	return t
}()

// encode is the linear value v as an sRGB byte, clamped.
func encode(v float64) uint8 {
	switch {
	case !(v > 0):
		return 0
	case v >= 1:
		return 255
	}
	return encodeTable[int(float64(v*4095)+0.5)]
}

// decodeTable is an sRGB byte as linear light.
var decodeTable = func() [256]float32 {
	var t [256]float32
	for i := range t {
		t[i] = srgbToLinear(float64(i) / 255)
	}
	return t
}()

// sample is tex at the texture coordinate u, v (0, 0 its top left),
// repeated past its edges, filtered bilinearly, as linear light.
func sample(tex *image.NRGBA, u, v float64) rgb {
	w, h := tex.Rect.Dx(), tex.Rect.Dy()
	x := float64((u-math.Floor(u))*float64(w)) - 0.5
	y := float64((v-math.Floor(v))*float64(h)) - 0.5
	if math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0) {
		return white
	}
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := float32(x-x0), float32(y-y0)
	ix, iy := int(x0), int(y0)
	at := func(px, py int) rgb {
		px, py = (px%w+w)%w, (py%h+h)%h
		o := tex.PixOffset(px, py)
		return rgb{decodeTable[tex.Pix[o]], decodeTable[tex.Pix[o+1]], decodeTable[tex.Pix[o+2]]}
	}
	a, b, c, d := at(ix, iy), at(ix+1, iy), at(ix, iy+1), at(ix+1, iy+1)
	var out rgb
	for k := range out {
		top := a[k] + float32((b[k]-a[k])*fx)
		bottom := c[k] + float32((d[k]-c[k])*fx)
		out[k] = top + float32((bottom-top)*fy)
	}
	return out
}
