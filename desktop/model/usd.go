package model

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"slices"
	"strings"
)

// usd reads a USD layer, of the directory dir within what the model's
// files are read from: USDA text or USDC (crate) binary, the stage it
// composes (compose), its defined prims' transforms, meshes (points,
// faces, normals, display colours and texture coordinates, primvars
// indexed or not) and gprims (cubes, spheres, cylinders, cones and
// capsules, tessellated), and the UsdPreviewSurface materials bound to
// them, whole or by GeomSubset (diffuse colour and texture); Z up where
// it says so.
func (r *reader) usd(data []byte, dir string) error {
	var layer *usdLayer
	var err error
	switch {
	case bytes.HasPrefix(data, []byte(usdcMagic)):
		layer, err = parseUSDC(data, r.m.lim)
	case bytes.HasPrefix(data, []byte(usdaMagic)):
		layer, err = parseUSDA(data)
	default:
		return fmt.Errorf("%w: neither a USDA nor a USDC layer", ErrDamaged)
	}
	if err != nil {
		return err
	}
	if layer, err = r.compose(layer, dir); err != nil {
		return err
	}
	s := &usdScene{r: r, layer: layer, mats: make(map[string]usdMaterial)}
	if v, ok := layer.meta["upAxis"]; ok && v.kind == usdText && len(v.strs) == 1 && v.strs[0] == "Z" {
		r.m.up = ZUp
	}
	s.fallback = usdMaterial{index: r.m.material(white, -1)}
	for _, p := range layer.roots {
		if err := s.prim(p, identity, ""); err != nil {
			return err
		}
	}
	return nil
}

// usdScene is a composed USD stage being drawn: the reader, the stage,
// and its materials as added.
type usdScene struct {
	r        *reader
	layer    *usdLayer
	mats     map[string]usdMaterial
	fallback usdMaterial
}

// usdMaterial is a material added to the mesh, and the primvar its
// texture coordinates are read from ("" for none).
type usdMaterial struct {
	index uint32
	st    string
}

// prim draws the defined prim p and its children, under the transform
// parent and the material bound above it.
func (s *usdScene) prim(p *usdPrim, parent xform, bound string) error {
	if p.spec != "def" || !p.shown() {
		return nil
	}
	xf, err := p.transform()
	if err != nil {
		return fmt.Errorf("the prim %s: %w", p.path, err)
	}
	if !p.resets() {
		xf = parent.mul(xf)
	}
	if !xf.finite() {
		return fmt.Errorf("%w: the transform of %s", ErrDamaged, p.path)
	}
	if b := p.binding(); b != "" {
		bound = b
	}
	if p.typeName == "Mesh" {
		if err := s.mesh(p, xf, bound); err != nil {
			return fmt.Errorf("the mesh %s: %w", p.path, err)
		}
	}
	if _, ok := usdGprims[p.typeName]; ok {
		if err := s.gprim(p, xf, bound); err != nil {
			return fmt.Errorf("the %s %s: %w", p.typeName, p.path, err)
		}
	}
	for _, c := range p.children {
		if err := s.prim(c, xf, bound); err != nil {
			return err
		}
	}
	return nil
}

// text is the property name's single text value, "" for none.
func (p *usdPrim) text(name string) string {
	if prop := p.props[name]; prop != nil && prop.value.kind == usdText && len(prop.value.strs) == 1 {
		return prop.value.strs[0]
	}
	return ""
}

// shown reports whether p is drawn: active, visible and no guide.
func (p *usdPrim) shown() bool {
	if v, ok := p.meta["active"]; ok && v.kind == usdText && len(v.strs) == 1 && v.strs[0] == "false" {
		return false
	}
	return p.text("visibility") != "invisible" && p.text("purpose") != "guide"
}

// binding is the path of the material bound to p, "" for none.
func (p *usdPrim) binding() string {
	if prop := p.props["material:binding"]; prop != nil && len(prop.connect) > 0 {
		return resolveUSDPath(p.path, prop.connect[0])
	}
	return ""
}

// resolveUSDPath is the prim path target names, relative to the prim
// at from where it does not begin at the root.
func resolveUSDPath(from, target string) string {
	if strings.HasPrefix(target, "/") {
		return target
	}
	return path.Join(from, target)
}

// xformOps are the xformOpOrder of p.
func (p *usdPrim) xformOps() []string {
	if prop := p.props["xformOpOrder"]; prop != nil && prop.value.kind == usdText {
		return prop.value.strs
	}
	return nil
}

// resets reports whether p's transform ignores its parents'.
func (p *usdPrim) resets() bool { return slices.Contains(p.xformOps(), "!resetXformStack!") }

// transform is p's own transform: its xformOpOrder's ops, the first
// applied last.
func (p *usdPrim) transform() (xform, error) {
	xf := identity
	for _, name := range p.xformOps() {
		if name == "!resetXformStack!" {
			continue
		}
		op, inverted := strings.CutPrefix(name, "!invert!")
		m, err := p.xformOp(op)
		if err != nil {
			return xform{}, err
		}
		if inverted {
			var ok bool
			if m, ok = m.inverse(); !ok {
				return xform{}, fmt.Errorf("%w: %s cannot be inverted", ErrDamaged, name)
			}
		}
		xf = xf.mul(m)
	}
	return xf, nil
}

// usdRotationOrders are the axes each rotateABC op turns about, the
// first first.
var usdRotationOrders = map[string][3]int{
	"rotateXYZ": {0, 1, 2}, "rotateXZY": {0, 2, 1}, "rotateYXZ": {1, 0, 2},
	"rotateYZX": {1, 2, 0}, "rotateZXY": {2, 0, 1}, "rotateZYX": {2, 1, 0},
}

// xformOp is the transform of the op named op ("xformOp:kind" with an
// optional suffix).
func (p *usdPrim) xformOp(op string) (xform, error) {
	prop := p.props[op]
	parts := strings.Split(op, ":")
	if prop == nil || len(parts) < 2 || parts[0] != "xformOp" || prop.value.kind != usdNumbers {
		return xform{}, fmt.Errorf("%w: the transform op %s has no value", ErrDamaged, op)
	}
	v := prop.value.nums
	want := map[string]int{"translate": 3, "scale": 3, "orient": 4, "transform": 16, "rotateX": 1, "rotateY": 1, "rotateZ": 1}
	kind := parts[1]
	n, ok := want[kind]
	if axes, rot := usdRotationOrders[kind]; rot {
		if len(v) != 3 {
			return xform{}, fmt.Errorf("%w: %s of %d values", ErrDamaged, op, len(v))
		}
		return turn(axes[2], v[axes[2]]).mul(turn(axes[1], v[axes[1]])).mul(turn(axes[0], v[axes[0]])), nil
	}
	if !ok {
		return xform{}, fmt.Errorf("%w: the transform op %s", ErrUnsupported, op)
	}
	if len(v) != n {
		return xform{}, fmt.Errorf("%w: %s of %d values", ErrDamaged, op, len(v))
	}
	switch kind {
	case "translate":
		return translation(vec3{v[0], v[1], v[2]}), nil
	case "scale":
		return scaling(vec3{v[0], v[1], v[2]}), nil
	case "orient":
		q := vec3{v[1], v[2], v[3]}
		l := q.dot(q) + float64(v[0]*v[0])
		if l == 0 {
			return identity, nil
		}
		q = q.scale(1 / math.Sqrt(l))
		return rotation(q[0], q[1], q[2], v[0]/math.Sqrt(l)), nil
	case "transform":
		return transposed([16]float64(v)), nil
	}
	return turn(int(kind[len(kind)-1]-'X'), v[0]), nil
}

// usdPrimvar is a primvar of a mesh: its values, how wide each is, how
// they are spread over the mesh, and their indices where it has them.
type usdPrimvar struct {
	vals    []float64
	width   int
	interp  string
	indices []float64
}

// primvar is the mesh p's primvar or attribute name of width values
// each, false where it has none of that width.
func (p *usdPrim) primvar(name string, width int) (usdPrimvar, bool) {
	prop := p.props[name]
	if prop == nil || prop.value.kind != usdNumbers || prop.value.width != width || len(prop.value.nums) == 0 {
		return usdPrimvar{}, false
	}
	pv := usdPrimvar{vals: prop.value.nums, width: width, interp: prop.interp}
	if ix := p.props[name+":indices"]; ix != nil && ix.value.kind == usdNumbers && ix.value.width == 1 {
		pv.indices = ix.value.nums
	}
	return pv, true
}

// at is the primvar's value for corner (of all faces' corners) of face,
// at point, false where it holds none there.
func (pv usdPrimvar) at(face, corner, point int) ([]float64, bool) {
	var i int
	switch pv.interp {
	case "constant", "":
		i = 0
	case "uniform":
		i = face
	case "faceVarying":
		i = corner
	default:
		i = point
	}
	if pv.indices != nil {
		if i >= len(pv.indices) {
			return nil, false
		}
		i = int(pv.indices[i])
	}
	if i < 0 || (i+1)*pv.width > len(pv.vals) {
		return nil, false
	}
	return pv.vals[i*pv.width : (i+1)*pv.width], true
}

// usdSTNames are the primvars a mesh's texture coordinates are looked
// for in, where its material names none.
var usdSTNames = []string{"primvars:st", "primvars:st0", "primvars:UVMap", "primvars:uv", "primvars:map1"}

// mesh adds the mesh p under the transform xf, of the material bound
// as a GeomSubset of it binds each face, else as bound names.
func (s *usdScene) mesh(p *usdPrim, xf xform, bound string) error {
	points, ok := p.primvar("points", 3)
	if !ok {
		return nil
	}
	countsProp, indicesProp := p.props["faceVertexCounts"], p.props["faceVertexIndices"]
	if countsProp == nil || indicesProp == nil || countsProp.value.kind != usdNumbers || indicesProp.value.kind != usdNumbers {
		return fmt.Errorf("%w: a mesh without its faces", ErrDamaged)
	}
	counts, indices := countsProp.value.nums, indicesProp.value.nums
	nPoints := len(points.vals) / 3
	whole := s.material(bound)
	faceMats, err := s.subsets(p, whole, len(counts))
	if err != nil {
		return err
	}
	normals, hasNormals := p.primvar("primvars:normals", 3)
	if !hasNormals {
		normals, hasNormals = p.primvar("normals", 3)
		if hasNormals && normals.interp == "" {
			normals.interp = "vertex"
		}
	}
	colors, hasColors := p.primvar("primvars:displayColor", 3)
	first, firstTri := uint32(len(s.r.m.pos)), len(s.r.m.tris) //nolint:gosec // below MaxVertices
	corner := 0
	var poly []uint32
	for face, c := range counts {
		n := int(c)
		if float64(n) != c || n < 0 || corner+n > len(indices) {
			return fmt.Errorf("%w: face %d of %v corners, past the %d indices", ErrDamaged, face, c, len(indices))
		}
		mat := faceMats[face]
		st, hasST := s.st(p, mat)
		poly = poly[:0]
		for k := range n {
			pi := int(indices[corner+k])
			if pi < 0 || pi >= nPoints || float64(pi) != indices[corner+k] {
				return fmt.Errorf("%w: the point %v of %d", ErrDamaged, indices[corner+k], nPoints)
			}
			pos := vec3{points.vals[pi*3], points.vals[pi*3+1], points.vals[pi*3+2]}
			var nv vec3
			if v, ok := normals.at(face, corner+k, pi); hasNormals && ok {
				nv = vec3{v[0], v[1], v[2]}.normalized()
			}
			col := white
			if v, ok := colors.at(face, corner+k, pi); hasColors && ok {
				col = linear(v[0], v[1], v[2])
			}
			var uv [2]float32
			if v, ok := st.at(face, corner+k, pi); hasST && ok {
				uv = [2]float32{float32(v[0]), float32(1 - v[1])}
			}
			vi, err := s.r.m.vertex(xf, attribs{pos: pos, normal: nv, color: col, uv: uv})
			if err != nil {
				return err
			}
			poly = append(poly, vi)
		}
		corner += n
		if n >= 3 {
			if err := s.r.m.polygon(poly, mat.index); err != nil {
				return err
			}
		}
	}
	if !hasNormals && p.text("subdivisionScheme") != "none" {
		s.r.m.smooth(first, firstTri)
	}
	return nil
}

// st is the texture coordinates of mesh p for material mat: the primvar
// its texture reads, else the first of usdSTNames p has.
func (s *usdScene) st(p *usdPrim, mat usdMaterial) (usdPrimvar, bool) {
	names := usdSTNames
	if mat.st != "" {
		names = []string{"primvars:" + mat.st}
	}
	for _, name := range names {
		if pv, ok := p.primvar(name, 2); ok {
			if pv.interp == "" {
				pv.interp = "faceVarying"
			}
			return pv, true
		}
	}
	return usdPrimvar{}, false
}

// subsets are the materials of mesh p's faces: whole, but where a
// materialBind GeomSubset child binds its faces another.
func (s *usdScene) subsets(p *usdPrim, whole usdMaterial, faces int) ([]usdMaterial, error) {
	mats := make([]usdMaterial, faces)
	for i := range mats {
		mats[i] = whole
	}
	for _, c := range p.children {
		if c.spec != "def" || c.typeName != "GeomSubset" || c.text("elementType") != "face" {
			continue
		}
		if fam := c.text("familyName"); fam != "materialBind" && fam != "" {
			continue
		}
		b := c.binding()
		if b == "" {
			continue
		}
		mat := s.material(b)
		ix := c.props["indices"]
		if ix == nil || ix.value.kind != usdNumbers {
			continue
		}
		for _, f := range ix.value.nums {
			if f < 0 || f >= float64(faces) || f != float64(int(f)) {
				return nil, fmt.Errorf("%w: the subset %s holds face %v of %d", ErrDamaged, c.path, f, faces)
			}
			mats[int(f)] = mat
		}
	}
	return mats, nil
}

// material is the mesh material of the Material prim at matPath: its
// UsdPreviewSurface's diffuse colour or the texture that gives it, the
// default for a path that is none.
func (s *usdScene) material(matPath string) usdMaterial {
	if matPath == "" {
		return s.fallback
	}
	if m, ok := s.mats[matPath]; ok {
		return m
	}
	m := s.readMaterial(matPath)
	s.mats[matPath] = m
	return m
}

func (s *usdScene) readMaterial(matPath string) usdMaterial {
	prim := s.layer.byPath[matPath]
	if prim == nil || prim.typeName != "Material" {
		return s.fallback
	}
	surface := s.shader(prim.path, prim.props["outputs:surface"])
	if surface == nil || surface.text("info:id") != "UsdPreviewSurface" {
		return s.fallback
	}
	diffuse := surface.props["inputs:diffuseColor"]
	c := linear(0.18, 0.18, 0.18)
	if diffuse != nil && diffuse.value.kind == usdNumbers && len(diffuse.value.nums) == 3 {
		v := diffuse.value.nums
		c = linear(v[0], v[1], v[2])
	}
	tex := s.shader(surface.path, diffuse)
	if tex == nil || tex.text("info:id") != "UsdUVTexture" {
		return usdMaterial{index: s.r.m.material(c, -1)}
	}
	file := tex.props["inputs:file"]
	if file == nil || file.value.kind != usdAsset || len(file.value.strs) != 1 {
		return usdMaterial{index: s.r.m.material(c, -1)}
	}
	st := ""
	if reader := s.shader(tex.path, tex.props["inputs:st"]); reader != nil {
		st = reader.text("inputs:varname")
	}
	t := s.r.textureFileFrom(file.files, path.Join(file.dir, strings.TrimPrefix(file.value.strs[0], "./")))
	if t < 0 {
		return usdMaterial{index: s.r.m.material(c, -1), st: st}
	}
	return usdMaterial{index: s.r.m.material(white, t), st: st}
}

// shader is the prim the property prop of the prim at from connects
// to, nil for none.
func (s *usdScene) shader(from string, prop *usdProp) *usdPrim {
	if prop == nil || len(prop.connect) == 0 {
		return nil
	}
	target, _, _ := strings.Cut(resolveUSDPath(from, prop.connect[0]), ".")
	return s.layer.byPath[target]
}

// usdz reads a USDZ archive: its first file, a USD layer, the files its
// layer names read from the archive.
func (r *reader) usdz(data []byte) error {
	files, root, err := r.openPackage(data)
	if err != nil {
		return err
	}
	r.files = files
	layer, err := r.file(root)
	if err != nil {
		return err
	}
	return r.usd(layer, path.Dir(root))
}

// openPackage opens the USDZ archive data: the files it holds, read
// within what is left of the bytes the model may read, and its root
// layer, its first file, which a USD layer must be.
func (r *reader) openPackage(data []byte) (Files, string, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", fmt.Errorf("%w: the archive: %w", ErrDamaged, err)
	}
	entries := make(map[string]*zip.File, len(z.File))
	for _, f := range z.File {
		entries[path.Clean(f.Name)] = f
	}
	files := func(name string) ([]byte, error) {
		f, ok := entries[path.Clean(name)]
		if !ok {
			return nil, fmt.Errorf("model: %s: %w", name, fs.ErrNotExist)
		}
		return readZipEntry(f, r.m.lim.input-r.read)
	}
	i := slices.IndexFunc(z.File, func(f *zip.File) bool { return !f.FileInfo().IsDir() })
	if i < 0 {
		return nil, "", fmt.Errorf("%w: an empty archive", ErrDamaged)
	}
	root := z.File[i]
	switch strings.ToLower(path.Ext(root.Name)) {
	case ".usda", ".usd", ".usdc":
	default:
		return nil, "", fmt.Errorf("%w: the archive begins with %s, no USD layer", ErrDamaged, root.Name)
	}
	return files, path.Clean(root.Name), nil
}

// readZipEntry reads the archive's file f, of at most limit bytes.
func readZipEntry(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(max(limit, 0)) {
		return nil, fmt.Errorf("%w: %s of %d bytes", ErrTooLarge, f.Name, f.UncompressedSize64)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, f.Name, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, max(limit, 0)+1))
	switch {
	case err != nil && !errors.Is(err, io.EOF):
		return nil, fmt.Errorf("%w: %s: %w", ErrDamaged, f.Name, err)
	case uint64(len(data)) != f.UncompressedSize64:
		return nil, fmt.Errorf("%w: %s holds %d bytes, not %d", ErrDamaged, f.Name, len(data), f.UncompressedSize64)
	}
	return data, nil
}
