package model

import (
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// read reads data as format f, failing the test where it does not.
func read(t *testing.T, f dochelper.ModelFormat, data []byte, fs Files) *Mesh {
	t.Helper()
	m, err := Read(f, data, fs)
	if err != nil {
		t.Fatalf("reading the %v model: %v", f, err)
	}
	return m
}

// colorsOf are the colours m's triangles are drawn in, material times
// first vertex, by triangle.
func colorsOf(m *Mesh) []rgb {
	out := make([]rgb, len(m.tris))
	for i, t := range m.tris {
		c, v := m.mats[t.mat].color, m.color[t.v[0]]
		out[i] = rgb{c[0] * v[0], c[1] * v[1], c[2] * v[2]}
	}
	return out
}

func near(a, b rgb) bool {
	for k := range a {
		if math.Abs(float64(a[k]-b[k])) > 1e-3 {
			return false
		}
	}
	return true
}

// An OBJ cube reads as its twelve triangles, its quads split, its
// corners shared where a face lists positions alone, each face in the
// colour its MTL material gives; without the library its faces take
// the default grey, and why is kept.
func TestAnOBJCubeReadsWithItsMaterials(t *testing.T) {
	m := read(t, dochelper.OBJ, objCube(), files(map[string][]byte{"cube.mtl": []byte(cubeMTL)}))
	if m.Triangles() != 12 || len(m.pos) != 8 {
		t.Fatalf("the cube is %d triangles of %d vertices, want 12 of 8", m.Triangles(), len(m.pos))
	}
	if len(m.LeftOut()) != 0 {
		t.Errorf("parts left out: %v", m.LeftOut())
	}
	for i, c := range colorsOf(m) {
		want := rgb{0.8, 0.1, 0.1}
		if i/2 == 3 {
			want = rgb{0.1, 0.2, 0.9}
		}
		if !near(c, want) {
			t.Errorf("triangle %d is %v, want %v", i, c, want)
		}
	}
	bare := read(t, dochelper.OBJ, objCube(), NoFiles)
	if c := colorsOf(bare)[0]; !near(c, defaultGrey) || len(bare.LeftOut()) != 1 {
		t.Errorf("without its library the cube is %v with %v left out, want the default grey and the library", c, bare.LeftOut())
	}
}

// An OBJ corner with a texture coordinate or a normal is a vertex of
// its own, the coordinate turned so 0 is the texture's top, and a
// vertex lists its colour after its position.
func TestAnOBJCornerCarriesItsCoordinateNormalAndColour(t *testing.T) {
	src := "v 0 0 0 1 0 0\nv 1 0 0\nv 0 1 0\nvt 0.25 0.75\nvn 0 0 2\nf 1/1/1 2//1 3/1\n"
	m := read(t, dochelper.OBJ, []byte(src), NoFiles)
	if len(m.pos) != 3 || m.Triangles() != 1 {
		t.Fatalf("%d vertices and %d triangles, want 3 and 1", len(m.pos), m.Triangles())
	}
	if m.uv[0] != [2]float32{0.25, 0.25} || m.normal[0] != [3]float32{0, 0, 1} || m.normal[2] != [3]float32{} {
		t.Errorf("corner 1 is at %v with normal %v, corner 3 has normal %v", m.uv[0], m.normal[0], m.normal[2])
	}
	if m.color[0] != (rgb{1, 0, 0}) || m.color[1] != white {
		t.Errorf("the colours are %v and %v", m.color[0], m.color[1])
	}
}

// An OBJ file that does not hold what it says fails as damaged: a face
// past its positions, a face of two corners, a number that is none, and
// one that holds no face has nothing to draw.
func TestADamagedOBJFails(t *testing.T) {
	for name, src := range map[string]string{
		"past":      "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 4\n",
		"two":       "v 0 0 0\nv 1 0 0\nf 1 2\n",
		"nan":       "v 0 0 nan\nv 1 0 0\nv 0 1 0\nf 1 2 3\n",
		"word":      "v 0 zero 0\n",
		"zero":      "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 0 1 2\n",
		"short":     "v 0 0\n",
		"emptyvt":   "vt\n",
		"badnormal": "vn 1 2\n",
	} {
		if _, err := Read(dochelper.OBJ, []byte(src), NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	if _, err := Read(dochelper.OBJ, []byte("v 0 0 0\n# nothing\n"), NoFiles); !errors.Is(err, ErrEmpty) {
		t.Errorf("an OBJ of no faces: %v, want nothing to draw", err)
	}
}

// A binary STL cube reads as its twelve triangles, Z up, each corner a
// vertex of its own, lit flat; triangles take the colour their
// attribute gives in VisCAM's convention, or Materialise's under a
// COLOR= header, and the header's colour where theirs is unset.
func TestABinarySTLCubeReadsWithItsColours(t *testing.T) {
	tris := cubeTriangles()
	visCAM := read(t, dochelper.STL, stlBinary("solid made by a writer that says solid", tris, func(i int) uint16 {
		if i == 0 {
			return 0x8000 | 31<<10
		}
		return 0
	}), NoFiles)
	if visCAM.Triangles() != 12 || len(visCAM.pos) != 36 || visCAM.up != ZUp || visCAM.normal[0] != [3]float32{} {
		t.Fatalf("the cube is %d triangles of %d vertices, up %v, normal %v", visCAM.Triangles(), len(visCAM.pos), visCAM.up, visCAM.normal[0])
	}
	if got := colorsOf(visCAM); !near(got[0], rgb{1, 0, 0}) || !near(got[1], defaultGrey) {
		t.Errorf("VisCAM colours %v and %v, want red and the default grey", got[0], got[1])
	}
	materialise := read(t, dochelper.STL, stlBinary("COLOR=\x00\xff\x00\xff", tris, func(i int) uint16 {
		if i == 0 {
			return 31
		}
		return 0x8000
	}), NoFiles)
	if got := colorsOf(materialise); !near(got[0], rgb{1, 0, 0}) || !near(got[1], rgb{0, 1, 0}) {
		t.Errorf("Materialise colours %v and %v, want red and the header's green", got[0], got[1])
	}
}

// An ASCII STL cube reads as its twelve triangles, and a binary file
// with trailing bytes still reads as binary.
func TestAnASCIISTLCubeReads(t *testing.T) {
	if m := read(t, dochelper.STL, stlASCII(cubeTriangles()), NoFiles); m.Triangles() != 12 || m.up != ZUp {
		t.Errorf("the ASCII cube is %d triangles, up %v", m.Triangles(), m.up)
	}
	padded := append(stlBinary("", cubeTriangles(), func(int) uint16 { return 0 }), 0, 0, 0)
	if m := read(t, dochelper.STL, padded, NoFiles); m.Triangles() != 12 {
		t.Errorf("the padded binary cube is %d triangles", m.Triangles())
	}
}

// A damaged STL file fails as damaged: one too short for its count, a
// loop of two vertices, a vertex outside a loop, a loop that does not
// end, a word for a number.
func TestADamagedSTLFails(t *testing.T) {
	short := stlBinary("x", cubeTriangles(), func(int) uint16 { return 0 })
	binary.LittleEndian.PutUint32(short[stlHeader:], 13)
	for name, data := range map[string][]byte{
		"short":   short,
		"tiny":    []byte("x"),
		"loop":    []byte("solid a\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nendloop\nendfacet\nendsolid\n"),
		"outside": []byte("solid a\nvertex 0 0 0\nendsolid\n"),
		"open":    []byte("solid a\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\n"),
		"word":    []byte("solid a\nouter loop\nvertex 0 zero 0\n"),
	} {
		if _, err := Read(dochelper.STL, data, NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
}

// A PLY cube reads alike in ASCII and both binary byte orders: its
// vertices' colours, its quads split, an element of another kind read
// past.
func TestAPLYCubeReadsInEveryEncoding(t *testing.T) {
	for name, data := range map[string][]byte{
		"ascii":  plyCube("ascii", nil),
		"little": plyCube("binary_little_endian", binary.LittleEndian),
		"big":    plyCube("binary_big_endian", binary.BigEndian),
	} {
		m := read(t, dochelper.PLY, data, NoFiles)
		if m.Triangles() != 12 || len(m.pos) != 8 {
			t.Errorf("%s: %d triangles of %d vertices, want 12 of 8", name, m.Triangles(), len(m.pos))
			continue
		}
		if want := srgb(36.0/255, 200.0/255, 225.0/255); !near(m.color[1], want) || m.mats[0].color != white {
			t.Errorf("%s: vertex 1 is %v of a %v material, want %v of white", name, m.color[1], m.mats[0].color, want)
		}
		if m.pos[6] != [3]float32{1, 1, 1} {
			t.Errorf("%s: vertex 6 is at %v", name, m.pos[6])
		}
	}
}

// A PLY face lists its own colour, and its corners become vertices of
// that colour; normals and texture coordinates read by the names
// writers give them.
func TestAPLYFaceAndVertexPropertiesRead(t *testing.T) {
	src := "ply\nformat ascii 1.0\nelement vertex 3\nproperty float x\nproperty float y\nproperty float z\nproperty float nx\nproperty float ny\nproperty float nz\nproperty float s\nproperty float t\n" +
		"element face 1\nproperty list uchar uint vertex_index\nproperty uchar red\nproperty uchar green\nproperty uchar blue\nend_header\n" +
		"0 0 0 0 0 3 0 1\n1 0 0 0 0 1 1 1\n0 1 0 0 0 1 0 0\n3 0 1 2 255 0 0\n"
	m := read(t, dochelper.PLY, []byte(src), NoFiles)
	if m.Triangles() != 1 || len(m.pos) != 6 {
		t.Fatalf("%d triangles of %d vertices, want 1 of 6", m.Triangles(), len(m.pos))
	}
	v := m.tris[0].v[0]
	if m.color[v] != (rgb{1, 0, 0}) || m.normal[v] != [3]float32{0, 0, 1} || m.uv[v] != [2]float32{0, 0} || m.uv[m.tris[0].v[2]] != [2]float32{0, 1} {
		t.Errorf("the first corner is %v, normal %v, at %v", m.color[v], m.normal[v], m.uv[v])
	}
}

// A damaged PLY file fails as damaged: no magic, no end to its header,
// a face past its vertices, values cut short, a property before an
// element; an encoding it does not know is unsupported.
func TestADamagedPLYFails(t *testing.T) {
	cube := string(plyCube("ascii", nil))
	for name, src := range map[string]string{
		"magic":    "plx\nformat ascii 1.0\nend_header\n",
		"end":      "ply\nformat ascii 1.0\nelement vertex 1\n",
		"past":     strings.Replace(cube, "4 0 3 2 1", "4 0 3 2 9", 1),
		"short":    cube[:len(cube)-20],
		"property": "ply\nformat ascii 1.0\nproperty float x\nend_header\n",
		"noformat": "ply\nelement vertex 0\nend_header\n",
		"type":     "ply\nformat ascii 1.0\nelement vertex 1\nproperty quad x\nend_header\n",
		"count":    "ply\nformat ascii 1.0\nelement vertex 99999999\nproperty float x\nend_header\n",
		"noxyz":    "ply\nformat ascii 1.0\nelement vertex 1\nproperty float q\nend_header\n1\n",
	} {
		if _, err := Read(dochelper.PLY, []byte(src), NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	if _, err := Read(dochelper.PLY, []byte("ply\nformat binary_middle_endian 1.0\nend_header\n"), NoFiles); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an unknown encoding: %v, want unsupported", err)
	}
}

// A GLB square reads as its two triangles, its normals smooth, its
// texture decoded from the binary chunk, its node's translation
// applied; the same document as JSON reads its buffer from a data URI or
// a file beside it.
func TestAGLTFSquareReadsWithItsTexture(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}))
	q := newGLTFQuad(tex)
	q.doc["nodes"].([]any)[0].(map[string]any)["translation"] = []float64{5, 0, 0}
	check := func(name string, m *Mesh) {
		t.Helper()
		if m.Triangles() != 2 || len(m.textures) != 1 || m.mats[m.tris[0].mat].texture != 0 {
			t.Fatalf("%s: %d triangles, %d textures", name, m.Triangles(), len(m.textures))
		}
		if m.pos[0] != [3]float32{4, -1, 0} || m.normal[0] != [3]float32{0, 0, 1} || m.uv[0] != [2]float32{0, 1} {
			t.Errorf("%s: vertex 0 at %v, normal %v, coordinate %v", name, m.pos[0], m.normal[0], m.uv[0])
		}
		if got := m.textures[0].NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 255}) {
			t.Errorf("%s: the texture's corner is %v", name, got)
		}
	}
	check("glb", read(t, dochelper.GLTF, q.glb(t), NoFiles))
	check("file", read(t, dochelper.GLTF, q.json(t, "quad%20data.bin"), files(map[string][]byte{"quad data.bin": q.bin})))
	check("data", read(t, dochelper.GLTF, q.json(t, "data:application/octet-stream;base64,"+b64(q.bin)), NoFiles))
}

// A glTF texture that does not decode leaves its material its colour,
// and is kept among what was left out.
func TestAGLTFTextureThatDoesNotDecodeIsLeftOut(t *testing.T) {
	q := newGLTFQuad([]byte("not a picture"))
	m := read(t, dochelper.GLTF, q.glb(t), NoFiles)
	if len(m.textures) != 0 || m.mats[m.tris[0].mat].texture != -1 || len(m.LeftOut()) != 1 {
		t.Errorf("%d textures, material texture %d, left out %v", len(m.textures), m.mats[m.tris[0].mat].texture, m.LeftOut())
	}
}

// A damaged glTF document fails as damaged: an index past the
// positions, an accessor past its view, a node holding itself, a buffer
// that is not there, a GLB file cut short; one requiring compressed
// geometry, or of version 1, is unsupported.
func TestADamagedGLTFFails(t *testing.T) {
	damaged := map[string]func(q gltfQuad) []byte{
		"index": func(q gltfQuad) []byte {
			binary.LittleEndian.PutUint16(q.bin[128:], 9)
			return q.glb(t)
		},
		"accessor": func(q gltfQuad) []byte {
			q.doc["accessors"].([]any)[0].(map[string]any)["count"] = 40
			return q.glb(t)
		},
		"cycle": func(q gltfQuad) []byte {
			q.doc["nodes"].([]any)[0].(map[string]any)["children"] = []int{0}
			return q.glb(t)
		},
		"buffer": func(q gltfQuad) []byte { return q.json(t, "") },
		"cut": func(q gltfQuad) []byte {
			b := q.glb(t)
			return b[:len(b)-10]
		},
		"json": func(gltfQuad) []byte { return []byte("{") },
	}
	for name, build := range damaged {
		if _, err := Read(dochelper.GLTF, build(newGLTFQuad(nil)), NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	draco := newGLTFQuad(nil)
	draco.doc["extensionsRequired"] = []string{"KHR_draco_mesh_compression"}
	old := newGLTFQuad(nil)
	old.doc["asset"] = map[string]any{"version": "1.0"}
	for name, q := range map[string]gltfQuad{"draco": draco, "old": old} {
		if _, err := Read(dochelper.GLTF, q.glb(t), NoFiles); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v, want unsupported", name, err)
		}
	}
}

// A USDA cube reads as its twelve triangles under its Xform's
// transform, Z up, flat as its subdivision scheme says, its faces the
// diffuse colour of the material bound to it but for its top, which a
// GeomSubset binds a texture; the prims under an over are not drawn.
func TestAUSDACubeReadsWithItsMaterials(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	m := read(t, dochelper.USD, usdaCube([3]float64{0.5, 0.5, 0.5}, "./tex/check.png"), files(map[string][]byte{"tex/check.png": tex}))
	if m.Triangles() != 12 || m.up != ZUp || len(m.textures) != 1 {
		t.Fatalf("%d triangles, up %v, %d textures, left out %v", m.Triangles(), m.up, len(m.textures), m.LeftOut())
	}
	if m.pos[0] != [3]float32{8, -2, -2} || m.normal[0] != [3]float32{} {
		t.Errorf("vertex 0 at %v, normal %v, want (8, -2, -2) unlit smooth", m.pos[0], m.normal[0])
	}
	for i, tri := range m.tris {
		mat := m.mats[tri.mat]
		switch {
		case i/2 == 3 && mat.texture != 0:
			t.Errorf("the top's triangle %d has texture %d", i, mat.texture)
		case i/2 != 3 && (mat.texture != -1 || !near(mat.color, rgb{0.2, 0.9, 0.3})):
			t.Errorf("triangle %d is %v with texture %d", i, mat.color, mat.texture)
		}
	}
	if top := m.tris[6]; m.uv[top.v[1]] != [2]float32{1, 1} {
		t.Errorf("the top's second corner is at %v, want (1, 1)", m.uv[top.v[1]])
	}
}

// A USD mesh with no normals and the default subdivision scheme is lit
// smooth.
func TestAUSDMeshSubdividedIsSmooth(t *testing.T) {
	src := strings.Replace(string(usdaCube([3]float64{1, 1, 1}, "x.png")), `uniform token subdivisionScheme = "none"`, "", 1)
	m := read(t, dochelper.USD, []byte(src), NoFiles)
	if n := m.normal[0]; n == [3]float32{} {
		t.Errorf("vertex 0 has no normal")
	}
}

// A damaged USDA layer fails as damaged: no header, a prim that does
// not end, a face past its points, a string that does not end, a
// subset holding a face the mesh does not have, a transform op with no
// value.
func TestADamagedUSDAFails(t *testing.T) {
	cube := string(usdaCube([3]float64{1, 1, 1}, "x.png"))
	for name, src := range map[string]string{
		"header": "#usda 0.1\n",
		"open":   "#usda 1.0\ndef Mesh \"A\" {\n",
		"past":   strings.Replace(cube, "int[] faceVertexIndices = [0,", "int[] faceVertexIndices = [99,", 1),
		"string": "#usda 1.0\ndef Mesh \"A\n",
		"subset": strings.Replace(cube, "int[] indices = [3]", "int[] indices = [6]", 1),
		"op":     strings.Replace(cube, `double3 xformOp:translate = (10, 0, 0)`, "", 1),
		"stray":  "#usda 1.0\n= 1\n",
		"deep":   "#usda 1.0\ndef X \"a\" { double3 x = " + strings.Repeat("(", 300) + "\n}\n",
	} {
		if _, err := Read(dochelper.USD, []byte(src), NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
}

// A USDZ archive reads its first file as its layer and the textures it
// names from beside it in the archive; one that begins with no layer,
// or with a crate layer cut short, is damaged.
func TestAUSDZArchiveReadsItsLayerAndTextures(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	z := zipOf(t, []string{"model/cube.usda", "model/tex/check.png"}, [][]byte{usdaCube([3]float64{1, 1, 1}, "tex/check.png"), tex})
	m := read(t, dochelper.USDZ, z, NoFiles)
	if m.Triangles() != 12 || len(m.textures) != 1 {
		t.Errorf("%d triangles, %d textures, left out %v", m.Triangles(), len(m.textures), m.LeftOut())
	}
	if _, err := Read(dochelper.USDZ, zipOf(t, []string{"a.png"}, [][]byte{tex}), NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("an archive of no layer: %v, want damaged", err)
	}
	if _, err := Read(dochelper.USDZ, []byte("PK\x03\x04 cut"), NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("a damaged archive: %v, want damaged", err)
	}
	crate := zipOf(t, []string{"a.usdc"}, [][]byte{[]byte(usdcMagic + "\x00")})
	if _, err := Read(dochelper.USDZ, crate, NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("an archive of a crate layer cut short: %v, want damaged", err)
	}
}
