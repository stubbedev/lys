// Package model reads 3D models and draws them: Wavefront OBJ with its
// MTL materials, STL, PLY, glTF 2.0, USD (USDA or USDC, the stage its
// layers compose), alone or in a USDZ archive, COLLADA and Alembic
// (its Ogawa container), drawn
// z-buffered and lit from a camera that frames the whole model. It parses untrusted input, so only lys-docthumb links it
// (dochelper.ModelFormat): never link it into a long-running process.
// Each reader is pure Go, reads only within the bytes it is given, and
// holds no more vertices, triangles and texture pixels than its limits.
package model

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// ErrDamaged is a model whose bytes do not hold what they say,
// ErrUnsupported one in a form of its format the package does not read,
// ErrTooLarge one past the package's limits, and ErrEmpty one that
// holds nothing to draw.
var (
	ErrDamaged     = errors.New("model: damaged")
	ErrUnsupported = errors.New("model: a form of its format that is not read")
	ErrTooLarge    = errors.New("model: past the limits of what is drawn")
	ErrEmpty       = errors.New("model: nothing to draw")
)

// The limits of a model: the bytes of the files it is read from, all
// together, its vertices, its triangles and the pixels of its textures,
// all together.
const (
	MaxInputBytes    = 1 << 30
	MaxVertices      = 1 << 23
	MaxTriangles     = 1 << 23
	MaxTexturePixels = 1 << 26
)

// Files reads a file a model names beside it (an OBJ's MTL library, a
// glTF's buffers, a texture), by a slash-separated path relative to
// the model's own: an fs.ErrNotExist error for one it does not have.
type Files func(name string) ([]byte, error)

// NoFiles is Files for a model read alone.
func NoFiles(name string) ([]byte, error) {
	return nil, fmt.Errorf("model: %s: %w", name, errNoFile)
}

var errNoFile = errors.New("no file beside the model")

// limits are what a model may hold: as the package's Max constants
// say, but in tests.
type limits struct {
	input                       int64
	vertices, triangles, texels int
}

// defaultLimits are the package's.
var defaultLimits = limits{input: MaxInputBytes, vertices: MaxVertices, triangles: MaxTriangles, texels: MaxTexturePixels}

// Read reads the model data holds, of format f, the files it names
// read through files.
func Read(f dochelper.ModelFormat, data []byte, files Files) (*Mesh, error) {
	return readWithin(f, data, files, defaultLimits)
}

// readWithin is Read within lim.
func readWithin(f dochelper.ModelFormat, data []byte, files Files, lim limits) (*Mesh, error) {
	r := &reader{files: files, read: int64(len(data)), m: Mesh{lim: lim}}
	if r.read > lim.input {
		return nil, fmt.Errorf("%w: %d bytes", ErrTooLarge, r.read)
	}
	var err error
	switch f {
	case dochelper.OBJ:
		err = r.obj(data)
	case dochelper.STL:
		err = r.stl(data)
	case dochelper.PLY:
		err = r.ply(data)
	case dochelper.GLTF:
		err = r.gltf(data)
	case dochelper.USD:
		err = r.usd(data, "")
	case dochelper.USDZ:
		err = r.usdz(data)
	case dochelper.DAE:
		err = r.dae(data)
	case dochelper.ABC:
		err = r.abc(data)
	default:
		err = fmt.Errorf("%w: %v", ErrUnsupported, f)
	}
	if err != nil {
		return nil, fmt.Errorf("model: reading %v: %w", f, err)
	}
	if len(r.m.tris) == 0 {
		return nil, fmt.Errorf("model: reading %v: %w", f, ErrEmpty)
	}
	return &r.m, nil
}

// reader is a model being read: the mesh it builds, where it reads the
// files the model names, and the bytes read so far.
type reader struct {
	m     Mesh
	files Files
	read  int64
}

// file reads the file name beside the model, within what is left of
// the bytes it may read.
func (r *reader) file(name string) ([]byte, error) { return r.fileFrom(r.files, name) }

// fileFrom reads the file name through files, within what is left of
// the bytes the model may read.
func (r *reader) fileFrom(files Files, name string) ([]byte, error) {
	data, err := files(name)
	if err != nil {
		return nil, err
	}
	r.read += int64(len(data))
	if r.read > r.m.lim.input {
		return nil, fmt.Errorf("%w: %s takes the files read past %d bytes", ErrTooLarge, name, r.m.lim.input)
	}
	return data, nil
}

// Axis is the axis a model holds up.
type Axis uint8

// The axes a model holds up: Y (OBJ, PLY, glTF, USD by default) and Z
// (STL, USD that says so).
const (
	YUp Axis = iota
	ZUp
)

// vec3 is a point or a direction.
type vec3 [3]float64

func (a vec3) add(b vec3) vec3      { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a vec3) sub(b vec3) vec3      { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a vec3) scale(s float64) vec3 { return vec3{a[0] * s, a[1] * s, a[2] * s} }
func (a vec3) dot(b vec3) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}

func (a vec3) cross(b vec3) vec3 {
	return vec3{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}
func (a vec3) length() float64 { return math.Sqrt(a.dot(a)) }

// normalized is a scaled to unit length, the zero vector for one of no
// length.
func (a vec3) normalized() vec3 {
	l := a.length()
	if l == 0 || math.IsNaN(l) || math.IsInf(l, 0) {
		return vec3{}
	}
	return a.scale(1 / l)
}

func (a vec3) finite() bool {
	for _, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// rgb is a linear colour.
type rgb [3]float32

// white is the colour of a vertex or material that names none.
var white = rgb{1, 1, 1}

// defaultGrey is the colour of a model that names no colour at all.
var defaultGrey = rgb{0.6, 0.6, 0.6}

// Mesh is a model read: its vertices, each a position, a normal (zero
// for none, where its triangle is lit flat), a linear colour and a
// texture coordinate (its texture's top left at 0,0), its triangles,
// each three vertices and a material, the materials, each a linear
// colour and a texture (-1 for none), the textures, and the axis it
// holds up, and what of it is drawn without what it names (a texture
// that does not read). Every index a triangle or material holds is
// within what it indexes.
type Mesh struct {
	pos      [][3]float32
	normal   [][3]float32
	color    []rgb
	uv       [][2]float32
	tris     []triangle
	mats     []material
	textures []*image.NRGBA
	texels   int
	up       Axis
	left     []error
	lim      limits
}

// Triangles is how many triangles the mesh holds.
func (m *Mesh) Triangles() int { return len(m.tris) }

// LeftOut is why parts of the model are drawn without what they name:
// a texture that does not read is drawn in its material's colour.
func (m *Mesh) LeftOut() []error { return m.left }

type triangle struct {
	v   [3]uint32
	mat uint32
}

type material struct {
	color   rgb
	texture int32
}

// attribs are what a vertex carries: its position, its normal (zero for
// none), its colour and its texture coordinates.
type attribs struct {
	pos, normal vec3
	color       rgb
	uv          [2]float32
}

// vertex adds the vertex a, its position and normal turned by xf, and
// is its index; a position that is not finite is damage.
func (m *Mesh) vertex(xf xform, a attribs) (uint32, error) {
	p, n := a.pos, a.normal
	if len(m.pos) >= m.lim.vertices {
		return 0, fmt.Errorf("%w: more than %d vertices", ErrTooLarge, m.lim.vertices)
	}
	if !p.finite() {
		return 0, fmt.Errorf("%w: a vertex at %v", ErrDamaged, p)
	}
	p, n = xf.point(p), xf.normal(n)
	if !p.finite() {
		return 0, fmt.Errorf("%w: a vertex moved to %v", ErrDamaged, p)
	}
	if !n.finite() {
		n = vec3{}
	}
	m.pos = append(m.pos, f32(p))
	m.normal = append(m.normal, f32(n))
	m.color = append(m.color, a.color)
	m.uv = append(m.uv, a.uv)
	return uint32(len(m.pos) - 1), nil //nolint:gosec // below MaxVertices
}

func f32(v vec3) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }

// triangle adds the triangle of the vertices a, b and c, of material
// mat, which the mesh holds.
func (m *Mesh) triangle(a, b, c, mat uint32) error {
	if len(m.tris) >= m.lim.triangles {
		return fmt.Errorf("%w: more than %d triangles", ErrTooLarge, m.lim.triangles)
	}
	n := uint32(len(m.pos)) //nolint:gosec // below MaxVertices
	if a >= n || b >= n || c >= n || int(mat) >= len(m.mats) {
		return fmt.Errorf("%w: a triangle of vertices %d, %d, %d and material %d, of %d and %d", ErrDamaged, a, b, c, mat, n, len(m.mats))
	}
	m.tris = append(m.tris, triangle{v: [3]uint32{a, b, c}, mat: mat})
	return nil
}

// polygon adds the polygon of the vertices vs as a fan of triangles.
func (m *Mesh) polygon(vs []uint32, mat uint32) error {
	for i := 2; i < len(vs); i++ {
		if err := m.triangle(vs[0], vs[i-1], vs[i], mat); err != nil {
			return err
		}
	}
	return nil
}

// material adds a material of the linear colour c and texture tex (-1
// for none), and is its index.
func (m *Mesh) material(c rgb, tex int32) uint32 {
	m.mats = append(m.mats, material{color: c, texture: tex})
	return uint32(len(m.mats) - 1) //nolint:gosec // one per material a file names, within its bytes
}

// texture adds a texture, within the texture pixels the mesh may hold,
// and is its index.
func (m *Mesh) texture(img *image.NRGBA) (int32, error) {
	px := img.Rect.Dx() * img.Rect.Dy()
	if px <= 0 {
		return -1, fmt.Errorf("%w: a texture of %v", ErrDamaged, img.Rect.Size())
	}
	if px > m.lim.texels-m.texels {
		return -1, fmt.Errorf("%w: textures of more than %d pixels", ErrTooLarge, m.lim.texels)
	}
	m.texels += px
	m.textures = append(m.textures, img)
	return int32(len(m.textures) - 1), nil //nolint:gosec // within MaxTexturePixels
}

// smooth gives the vertices from first on that have no normal the
// normal of the triangles from tri on that share their positions,
// weighted by their areas, so a surface its file says to draw smooth is
// lit smooth.
func (m *Mesh) smooth(first uint32, tri int) {
	sum := make(map[[3]float32]vec3)
	for _, t := range m.tris[tri:] {
		n := m.faceNormal(t)
		for _, v := range t.v {
			sum[m.pos[v]] = sum[m.pos[v]].add(n)
		}
	}
	for v := int(first); v < len(m.pos); v++ {
		if m.normal[v] == ([3]float32{}) {
			m.normal[v] = f32(sum[m.pos[v]].normalized())
		}
	}
}

// faceNormal is t's normal, as long as twice its area.
func (m *Mesh) faceNormal(t triangle) vec3 {
	a, b, c := v64(m.pos[t.v[0]]), v64(m.pos[t.v[1]]), v64(m.pos[t.v[2]])
	return b.sub(a).cross(c.sub(a))
}

func v64(v [3]float32) vec3 { return vec3{float64(v[0]), float64(v[1]), float64(v[2])} }

// srgbToLinear is an sRGB value of 0 to 1 as linear light.
func srgbToLinear(v float64) float32 {
	if v <= 0.04045 {
		return float32(v / 12.92)
	}
	return float32(gomath.Pow((v+0.055)/1.055, 2.4))
}

// srgb is the sRGB colour of r, g and b, each 0 to 1, as linear light.
func srgb(r, g, b float64) rgb {
	return rgb{srgbToLinear(clamp01(r)), srgbToLinear(clamp01(g)), srgbToLinear(clamp01(b))}
}

// linear is the linear colour r, g and b, each clamped to 0 to 1.
func linear(r, g, b float64) rgb {
	return rgb{float32(clamp01(r)), float32(clamp01(g)), float32(clamp01(b))}
}

func clamp01(v float64) float64 {
	switch {
	case v > 1:
		return 1
	case v >= 0:
		return v
	}
	return 0
}
