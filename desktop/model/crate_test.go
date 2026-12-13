package model

import (
	"encoding/binary"
	"math"
	"slices"
	"strings"
)

// crateWriter writes a crate layer as OpenUSD lays one out, for tests:
// tokens, strings, fields, field sets, paths and specs, and the values
// the fields' reps point at, of a version.
type crateWriter struct {
	ver    [3]byte
	tokens []string
	tokIdx map[string]uint32
	strs   []uint32
	paths  []string
	pathIx map[string]uint32
	specs  []writtenSpec
	blob   []byte
}

type writtenSpec struct {
	path   string
	kind   uint32
	fields []namedRep
}

type namedRep struct {
	name string
	rep  uint64
}

func newCrateWriter(major, minor byte) *crateWriter {
	w := &crateWriter{ver: [3]byte{major, minor, 0}, tokIdx: map[string]uint32{}, pathIx: map[string]uint32{}}
	w.token("")
	w.path("/")
	return w
}

func (w *crateWriter) atLeast(minor byte) bool { return w.ver[1] >= minor }

func (w *crateWriter) token(s string) uint32 {
	if i, ok := w.tokIdx[s]; ok {
		return i
	}
	w.tokIdx[s] = uint32(len(w.tokens))
	w.tokens = append(w.tokens, s)
	return w.tokIdx[s]
}

// path is the index of path p, its ancestors given theirs first.
func (w *crateWriter) path(p string) uint32 {
	if i, ok := w.pathIx[p]; ok {
		return i
	}
	if p != "/" && p != "" {
		w.path(parentOf(p))
	}
	w.pathIx[p] = uint32(len(w.paths))
	w.paths = append(w.paths, p)
	return w.pathIx[p]
}

// parentOf is the path p is under: a property's owner, a variant's
// prim, a prim's parent (a variant, for a prim in one).
func parentOf(p string) string {
	end := strings.LastIndexAny(p, "/}")
	if dot := strings.LastIndexByte(p, '.'); dot > end {
		return p[:dot]
	}
	switch {
	case strings.HasSuffix(p, "}"):
		return p[:strings.LastIndexByte(p, '{')]
	case end < 0, end == 0:
		return "/"
	case p[end] == '}':
		return p[:end+1]
	}
	return p[:end]
}

// elementOf is the last element of p: a property's name, a variant
// selection in braces, a prim's name.
func elementOf(p string) string {
	end := strings.LastIndexAny(p, "/}")
	if dot := strings.LastIndexByte(p, '.'); dot > end {
		return p[dot+1:]
	}
	if strings.HasSuffix(p, "}") {
		return p[strings.LastIndexByte(p, '{'):]
	}
	return p[end+1:]
}

func (w *crateWriter) spec(path string, kind uint32, fields ...namedRep) {
	w.path(path)
	w.specs = append(w.specs, writtenSpec{path: path, kind: kind, fields: fields})
}

func field(name string, rep uint64) namedRep { return namedRep{name, rep} }

func crateRep(t int, flags, payload uint64) uint64 { return flags | uint64(t)<<48 | payload }

func (w *crateWriter) at() uint64 { return uint64(crateBootstrap + len(w.blob)) }

func (w *crateWriter) u32(v uint32) { w.blob = binary.LittleEndian.AppendUint32(w.blob, v) }
func (w *crateWriter) u64(v uint64) { w.blob = binary.LittleEndian.AppendUint64(w.blob, v) }

func (w *crateWriter) tok(s string) uint64 {
	return crateRep(crateToken, crateIsInlined, uint64(w.token(s)))
}

func (w *crateWriter) str(s string) uint64 {
	w.strs = append(w.strs, w.token(s))
	return crateRep(crateString, crateIsInlined, uint64(len(w.strs)-1))
}

func (w *crateWriter) asset(s string) uint64 {
	return crateRep(crateAssetPath, crateIsInlined, uint64(w.token(s)))
}

func (w *crateWriter) specifier(v uint64) uint64 { return crateRep(crateSpecifier, crateIsInlined, v) }

// vecInline is a vector of type t whose components fit int8, inlined.
func (w *crateWriter) vecInline(t int, comps ...int8) uint64 {
	var p uint64
	for k, c := range comps {
		p |= uint64(uint8(c)) << (8 * k)
	}
	return crateRep(t, crateIsInlined, p)
}

// floats is a value of type t of 32-bit floats, written out.
func (w *crateWriter) floats(t int, vs ...float32) uint64 {
	at := w.at()
	for _, v := range vs {
		w.u32(math.Float32bits(v))
	}
	return crateRep(t, 0, at)
}

// doubles is a value of type t of doubles, written out.
func (w *crateWriter) doubles(t int, vs ...float64) uint64 {
	at := w.at()
	for _, v := range vs {
		w.u64(math.Float64bits(v))
	}
	return crateRep(t, 0, at)
}

// count writes an array's count as the version stores it.
func (w *crateWriter) count(n int) {
	switch {
	case !w.atLeast(5):
		w.u32(1)
		w.u32(uint32(n))
	case !w.atLeast(7):
		w.u32(uint32(n))
	default:
		w.u64(uint64(n))
	}
}

// floatArray is an array of type t, each element comps 32-bit floats.
func (w *crateWriter) floatArray(t int, vs ...float32) uint64 {
	at := w.at()
	s := crateScalars[t]
	w.count(len(vs) / s.n)
	for _, v := range vs {
		w.u32(math.Float32bits(v))
	}
	return crateRep(t, crateIsArray, at)
}

// intArray is an int array, compressed where the version and its
// length allow.
func (w *crateWriter) intArray(vs ...int64) uint64 {
	at := w.at()
	w.count(len(vs))
	if !w.atLeast(5) || len(vs) < crateMinCompressed {
		for _, v := range vs {
			w.u32(uint32(v))
		}
		return crateRep(crateInt, crateIsArray, at)
	}
	w.blob = append(w.blob, compressInts(vs, false)...)
	return crateRep(crateInt, crateIsArray|crateIsCompressed, at)
}

// floatLUT is a float array compressed as a table and indices.
func (w *crateWriter) floatLUT(lut []float32, idx ...int64) uint64 {
	at := w.at()
	w.count(len(idx))
	w.blob = append(w.blob, 't')
	w.u32(uint32(len(lut)))
	for _, v := range lut {
		w.u32(math.Float32bits(v))
	}
	w.blob = append(w.blob, compressInts(idx, false)...)
	return crateRep(crateFloat, crateIsArray|crateIsCompressed, at)
}

// tokenArray is an array of tokens.
func (w *crateWriter) tokenArray(ss ...string) uint64 {
	at := w.at()
	w.count(len(ss))
	for _, s := range ss {
		w.u32(w.token(s))
	}
	return crateRep(crateToken, crateIsArray, at)
}

// tokenVector is a vector of tokens, as primChildren is.
func (w *crateWriter) tokenVector(ss ...string) uint64 {
	at := w.at()
	w.u64(uint64(len(ss)))
	for _, s := range ss {
		w.u32(w.token(s))
	}
	return crateRep(crateTokenVector, 0, at)
}

// pathListOp is a list op of paths, explicit or prepended.
func (w *crateWriter) pathListOp(explicit bool, ps ...string) uint64 {
	at := w.at()
	head := byte(listPrepend)
	if explicit {
		head = 1 | listExplicit
	}
	w.blob = append(w.blob, head)
	w.u64(uint64(len(ps)))
	for _, p := range ps {
		w.u32(w.path(p))
	}
	return crateRep(cratePathListOp, 0, at)
}

// refListOp is a list op prepending references, each an asset and a
// prim path ("" for the layer's default prim), with no layer offset or
// custom data.
func (w *crateWriter) refListOp(arcs ...[2]string) uint64 {
	at := w.at()
	w.blob = append(w.blob, listPrepend)
	w.u64(uint64(len(arcs)))
	for _, a := range arcs {
		w.strs = append(w.strs, w.token(a[0]))
		w.u32(uint32(len(w.strs) - 1))
		w.u32(w.path(a[1]))
		w.u64(0)
		w.u64(0)
		w.u64(0)
	}
	return crateRep(crateRefListOp, 0, at)
}

// variantSelection is a map of variant sets to the variants selected.
func (w *crateWriter) variantSelection(kv ...string) uint64 {
	at := w.at()
	w.u64(uint64(len(kv) / 2))
	for _, s := range kv {
		w.strs = append(w.strs, w.token(s))
		w.u32(uint32(len(w.strs) - 1))
	}
	return crateRep(crateVariantSel, 0, at)
}

// timeSamples is values at times, as OpenUSD writes them: the times as
// a vector of doubles, a jump to their rep, a jump to the reps.
func (w *crateWriter) timeSamples(times []float64, values ...uint64) uint64 {
	timesAt := w.at()
	w.u64(uint64(len(times)))
	for _, t := range times {
		w.u64(math.Float64bits(t))
	}
	at := w.at()
	w.u64(8)
	w.u64(crateRep(crateDoubleVec, 0, timesAt))
	w.u64(8)
	w.u64(uint64(len(values)))
	for _, v := range values {
		w.u64(v)
	}
	return crateRep(crateTimeSamples, 0, at)
}

// lz4Literals is data as an LZ4 block of literals alone.
func lz4Literals(data []byte) []byte {
	n := len(data)
	out := []byte{byte(min(n, 15)) << 4}
	if n >= 15 {
		for n -= 15; n >= 255; n -= 255 {
			out = append(out, 255)
		}
		out = append(out, byte(n))
	}
	return append(out, data...)
}

// fastCompress is data as a TfFastCompression buffer of one chunk.
func fastCompress(data []byte) []byte { return append([]byte{0}, lz4Literals(data)...) }

// encodeInts codes vs as USD's integer coding does: the most common
// difference between neighbours, two bits of code each, and the other
// differences each as small as it fits.
func encodeInts(vs []int64, wide bool) []byte {
	width, sizes := 4, [4]int{0, 1, 2, 4}
	if wide {
		width, sizes = 8, [4]int{0, 2, 4, 8}
	}
	counts := map[int64]int{}
	var prev, common int64
	for _, v := range vs {
		d := v - prev
		counts[d]++
		if counts[d] > counts[common] || (counts[d] == counts[common] && d > common) {
			common = d
		}
		prev = v
	}
	out := appendSigned(nil, common, width)
	codes := make([]byte, (2*len(vs)+7)/8)
	var vints []byte
	prev = 0
	for i, v := range vs {
		d := v - prev
		prev = v
		code := 3
		switch {
		case d == common:
			code = 0
		case d >= -1<<(8*sizes[1]-1) && d < 1<<(8*sizes[1]-1):
			code = 1
		case d >= -1<<(8*sizes[2]-1) && d < 1<<(8*sizes[2]-1):
			code = 2
		}
		codes[i/4] |= byte(code) << (2 * (i % 4))
		if code != 0 {
			vints = appendSigned(vints, d, sizes[code])
		}
	}
	return append(append(out, codes...), vints...)
}

func appendSigned(b []byte, v int64, size int) []byte {
	switch size {
	case 1:
		return append(b, byte(v))
	case 2:
		return binary.LittleEndian.AppendUint16(b, uint16(v))
	case 4:
		return binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return binary.LittleEndian.AppendUint64(b, uint64(v))
}

// compressInts is vs stored compressed: a size, then the buffer.
func compressInts(vs []int64, wide bool) []byte {
	buf := fastCompress(encodeInts(vs, wide))
	return append(binary.LittleEndian.AppendUint64(nil, uint64(len(buf))), buf...)
}

func ints32(vs []uint32) []int64 {
	out := make([]int64, len(vs))
	for i, v := range vs {
		out[i] = int64(v)
	}
	return out
}

// tree is the paths as the PATHS section codes them: each node in
// order, depth first, its index, its element's token (negative for a
// property) and where its next sibling lies.
func (w *crateWriter) tree() (idx, elems, jumps []int64) {
	kids := map[string][]string{}
	for _, p := range w.paths[1:] {
		if p != "" {
			kids[parentOf(p)] = append(kids[parentOf(p)], p)
		}
	}
	size := map[string]int{}
	var measure func(p string) int
	measure = func(p string) int {
		n := 1
		for _, k := range kids[p] {
			n += measure(k)
		}
		size[p] = n
		return n
	}
	measure("/")
	var walk func(p string, last bool)
	walk = func(p string, last bool) {
		idx = append(idx, int64(w.pathIx[p]))
		var elem int64
		if p != "/" {
			elem = int64(w.token(elementOf(p)))
			if strings.LastIndexByte(p, '.') > strings.LastIndexAny(p, "/}") {
				elem = -elem
			}
		}
		child, sibling := len(kids[p]) > 0, !last
		switch {
		case child && sibling:
			jumps = append(jumps, int64(size[p]))
		case child:
			jumps = append(jumps, -1)
		case sibling:
			jumps = append(jumps, 0)
		default:
			jumps = append(jumps, -2)
		}
		elems = append(elems, elem)
		for i, k := range kids[p] {
			walk(k, i == len(kids[p])-1)
		}
	}
	walk("/", true)
	return idx, elems, jumps
}

// bytes is the whole layer.
func (w *crateWriter) bytes() []byte {
	var fields []crateField
	var sets []uint32
	specPaths, specSets, specKinds := []int64{}, []int64{}, []int64{}
	for _, s := range w.specs {
		specPaths = append(specPaths, int64(w.path(s.path)))
		specSets = append(specSets, int64(len(sets)))
		specKinds = append(specKinds, int64(s.kind))
		for _, f := range s.fields {
			sets = append(sets, uint32(len(fields)))
			fields = append(fields, crateField{token: w.token(f.name), rep: f.rep})
		}
		sets = append(sets, noField)
	}
	idx, elems, jumps := w.tree()
	out := make([]byte, crateBootstrap)
	copy(out, usdcMagic)
	copy(out[8:], w.ver[:])
	out = append(out, w.blob...)
	type section struct {
		name  string
		start int
	}
	var toc []section
	begin := func(name string) { toc = append(toc, section{name, len(out)}) }
	u64 := func(v uint64) { out = binary.LittleEndian.AppendUint64(out, v) }

	begin("TOKENS")
	var chars []byte
	for _, t := range w.tokens {
		chars = append(append(chars, t...), 0)
	}
	comp := fastCompress(chars)
	u64(uint64(len(w.tokens)))
	u64(uint64(len(chars)))
	u64(uint64(len(comp)))
	out = append(out, comp...)

	begin("STRINGS")
	u64(uint64(len(w.strs)))
	for _, s := range w.strs {
		out = binary.LittleEndian.AppendUint32(out, s)
	}

	begin("FIELDS")
	u64(uint64(len(fields)))
	toks := make([]int64, len(fields))
	var reps []byte
	for i, f := range fields {
		toks[i] = int64(f.token)
		reps = binary.LittleEndian.AppendUint64(reps, f.rep)
	}
	out = append(out, compressInts(toks, false)...)
	comp = fastCompress(reps)
	u64(uint64(len(comp)))
	out = append(out, comp...)

	begin("FIELDSETS")
	u64(uint64(len(sets)))
	out = append(out, compressInts(ints32(sets), false)...)

	begin("PATHS")
	u64(uint64(len(w.paths)))
	u64(uint64(len(idx)))
	for _, vs := range [][]int64{idx, elems, jumps} {
		out = append(out, compressInts(vs, false)...)
	}

	begin("SPECS")
	u64(uint64(len(w.specs)))
	for _, vs := range [][]int64{specPaths, specSets, specKinds} {
		out = append(out, compressInts(vs, false)...)
	}

	tocAt := len(out)
	u64(uint64(len(toc)))
	for i, s := range toc {
		end := tocAt
		if i+1 < len(toc) {
			end = toc[i+1].start
		}
		name := make([]byte, 16)
		copy(name, s.name)
		out = append(out, name...)
		u64(uint64(s.start))
		u64(uint64(end - s.start))
	}
	binary.LittleEndian.PutUint64(out[16:], uint64(tocAt))
	return out
}

// crateCube is usdaCube as a crate layer of the version major.minor:
// its translate time-sampled (the earliest sample the one USDA gives),
// its indices compressed where the version allows.
func crateCube(display [3]float64, textureFile string, major, minor byte) []byte {
	w := newCrateWriter(major, minor)
	def := w.specifier(0)
	w.spec("/", cratePseudoRoot, field("upAxis", w.tok("Z")), field("primChildren", w.tokenVector("Root")), field("defaultPrim", w.tok("Root")))
	w.spec("/Root", cratePrim, field("specifier", def), field("typeName", w.tok("Xform")), field("primChildren", w.tokenVector("Cube", "Looks", "Elsewhere")))
	far := w.doubles(23, 99, 99, 99)
	w.spec("/Root.xformOp:translate", crateAttribute, field("timeSamples", w.timeSamples([]float64{2, 1}, far, w.vecInline(23, 10, 0, 0))))
	w.spec("/Root.xformOp:scale", crateAttribute, field("default", w.vecInline(24, 2, 2, 2)))
	w.spec("/Root.xformOpOrder", crateAttribute, field("default", w.tokenArray("xformOp:translate", "xformOp:scale")))

	var points []float32
	for _, c := range cubeCorners {
		points = append(points, float32(c[0]), float32(c[1]), float32(c[2]))
	}
	var counts, indices []int64
	var st []float32
	for _, f := range cubeFaces {
		counts = append(counts, 4)
		for _, i := range f {
			indices = append(indices, int64(i))
		}
		st = append(st, 0, 0, 1, 0, 1, 1, 0, 1)
	}
	w.spec("/Root/Cube", cratePrim, field("specifier", def), field("typeName", w.tok("Mesh")), field("primChildren", w.tokenVector("Top")))
	w.spec("/Root/Cube.faceVertexCounts", crateAttribute, field("default", w.intArray(counts...)))
	w.spec("/Root/Cube.faceVertexIndices", crateAttribute, field("default", w.intArray(indices...)))
	w.spec("/Root/Cube.points", crateAttribute, field("default", w.floatArray(24, points...)))
	w.spec("/Root/Cube.primvars:displayColor", crateAttribute,
		field("default", w.floatArray(24, float32(display[0]), float32(display[1]), float32(display[2]))), field("interpolation", w.tok("constant")))
	w.spec("/Root/Cube.primvars:st", crateAttribute, field("default", w.floatArray(20, st...)), field("interpolation", w.tok("faceVarying")))
	w.spec("/Root/Cube.subdivisionScheme", crateAttribute, field("default", w.tok("none")))
	w.spec("/Root/Cube.material:binding", crateRelationship, field("targetPaths", w.pathListOp(true, "/Root/Looks/Shiny")))
	w.spec("/Root/Cube/Top", cratePrim, field("specifier", def), field("typeName", w.tok("GeomSubset")))
	w.spec("/Root/Cube/Top.elementType", crateAttribute, field("default", w.tok("face")))
	w.spec("/Root/Cube/Top.familyName", crateAttribute, field("default", w.tok("materialBind")))
	w.spec("/Root/Cube/Top.indices", crateAttribute, field("default", w.intArray(3)))
	w.spec("/Root/Cube/Top.material:binding", crateRelationship, field("targetPaths", w.pathListOp(false, "/Root/Looks/Textured")))

	w.spec("/Root/Looks", cratePrim, field("specifier", def), field("typeName", w.tok("Scope")))
	w.spec("/Root/Looks/Shiny", cratePrim, field("specifier", def), field("typeName", w.tok("Material")))
	w.spec("/Root/Looks/Shiny.outputs:surface", crateAttribute, field("connectionPaths", w.pathListOp(true, "/Root/Looks/Shiny/Surface.outputs:surface")))
	w.spec("/Root/Looks/Shiny/Surface", cratePrim, field("specifier", def), field("typeName", w.tok("Shader")))
	w.spec("/Root/Looks/Shiny/Surface.info:id", crateAttribute, field("default", w.tok("UsdPreviewSurface")))
	w.spec("/Root/Looks/Shiny/Surface.inputs:diffuseColor", crateAttribute, field("default", w.floats(24, 0.2, 0.9, 0.3)))
	w.spec("/Root/Looks/Shiny/Surface.inputs:roughness", crateAttribute, field("default", crateRep(crateFloat, crateIsInlined, uint64(math.Float32bits(0.4)))))
	w.spec("/Root/Looks/Textured", cratePrim, field("specifier", def), field("typeName", w.tok("Material")))
	w.spec("/Root/Looks/Textured.outputs:surface", crateAttribute, field("connectionPaths", w.pathListOp(true, "/Root/Looks/Textured/Surface.outputs:surface")))
	w.spec("/Root/Looks/Textured/Surface", cratePrim, field("specifier", def), field("typeName", w.tok("Shader")))
	w.spec("/Root/Looks/Textured/Surface.info:id", crateAttribute, field("default", w.tok("UsdPreviewSurface")))
	w.spec("/Root/Looks/Textured/Surface.inputs:diffuseColor", crateAttribute, field("connectionPaths", w.pathListOp(true, "/Root/Looks/Textured/Picture.outputs:rgb")))
	w.spec("/Root/Looks/Textured/Picture", cratePrim, field("specifier", def), field("typeName", w.tok("Shader")))
	w.spec("/Root/Looks/Textured/Picture.info:id", crateAttribute, field("default", w.tok("UsdUVTexture")))
	w.spec("/Root/Looks/Textured/Picture.inputs:file", crateAttribute, field("default", w.asset(textureFile)))
	w.spec("/Root/Looks/Textured/Picture.inputs:st", crateAttribute, field("connectionPaths", w.pathListOp(true, "/Root/Looks/Textured/Reader.outputs:result")))
	w.spec("/Root/Looks/Textured/Reader", cratePrim, field("specifier", def), field("typeName", w.tok("Shader")))
	w.spec("/Root/Looks/Textured/Reader.info:id", crateAttribute, field("default", w.tok("UsdPrimvarReader_float2")))
	w.spec("/Root/Looks/Textured/Reader.inputs:varname", crateAttribute, field("default", w.str("st")))

	w.spec("/Root/Elsewhere", cratePrim, field("specifier", w.specifier(1)), field("primChildren", w.tokenVector("NotDrawn")))
	w.spec("/Root/Elsewhere/NotDrawn", cratePrim, field("specifier", def), field("typeName", w.tok("Mesh")))
	w.spec("/Root/Elsewhere/NotDrawn.points", crateAttribute, field("default", w.floatArray(24, 0, 0, 0, 1, 0, 0, 0, 1, 0)))
	w.spec("/Root/Elsewhere/NotDrawn.faceVertexCounts", crateAttribute, field("default", w.intArray(3)))
	w.spec("/Root/Elsewhere/NotDrawn.faceVertexIndices", crateAttribute, field("default", w.intArray(0, 1, 2)))
	slices.Reverse(w.specs[3:6])
	return w.bytes()
}
