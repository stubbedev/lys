package model

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// The layout of an Alembic archive in its Ogawa container (Alembic's
// lib/Alembic/Ogawa and AbcCoreOgawa, BSD-3-Clause): a 16-byte header of
// the magic, a byte saying it was closed cleanly, a 16-bit version and
// where its top group lies, then groups (a count of children and where
// each lies, the top bit marking data) and data (a size and its bytes).
const (
	ogawaMagic     = "Ogawa"
	ogawaHeader    = 16
	ogawaFrozen    = 0xff
	ogawaVersion   = 1
	ogawaDataBit   = 1 << 63
	ogawaPosMask   = ogawaDataBit - 1
	abcMinVersion  = 9999
	abcSampleKey   = 16
	maxABCDepth    = 256
	maxABCGroups   = 1 << 20
	abcHashesBytes = 32
	hdf5Magic      = "\x89HDF\r\n\x1a\n"
)

// The kinds of an Alembic property, and its plain old data types by
// their numbers.
const (
	abcCompound = 0
	abcScalar   = 1
	abcArray    = 2

	abcInt32   = 6
	abcFloat32 = 10
	abcFloat64 = 11
	abcUint8   = 1
)

// abcPODSizes are the bytes of each plain old data type, by number.
var abcPODSizes = [...]int{1, 1, 1, 2, 2, 4, 4, 8, 8, 2, 4, 8}

// ogawa is an Ogawa container being read: its bytes, and the groups
// read so far.
type ogawa struct {
	data   []byte
	groups int
}

// ogawaGroup is a group's children, each where it lies, data marked by
// the top bit.
type ogawaGroup []uint64

// group reads the group at pos.
func (o *ogawa) group(pos uint64) (ogawaGroup, error) {
	if o.groups++; o.groups > maxABCGroups {
		return nil, fmt.Errorf("%w: more than %d groups", ErrTooLarge, maxABCGroups)
	}
	if pos == 0 {
		return nil, nil
	}
	if pos > uint64(len(o.data))-8 || pos < ogawaHeader {
		return nil, fmt.Errorf("%w: a group at %d past the archive", ErrDamaged, pos)
	}
	n := binary.LittleEndian.Uint64(o.data[pos:])
	if n > (uint64(len(o.data))-pos-8)/8 {
		return nil, fmt.Errorf("%w: a group of %d children at %d", ErrDamaged, n, pos)
	}
	g := make(ogawaGroup, n)
	for i := range g {
		g[i] = binary.LittleEndian.Uint64(o.data[pos+8+uint64(i)*8:])
	}
	return g, nil
}

// child is child i of g as a group, an error for one that is data.
func (o *ogawa) child(g ogawaGroup, i int) (ogawaGroup, error) {
	if i < 0 || i >= len(g) || g[i]&ogawaDataBit != 0 {
		return nil, fmt.Errorf("%w: child %d of a group of %d is no group", ErrDamaged, i, len(g))
	}
	return o.group(g[i])
}

// bytesAt is child i of g as data, an error for one that is a group.
func (o *ogawa) bytesAt(g ogawaGroup, i int) ([]byte, error) {
	if i < 0 || i >= len(g) || g[i]&ogawaDataBit == 0 {
		return nil, fmt.Errorf("%w: child %d of a group of %d is no data", ErrDamaged, i, len(g))
	}
	pos := g[i] & ogawaPosMask
	if pos == 0 {
		return nil, nil
	}
	if pos > uint64(len(o.data))-8 || pos < ogawaHeader {
		return nil, fmt.Errorf("%w: data at %d past the archive", ErrDamaged, pos)
	}
	n := binary.LittleEndian.Uint64(o.data[pos:])
	if n > uint64(len(o.data))-pos-8 {
		return nil, fmt.Errorf("%w: data of %d bytes at %d", ErrDamaged, n, pos)
	}
	return o.data[pos+8 : pos+8+n], nil
}

// abcProperty is a property of a compound: its name, kind, plain old
// data type and extent, metadata, and the group of its samples.
type abcProperty struct {
	name   string
	kind   int
	pod    int
	extent int
	meta   map[string]string
	group  ogawaGroup
}

// abcArchive is an Alembic archive being read: its container and its
// indexed metadata.
type abcArchive struct {
	o    *ogawa
	meta []map[string]string
}

// abc reads an Alembic archive in its Ogawa container: its objects'
// hierarchy, their transforms (Xform schemas, which may not inherit
// their parents'), and the polygon meshes and subdivision surfaces
// among them, the first sample of each: their points, faces and, where
// they have them, normals. A subdivision surface is lit smooth. An
// archive of the older HDF5 container is not read.
func (r *reader) abc(data []byte) error {
	if strings.HasPrefix(string(data[:min(len(data), len(hdf5Magic))]), hdf5Magic) {
		return fmt.Errorf("%w: an Alembic archive in an HDF5 container", ErrUnsupported)
	}
	if len(data) < ogawaHeader || string(data[:len(ogawaMagic)]) != ogawaMagic {
		return fmt.Errorf("%w: no Ogawa header", ErrDamaged)
	}
	if data[5] != ogawaFrozen {
		return fmt.Errorf("%w: an archive not closed when it was written", ErrDamaged)
	}
	if v := binary.BigEndian.Uint16(data[6:]); v != ogawaVersion {
		return fmt.Errorf("%w: Ogawa version %d", ErrUnsupported, v)
	}
	a := &abcArchive{o: &ogawa{data: data}}
	top, err := a.o.group(binary.LittleEndian.Uint64(data[8:]))
	if err != nil {
		return err
	}
	if len(top) < 6 {
		return fmt.Errorf("%w: an archive of %d parts", ErrDamaged, len(top))
	}
	ver, err := a.o.bytesAt(top, 1)
	if err != nil {
		return err
	}
	if len(ver) != 4 || int32(binary.LittleEndian.Uint32(ver)) < abcMinVersion { //nolint:gosec // the stored bits
		return fmt.Errorf("%w: an Alembic file of version %v", ErrUnsupported, ver)
	}
	indexed, err := a.o.bytesAt(top, 5)
	if err != nil {
		return err
	}
	if a.meta, err = abcIndexedMeta(indexed); err != nil {
		return err
	}
	root, err := a.o.child(top, 2)
	if err != nil {
		return err
	}
	mat := r.m.material(defaultGrey, -1)
	return r.abcObject(a, root, identity, mat, 0)
}

// abcIndexedMeta reads the metadata objects and properties name by
// index: each a byte of size and its text, after the empty one at 0.
func abcIndexedMeta(b []byte) ([]map[string]string, error) {
	out := []map[string]string{{}}
	for len(b) > 0 {
		n := int(b[0])
		if 1+n > len(b) {
			return nil, fmt.Errorf("%w: indexed metadata cut short", ErrDamaged)
		}
		out = append(out, abcMetaData(string(b[1:1+n])))
		b = b[1+n:]
	}
	return out, nil
}

// abcMetaData reads metadata, key=value pairs each ended by a semicolon.
func abcMetaData(s string) map[string]string {
	out := map[string]string{}
	for kv := range strings.SplitSeq(s, ";") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			out[k] = v
		}
	}
	return out
}

// abcObject adds the object g, under the transform parent: its
// properties' Xform or mesh schema, and its children, the groups
// between its properties (child 0) and its headers (its last child).
func (r *reader) abcObject(a *abcArchive, g ogawaGroup, parent xform, mat uint32, depth int) error {
	if depth > maxABCDepth {
		return fmt.Errorf("%w: objects nested past %d", ErrDamaged, maxABCDepth)
	}
	if len(g) == 0 {
		return nil
	}
	xf := parent
	var props []abcProperty
	if g[0]&ogawaDataBit == 0 {
		pg, err := a.o.child(g, 0)
		if err != nil {
			return err
		}
		if props, err = a.compound(pg); err != nil {
			return err
		}
	}
	for _, p := range props {
		if p.kind != abcCompound {
			continue
		}
		var err error
		switch {
		case p.name == ".xform":
			xf, err = a.xform(p, parent)
		case p.name == ".geom" && (strings.HasPrefix(p.meta["schema"], "AbcGeom_PolyMesh") || strings.HasPrefix(p.meta["schema"], "AbcGeom_SubD")):
			err = r.abcMesh(a, p, xf, mat, strings.HasPrefix(p.meta["schema"], "AbcGeom_SubD"))
		}
		if err != nil {
			return fmt.Errorf("the object's %s: %w", p.name, err)
		}
	}
	if !xf.finite() {
		return fmt.Errorf("%w: an object's transform", ErrDamaged)
	}
	for i := 1; i < len(g)-1; i++ {
		if g[i]&ogawaDataBit != 0 {
			continue
		}
		c, err := a.o.child(g, i)
		if err != nil {
			return err
		}
		if err := r.abcObject(a, c, xf, mat, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// compound reads the properties of the compound g: their headers, its
// last child, each naming the group of the child it is the index of.
func (a *abcArchive) compound(g ogawaGroup) ([]abcProperty, error) {
	if len(g) == 0 || g[len(g)-1]&ogawaDataBit == 0 {
		return nil, nil
	}
	b, err := a.o.bytesAt(g, len(g)-1)
	if err != nil {
		return nil, err
	}
	var out []abcProperty
	for len(b) > 0 {
		p, rest, err := a.propertyHeader(b)
		if err != nil {
			return nil, err
		}
		b = rest
		if i := len(out); i < len(g)-1 && g[i]&ogawaDataBit == 0 {
			if p.group, err = a.o.child(g, i); err != nil {
				return nil, err
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// propertyHeader reads a property's header: a word of its kind, the
// size its numbers take, its plain old data type, whether it names its
// time sampling, whether it lists its first and last changed samples,
// its extent and its metadata's index; then its sample count and those,
// its name, and its metadata where it is not indexed.
func (a *abcArchive) propertyHeader(b []byte) (abcProperty, []byte, error) {
	if len(b) < 4 {
		return abcProperty{}, nil, fmt.Errorf("%w: a property header cut short", ErrDamaged)
	}
	info := binary.LittleEndian.Uint32(b)
	b = b[4:]
	hint := int(info >> 2 & 3)
	num := func() (int, error) {
		size := [...]int{1, 2, 4, 0}[hint]
		if size == 0 || len(b) < size {
			return 0, fmt.Errorf("%w: a property header's number cut short", ErrDamaged)
		}
		var v uint32
		switch size {
		case 1:
			v = uint32(b[0])
		case 2:
			v = uint32(binary.LittleEndian.Uint16(b))
		default:
			v = binary.LittleEndian.Uint32(b)
		}
		b = b[size:]
		return int(v), nil
	}
	p := abcProperty{kind: int(info & 3)}
	if p.kind == 3 {
		p.kind = abcArray
	}
	if p.kind != abcCompound {
		p.pod, p.extent = int(info>>4&0xf), int(info>>12&0xff)
		if p.pod > 13 {
			return abcProperty{}, nil, fmt.Errorf("%w: a property of data type %d", ErrDamaged, p.pod)
		}
		reads := 1
		if info&0x200 != 0 {
			reads += 2
		}
		if info&0x100 != 0 {
			reads++
		}
		for range reads {
			if _, err := num(); err != nil {
				return abcProperty{}, nil, err
			}
		}
	}
	n, err := num()
	if err != nil {
		return abcProperty{}, nil, err
	}
	if n == 0 || n > len(b) {
		return abcProperty{}, nil, fmt.Errorf("%w: a property name of %d bytes", ErrDamaged, n)
	}
	p.name, b = string(b[:n]), b[n:]
	switch idx := int(info >> 20 & 0xff); {
	case idx == 0xff:
		n, err := num()
		if err != nil || n > len(b) {
			return abcProperty{}, nil, fmt.Errorf("%w: a property's metadata cut short", ErrDamaged)
		}
		p.meta, b = abcMetaData(string(b[:n])), b[n:]
	case idx < len(a.meta):
		p.meta = a.meta[idx]
	default:
		return abcProperty{}, nil, fmt.Errorf("%w: metadata %d of %d", ErrDamaged, idx, len(a.meta))
	}
	return p, b, nil
}

// find is the property of props named name.
func find(props []abcProperty, name string) (abcProperty, bool) {
	for _, p := range props {
		if p.name == name {
			return p, true
		}
	}
	return abcProperty{}, false
}

// sample is a property's first sample as numbers: a scalar's values or
// an array's elements, extent numbers each, the 16-byte key before them
// read past.
func (a *abcArchive) sample(p abcProperty) ([]float64, error) {
	if p.kind == abcCompound || p.pod >= len(abcPODSizes) || len(p.group) == 0 {
		return nil, fmt.Errorf("%w: the property %s holds no numbers", ErrDamaged, p.name)
	}
	b, err := a.o.bytesAt(p.group, 0)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, nil
	}
	if len(b) < abcSampleKey {
		return nil, fmt.Errorf("%w: a sample of %d bytes", ErrDamaged, len(b))
	}
	b = b[abcSampleKey:]
	size := abcPODSizes[p.pod]
	out := make([]float64, len(b)/size)
	for i := range out {
		e := b[i*size:]
		switch p.pod {
		case 0, abcUint8:
			out[i] = float64(e[0])
		case 2:
			out[i] = float64(int8(e[0])) //nolint:gosec // the stored bits
		case 3:
			out[i] = float64(binary.LittleEndian.Uint16(e))
		case 4:
			out[i] = float64(int16(binary.LittleEndian.Uint16(e))) //nolint:gosec // the stored bits
		case 5:
			out[i] = float64(binary.LittleEndian.Uint32(e))
		case abcInt32:
			out[i] = float64(int32(binary.LittleEndian.Uint32(e))) //nolint:gosec // the stored bits
		case 7:
			out[i] = float64(binary.LittleEndian.Uint64(e))
		case 8:
			out[i] = float64(int64(binary.LittleEndian.Uint64(e))) //nolint:gosec // the stored bits
		case 9:
			out[i] = halfToFloat(binary.LittleEndian.Uint16(e))
		case abcFloat32:
			out[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(e)))
		case abcFloat64:
			out[i] = math.Float64frombits(binary.LittleEndian.Uint64(e))
		}
	}
	return out, nil
}

// The transform operations of an Xform schema, by the high nibble of
// their codes.
const (
	abcScaleOp = iota
	abcTranslateOp
	abcRotateOp
	abcMatrixOp
	abcRotateXOp
	abcRotateYOp
	abcRotateZOp
)

// abcOpChannels are the values each operation takes.
var abcOpChannels = [...]int{3, 3, 4, 16, 1, 1, 1}

// xform is an Xform schema's transform under parent: its operations
// (.ops, a code each) applied in turn, the first last, each taking its
// values from .vals in order; its parent's not under it where .inherits
// says it does not inherit them.
func (a *abcArchive) xform(p abcProperty, parent xform) (xform, error) {
	props, err := a.compound(p.group)
	if err != nil {
		return xform{}, err
	}
	if inh, ok := find(props, ".inherits"); ok {
		if v, err := a.sample(inh); err == nil && len(v) == 1 && v[0] == 0 {
			parent = identity
		}
	}
	opsProp, ok := find(props, ".ops")
	if !ok {
		return parent, nil
	}
	ops, err := a.sample(opsProp)
	if err != nil {
		return xform{}, err
	}
	var vals []float64
	if v, ok := find(props, ".vals"); ok {
		if vals, err = a.sample(v); err != nil {
			return xform{}, err
		}
	}
	xf := parent
	for _, code := range ops {
		typ := int(code) >> 4
		if typ >= len(abcOpChannels) {
			return xform{}, fmt.Errorf("%w: a transform operation of type %d", ErrDamaged, typ)
		}
		n := abcOpChannels[typ]
		if len(vals) < n {
			return xform{}, fmt.Errorf("%w: a transform's values cut short", ErrDamaged)
		}
		v := vals[:n]
		vals = vals[n:]
		var m xform
		switch typ {
		case abcScaleOp:
			m = scaling(vec3{v[0], v[1], v[2]})
		case abcTranslateOp:
			m = translation(vec3{v[0], v[1], v[2]})
		case abcRotateOp:
			m = axisRotation(vec3{v[0], v[1], v[2]}, v[3])
		case abcMatrixOp:
			m = transposed([16]float64(v))
		default:
			m = turn(typ-abcRotateXOp, v[0])
		}
		xf = xf.mul(m)
	}
	return xf, nil
}

// abcMesh adds a polygon mesh's (or subdivision surface's, smooth)
// first sample under xf: its points (P), faces (.faceCounts of
// .faceIndices) and normals (N, an array or an indexed compound of
// .vals and .indices) by face corner or by point as its geometry scope
// says.
func (r *reader) abcMesh(a *abcArchive, geom abcProperty, xf xform, mat uint32, subd bool) error {
	props, err := a.compound(geom.group)
	if err != nil {
		return err
	}
	get := func(name string) ([]float64, error) {
		p, ok := find(props, name)
		if !ok {
			return nil, fmt.Errorf("%w: a mesh without %s", ErrDamaged, name)
		}
		return a.sample(p)
	}
	points, err := get("P")
	if err != nil {
		return err
	}
	counts, err := get(".faceCounts")
	if err != nil {
		return err
	}
	indices, err := get(".faceIndices")
	if err != nil {
		return err
	}
	normals, byCorner, err := a.abcNormals(props)
	if err != nil {
		return err
	}
	nPoints := len(points) / 3
	first, firstTri := uint32(len(r.m.pos)), len(r.m.tris) //nolint:gosec // below MaxVertices
	corner := 0
	var poly []uint32
	for _, c := range counts {
		n := int(c)
		if n < 0 || corner+n > len(indices) {
			return fmt.Errorf("%w: a face of %v corners past the %d indices", ErrDamaged, c, len(indices))
		}
		poly = poly[:0]
		for k := range n {
			pi := int(indices[corner+k])
			if pi < 0 || pi >= nPoints {
				return fmt.Errorf("%w: the point %d of %d", ErrDamaged, pi, nPoints)
			}
			var nv vec3
			at := pi
			if byCorner {
				at = corner + k
			}
			if (at+1)*3 <= len(normals) {
				nv = vec3{normals[at*3], normals[at*3+1], normals[at*3+2]}.normalized()
			}
			v, err := r.m.vertex(xf, attribs{pos: vec3{points[pi*3], points[pi*3+1], points[pi*3+2]}, normal: nv, color: white})
			if err != nil {
				return err
			}
			poly = append(poly, v)
		}
		corner += n
		if n >= 3 {
			if err := r.m.polygon(poly, mat); err != nil {
				return err
			}
		}
	}
	if subd && len(normals) == 0 {
		r.m.smooth(first, firstTri)
	}
	return nil
}

// abcNormals are a mesh's normals (N), expanded through their indices
// where they are an indexed compound, and whether they are by face
// corner (a face-varying geometry scope) rather than by point; none
// where the mesh has none.
func (a *abcArchive) abcNormals(props []abcProperty) ([]float64, bool, error) {
	n, ok := find(props, "N")
	if !ok {
		return nil, false, nil
	}
	byCorner := n.meta["geoScope"] == "fvr"
	if n.kind != abcCompound {
		v, err := a.sample(n)
		return v, byCorner, err
	}
	sub, err := a.compound(n.group)
	if err != nil {
		return nil, false, err
	}
	valsProp, ok := find(sub, ".vals")
	if !ok {
		return nil, false, nil
	}
	vals, err := a.sample(valsProp)
	if err != nil {
		return nil, false, err
	}
	if valsProp.meta["geoScope"] == "fvr" {
		byCorner = true
	}
	idxProp, ok := find(sub, ".indices")
	if !ok {
		return vals, byCorner, nil
	}
	idx, err := a.sample(idxProp)
	if err != nil {
		return nil, false, err
	}
	out := make([]float64, 0, len(idx)*3)
	for _, i := range idx {
		k := int(i)
		if k < 0 || (k+1)*3 > len(vals) {
			return nil, false, fmt.Errorf("%w: the normal %d of %d", ErrDamaged, k, len(vals)/3)
		}
		out = append(out, vals[k*3:k*3+3]...)
	}
	return out, byCorner, nil
}
