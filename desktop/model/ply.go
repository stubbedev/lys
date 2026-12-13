package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"
)

// plyEncoding is how a PLY file's elements are stored.
type plyEncoding uint8

const (
	plyASCII plyEncoding = iota
	plyLittle
	plyBig
)

// plyType is a PLY scalar type.
type plyType uint8

const (
	plyInt8 plyType = iota + 1
	plyUint8
	plyInt16
	plyUint16
	plyInt32
	plyUint32
	plyFloat32
	plyFloat64
)

// plyTypes are the scalar types by the names PLY gives them.
var plyTypes = map[string]plyType{
	"char": plyInt8, "int8": plyInt8, "uchar": plyUint8, "uint8": plyUint8,
	"short": plyInt16, "int16": plyInt16, "ushort": plyUint16, "uint16": plyUint16,
	"int": plyInt32, "int32": plyInt32, "uint": plyUint32, "uint32": plyUint32,
	"float": plyFloat32, "float32": plyFloat32, "double": plyFloat64, "float64": plyFloat64,
}

func (t plyType) size() int {
	switch t {
	case plyInt8, plyUint8:
		return 1
	case plyInt16, plyUint16:
		return 2
	case plyFloat64:
		return 8
	}
	return 4
}

// unit is the scale that takes the type's values to 0 to 1, as a
// colour channel stored in it is: an integer channel is out of its
// maximum, a float one already is.
func (t plyType) unit() float64 {
	switch t {
	case plyUint8, plyInt8:
		return 255
	case plyUint16, plyInt16:
		return 65535
	case plyFloat32, plyFloat64:
		return 1
	}
	return math.MaxUint32
}

// plyProperty is a property of an element: its name, its type, and for
// a list, the type of its count.
type plyProperty struct {
	name  string
	typ   plyType
	count plyType
}

// plyElement is a kind of element a PLY file holds, how many, and their
// properties.
type plyElement struct {
	name  string
	n     int
	props []plyProperty
}

// plyHeader is what a PLY file's header says: its encoding, its
// elements in order, the texture a comment names, and where its body
// begins.
type plyHeader struct {
	enc      plyEncoding
	elements []plyElement
	texture  string
	body     int
}

// maxPLYHeader bounds the header of a PLY file.
const maxPLYHeader = 1 << 16

func parsePLYHeader(data []byte) (plyHeader, error) {
	var h plyHeader
	if !bytes.HasPrefix(data, []byte("ply")) {
		return h, fmt.Errorf("%w: no ply magic", ErrDamaged)
	}
	end := bytes.Index(data[:min(len(data), maxPLYHeader)], []byte("end_header"))
	if end < 0 {
		return h, fmt.Errorf("%w: no end to the header within %d bytes", ErrDamaged, maxPLYHeader)
	}
	h.body = end + len("end_header")
	switch {
	case bytes.HasPrefix(data[h.body:], []byte("\r\n")):
		h.body += 2
	case bytes.HasPrefix(data[h.body:], []byte("\n")):
		h.body++
	default:
		return h, fmt.Errorf("%w: end_header ends no line", ErrDamaged)
	}
	format := false
	var fs [][]byte
	for _, line := range lines(data[:end]) {
		fs = fields(line, fs)
		if len(fs) == 0 {
			continue
		}
		switch string(fs[0]) {
		case "format":
			if len(fs) < 3 || string(fs[2]) != "1.0" {
				return h, fmt.Errorf("%w: the format line %q", ErrUnsupported, line)
			}
			switch string(fs[1]) {
			case "ascii":
				h.enc = plyASCII
			case "binary_little_endian":
				h.enc = plyLittle
			case "binary_big_endian":
				h.enc = plyBig
			default:
				return h, fmt.Errorf("%w: the encoding %q", ErrUnsupported, fs[1])
			}
			format = true
		case "comment", "obj_info":
			if len(fs) > 2 && strings.EqualFold(string(fs[1]), "TextureFile") {
				h.texture = string(bytes.Join(fs[2:], []byte{' '}))
			}
		case "element":
			if len(fs) != 3 {
				return h, fmt.Errorf("%w: the element line %q", ErrDamaged, line)
			}
			n, err := integer(fs[2])
			if err != nil || n < 0 || n > len(data) {
				return h, fmt.Errorf("%w: %q elements in %d bytes", ErrDamaged, fs[2], len(data))
			}
			h.elements = append(h.elements, plyElement{name: string(fs[1]), n: n})
		case "property":
			if err := h.property(fs); err != nil {
				return h, err
			}
		}
	}
	if !format {
		return h, fmt.Errorf("%w: no format line", ErrDamaged)
	}
	return h, nil
}

// property adds the property a property line declares to the last
// element.
func (h *plyHeader) property(fs [][]byte) error {
	if len(h.elements) == 0 {
		return fmt.Errorf("%w: a property before any element", ErrDamaged)
	}
	e := &h.elements[len(h.elements)-1]
	switch {
	case len(fs) == 3:
		t, ok := plyTypes[string(fs[1])]
		if !ok {
			return fmt.Errorf("%w: the type %q", ErrDamaged, fs[1])
		}
		e.props = append(e.props, plyProperty{name: string(fs[2]), typ: t})
	case len(fs) == 5 && string(fs[1]) == "list":
		c, cok := plyTypes[string(fs[2])]
		t, tok := plyTypes[string(fs[3])]
		if !cok || !tok || c == plyFloat32 || c == plyFloat64 {
			return fmt.Errorf("%w: the list of %q counted in %q", ErrDamaged, fs[3], fs[2])
		}
		e.props = append(e.props, plyProperty{name: string(fs[4]), typ: t, count: c})
	default:
		return fmt.Errorf("%w: the property line %q", ErrDamaged, bytes.Join(fs, []byte{' '}))
	}
	return nil
}

// plyBody reads the values of a PLY file's elements in turn.
type plyBody struct {
	enc  plyEncoding
	data []byte
	at   int
	fs   [][]byte
	line int
}

// scalar is the next value, of type t.
func (b *plyBody) scalar(t plyType) (float64, error) {
	if b.enc == plyASCII {
		return b.word()
	}
	n := t.size()
	if b.at+n > len(b.data) {
		return 0, fmt.Errorf("%w: the elements end early", ErrDamaged)
	}
	p := b.data[b.at : b.at+n]
	b.at += n
	var order binary.ByteOrder = binary.LittleEndian
	if b.enc == plyBig {
		order = binary.BigEndian
	}
	var v float64
	switch t {
	case plyInt8:
		v = float64(int8(p[0])) //nolint:gosec // reinterpreting the stored bits
	case plyUint8:
		v = float64(p[0])
	case plyInt16:
		v = float64(int16(order.Uint16(p))) //nolint:gosec // reinterpreting the stored bits
	case plyUint16:
		v = float64(order.Uint16(p))
	case plyInt32:
		v = float64(int32(order.Uint32(p))) //nolint:gosec // reinterpreting the stored bits
	case plyUint32:
		v = float64(order.Uint32(p))
	case plyFloat32:
		v = float64(math.Float32frombits(order.Uint32(p)))
	case plyFloat64:
		v = math.Float64frombits(order.Uint64(p))
	}
	if !(vec3{v}).finite() {
		return 0, fmt.Errorf("%w: the value %v", ErrDamaged, v)
	}
	return v, nil
}

// word is the next number of an ASCII body, which may run on to the
// lines after.
func (b *plyBody) word() (float64, error) {
	for len(b.fs) == 0 {
		if b.at >= len(b.data) {
			return 0, fmt.Errorf("%w: the elements end early", ErrDamaged)
		}
		end := bytes.IndexByte(b.data[b.at:], '\n')
		if end < 0 {
			end = len(b.data) - b.at
		}
		b.fs = fields(b.data[b.at:b.at+end], b.fs[:0])
		b.at += end + 1
		b.line++
	}
	v, err := number(b.fs[0])
	b.fs = b.fs[1:]
	if err != nil {
		return 0, fmt.Errorf("line %d of the elements: %w", b.line, err)
	}
	return v, nil
}

// plyVertexAttrs are the vertex properties a PLY model is drawn with,
// each among the names writers give it.
var plyVertexAttrs = [...][]string{
	{"x"},
	{"y"},
	{"z"},
	{"nx", "normal_x"},
	{"ny", "normal_y"},
	{"nz", "normal_z"},
	{"red", "r", "diffuse_red"},
	{"green", "g", "diffuse_green"},
	{"blue", "b", "diffuse_blue"},
	{"s", "u", "texture_u", "texture_s"},
	{"t", "v", "texture_v", "texture_t"},
}

// The indices of plyVertexAttrs.
const (
	plyX = iota
	plyY
	plyZ
	plyNX
	plyNY
	plyNZ
	plyRed
	plyGreen
	plyBlue
	plyS
	plyT
	plyAttrs
)

// ply reads a PLY file, ASCII or binary: its vertices' positions and,
// where it has them, normals, colours and texture coordinates (the
// texture a TextureFile comment names), and its faces' vertex_indices
// (or vertex_index) polygons, in their own colour where they list one.
// Other elements and properties are read past.
func (r *reader) ply(data []byte) error {
	h, err := parsePLYHeader(data)
	if err != nil {
		return err
	}
	tex := int32(-1)
	if h.texture != "" {
		tex = r.textureFile(h.texture)
	}
	mat := r.m.material(white, tex)
	b := &plyBody{enc: h.enc, data: data, at: h.body}
	var verts []uint32
	colored := false
	for _, e := range h.elements {
		switch e.name {
		case "vertex":
			var own bool
			if verts, own, err = r.plyVertices(b, e); err != nil {
				return fmt.Errorf("the vertices: %w", err)
			}
			colored = colored || own
		case "face":
			own, err := r.plyFaces(b, e, verts, mat)
			if err != nil {
				return fmt.Errorf("the faces: %w", err)
			}
			colored = colored || own
		default:
			if err := b.skip(e); err != nil {
				return fmt.Errorf("the %s elements: %w", e.name, err)
			}
		}
	}
	if !colored && tex < 0 {
		r.m.mats[mat].color = defaultGrey
	}
	return nil
}

// skip reads past the elements of e.
func (b *plyBody) skip(e plyElement) error {
	for range e.n {
		for _, p := range e.props {
			if _, err := b.list(p, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

// list reads the property p, a scalar or a list, its values into dst.
func (b *plyBody) list(p plyProperty, dst []float64) ([]float64, error) {
	dst = dst[:0]
	if p.count == 0 {
		v, err := b.scalar(p.typ)
		return append(dst, v), err
	}
	n, err := b.scalar(p.count)
	if err != nil {
		return nil, err
	}
	if n < 0 || n > float64(len(b.data)) {
		return nil, fmt.Errorf("%w: a list of %v values", ErrDamaged, n)
	}
	for range int(n) {
		v, err := b.scalar(p.typ)
		if err != nil {
			return nil, err
		}
		dst = append(dst, v)
	}
	return dst, nil
}

// plyVertices reads the vertex elements e into vertices, and reports
// whether they carry colours.
func (r *reader) plyVertices(b *plyBody, e plyElement) ([]uint32, bool, error) {
	var at [plyAttrs]int
	var unit [plyAttrs]float64
	for i, names := range plyVertexAttrs {
		at[i] = slices.IndexFunc(e.props, func(p plyProperty) bool { return p.count == 0 && slices.Contains(names, p.name) })
		if at[i] >= 0 {
			unit[i] = e.props[at[i]].typ.unit()
		}
	}
	if at[plyX] < 0 || at[plyY] < 0 || at[plyZ] < 0 {
		return nil, false, fmt.Errorf("%w: vertices without x, y and z", ErrDamaged)
	}
	normals := at[plyNX] >= 0 && at[plyNY] >= 0 && at[plyNZ] >= 0
	colors := at[plyRed] >= 0 && at[plyGreen] >= 0 && at[plyBlue] >= 0
	uvs := at[plyS] >= 0 && at[plyT] >= 0
	if e.n > r.m.lim.vertices {
		return nil, false, fmt.Errorf("%w: %d vertices", ErrTooLarge, e.n)
	}
	verts := make([]uint32, 0, e.n)
	vals := make([]float64, len(e.props))
	var buf []float64
	for range e.n {
		for i, p := range e.props {
			got, err := b.list(p, buf)
			if err != nil {
				return nil, false, err
			}
			buf, vals[i] = got, 0
			if len(got) > 0 {
				vals[i] = got[0]
			}
		}
		get := func(a int) float64 { return vals[at[a]] }
		var n vec3
		if normals {
			n = vec3{get(plyNX), get(plyNY), get(plyNZ)}.normalized()
		}
		c := white
		if colors {
			c = srgb(get(plyRed)/unit[plyRed], get(plyGreen)/unit[plyGreen], get(plyBlue)/unit[plyBlue])
		}
		var uv [2]float32
		if uvs {
			uv = [2]float32{float32(get(plyS)), float32(1 - get(plyT))}
		}
		v, err := r.m.vertex(identity, attribs{pos: vec3{get(plyX), get(plyY), get(plyZ)}, normal: n, color: c, uv: uv})
		if err != nil {
			return nil, false, err
		}
		verts = append(verts, v)
	}
	return verts, colors, nil
}

// plyFaces reads the face elements e, polygons of verts, of material
// mat or in their own colour, and reports whether they carry colours.
func (r *reader) plyFaces(b *plyBody, e plyElement, verts []uint32, mat uint32) (bool, error) {
	idx := slices.IndexFunc(e.props, func(p plyProperty) bool {
		return p.count != 0 && (p.name == "vertex_indices" || p.name == "vertex_index")
	})
	if idx < 0 {
		return false, fmt.Errorf("%w: faces without vertex_indices", ErrDamaged)
	}
	var color [3]int
	for i, names := range plyVertexAttrs[plyRed : plyBlue+1] {
		color[i] = slices.IndexFunc(e.props, func(p plyProperty) bool { return p.count == 0 && slices.Contains(names, p.name) })
	}
	own := color[0] >= 0 && color[1] >= 0 && color[2] >= 0
	vals := make([]float64, len(e.props))
	var corners []float64
	var buf []float64
	var poly []uint32
	for range e.n {
		for i, p := range e.props {
			got, err := b.list(p, buf)
			if err != nil {
				return false, err
			}
			if i == idx {
				corners = append(corners[:0], got...)
				continue
			}
			buf, vals[i] = got, 0
			if len(got) > 0 {
				vals[i] = got[0]
			}
		}
		poly = poly[:0]
		for _, c := range corners {
			if c < 0 || c >= float64(len(verts)) || c != math.Trunc(c) {
				return false, fmt.Errorf("%w: the vertex %v of %d", ErrDamaged, c, len(verts))
			}
			poly = append(poly, verts[int(c)])
		}
		if own {
			var err error
			if poly, err = r.recolored(poly, e.props, color, vals); err != nil {
				return false, err
			}
		}
		if err := r.m.polygon(poly, mat); err != nil {
			return false, err
		}
	}
	return own, nil
}

// recolored is the polygon poly with vertices of its own, coloured as
// the face's properties at color say.
func (r *reader) recolored(poly []uint32, props []plyProperty, color [3]int, vals []float64) ([]uint32, error) {
	c := srgb(vals[color[0]]/props[color[0]].typ.unit(), vals[color[1]]/props[color[1]].typ.unit(), vals[color[2]]/props[color[2]].typ.unit())
	for i, v := range poly {
		nv, err := r.m.vertex(identity, attribs{pos: v64(r.m.pos[v]), normal: v64(r.m.normal[v]), color: c, uv: r.m.uv[v]})
		if err != nil {
			return nil, err
		}
		poly[i] = nv
	}
	return poly, nil
}
