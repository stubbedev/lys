package model

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"net/url"
	"path"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/urischeme"
)

// The COLLADA document a model is, as far as it is drawn.
type daeDoc struct {
	Asset struct {
		UpAxis string `xml:"up_axis"`
	} `xml:"asset"`
	Images     []daeImage       `xml:"library_images>image"`
	Effects    []daeEffect      `xml:"library_effects>effect"`
	Materials  []daeMaterial    `xml:"library_materials>material"`
	Geometries []daeGeometry    `xml:"library_geometries>geometry"`
	Nodes      []daeNode        `xml:"library_nodes>node"`
	Scenes     []daeVisualScene `xml:"library_visual_scenes>visual_scene"`
	Scene      struct {
		Instance daeURL `xml:"instance_visual_scene"`
	} `xml:"scene"`
}

type daeURL struct {
	URL string `xml:"url,attr"`
}

type daeImage struct {
	ID       string `xml:"id,attr"`
	InitFrom struct {
		Text string `xml:",chardata"`
		Ref  string `xml:"ref"`
	} `xml:"init_from"`
}

type daeEffect struct {
	ID        string        `xml:"id,attr"`
	Params    []daeNewparam `xml:"profile_COMMON>newparam"`
	Technique struct {
		Phong    *daeShading `xml:"phong"`
		Lambert  *daeShading `xml:"lambert"`
		Blinn    *daeShading `xml:"blinn"`
		Constant *daeShading `xml:"constant"`
	} `xml:"profile_COMMON>technique"`
}

type daeNewparam struct {
	SID           string `xml:"sid,attr"`
	SurfaceInit   string `xml:"surface>init_from"`
	SamplerSource string `xml:"sampler2D>source"`
	SamplerImage  daeURL `xml:"sampler2D>instance_image"`
}

type daeShading struct {
	Diffuse  *daeColorOrTexture `xml:"diffuse"`
	Emission *daeColorOrTexture `xml:"emission"`
}

type daeColorOrTexture struct {
	Color   string `xml:"color"`
	Texture *struct {
		Texture string `xml:"texture,attr"`
	} `xml:"texture"`
}

type daeMaterial struct {
	ID     string `xml:"id,attr"`
	Effect daeURL `xml:"instance_effect"`
}

type daeGeometry struct {
	ID   string   `xml:"id,attr"`
	Mesh *daeMesh `xml:"mesh"`
}

type daeMesh struct {
	Sources  []daeSource `xml:"source"`
	Vertices struct {
		ID     string     `xml:"id,attr"`
		Inputs []daeInput `xml:"input"`
	} `xml:"vertices"`
	Triangles []daePrims `xml:"triangles"`
	Polylists []daePrims `xml:"polylist"`
	Polygons  []daePrims `xml:"polygons"`
}

type daeSource struct {
	ID     string `xml:"id,attr"`
	Floats struct {
		Text  string `xml:",chardata"`
		Count int    `xml:"count,attr"`
	} `xml:"float_array"`
	Accessor struct {
		Count  int `xml:"count,attr"`
		Stride int `xml:"stride,attr"`
		Offset int `xml:"offset,attr"`
	} `xml:"technique_common>accessor"`
}

type daeInput struct {
	Semantic string `xml:"semantic,attr"`
	Source   string `xml:"source,attr"`
	Offset   int    `xml:"offset,attr"`
	Set      int    `xml:"set,attr"`
}

type daePrims struct {
	Material string     `xml:"material,attr"`
	Inputs   []daeInput `xml:"input"`
	VCount   string     `xml:"vcount"`
	P        []string   `xml:"p"`
}

type daeNode struct {
	ID        string             `xml:"id,attr"`
	Children  []daeNode          `xml:"node"`
	Instances []daeInstanceGeom  `xml:"instance_geometry"`
	NodeRefs  []daeURL           `xml:"instance_node"`
	Other     []daeTransformElem `xml:",any"`
}

type daeInstanceGeom struct {
	URL      string `xml:"url,attr"`
	Bindings []struct {
		Symbol string `xml:"symbol,attr"`
		Target string `xml:"target,attr"`
	} `xml:"bind_material>technique_common>instance_material"`
}

type daeTransformElem struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
}

type daeVisualScene struct {
	ID    string    `xml:"id,attr"`
	Nodes []daeNode `xml:"node"`
}

// maxDAEDepth bounds how deep a COLLADA scene's nodes nest, through
// the nodes they instance too.
const maxDAEDepth = 256

// daeModel is a COLLADA document being read: the document, its
// libraries by id, the materials added for its materials, and the
// library nodes being instanced.
type daeModel struct {
	doc       daeDoc
	images    map[string]daeImage
	effects   map[string]daeEffect
	materials map[string]daeMaterial
	geoms     map[string]daeGeometry
	nodes     map[string]daeNode
	mats      map[string]uint32
	fallback  uint32
	visiting  map[string]bool
}

// dae reads a COLLADA document: its scene's nodes, their transforms
// (matrix, translate, rotate, scale) and the nodes they instance, their
// geometry's meshes (triangles, polylists and polygons; their
// positions, normals, first texture coordinates and colours), and the
// diffuse colour or texture of the materials bound to them, Z or X up
// where its asset says so.
func (r *reader) dae(data []byte) error {
	g := &daeModel{
		images: map[string]daeImage{}, effects: map[string]daeEffect{}, materials: map[string]daeMaterial{},
		geoms: map[string]daeGeometry{}, nodes: map[string]daeNode{}, mats: map[string]uint32{}, visiting: map[string]bool{},
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	if err := dec.Decode(&g.doc); err != nil {
		return fmt.Errorf("%w: the XML: %w", ErrDamaged, err)
	}
	for _, v := range g.doc.Images {
		g.images[v.ID] = v
	}
	for _, v := range g.doc.Effects {
		g.effects[v.ID] = v
	}
	for _, v := range g.doc.Materials {
		g.materials[v.ID] = v
	}
	for _, v := range g.doc.Geometries {
		g.geoms[v.ID] = v
	}
	for _, v := range g.doc.Nodes {
		g.nodes[v.ID] = v
	}
	g.fallback = r.m.material(defaultGrey, -1)
	root := identity
	switch strings.TrimSpace(g.doc.Asset.UpAxis) {
	case "Z_UP":
		r.m.up = ZUp
	case "X_UP":
		root = turn(2, 90)
	}
	scene, err := g.scene()
	if err != nil {
		return err
	}
	for _, n := range scene.Nodes {
		if err := r.daeNode(g, n, root, 0); err != nil {
			return err
		}
	}
	return nil
}

// scene is the visual scene the document's scene instances, else its
// first.
func (g *daeModel) scene() (daeVisualScene, error) {
	if len(g.doc.Scenes) == 0 {
		return daeVisualScene{}, fmt.Errorf("%w: no visual scene", ErrEmpty)
	}
	id, ok := strings.CutPrefix(g.doc.Scene.Instance.URL, "#")
	if !ok {
		return g.doc.Scenes[0], nil
	}
	for _, s := range g.doc.Scenes {
		if s.ID == id {
			return s, nil
		}
	}
	return daeVisualScene{}, fmt.Errorf("%w: no visual scene %q", ErrDamaged, id)
}

// local is the node's own transform: its transform elements in order,
// the first applied last.
func (n daeNode) local() (xform, error) {
	xf := identity
	for _, e := range n.Other {
		var want int
		switch e.XMLName.Local {
		case "matrix":
			want = 16
		case "translate", "scale":
			want = 3
		case "rotate":
			want = 4
		default:
			continue
		}
		v, err := numbers(fields([]byte(e.Text), nil), nil)
		if err != nil {
			return xform{}, fmt.Errorf("the node %s's %s: %w", n.ID, e.XMLName.Local, err)
		}
		if len(v) != want {
			return xform{}, fmt.Errorf("%w: the node %s's %s of %d numbers", ErrDamaged, n.ID, e.XMLName.Local, len(v))
		}
		switch e.XMLName.Local {
		case "matrix":
			xf = xf.mul(xform([16]float64(v)))
		case "translate":
			xf = xf.mul(translation(vec3(v)))
		case "scale":
			xf = xf.mul(scaling(vec3(v)))
		case "rotate":
			xf = xf.mul(axisRotation(vec3(v[:3]), v[3]))
		}
	}
	return xf, nil
}

// axisRotation turns by degrees about axis.
func axisRotation(axis vec3, degrees float64) xform {
	a := axis.normalized()
	if a == (vec3{}) {
		return identity
	}
	s, c := gomath.Sincos(degrees * math.Pi / 360)
	return rotation(a[0]*s, a[1]*s, a[2]*s, c)
}

// daeNode adds node n under the transform parent, its geometry, the
// nodes it instances and its children.
func (r *reader) daeNode(g *daeModel, n daeNode, parent xform, depth int) error {
	if depth > maxDAEDepth {
		return fmt.Errorf("%w: nodes nested past %d", ErrDamaged, maxDAEDepth)
	}
	local, err := n.local()
	if err != nil {
		return err
	}
	xf := parent.mul(local)
	if !xf.finite() {
		return fmt.Errorf("%w: the transform of the node %s", ErrDamaged, n.ID)
	}
	for _, inst := range n.Instances {
		if err := r.daeInstance(g, inst, xf); err != nil {
			return err
		}
	}
	for _, ref := range n.NodeRefs {
		id := strings.TrimPrefix(ref.URL, "#")
		target, ok := g.nodes[id]
		switch {
		case !ok:
			return fmt.Errorf("%w: no node %q", ErrDamaged, ref.URL)
		case g.visiting[id]:
			return fmt.Errorf("%w: the node %s instances itself", ErrDamaged, id)
		}
		g.visiting[id] = true
		err := r.daeNode(g, target, xf, depth+1)
		delete(g.visiting, id)
		if err != nil {
			return err
		}
	}
	for _, c := range n.Children {
		if err := r.daeNode(g, c, xf, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// daeInstance adds the geometry inst instances under xf, its
// primitives in the materials it binds.
func (r *reader) daeInstance(g *daeModel, inst daeInstanceGeom, xf xform) error {
	geom, ok := g.geoms[strings.TrimPrefix(inst.URL, "#")]
	if !ok {
		return fmt.Errorf("%w: no geometry %q", ErrDamaged, inst.URL)
	}
	if geom.Mesh == nil {
		return nil
	}
	binds := map[string]string{}
	for _, b := range inst.Bindings {
		binds[b.Symbol] = strings.TrimPrefix(b.Target, "#")
	}
	m := geom.Mesh
	for _, list := range []struct {
		kind  string
		prims []daePrims
	}{{"triangles", m.Triangles}, {"polylist", m.Polylists}, {"polygons", m.Polygons}} {
		for i, p := range list.prims {
			if err := r.daePrims(g, m, list.kind, p, r.daeMaterial(g, binds[p.Material]), xf); err != nil {
				return fmt.Errorf("the geometry %s's %s %d: %w", geom.ID, list.kind, i, err)
			}
		}
	}
	return nil
}

// daeValues are a source's values: its floats, read once, and its
// accessor's stride and offset.
type daeValues struct {
	vals           []float64
	stride, offset int
	count          int
}

// at is component k of value i, 0 past the value's stride.
func (v daeValues) at(i, k int) float64 {
	if k >= v.stride {
		return 0
	}
	return v.vals[v.offset+i*v.stride+k]
}

// source is the mesh's source id, its values bounds-checked against
// its float array.
func (g *daeModel) source(m *daeMesh, id string) (daeValues, error) {
	id = strings.TrimPrefix(id, "#")
	for _, s := range m.Sources {
		if s.ID != id {
			continue
		}
		vals, err := numbers(fields([]byte(s.Floats.Text), nil), nil)
		if err != nil {
			return daeValues{}, fmt.Errorf("the source %s: %w", id, err)
		}
		a := s.Accessor
		stride := max(a.Stride, 1)
		if a.Count < 0 || a.Offset < 0 || (a.Count > 0 && int64(a.Offset)+int64(a.Count-1)*int64(stride)+int64(stride) > int64(len(vals))) {
			return daeValues{}, fmt.Errorf("%w: the source %s's %d values of %d past its %d floats", ErrDamaged, id, a.Count, stride, len(vals))
		}
		return daeValues{vals: vals, stride: stride, offset: a.Offset, count: a.Count}, nil
	}
	return daeValues{}, fmt.Errorf("%w: no source %q", ErrDamaged, id)
}

// daeCorner is what an input gives a corner: its values and where its
// index lies in a corner's indices.
type daeCorner struct {
	vals   daeValues
	offset int
}

// daePrims adds a primitive list of kind (triangles, polylist or
// polygons) under xf, of material mat.
func (r *reader) daePrims(g *daeModel, m *daeMesh, kind string, p daePrims, mat uint32, xf xform) error {
	var pos, normal, uv, color *daeCorner
	stride := 0
	for _, in := range p.Inputs {
		stride = max(stride, in.Offset+1)
		if in.Offset < 0 {
			return fmt.Errorf("%w: an input at offset %d", ErrDamaged, in.Offset)
		}
		inputs := []daeInput{in}
		if in.Semantic == "VERTEX" {
			if strings.TrimPrefix(in.Source, "#") != m.Vertices.ID {
				return fmt.Errorf("%w: vertices %q, not %q", ErrDamaged, in.Source, m.Vertices.ID)
			}
			inputs = nil
			for _, v := range m.Vertices.Inputs {
				v.Offset = in.Offset
				inputs = append(inputs, v)
			}
		}
		for _, in := range inputs {
			var dst **daeCorner
			switch {
			case in.Semantic == "POSITION":
				dst = &pos
			case in.Semantic == "NORMAL":
				dst = &normal
			case in.Semantic == "TEXCOORD" && uv == nil:
				dst = &uv
			case in.Semantic == "COLOR":
				dst = &color
			default:
				continue
			}
			vals, err := g.source(m, in.Source)
			if err != nil {
				return err
			}
			*dst = &daeCorner{vals: vals, offset: in.Offset}
		}
	}
	if pos == nil {
		return fmt.Errorf("%w: a primitive list without positions", ErrDamaged)
	}
	var polys [][]int
	switch kind {
	case "triangles":
		idx, err := daeInts(strings.Join(p.P, " "))
		if err != nil {
			return err
		}
		for i := 0; i+3*stride <= len(idx); i += 3 * stride {
			polys = append(polys, idx[i:i+3*stride])
		}
	case "polylist":
		idx, err := daeInts(strings.Join(p.P, " "))
		if err != nil {
			return err
		}
		counts, err := daeInts(p.VCount)
		if err != nil {
			return err
		}
		at := 0
		for _, n := range counts {
			if n < 0 || at+n*stride > len(idx) {
				return fmt.Errorf("%w: a polygon of %d corners past the %d indices", ErrDamaged, n, len(idx))
			}
			polys = append(polys, idx[at:at+n*stride])
			at += n * stride
		}
	default:
		for _, text := range p.P {
			idx, err := daeInts(text)
			if err != nil {
				return err
			}
			polys = append(polys, idx)
		}
	}
	var vs []uint32
	for _, poly := range polys {
		vs = vs[:0]
		for c := 0; c+stride <= len(poly); c += stride {
			corner := poly[c : c+stride]
			get := func(in *daeCorner) (int, bool, error) {
				if in == nil {
					return 0, false, nil
				}
				i := corner[in.offset]
				if i < 0 || i >= in.vals.count {
					return 0, false, fmt.Errorf("%w: the index %d of %d", ErrDamaged, i, in.vals.count)
				}
				return i, true, nil
			}
			pi, _, err := get(pos)
			if err != nil {
				return err
			}
			p := vec3{pos.vals.at(pi, 0), pos.vals.at(pi, 1), pos.vals.at(pi, 2)}
			var n vec3
			if ni, ok, err := get(normal); err != nil {
				return err
			} else if ok {
				n = vec3{normal.vals.at(ni, 0), normal.vals.at(ni, 1), normal.vals.at(ni, 2)}.normalized()
			}
			var t [2]float32
			if ti, ok, err := get(uv); err != nil {
				return err
			} else if ok {
				t = [2]float32{float32(uv.vals.at(ti, 0)), float32(1 - uv.vals.at(ti, 1))}
			}
			col := white
			if ci, ok, err := get(color); err != nil {
				return err
			} else if ok {
				col = linear(color.vals.at(ci, 0), color.vals.at(ci, 1), color.vals.at(ci, 2))
			}
			v, err := r.m.vertex(xf, attribs{pos: p, normal: n, color: col, uv: t})
			if err != nil {
				return err
			}
			vs = append(vs, v)
		}
		if len(vs) >= 3 {
			if err := r.m.polygon(vs, mat); err != nil {
				return err
			}
		}
	}
	return nil
}

// daeInts are the integers text lists.
func daeInts(text string) ([]int, error) {
	fs := fields([]byte(text), nil)
	out := make([]int, len(fs))
	for i, f := range fs {
		v, err := integer(f)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

// daeMaterial is the mesh material of the COLLADA material id: its
// effect's diffuse colour (a constant shading's emission), or the
// texture that gives it; the default grey for none.
func (r *reader) daeMaterial(g *daeModel, id string) uint32 {
	if mat, ok := g.mats[id]; ok {
		return mat
	}
	mat := g.fallback
	if m, ok := g.materials[id]; ok {
		mat = r.daeEffect(g, g.effects[strings.TrimPrefix(m.Effect.URL, "#")])
	}
	g.mats[id] = mat
	return mat
}

func (r *reader) daeEffect(g *daeModel, e daeEffect) uint32 {
	t := e.Technique
	var diffuse *daeColorOrTexture
	for _, s := range []*daeShading{t.Phong, t.Blinn, t.Lambert} {
		if s != nil && s.Diffuse != nil {
			diffuse = s.Diffuse
			break
		}
	}
	if diffuse == nil && t.Constant != nil {
		diffuse = t.Constant.Emission
	}
	if diffuse == nil {
		return g.fallback
	}
	if diffuse.Texture != nil {
		if tex := r.daeTexture(g, e, diffuse.Texture.Texture); tex >= 0 {
			return r.m.material(white, tex)
		}
	}
	c, err := numbers(fields([]byte(diffuse.Color), nil), nil)
	if err != nil || len(c) < 3 {
		return g.fallback
	}
	return r.m.material(linear(c[0], c[1], c[2]), -1)
}

// daeTexture is the texture a sampler of e names, through the surface
// it samples (COLLADA 1.4) or the image it instances (1.5), or an
// image named directly; -1 for one that does not read.
func (r *reader) daeTexture(g *daeModel, e daeEffect, sampler string) int32 {
	params := map[string]daeNewparam{}
	for _, p := range e.Params {
		params[p.SID] = p
	}
	image := sampler
	if s, ok := params[sampler]; ok {
		switch {
		case s.SamplerImage.URL != "":
			image = strings.TrimPrefix(s.SamplerImage.URL, "#")
		case s.SamplerSource != "":
			image = params[s.SamplerSource].SurfaceInit
		}
	}
	img, ok := g.images[strings.TrimSpace(image)]
	if !ok {
		r.leaveOut(fmt.Errorf("model: the texture %q: %w", sampler, ErrDamaged))
		return -1
	}
	file := strings.TrimSpace(img.InitFrom.Text)
	if ref := strings.TrimSpace(img.InitFrom.Ref); ref != "" {
		file = ref
	}
	file = strings.TrimPrefix(file, urischeme.File)
	if u, err := url.PathUnescape(file); err == nil {
		file = u
	}
	return r.textureFile(path.Clean(strings.TrimPrefix(file, "./")))
}
