package model

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// ogawaWriter writes an Ogawa container for tests, its groups and data
// after its header, each written before the groups that hold it.
type ogawaWriter struct{ b []byte }

func newOgawaWriter() *ogawaWriter { return &ogawaWriter{b: make([]byte, ogawaHeader)} }

// data writes b as data and is where it lies, its top bit set.
func (w *ogawaWriter) data(b []byte) uint64 {
	if len(b) == 0 {
		return ogawaDataBit
	}
	pos := uint64(len(w.b))
	w.b = binary.LittleEndian.AppendUint64(w.b, uint64(len(b)))
	w.b = append(w.b, b...)
	return pos | ogawaDataBit
}

// group writes a group of children and is where it lies.
func (w *ogawaWriter) group(children ...uint64) uint64 {
	pos := uint64(len(w.b))
	w.b = binary.LittleEndian.AppendUint64(w.b, uint64(len(children)))
	for _, c := range children {
		w.b = binary.LittleEndian.AppendUint64(w.b, c)
	}
	return pos
}

// finish is the container whose top group is top.
func (w *ogawaWriter) finish(top uint64) []byte {
	copy(w.b, ogawaMagic)
	w.b[5], w.b[6], w.b[7] = ogawaFrozen, 0, ogawaVersion
	binary.LittleEndian.PutUint64(w.b[8:], top)
	return w.b
}

// abcProp is a property as the writer writes it: its header's fields
// and its group.
type abcProp struct {
	name           string
	kind, pod, ext int
	meta           string
	group          uint64
}

// abcSample is a property's one sample: the 16-byte key, then the values.
func abcSample(values []byte) []byte { return append(make([]byte, abcSampleKey), values...) }

func (w *ogawaWriter) array(name string, pod, ext int, values []byte) abcProp {
	return abcProp{name: name, kind: abcArray, pod: pod, ext: ext, group: w.group(w.data(abcSample(values)), w.data(nil))}
}

func (w *ogawaWriter) scalar(name string, pod, ext int, values []byte) abcProp {
	return abcProp{name: name, kind: abcScalar, pod: pod, ext: ext, group: w.group(w.data(abcSample(values)))}
}

// compound writes a compound of props, its headers last, and is it as a
// property named name of metadata meta.
func (w *ogawaWriter) compound(name, meta string, props ...abcProp) abcProp {
	var headers []byte
	children := make([]uint64, 0, len(props)+1)
	for _, p := range props {
		info := uint32(p.kind) | 2<<2
		if p.kind != abcCompound {
			info |= uint32(p.pod)<<4 | uint32(p.ext)<<12
		}
		info |= 0xff << 20
		headers = binary.LittleEndian.AppendUint32(headers, info)
		if p.kind != abcCompound {
			headers = binary.LittleEndian.AppendUint32(headers, 1)
		}
		headers = binary.LittleEndian.AppendUint32(headers, uint32(len(p.name)))
		headers = append(headers, p.name...)
		headers = binary.LittleEndian.AppendUint32(headers, uint32(len(p.meta)))
		headers = append(headers, p.meta...)
		children = append(children, p.group)
	}
	children = append(children, w.data(headers))
	return abcProp{name: name, kind: abcCompound, meta: meta, group: w.group(children...)}
}

// object writes an object of the properties props and the children
// objects, and is where it lies.
func (w *ogawaWriter) object(props abcProp, children ...uint64) uint64 {
	var headers []byte
	for range children {
		headers = binary.LittleEndian.AppendUint32(headers, 1)
		headers = append(headers, 'o', 0)
	}
	headers = append(headers, make([]byte, abcHashesBytes)...)
	return w.group(append(append([]uint64{props.group}, children...), w.data(headers))...)
}

// archive is the container of the top object top.
func (w *ogawaWriter) archive(top uint64) []byte {
	i32 := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	return w.finish(w.group(w.data(i32(1)), w.data(i32(10709)), top, w.data(nil), w.data(nil), w.data(nil)))
}

func f32s(vs ...float64) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
	}
	return b
}

func f64s(vs ...float64) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
	}
	return b
}

func i32s(vs ...int) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, uint32(v))
	}
	return b
}

// abcCube is an Alembic archive: an Xform translating by (10, 0, 0)
// after scaling by 2, holding the cube as a polygon mesh with normals
// by point, and an Xform that does not inherit its parent's, moving by
// (0, 5, 0), holding the cube as a subdivision surface.
func abcCube() []byte {
	w := newOgawaWriter()
	var points []float64
	for _, c := range cubeCorners {
		points = append(points, c[0], c[1], c[2])
	}
	var counts, indices []int
	for _, f := range cubeFaces {
		counts = append(counts, 4)
		indices = append(indices, f[0], f[1], f[2], f[3])
	}
	geom := func(schema string, normals bool) uint64 {
		props := []abcProp{w.array("P", abcFloat32, 3, f32s(points...)), w.array(".faceIndices", abcInt32, 1, i32s(indices...)), w.array(".faceCounts", abcInt32, 1, i32s(counts...))}
		if normals {
			n := w.array("N", abcFloat32, 3, f32s(points...))
			n.meta = "geoScope=vtx"
			props = append(props, n)
		}
		return w.object(w.compound("", "", w.compound(".geom", "schema="+schema, props...)))
	}
	mesh := geom("AbcGeom_PolyMesh_v1", true)
	subd := geom("AbcGeom_SubD_v1", false)
	inner := w.object(w.compound("", "", w.compound(".xform", "schema=AbcGeom_Xform_v3",
		w.scalar(".inherits", 0, 1, []byte{0}), w.scalar(".ops", abcUint8, 1, []byte{abcTranslateOp << 4}), w.scalar(".vals", abcFloat64, 3, f64s(0, 5, 0)))), subd)
	outer := w.object(w.compound("", "", w.compound(".xform", "schema=AbcGeom_Xform_v3",
		w.scalar(".ops", abcUint8, 2, []byte{abcTranslateOp << 4, abcScaleOp << 4}), w.scalar(".vals", abcFloat64, 6, f64s(10, 0, 0, 2, 2, 2)))), mesh, inner)
	return w.archive(w.object(w.compound("", ""), outer))
}

// An Alembic archive reads as its meshes under their Xforms: the
// polygon mesh scaled then moved, its normals by point, and the
// subdivision surface under an Xform that does not inherit, moved alone
// and lit smooth.
func TestAnAlembicArchiveReadsItsMeshes(t *testing.T) {
	m := read(t, dochelper.ABC, abcCube(), NoFiles)
	if m.Triangles() != 24 || len(m.pos) != 48 {
		t.Fatalf("%d triangles of %d vertices, want 24 of 48", m.Triangles(), len(m.pos))
	}
	if m.pos[0] != [3]float32{8, -2, -2} || m.normal[0] == [3]float32{} {
		t.Errorf("the mesh's first corner is at %v, normal %v; want (8, -2, -2) with its normal", m.pos[0], m.normal[0])
	}
	if m.pos[24] != [3]float32{-1, 4, -1} || m.normal[24] == [3]float32{} {
		t.Errorf("the surface's first corner is at %v, normal %v; want (-1, 4, -1), lit smooth", m.pos[24], m.normal[24])
	}
}

// A damaged Alembic archive fails as damaged: cut short, not closed
// when it was written, a group past its end, a face past its points, an
// object that holds itself; a version or container it does not read is
// unsupported.
func TestADamagedAlembicArchiveFails(t *testing.T) {
	good := abcCube()
	mutate := func(f func([]byte)) []byte {
		b := append([]byte(nil), good...)
		f(b)
		return b
	}
	for name, data := range map[string][]byte{
		"short":  good[:10],
		"frozen": mutate(func(b []byte) { b[5] = 0 }),
		"top":    mutate(func(b []byte) { binary.LittleEndian.PutUint64(b[8:], uint64(len(b)+8)) }),
		"magic":  mutate(func(b []byte) { b[0] = 'X' }),
	} {
		if _, err := Read(dochelper.ABC, data, NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	if _, err := Read(dochelper.ABC, mutate(func(b []byte) { b[7] = 2 }), NoFiles); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Ogawa version 2: %v, want unsupported", err)
	}
	if _, err := Read(dochelper.ABC, []byte(hdf5Magic+"rest of an HDF5 file"), NoFiles); !errors.Is(err, ErrUnsupported) {
		t.Errorf("an HDF5 archive: %v, want unsupported", err)
	}
	w := newOgawaWriter()
	mesh := w.object(w.compound("", "", w.compound(".geom", "schema=AbcGeom_PolyMesh_v1",
		w.array("P", abcFloat32, 3, f32s(0, 0, 0)), w.array(".faceIndices", abcInt32, 1, i32s(0, 1, 2)), w.array(".faceCounts", abcInt32, 1, i32s(3)))))
	if _, err := Read(dochelper.ABC, w.archive(w.object(w.compound("", ""), mesh)), NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("a face past its points: %v, want damaged", err)
	}
	loop := newOgawaWriter()
	props := loop.compound("", "").group
	headers := loop.data(make([]byte, abcHashesBytes))
	self := uint64(len(loop.b))
	loop.group(props, self, headers)
	if _, err := Read(dochelper.ABC, loop.archive(self), NoFiles); !errors.Is(err, ErrDamaged) {
		t.Errorf("an object that holds itself: %v, want damaged", err)
	}
}

func FuzzABC(f *testing.F) {
	f.Add(abcCube())
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.ABC, data) })
}
