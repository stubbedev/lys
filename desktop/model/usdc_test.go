package model

import (
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"reflect"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// sameMesh fails the test where a and b differ in what they draw.
func sameMesh(t *testing.T, name string, a, b *Mesh) {
	t.Helper()
	for what, pair := range map[string][2]any{
		"positions": {a.pos, b.pos}, "normals": {a.normal, b.normal}, "colours": {a.color, b.color},
		"coordinates": {a.uv, b.uv}, "triangles": {a.tris, b.tris}, "materials": {a.mats, b.mats}, "up": {a.up, b.up},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s: the %s differ: %v and %v", name, what, pair[0], pair[1])
		}
	}
	if len(a.textures) != len(b.textures) {
		t.Errorf("%s: %d and %d textures", name, len(a.textures), len(b.textures))
	}
}

// A crate cube reads as the USDA cube it is written from, in every
// crate version that lays arrays out differently (a rank before 0.5.0,
// 32-bit counts before 0.7.0, compressed integers from 0.5.0): its
// transform (its translate's earliest time sample), mesh, display
// colour, texture coordinates, materials bound whole and by subset,
// texture and up axis; the prims under an over are not drawn.
func TestACrateCubeReadsAsItsUSDA(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	fs := files(map[string][]byte{"tex/check.png": tex})
	want := read(t, dochelper.USD, usdaCube([3]float64{0.5, 0.25, 1}, "./tex/check.png"), fs)
	for _, v := range [][2]byte{{0, 4}, {0, 6}, {0, 8}, {0, 10}} {
		got := read(t, dochelper.USD, crateCube([3]float64{0.5, 0.25, 1}, "./tex/check.png", v[0], v[1]), fs)
		sameMesh(t, "crate "+string(rune('0'+v[0]))+"."+string(rune('0'+v[1]%10)), want, got)
	}
}

// A USDZ archive of a crate layer reads its textures from beside it.
func TestAUSDZOfACrateLayerReads(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	z := zipOf(t, []string{"m/cube.usdc", "m/tex/check.png"}, [][]byte{crateCube([3]float64{1, 1, 1}, "tex/check.png", 0, 8), tex})
	m := read(t, dochelper.USDZ, z, NoFiles)
	if m.Triangles() != 12 || len(m.textures) != 1 || len(m.LeftOut()) != 0 {
		t.Errorf("%d triangles, %d textures, left out %v", m.Triangles(), len(m.textures), m.LeftOut())
	}
}

// A crate layer's values decode as USDA writes them: a float array
// compressed as a table and as integers, a half, a quaternion real part
// first, a matrix inlined as its diagonal, a double inlined as a float,
// an int64 at its payload, a string array, and an empty array.
func TestCrateValuesDecode(t *testing.T) {
	w := newCrateWriter(0, 8)
	ints := make([]int64, 20)
	for i := range ints {
		ints[i] = int64(i % 3)
	}
	lut := w.floatLUT([]float32{0.5, -2, 8}, ints...)
	at := w.at()
	w.count(20)
	w.blob = append(w.blob, 'i')
	w.blob = append(w.blob, compressInts(ints, false)...)
	asInts := crateRep(crateFloat, crateIsArray|crateIsCompressed, at)
	quat := w.floats(17, 1, 2, 3, 4)
	big := w.at()
	w.u64(uint64(1) << 40)
	strsAt := w.at()
	w.count(2)
	w.strs = append(w.strs, w.token("a"), w.token("b"))
	w.u32(0)
	w.u32(1)
	cases := []struct {
		rep  uint64
		want usdValue
	}{
		{lut, usdValue{kind: usdNumbers, width: 1, array: true, nums: []float64{0.5, -2, 8, 0.5, -2, 8, 0.5, -2, 8, 0.5, -2, 8, 0.5, -2, 8, 0.5, -2, 8, 0.5, -2}}},
		{asInts, usdValue{kind: usdNumbers, width: 1, array: true, nums: []float64{0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1}}},
		{crateRep(crateHalf, crateIsInlined, 0x3e00), usdValue{kind: usdNumbers, width: 1, nums: []float64{1.5}}},
		{quat, usdValue{kind: usdNumbers, width: 4, nums: []float64{4, 1, 2, 3}}},
		{w.vecInline(crateMatrix4d, 2, 3, 4, 1), usdValue{kind: usdNumbers, width: 16, nums: []float64{2, 0, 0, 0, 0, 3, 0, 0, 0, 0, 4, 0, 0, 0, 0, 1}}},
		{crateRep(crateDouble, crateIsInlined, uint64(math.Float32bits(0.25))), usdValue{kind: usdNumbers, width: 1, nums: []float64{0.25}}},
		{crateRep(crateInt64, 0, big), usdValue{kind: usdNumbers, width: 1, nums: []float64{1 << 40}}},
		{crateRep(crateString, crateIsArray, strsAt), usdValue{kind: usdText, array: true, strs: []string{"a", "b"}}},
		{crateRep(crateFloat, crateIsArray, 0), usdValue{array: true}},
		{crateRep(crateBool, crateIsInlined, 0), usdValue{kind: usdText, strs: []string{"false"}}},
	}
	for i, c := range cases {
		w.spec("/P.v"+string(rune('a'+i)), crateAttribute, field("default", c.rep))
	}
	w.spec("/P", cratePrim, field("specifier", w.specifier(0)))
	l, err := parseUSDC(w.bytes(), defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		name := "v" + string(rune('a'+i))
		if got := l.byPath["/P"].props[name].value; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %+v, want %+v", name, got, c.want)
		}
	}
}

// A damaged crate layer fails as damaged: cut short, its table of
// contents past its end, a section missing, a string past the tokens,
// corrupt LZ4; a crate of a
// version before 0.4.0 or of a major version after 0 is unsupported.
func TestADamagedCrateFails(t *testing.T) {
	good := crateCube([3]float64{1, 1, 1}, "x.png", 0, 8)
	toc := binary.LittleEndian.Uint64(good[16:])
	mutate := func(f func(b []byte) []byte) []byte { return f(append([]byte(nil), good...)) }
	sectionAt := func(b []byte, name string) int {
		n := int(binary.LittleEndian.Uint64(b[toc:]))
		for i := range n {
			e := b[int(toc)+8+i*crateSection:]
			if string(e[:len(name)]) == name && e[len(name)] == 0 {
				return int(binary.LittleEndian.Uint64(e[16:]))
			}
		}
		t.Fatalf("no %s section", name)
		return 0
	}
	for name, data := range map[string][]byte{
		"short": good[:40],
		"toc": mutate(func(b []byte) []byte {
			binary.LittleEndian.PutUint64(b[16:], uint64(len(b)+5))
			return b
		}),
		"section": mutate(func(b []byte) []byte {
			copy(b[toc+8:], "NOTHING\x00")
			return b
		}),
		"strings": mutate(func(b []byte) []byte {
			at := sectionAt(b, "STRINGS")
			binary.LittleEndian.PutUint32(b[at+8:], 9999)
			return b
		}),
		"lz4": mutate(func(b []byte) []byte {
			at := sectionAt(b, "TOKENS")
			b[at+24+1] = 0x0f
			return b
		}),
	} {
		if _, err := Read(dochelper.USD, data, NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	for name, ver := range map[string][2]byte{"old": {0, 3}, "new": {1, 0}} {
		b := append([]byte(nil), good...)
		b[8], b[9] = ver[0], ver[1]
		if _, err := Read(dochelper.USD, b, NoFiles); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v, want unsupported", name, err)
		}
	}
}

// A path tree whose jumps lead to a node already read is damaged, not
// read twice.
func TestACratePathTreeThatLoopsIsDamaged(t *testing.T) {
	w := newCrateWriter(0, 8)
	w.spec("/A", cratePrim, field("specifier", w.specifier(0)))
	w.spec("/B", cratePrim, field("specifier", w.specifier(0)))
	c := &crate{tokens: w.tokens, lim: defaultLimits}
	enc := func(vs ...int64) []byte { return compressInts(vs, false) }
	var sec []byte
	sec = binary.LittleEndian.AppendUint64(sec, 3)
	sec = binary.LittleEndian.AppendUint64(sec, 3)
	sec = append(sec, enc(0, 1, 2)...)
	sec = append(sec, enc(0, int64(w.token("A")), int64(w.token("B")))...)
	sec = append(sec, enc(-1, 1, -2)...)
	c.data = sec
	if err := c.readPaths(&crateCursor{c: c}); !errors.Is(err, ErrDamaged) {
		t.Errorf("a looping path tree: %v, want damaged", err)
	}
}

// A crate layer composes as a USDA one does: a prim's references, by
// prim path and to the default prim of a layer beside it, and its
// selected variant, whose specs the crate names in braces, holding a
// prim of its own.
func TestACrateLayerComposes(t *testing.T) {
	w := newCrateWriter(0, 8)
	def := w.specifier(0)
	w.spec("/", cratePseudoRoot, field("primChildren", w.tokenVector("Ref", "Default", "V")))
	w.spec("/Ref", cratePrim, field("specifier", def), field("references", w.refListOp([2]string{"asset.usda", "/Asset"})))
	w.spec("/Default", cratePrim, field("specifier", def), field("references", w.refListOp([2]string{"asset.usda", ""})))
	w.spec("/V", cratePrim, field("specifier", def), field("variantSelection", w.variantSelection("shape", "big")))
	w.spec("/V{shape=}", 11)
	w.spec("/V{shape=big}", crateVariant, field("primChildren", w.tokenVector("Tri")))
	w.spec("/V{shape=small}", crateVariant)
	w.spec("/V{shape=big}Tri", cratePrim, field("specifier", def), field("typeName", w.tok("Mesh")))
	w.spec("/V{shape=big}Tri.points", crateAttribute, field("default", w.floatArray(24, 7, 0, 0, 8, 0, 0, 7, 1, 0)))
	w.spec("/V{shape=big}Tri.faceVertexCounts", crateAttribute, field("default", w.intArray(3)))
	w.spec("/V{shape=big}Tri.faceVertexIndices", crateAttribute, field("default", w.intArray(0, 1, 2)))
	asset := "#usda 1.0\n(\n    defaultPrim = \"Asset\"\n)\ndef \"Asset\"\n{\n" + usdaTriangle("Tri", 0, [3]float64{1, 0, 0}, "") + "}\n"
	m := read(t, dochelper.USD, w.bytes(), files(map[string][]byte{"asset.usda": []byte(asset)}))
	if got := triangleColours(m); len(got) != 2 || m.Triangles() != 3 || len(m.LeftOut()) != 0 {
		t.Errorf("%d triangles at %v, left out %v; want both references' and the variant's", m.Triangles(), got, m.LeftOut())
	}
}

// A crate prim inherits the class its inheritPaths name, and
// specializes the base its specializes name.
func TestACratePrimInheritsAndSpecializes(t *testing.T) {
	w := newCrateWriter(0, 8)
	def, class := w.specifier(0), w.specifier(2)
	w.spec("/", cratePseudoRoot, field("primChildren", w.tokenVector("_class", "Base", "A")))
	w.spec("/_class", cratePrim, field("specifier", class))
	w.spec("/_class.primvars:displayColor", crateAttribute, field("default", w.floatArray(24, 1, 0, 0)))
	w.spec("/Base", cratePrim, field("specifier", class))
	w.spec("/Base.points", crateAttribute, field("default", w.floatArray(24, 7, 0, 0, 8, 0, 0, 7, 1, 0)))
	w.spec("/A", cratePrim, field("specifier", def), field("typeName", w.tok("Mesh")),
		field("inheritPaths", w.pathListOp(true, "/_class")), field("specializes", w.pathListOp(false, "/Base")))
	w.spec("/A.faceVertexCounts", crateAttribute, field("default", w.intArray(3)))
	w.spec("/A.faceVertexIndices", crateAttribute, field("default", w.intArray(0, 1, 2)))
	m := read(t, dochelper.USD, w.bytes(), NoFiles)
	if got := triangleColours(m); len(got) != 1 || !near(got[7], rgb{1, 0, 0}) {
		t.Errorf("the triangles are %v, want the base's points in the class's red", got)
	}
}

func FuzzUSDC(f *testing.F) {
	f.Add(crateCube([3]float64{1, 0.5, 0}, "tex.png", 0, 8))
	f.Add(crateCube([3]float64{1, 0.5, 0}, "tex.png", 0, 4))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.USD, data) })
}
