package model

import (
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// fuzzLimits keep what a fuzzed model holds small, so a run spends its
// time on parsing.
var fuzzLimits = limits{input: 1 << 20, vertices: 1 << 12, triangles: 1 << 12, texels: 1 << 12}

// fuzzModel reads data as format f and draws what reads: neither
// panics, a failure is one of the package's, and a model that reads
// draws, or has no extent.
func fuzzModel(t *testing.T, f dochelper.ModelFormat, data []byte) {
	m, err := readWithin(f, data, NoFiles, fuzzLimits)
	if err != nil {
		if !errors.Is(err, ErrDamaged) && !errors.Is(err, ErrUnsupported) && !errors.Is(err, ErrTooLarge) && !errors.Is(err, ErrEmpty) {
			t.Fatalf("a failure of no kind the package defines: %v", err)
		}
		return
	}
	if _, err := Render(m, 24, dochelper.ModelView{}); err != nil && !errors.Is(err, ErrEmpty) {
		t.Fatalf("a model that reads does not draw: %v", err)
	}
}

func FuzzOBJ(f *testing.F) {
	f.Add(objCube())
	f.Add([]byte("v 0 0 0 1 0 0\nv 1 0 0\nv 0 1 0\nvt 0.25 0.75\nvn 0 0 2\nf 1/1/1 2//1 3/1\n"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.OBJ, data) })
}

func FuzzSTL(f *testing.F) {
	f.Add(stlASCII(cubeTriangles()))
	f.Add(stlBinary("COLOR=\x00\xff\x00\xff", cubeTriangles(), func(i int) uint16 { return uint16(i) }))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.STL, data) })
}

func FuzzPLY(f *testing.F) {
	f.Add(plyCube("ascii", nil))
	f.Add(plyCube("binary_little_endian", binary.LittleEndian))
	f.Add(plyCube("binary_big_endian", binary.BigEndian))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.PLY, data) })
}

func FuzzGLTF(f *testing.F) {
	q := newGLTFQuad(pngOf(f, checker(4, color.NRGBA{A: 255}, color.NRGBA{R: 255, A: 255})))
	f.Add(q.glb(f))
	f.Add(q.json(f, "data:application/octet-stream;base64,"+b64(q.bin)))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.GLTF, data) })
}

func FuzzUSDA(f *testing.F) {
	f.Add(usdaCube([3]float64{1, 0.5, 0}, "tex.png"))
	f.Add([]byte("#usda 1.0\ndef Mesh \"M\" { point3f[] points = [(0,0,0),(1,0,0),(0,1,0)] int[] faceVertexCounts = [3] int[] faceVertexIndices = [0,1,2] float3 xformOp:translate.timeSamples = { 2: (1,1,1), 1: (0,0,0) } uniform token[] xformOpOrder = [\"!invert!xformOp:translate\"] }\n"))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.USD, data) })
}

func FuzzUSDZ(f *testing.F) {
	tex := pngOf(f, checker(4, color.NRGBA{A: 255}, color.NRGBA{G: 255, A: 255}))
	f.Add(zipOf(f, []string{"cube.usda", "tex.png"}, [][]byte{usdaCube([3]float64{1, 1, 1}, "tex.png"), tex}))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.USDZ, data) })
}
