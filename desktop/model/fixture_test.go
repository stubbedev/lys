package model

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"strings"
	"testing"
)

// cubeCorners are a unit cube's corners, cubeFaces its six faces,
// counter-clockwise from outside: -Z, +Z, -Y, +Y, -X, +X.
var (
	cubeCorners = [8]vec3{{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1}, {-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}
	cubeFaces   = [6][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {3, 7, 6, 2}, {0, 4, 7, 3}, {1, 2, 6, 5}}
)

// cubeTriangles are the cube's faces as triangles, two each.
func cubeTriangles() [][3]vec3 {
	var out [][3]vec3
	for _, f := range cubeFaces {
		c := [4]vec3{cubeCorners[f[0]], cubeCorners[f[1]], cubeCorners[f[2]], cubeCorners[f[3]]}
		out = append(out, [3]vec3{c[0], c[1], c[2]}, [3]vec3{c[0], c[2], c[3]})
	}
	return out
}

// files is Files over a map of names to contents.
func files(m map[string][]byte) Files {
	return func(name string) ([]byte, error) {
		if data, ok := m[name]; ok {
			return data, nil
		}
		return nil, fmt.Errorf("test: %s: %w", name, fs.ErrNotExist)
	}
}

// objCube is a cube in OBJ, its faces red but the top, which is blue,
// its materials in cube.mtl.
func objCube() []byte {
	var b strings.Builder
	b.WriteString("# a cube\nmtllib cube.mtl\no Cube\n")
	for _, c := range cubeCorners {
		fmt.Fprintf(&b, "v %g %g %g\n", c[0], c[1], c[2])
	}
	for i, f := range cubeFaces {
		if i == 3 {
			b.WriteString("usemtl Blue\n")
		} else {
			b.WriteString("usemtl Red\n")
		}
		fmt.Fprintf(&b, "f %d %d %d -%d\n", f[0]+1, f[1]+1, f[2]+1, 8-f[3])
	}
	return []byte(b.String())
}

const cubeMTL = "newmtl Red\nKd 0.8 0.1 0.1\nnewmtl Blue\nKd 0.1 0.2 0.9\n"

// stlBinary is triangles as a binary STL file, each of the attribute
// attrs gives.
func stlBinary(header string, tris [][3]vec3, attr func(int) uint16) []byte {
	out := make([]byte, stlHeader, stlHeader+4+len(tris)*stlTriangle)
	copy(out, header)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(tris)))
	for i, t := range tris {
		out = append(out, make([]byte, 12)...)
		for _, p := range t {
			for _, v := range p {
				out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
			}
		}
		out = binary.LittleEndian.AppendUint16(out, attr(i))
	}
	return out
}

// stlASCII is triangles as an ASCII STL file.
func stlASCII(tris [][3]vec3) []byte {
	var b strings.Builder
	b.WriteString("solid cube\n")
	for _, t := range tris {
		b.WriteString("  facet normal 0 0 0\n    outer loop\n")
		for _, p := range t {
			fmt.Fprintf(&b, "      vertex %g %g %g\n", p[0], p[1], p[2])
		}
		b.WriteString("    endloop\n  endfacet\n")
	}
	b.WriteString("endsolid cube\n")
	return []byte(b.String())
}

// plyCube is the cube as a PLY file, ASCII or binary of the byte order
// order, each corner coloured, its faces quads, with an element of
// another kind between, to be read past.
func plyCube(format string, order binary.ByteOrder) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "ply\nformat %s 1.0\ncomment a cube\nelement vertex 8\nproperty float x\nproperty float y\nproperty float z\n", format)
	b.WriteString("property uchar red\nproperty uchar green\nproperty uchar blue\nelement material 1\nproperty list uchar int ids\nproperty double weight\n")
	b.WriteString("element face 6\nproperty list uchar int vertex_indices\nend_header\n")
	color := func(i int) [3]uint8 { return [3]uint8{uint8(i * 36), 200, uint8(255 - i*30)} }
	for i, c := range cubeCorners {
		col := color(i)
		if order == nil {
			fmt.Fprintf(&b, "%g %g %g %d %d %d\n", c[0], c[1], c[2], col[0], col[1], col[2])
			continue
		}
		for _, v := range c {
			_ = binary.Write(&b, order, float32(v))
		}
		b.Write(col[:])
	}
	if order == nil {
		b.WriteString("2 7 9 0.5\n")
	} else {
		b.WriteByte(2)
		_ = binary.Write(&b, order, [2]int32{7, 9})
		_ = binary.Write(&b, order, 0.5)
	}
	for _, f := range cubeFaces {
		if order == nil {
			fmt.Fprintf(&b, "4 %d %d %d %d\n", f[0], f[1], f[2], f[3])
			continue
		}
		b.WriteByte(4)
		for _, i := range f {
			_ = binary.Write(&b, order, int32(i))
		}
	}
	return b.Bytes()
}

// checker is a size x size checkerboard of a and b, two pixels a square.
func checker(size int, a, b color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c := a
			if (x/2+y/2)%2 == 1 {
				c = b
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func pngOf(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// gltfQuad is a glTF document of a textured square of side 2 facing +Z,
// moved by its node's translation, its texture texture's bytes, its
// buffer and picture in the GLB binary chunk where glb, else in
// quad.bin and the PNG file pictureName.
type gltfQuad struct {
	doc     map[string]any
	bin     []byte
	texture []byte
}

func newGLTFQuad(texture []byte) gltfQuad {
	var bin []byte
	f32 := func(vs ...float32) {
		for _, v := range vs {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
	}
	f32(-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0)
	f32(0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1)
	f32(0, 1, 1, 1, 1, 0, 0, 0)
	for _, i := range []uint16{0, 1, 2, 0, 2, 3} {
		bin = binary.LittleEndian.AppendUint16(bin, i)
	}
	imageAt := len(bin)
	bin = append(bin, texture...)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"mesh": 0, "translation": []float64{0, 0, 0}}},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{
			"attributes": map[string]int{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2},
			"indices":    3, "material": 0,
		}}}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": 0, "byteOffset": 48, "componentType": 5126, "count": 4, "type": "VEC3"},
			map[string]any{"bufferView": 0, "byteOffset": 96, "componentType": 5126, "count": 4, "type": "VEC2"},
			map[string]any{"bufferView": 1, "componentType": 5123, "count": 6, "type": "SCALAR"},
		},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 128},
			map[string]any{"buffer": 0, "byteOffset": 128, "byteLength": 12},
			map[string]any{"buffer": 0, "byteOffset": imageAt, "byteLength": len(texture)},
		},
		"buffers":   []any{map[string]any{"byteLength": len(bin)}},
		"materials": []any{map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{1, 1, 1, 1}, "baseColorTexture": map[string]int{"index": 0}}}},
		"textures":  []any{map[string]any{"source": 0}},
		"images":    []any{map[string]any{"bufferView": 2, "mimeType": "image/png"}},
	}
	return gltfQuad{doc: doc, bin: bin, texture: texture}
}

// glb is the document as a GLB file.
func (q gltfQuad) glb(t testing.TB) []byte {
	t.Helper()
	js, err := json.Marshal(q.doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out []byte
	out = append(out, glbMagic...)
	out = binary.LittleEndian.AppendUint32(out, glbVersion)
	out = binary.LittleEndian.AppendUint32(out, uint32(glbHeader+8+len(js)+8+len(q.bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(js)))
	out = binary.LittleEndian.AppendUint32(out, glbJSON)
	out = append(out, js...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(q.bin)))
	out = binary.LittleEndian.AppendUint32(out, glbBIN)
	return append(out, q.bin...)
}

// json is the document as a .gltf file whose buffer is the file
// bufferURI names, or a data URI where it is "".
func (q gltfQuad) json(t testing.TB, bufferURI string) []byte {
	t.Helper()
	buf := q.doc["buffers"].([]any)[0].(map[string]any)
	buf["uri"] = bufferURI
	defer delete(buf, "uri")
	js, err := json.Marshal(q.doc)
	if err != nil {
		t.Fatal(err)
	}
	return js
}

// usdaCube is a USDA layer, Z up, of a cube mesh of colour display
// moved by its Xform's translate and scale, the material Shiny bound to
// it but for its top, which a GeomSubset binds Textured, whose
// UsdUVTexture reads textureFile.
func usdaCube(display [3]float64, textureFile string) []byte {
	var points, counts, indices, st strings.Builder
	for i, c := range cubeCorners {
		if i > 0 {
			points.WriteString(", ")
		}
		fmt.Fprintf(&points, "(%g, %g, %g)", c[0], c[1], c[2])
	}
	for i, f := range cubeFaces {
		if i > 0 {
			counts.WriteString(", ")
			indices.WriteString(", ")
			st.WriteString(", ")
		}
		counts.WriteString("4")
		fmt.Fprintf(&indices, "%d, %d, %d, %d", f[0], f[1], f[2], f[3])
		st.WriteString("(0, 0), (1, 0), (1, 1), (0, 1)")
	}
	return fmt.Appendf(nil, `#usda 1.0
(
    defaultPrim = "Root"
    upAxis = "Z"
    doc = """A cube,
on two lines"""
)

def Xform "Root" (
    kind = "component"
)
{
    double3 xformOp:translate = (10, 0, 0)
    float3 xformOp:scale = (2, 2, 2)
    uniform token[] xformOpOrder = ["xformOp:translate", "xformOp:scale"]

    def Mesh "Cube" (
        prepend apiSchemas = ["MaterialBindingAPI"]
    )
    {
        int[] faceVertexCounts = [%s]
        int[] faceVertexIndices = [%s]
        point3f[] points = [%s]
        color3f[] primvars:displayColor = [(%g, %g, %g)] (
            interpolation = "constant"
        )
        texCoord2f[] primvars:st = [%s] (
            interpolation = "faceVarying"
        )
        uniform token subdivisionScheme = "none"
        rel material:binding = </Root/Looks/Shiny>

        def GeomSubset "Top"
        {
            uniform token elementType = "face"
            uniform token familyName = "materialBind"
            int[] indices = [3]
            rel material:binding = </Root/Looks/Textured>
        }
    }

    def Scope "Looks"
    {
        def Material "Shiny"
        {
            token outputs:surface.connect = </Root/Looks/Shiny/Surface.outputs:surface>
            def Shader "Surface"
            {
                uniform token info:id = "UsdPreviewSurface"
                color3f inputs:diffuseColor = (0.2, 0.9, 0.3)
                float inputs:roughness = 0.4
                token outputs:surface
            }
        }

        def Material "Textured"
        {
            token outputs:surface.connect = </Root/Looks/Textured/Surface.outputs:surface>
            def Shader "Surface"
            {
                uniform token info:id = "UsdPreviewSurface"
                color3f inputs:diffuseColor.connect = </Root/Looks/Textured/Picture.outputs:rgb>
            }
            def Shader "Picture"
            {
                uniform token info:id = "UsdUVTexture"
                asset inputs:file = @%s@
                float2 inputs:st.connect = </Root/Looks/Textured/Reader.outputs:result>
                float3 outputs:rgb
            }
            def Shader "Reader"
            {
                uniform token info:id = "UsdPrimvarReader_float2"
                string inputs:varname = "st"
            }
        }
    }

    over "Elsewhere"
    {
        def Mesh "NotDrawn"
        {
            point3f[] points = [(0, 0, 0), (1, 0, 0), (0, 1, 0)]
            int[] faceVertexCounts = [3]
            int[] faceVertexIndices = [0, 1, 2]
        }
    }
}
`, counts.String(), indices.String(), points.String(), display[0], display[1], display[2], st.String(), textureFile)
}

// zipOf is a zip archive of the files, in order, stored.
func zipOf(t testing.TB, names []string, contents [][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i, name := range names {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(contents[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
