package model

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/urischeme"
)

// The glTF document a model is, as far as it is drawn.
type gltfDoc struct {
	Asset struct {
		Version string `json:"version"`
	} `json:"asset"`
	ExtensionsRequired []string         `json:"extensionsRequired"`
	Scene              *int             `json:"scene"`
	Scenes             []gltfScene      `json:"scenes"`
	Nodes              []gltfNode       `json:"nodes"`
	Meshes             []gltfMesh       `json:"meshes"`
	Accessors          []gltfAccessor   `json:"accessors"`
	BufferViews        []gltfBufferView `json:"bufferViews"`
	Buffers            []gltfBuffer     `json:"buffers"`
	Materials          []gltfMaterial   `json:"materials"`
	Textures           []gltfTexture    `json:"textures"`
	Images             []gltfImage      `json:"images"`
}

type gltfScene struct {
	Nodes []int `json:"nodes"`
}

type gltfNode struct {
	Children    []int        `json:"children"`
	Mesh        *int         `json:"mesh"`
	Matrix      *[16]float64 `json:"matrix"`
	Translation *[3]float64  `json:"translation"`
	Rotation    *[4]float64  `json:"rotation"`
	Scale       *[3]float64  `json:"scale"`
}

type gltfMesh struct {
	Primitives []gltfPrimitive `json:"primitives"`
}

type gltfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Material   *int           `json:"material"`
	Mode       *int           `json:"mode"`
}

type gltfAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Normalized    bool   `json:"normalized"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
	Sparse        *struct {
		Count   int `json:"count"`
		Indices struct {
			BufferView    int `json:"bufferView"`
			ByteOffset    int `json:"byteOffset"`
			ComponentType int `json:"componentType"`
		} `json:"indices"`
		Values struct {
			BufferView int `json:"bufferView"`
			ByteOffset int `json:"byteOffset"`
		} `json:"values"`
	} `json:"sparse"`
}

type gltfBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type gltfBuffer struct {
	URI        string `json:"uri"`
	ByteLength int    `json:"byteLength"`
}

type gltfMaterial struct {
	PBR *struct {
		BaseColorFactor  *[4]float64 `json:"baseColorFactor"`
		BaseColorTexture *struct {
			Index    int `json:"index"`
			TexCoord int `json:"texCoord"`
		} `json:"baseColorTexture"`
	} `json:"pbrMetallicRoughness"`
}

type gltfTexture struct {
	Source *int `json:"source"`
}

type gltfImage struct {
	URI        string `json:"uri"`
	BufferView *int   `json:"bufferView"`
}

// The GLB container: its magic, version and chunk types.
const (
	glbMagic   = "glTF"
	glbHeader  = 12
	glbJSON    = 0x4E4F534A
	glbBIN     = 0x004E4942
	glbVersion = 2
)

// gltfUnsupported are the extensions a file may require that compress
// its geometry, which the package does not decode.
var gltfUnsupported = []string{"KHR_draco_mesh_compression", "EXT_meshopt_compression", "KHR_meshopt_compression"}

// gltfModel is a glTF document being read: the document, its buffers
// as read, and its textures and materials once added.
type gltfModel struct {
	doc      gltfDoc
	buffers  [][]byte
	textures map[int]int32
	mats     map[int]uint32
	fallback uint32
	white    uint32
	visiting []bool
}

// maxGLTFDepth bounds how deep a glTF scene's nodes nest.
const maxGLTFDepth = 256

// gltf reads a glTF 2.0 model, JSON or GLB: the default scene's nodes
// (each scene's, without one), their transforms, their meshes'
// triangles (lists, strips and fans; points and lines are not drawn),
// positions, normals, first texture coordinates and colours, and their
// materials' base colour and base colour texture.
func (r *reader) gltf(data []byte) error {
	g := &gltfModel{textures: make(map[int]int32), mats: make(map[int]uint32)}
	jsonPart, bin, err := splitGLB(data)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(jsonPart, &g.doc); err != nil {
		return fmt.Errorf("%w: the JSON: %w", ErrDamaged, err)
	}
	if !strings.HasPrefix(g.doc.Asset.Version, "2.") {
		return fmt.Errorf("%w: glTF version %q", ErrUnsupported, g.doc.Asset.Version)
	}
	for _, ext := range g.doc.ExtensionsRequired {
		if slices.Contains(gltfUnsupported, ext) {
			return fmt.Errorf("%w: the required extension %s", ErrUnsupported, ext)
		}
	}
	if err := r.gltfBuffers(g, bin); err != nil {
		return err
	}
	g.fallback, g.white = r.m.material(defaultGrey, -1), r.m.material(white, -1)
	g.visiting = make([]bool, len(g.doc.Nodes))
	for _, root := range g.roots() {
		if err := r.gltfNode(g, root, identity, 0); err != nil {
			return err
		}
	}
	return nil
}

// splitGLB is the JSON and binary chunk of a GLB file, or a JSON
// document whole with no binary chunk.
func splitGLB(data []byte) ([]byte, []byte, error) {
	if !bytes.HasPrefix(data, []byte(glbMagic)) {
		return data, nil, nil
	}
	if len(data) < glbHeader {
		return nil, nil, fmt.Errorf("%w: a GLB header of %d bytes", ErrDamaged, len(data))
	}
	if v := binary.LittleEndian.Uint32(data[4:]); v != glbVersion {
		return nil, nil, fmt.Errorf("%w: GLB version %d", ErrUnsupported, v)
	}
	n := binary.LittleEndian.Uint32(data[8:])
	if int64(n) > int64(len(data)) || n < glbHeader {
		return nil, nil, fmt.Errorf("%w: a GLB file of %d bytes says it is %d", ErrDamaged, len(data), n)
	}
	data = data[:n]
	var jsonPart, bin []byte
	for at := glbHeader; at < len(data); {
		if at+8 > len(data) {
			return nil, nil, fmt.Errorf("%w: a GLB chunk header cut short", ErrDamaged)
		}
		n, typ := int64(binary.LittleEndian.Uint32(data[at:])), binary.LittleEndian.Uint32(data[at+4:])
		if int64(at)+8+n > int64(len(data)) {
			return nil, nil, fmt.Errorf("%w: a GLB chunk of %d bytes past the file", ErrDamaged, n)
		}
		chunk := data[at+8 : at+8+int(n)]
		switch {
		case typ == glbJSON && jsonPart == nil:
			jsonPart = chunk
		case typ == glbBIN && bin == nil:
			bin = chunk
		}
		at += 8 + int(n)
	}
	if jsonPart == nil {
		return nil, nil, fmt.Errorf("%w: a GLB file without its JSON", ErrDamaged)
	}
	return jsonPart, bin, nil
}

// gltfBuffers reads the document's buffers: the GLB binary chunk, data
// URIs and files beside the model.
func (r *reader) gltfBuffers(g *gltfModel, bin []byte) error {
	g.buffers = make([][]byte, len(g.doc.Buffers))
	for i, b := range g.doc.Buffers {
		var data []byte
		var err error
		switch {
		case b.URI == "" && i == 0 && bin != nil:
			data = bin
		case b.URI == "":
			return fmt.Errorf("%w: buffer %d has no data", ErrDamaged, i)
		default:
			data, err = r.gltfURI(b.URI)
		}
		if err != nil {
			return fmt.Errorf("buffer %d: %w", i, err)
		}
		if len(data) < b.ByteLength || b.ByteLength < 0 {
			return fmt.Errorf("%w: buffer %d holds %d bytes, not %d", ErrDamaged, i, len(data), b.ByteLength)
		}
		g.buffers[i] = data[:b.ByteLength]
	}
	return nil
}

// gltfURI is the data a glTF URI names: a base64 data URI's bytes, or
// the file beside the model its path names.
func (r *reader) gltfURI(uri string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(uri, urischeme.Data); ok {
		_, payload, ok := strings.Cut(rest, ";base64,")
		if !ok {
			return nil, fmt.Errorf("%w: a data URI that is not base64", ErrUnsupported)
		}
		data, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, fmt.Errorf("%w: a data URI: %w", ErrDamaged, err)
		}
		return data, nil
	}
	name, err := url.PathUnescape(uri)
	if err != nil {
		return nil, fmt.Errorf("%w: the URI %q: %w", ErrDamaged, uri, err)
	}
	return r.file(name)
}

// roots are the nodes drawn: the default scene's, else every scene's,
// else every node no other node holds.
func (g *gltfModel) roots() []int {
	if s := g.doc.Scene; s != nil && *s >= 0 && *s < len(g.doc.Scenes) {
		return g.doc.Scenes[*s].Nodes
	}
	if len(g.doc.Scenes) > 0 {
		var out []int
		for _, s := range g.doc.Scenes {
			out = append(out, s.Nodes...)
		}
		return out
	}
	held := make([]bool, len(g.doc.Nodes))
	for _, n := range g.doc.Nodes {
		for _, c := range n.Children {
			if c >= 0 && c < len(held) {
				held[c] = true
			}
		}
	}
	var out []int
	for i, h := range held {
		if !h {
			out = append(out, i)
		}
	}
	return out
}

// gltfNode adds node i, under the transform parent, and its children.
func (r *reader) gltfNode(g *gltfModel, i int, parent xform, depth int) error {
	if i < 0 || i >= len(g.doc.Nodes) {
		return fmt.Errorf("%w: node %d of %d", ErrDamaged, i, len(g.doc.Nodes))
	}
	if depth > maxGLTFDepth || g.visiting[i] {
		return fmt.Errorf("%w: node %d holds itself, or nests past %d", ErrDamaged, i, maxGLTFDepth)
	}
	g.visiting[i] = true
	defer func() { g.visiting[i] = false }()
	n := g.doc.Nodes[i]
	xf := parent.mul(n.local())
	if !xf.finite() {
		return fmt.Errorf("%w: node %d's transform", ErrDamaged, i)
	}
	if n.Mesh != nil {
		if *n.Mesh < 0 || *n.Mesh >= len(g.doc.Meshes) {
			return fmt.Errorf("%w: mesh %d of %d", ErrDamaged, *n.Mesh, len(g.doc.Meshes))
		}
		for p, prim := range g.doc.Meshes[*n.Mesh].Primitives {
			if err := r.gltfPrimitive(g, prim, xf); err != nil {
				return fmt.Errorf("mesh %d primitive %d: %w", *n.Mesh, p, err)
			}
		}
	}
	for _, c := range n.Children {
		if err := r.gltfNode(g, c, xf, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// local is the node's own transform: its matrix, else its translation,
// rotation and scale.
func (n gltfNode) local() xform {
	if n.Matrix != nil {
		return transposed(*n.Matrix)
	}
	xf := identity
	if t := n.Translation; t != nil {
		xf = xf.mul(translation(vec3(*t)))
	}
	if q := n.Rotation; q != nil {
		v := vec3{q[0], q[1], q[2]}
		l := math.Sqrt(v.dot(v) + float64(q[3]*q[3]))
		if l > 0 {
			xf = xf.mul(rotation(q[0]/l, q[1]/l, q[2]/l, q[3]/l))
		}
	}
	if s := n.Scale; s != nil {
		xf = xf.mul(scaling(vec3(*s)))
	}
	return xf
}

// The primitive modes drawn: triangles, a strip and a fan.
const (
	gltfTriangles     = 4
	gltfTriangleStrip = 5
	gltfTriangleFan   = 6
)

// gltfPrimitive adds a primitive's triangles under the transform xf.
func (r *reader) gltfPrimitive(g *gltfModel, p gltfPrimitive, xf xform) error {
	mode := gltfTriangles
	if p.Mode != nil {
		mode = *p.Mode
	}
	if mode != gltfTriangles && mode != gltfTriangleStrip && mode != gltfTriangleFan {
		return nil
	}
	posAt, ok := p.Attributes["POSITION"]
	if !ok {
		return nil
	}
	pos, err := g.accessor(posAt, 3)
	if err != nil {
		return fmt.Errorf("its positions: %w", err)
	}
	var normal, uv, color *gltfValues
	var colorWidth int
	if at, ok := p.Attributes["NORMAL"]; ok {
		if normal, err = g.accessor(at, 3); err != nil {
			return fmt.Errorf("its normals: %w", err)
		}
	}
	if at, ok := p.Attributes["TEXCOORD_0"]; ok {
		if uv, err = g.accessor(at, 2); err != nil {
			return fmt.Errorf("its texture coordinates: %w", err)
		}
	}
	if at, ok := p.Attributes["COLOR_0"]; ok {
		if color, err = g.accessor(at, 0); err != nil {
			return fmt.Errorf("its colours: %w", err)
		}
		if colorWidth = color.width; colorWidth != 3 && colorWidth != 4 {
			return fmt.Errorf("%w: colours of %d components", ErrDamaged, colorWidth)
		}
	}
	for _, a := range []*gltfValues{normal, uv, color} {
		if a != nil && a.count != pos.count {
			return fmt.Errorf("%w: %d values for %d positions", ErrDamaged, a.count, pos.count)
		}
	}
	mat, err := r.gltfMaterial(g, p.Material, color != nil)
	if err != nil {
		return err
	}
	first := uint32(len(r.m.pos)) //nolint:gosec // below MaxVertices
	for i := range pos.count {
		var n vec3
		c := white
		var t [2]float32
		if normal != nil {
			n = vec3{normal.at(i, 0), normal.at(i, 1), normal.at(i, 2)}.normalized()
		}
		if uv != nil {
			t = [2]float32{float32(uv.at(i, 0)), float32(uv.at(i, 1))}
		}
		if color != nil {
			c = linear(color.at(i, 0), color.at(i, 1), color.at(i, 2))
		}
		if _, err := r.m.vertex(xf, attribs{pos: vec3{pos.at(i, 0), pos.at(i, 1), pos.at(i, 2)}, normal: n, color: c, uv: t}); err != nil {
			return err
		}
	}
	idx := func(i int) (uint32, error) { return uint32(i), nil } //nolint:gosec // below the positions' count
	count := pos.count
	if p.Indices != nil {
		ind, err := g.accessor(*p.Indices, 1)
		if err != nil {
			return fmt.Errorf("its indices: %w", err)
		}
		count = ind.count
		idx = func(i int) (uint32, error) {
			v := ind.at(i, 0)
			if v < 0 || v >= float64(pos.count) {
				return 0, fmt.Errorf("%w: the index %v of %d positions", ErrDamaged, v, pos.count)
			}
			return uint32(v), nil
		}
	}
	return r.gltfTriangles(mode, count, first, mat, idx)
}

// gltfTriangles adds the triangles of count indices idx gives, of a
// primitive in mode, its vertices from first on.
func (r *reader) gltfTriangles(mode, count int, first, mat uint32, idx func(int) (uint32, error)) error {
	tri := func(a, b, c int) error {
		var v [3]uint32
		for k, i := range [3]int{a, b, c} {
			x, err := idx(i)
			if err != nil {
				return err
			}
			v[k] = first + x
		}
		return r.m.triangle(v[0], v[1], v[2], mat)
	}
	switch mode {
	case gltfTriangles:
		for i := 0; i+2 < count; i += 3 {
			if err := tri(i, i+1, i+2); err != nil {
				return err
			}
		}
	case gltfTriangleStrip:
		for i := 0; i+2 < count; i++ {
			a, b := i, i+1
			if i%2 == 1 {
				a, b = b, a
			}
			if err := tri(a, b, i+2); err != nil {
				return err
			}
		}
	case gltfTriangleFan:
		for i := 1; i+1 < count; i++ {
			if err := tri(0, i, i+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// gltfMaterial is the mesh material of glTF material i: its base colour
// and base colour texture; for none, white where the primitive's
// vertices are coloured, else the default grey.
func (r *reader) gltfMaterial(g *gltfModel, i *int, colored bool) (uint32, error) {
	switch {
	case i == nil && colored:
		return g.white, nil
	case i == nil:
		return g.fallback, nil
	}
	if mat, ok := g.mats[*i]; ok {
		return mat, nil
	}
	if *i < 0 || *i >= len(g.doc.Materials) {
		return 0, fmt.Errorf("%w: material %d of %d", ErrDamaged, *i, len(g.doc.Materials))
	}
	c, tex := white, int32(-1)
	if pbr := g.doc.Materials[*i].PBR; pbr != nil {
		if f := pbr.BaseColorFactor; f != nil {
			c = linear(f[0], f[1], f[2])
		}
		if t := pbr.BaseColorTexture; t != nil && t.TexCoord == 0 {
			tex = r.gltfTexture(g, t.Index)
		}
	}
	mat := r.m.material(c, tex)
	g.mats[*i] = mat
	return mat, nil
}

// gltfTexture is the mesh texture of glTF texture i, -1 for one that
// does not read (kept among what was left out).
func (r *reader) gltfTexture(g *gltfModel, i int) int32 {
	if tex, ok := g.textures[i]; ok {
		return tex
	}
	tex := int32(-1)
	name := fmt.Sprintf("texture %d", i)
	switch data, err := g.image(r, i); {
	case err != nil:
		r.leaveOut(fmt.Errorf("model: %s: %w", name, err))
	default:
		tex = r.textureBytes(name, data)
	}
	g.textures[i] = tex
	return tex
}

// image is the encoded picture of texture i: a buffer view's bytes, a
// data URI's or a file's.
func (g *gltfModel) image(r *reader, i int) ([]byte, error) {
	if i < 0 || i >= len(g.doc.Textures) || g.doc.Textures[i].Source == nil {
		return nil, fmt.Errorf("%w: no such texture, or one without a picture", ErrDamaged)
	}
	src := *g.doc.Textures[i].Source
	if src < 0 || src >= len(g.doc.Images) {
		return nil, fmt.Errorf("%w: image %d of %d", ErrDamaged, src, len(g.doc.Images))
	}
	img := g.doc.Images[src]
	if img.BufferView != nil {
		data, _, err := g.view(*img.BufferView)
		return data, err
	}
	return r.gltfURI(img.URI)
}

// view is the bytes of buffer view i and its stride (0 for packed).
func (g *gltfModel) view(i int) ([]byte, int, error) {
	if i < 0 || i >= len(g.doc.BufferViews) {
		return nil, 0, fmt.Errorf("%w: buffer view %d of %d", ErrDamaged, i, len(g.doc.BufferViews))
	}
	v := g.doc.BufferViews[i]
	if v.Buffer < 0 || v.Buffer >= len(g.buffers) {
		return nil, 0, fmt.Errorf("%w: buffer %d of %d", ErrDamaged, v.Buffer, len(g.buffers))
	}
	b := g.buffers[v.Buffer]
	if v.ByteOffset < 0 || v.ByteLength < 0 || int64(v.ByteOffset)+int64(v.ByteLength) > int64(len(b)) {
		return nil, 0, fmt.Errorf("%w: buffer view %d past its buffer", ErrDamaged, i)
	}
	if v.ByteStride != 0 && (v.ByteStride < 4 || v.ByteStride > 252) {
		return nil, 0, fmt.Errorf("%w: buffer view %d of stride %d", ErrDamaged, i, v.ByteStride)
	}
	return b[v.ByteOffset : v.ByteOffset+v.ByteLength], v.ByteStride, nil
}

// gltfComponent is a glTF component type: its size and how its value
// reads, normalized or not.
type gltfComponent struct {
	size int
	read func(p []byte, normalized bool) float64
}

var gltfComponents = map[int]gltfComponent{
	5120: {1, func(p []byte, n bool) float64 { return unorm(float64(int8(p[0])), n, 127, true) }},
	5121: {1, func(p []byte, n bool) float64 { return unorm(float64(p[0]), n, 255, false) }},
	5122: {2, func(p []byte, n bool) float64 {
		return unorm(float64(int16(binary.LittleEndian.Uint16(p))), n, 32767, true)
	}},
	5123: {2, func(p []byte, n bool) float64 { return unorm(float64(binary.LittleEndian.Uint16(p)), n, 65535, false) }},
	5125: {4, func(p []byte, _ bool) float64 { return float64(binary.LittleEndian.Uint32(p)) }},
	5126: {4, func(p []byte, _ bool) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(p))) }},
}

// unorm is v of a normalized type out of max, signed ones clamped at
// -1, or v itself.
func unorm(v float64, normalized bool, maxV float64, signed bool) float64 {
	if !normalized {
		return v
	}
	v /= maxV
	if signed && v < -1 {
		return -1
	}
	return v
}

// gltfWidths are the components of each accessor type.
var gltfWidths = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}

// gltfValues are an accessor's values, read in place, its sparse
// values laid over them.
type gltfValues struct {
	data   []byte
	stride int
	comp   gltfComponent
	norm   bool
	count  int
	width  int
	sparse map[int][]float64
}

// at is component k of value i, 0 past its width.
func (v *gltfValues) at(i, k int) float64 {
	if k >= v.width {
		return 0
	}
	if s, ok := v.sparse[i]; ok {
		return s[k]
	}
	if v.data == nil {
		return 0
	}
	x := v.comp.read(v.data[i*v.stride+k*v.comp.size:], v.norm)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return x
}

// accessor is accessor i's values, of width components (0 for any).
func (g *gltfModel) accessor(i, width int) (*gltfValues, error) {
	if i < 0 || i >= len(g.doc.Accessors) {
		return nil, fmt.Errorf("%w: accessor %d of %d", ErrDamaged, i, len(g.doc.Accessors))
	}
	a := g.doc.Accessors[i]
	comp, ok := gltfComponents[a.ComponentType]
	w := gltfWidths[a.Type]
	switch {
	case !ok || w == 0:
		return nil, fmt.Errorf("%w: accessor %d of %s of component type %d", ErrUnsupported, i, a.Type, a.ComponentType)
	case width != 0 && w != width:
		return nil, fmt.Errorf("%w: accessor %d is %s, not of %d components", ErrDamaged, i, a.Type, width)
	case a.Count < 0 || a.Count > MaxInputBytes:
		return nil, fmt.Errorf("%w: accessor %d of %d values", ErrDamaged, i, a.Count)
	}
	v := &gltfValues{comp: comp, norm: a.Normalized, count: a.Count, width: w, stride: w * comp.size}
	if a.BufferView != nil {
		data, stride, err := g.view(*a.BufferView)
		if err != nil {
			return nil, err
		}
		if stride != 0 {
			if stride < v.stride {
				return nil, fmt.Errorf("%w: accessor %d of %d-byte values in a stride of %d", ErrDamaged, i, v.stride, stride)
			}
			v.stride = stride
		}
		need := int64(0)
		if a.Count > 0 {
			need = int64(a.ByteOffset) + int64(a.Count-1)*int64(v.stride) + int64(w*comp.size)
		}
		if a.ByteOffset < 0 || need > int64(len(data)) {
			return nil, fmt.Errorf("%w: accessor %d past its buffer view", ErrDamaged, i)
		}
		v.data = data[a.ByteOffset:]
	}
	if a.Sparse != nil {
		if err := g.sparse(v, a); err != nil {
			return nil, fmt.Errorf("accessor %d: %w", i, err)
		}
	}
	return v, nil
}

// sparse lays accessor a's sparse values over v.
func (g *gltfModel) sparse(v *gltfValues, a gltfAccessor) error {
	s := a.Sparse
	if s.Count < 0 || s.Count > a.Count {
		return fmt.Errorf("%w: %d sparse values of %d", ErrDamaged, s.Count, a.Count)
	}
	ic, ok := gltfComponents[s.Indices.ComponentType]
	if !ok || s.Indices.ComponentType == 5126 {
		return fmt.Errorf("%w: sparse indices of component type %d", ErrDamaged, s.Indices.ComponentType)
	}
	idata, _, err := g.view(s.Indices.BufferView)
	if err != nil {
		return err
	}
	vdata, _, err := g.view(s.Values.BufferView)
	if err != nil {
		return err
	}
	valSize := v.width * v.comp.size
	if s.Indices.ByteOffset < 0 || s.Values.ByteOffset < 0 ||
		int64(s.Indices.ByteOffset)+int64(s.Count)*int64(ic.size) > int64(len(idata)) ||
		int64(s.Values.ByteOffset)+int64(s.Count)*int64(valSize) > int64(len(vdata)) {
		return fmt.Errorf("%w: sparse values past their buffer views", ErrDamaged)
	}
	v.sparse = make(map[int][]float64, s.Count)
	for k := range s.Count {
		at := ic.read(idata[s.Indices.ByteOffset+k*ic.size:], false)
		if at < 0 || at >= float64(a.Count) {
			return fmt.Errorf("%w: the sparse index %v of %d", ErrDamaged, at, a.Count)
		}
		vals := make([]float64, v.width)
		for c := range v.width {
			vals[c] = v.comp.read(vdata[s.Values.ByteOffset+k*valSize+c*v.comp.size:], v.norm)
		}
		v.sparse[int(at)] = vals
	}
	return nil
}
