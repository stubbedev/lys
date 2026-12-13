package model

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// daeCube is a COLLADA document, Z up, of the cube as a polylist of
// quads, its top face a triangles list of its own in a textured
// material, the rest red; drawn by a node under a parent that moves it
// by a translate, a rotate and a scale, and again through a library
// node a matrix moves, which, instanced, is drawn before the node's
// children; each geometry's triangles before its polylist.
func daeCube(texture string) string {
	var pos strings.Builder
	for _, c := range cubeCorners {
		fmt.Fprintf(&pos, "%g %g %g ", c[0], c[1], c[2])
	}
	var vcount, sides, top strings.Builder
	for i, f := range cubeFaces {
		if i == 3 {
			fmt.Fprintf(&top, "%d 0 %d 1 %d 2 %d 0 %d 2 %d 3", f[0], f[1], f[2], f[0], f[2], f[3])
			continue
		}
		vcount.WriteString("4 ")
		fmt.Fprintf(&sides, "%d %d %d %d ", f[0], f[1], f[2], f[3])
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<COLLADA xmlns="http://www.collada.org/2005/11/COLLADASchema" version="1.4.1">
  <asset><up_axis>Z_UP</up_axis></asset>
  <library_images>
    <image id="check-image"><init_from>%s</init_from></image>
  </library_images>
  <library_effects>
    <effect id="red-effect"><profile_COMMON><technique sid="common">
      <lambert><diffuse><color>0.8 0.1 0.1 1</color></diffuse></lambert>
    </technique></profile_COMMON></effect>
    <effect id="check-effect"><profile_COMMON>
      <newparam sid="check-surface"><surface type="2D"><init_from>check-image</init_from></surface></newparam>
      <newparam sid="check-sampler"><sampler2D><source>check-surface</source></sampler2D></newparam>
      <technique sid="common"><phong><diffuse><texture texture="check-sampler" texcoord="UVMap"/></diffuse></phong></technique>
    </profile_COMMON></effect>
  </library_effects>
  <library_materials>
    <material id="red"><instance_effect url="#red-effect"/></material>
    <material id="check"><instance_effect url="#check-effect"/></material>
  </library_materials>
  <library_geometries>
    <geometry id="cube"><mesh>
      <source id="cube-pos">
        <float_array id="cube-pos-array" count="24">%s</float_array>
        <technique_common><accessor source="#cube-pos-array" count="8" stride="3">
          <param name="X" type="float"/><param name="Y" type="float"/><param name="Z" type="float"/>
        </accessor></technique_common>
      </source>
      <source id="cube-uv">
        <float_array id="cube-uv-array" count="8">0 0 1 0 1 1 0 1</float_array>
        <technique_common><accessor source="#cube-uv-array" count="4" stride="2"/></technique_common>
      </source>
      <vertices id="cube-verts"><input semantic="POSITION" source="#cube-pos"/></vertices>
      <polylist material="sides" count="5">
        <input semantic="VERTEX" source="#cube-verts" offset="0"/>
        <vcount>%s</vcount>
        <p>%s</p>
      </polylist>
      <triangles material="top" count="2">
        <input semantic="VERTEX" source="#cube-verts" offset="0"/>
        <input semantic="TEXCOORD" source="#cube-uv" offset="1" set="0"/>
        <p>%s</p>
      </triangles>
    </mesh></geometry>
  </library_geometries>
  <library_nodes>
    <node id="again"><matrix>1 0 0 0 0 1 0 20 0 0 1 0 0 0 0 1</matrix>
      <instance_geometry url="#cube"><bind_material><technique_common>
        <instance_material symbol="sides" target="#red"/>
      </technique_common></bind_material></instance_geometry>
    </node>
  </library_nodes>
  <library_visual_scenes>
    <visual_scene id="scene">
      <node id="parent">
        <translate>10 0 0</translate>
        <rotate>0 0 1 90</rotate>
        <scale>2 2 2</scale>
        <node id="cube-node">
          <instance_geometry url="#cube"><bind_material><technique_common>
            <instance_material symbol="sides" target="#red"/>
            <instance_material symbol="top" target="#check"/>
          </technique_common></bind_material></instance_geometry>
        </node>
        <instance_node url="#again"/>
      </node>
    </visual_scene>
  </library_visual_scenes>
  <scene><instance_visual_scene url="#scene"/></scene>
</COLLADA>
`, texture, pos.String(), vcount.String(), sides.String(), top.String())
}

// A COLLADA cube reads with its node hierarchy's transforms (translate,
// rotate, scale, and a library node's matrix), its polylist and
// triangles, the diffuse colour and texture of the materials it binds
// (an unbound symbol the default grey), its texture coordinates and its
// up axis.
func TestACOLLADACubeReads(t *testing.T) {
	tex := pngOf(t, checker(4, color.NRGBA{255, 255, 0, 255}, color.NRGBA{0, 0, 0, 255}))
	m := read(t, dochelper.DAE, []byte(daeCube("./tex/check.png")), files(map[string][]byte{"tex/check.png": tex}))
	if m.Triangles() != 24 || m.up != ZUp || len(m.textures) != 1 || len(m.LeftOut()) != 0 {
		t.Fatalf("%d triangles, up %v, %d textures, left out %v", m.Triangles(), m.up, len(m.textures), m.LeftOut())
	}
	if got := m.pos[m.tris[12].v[0]]; got != [3]float32{8, -2, -2} {
		t.Errorf("the node's cube's top starts at %v, want (-1, 1, -1) scaled, turned and moved to (8, -2, -2)", got)
	}
	if got := m.pos[m.tris[0].v[0]]; got != [3]float32{-32, -2, -2} {
		t.Errorf("the library node's cube's top starts at %v, want moved 20 along Y first, to (-32, -2, -2)", got)
	}
	reds, textured, grey := 0, 0, 0
	for _, tri := range m.tris {
		mat := m.mats[tri.mat]
		switch {
		case mat.texture == 0:
			textured++
		case near(mat.color, rgb{0.8, 0.1, 0.1}):
			reds++
		case near(mat.color, defaultGrey):
			grey++
		}
	}
	if reds != 20 || textured != 2 || grey != 2 {
		t.Errorf("%d red, %d textured and %d grey triangles, want 20, 2 and 2", reds, textured, grey)
	}
	if top := m.tris[12]; m.uv[top.v[1]] != [2]float32{1, 1} {
		t.Errorf("the top's second corner is at %v, want (1, 1)", m.uv[top.v[1]])
	}
}

// A damaged COLLADA document fails as damaged: XML that does not
// parse, an index past its source, a source past its floats, a node
// that instances itself, a geometry that is not there, a transform of
// the wrong count.
func TestADamagedCOLLADAFails(t *testing.T) {
	cube := daeCube("x.png")
	for name, src := range map[string]string{
		"xml":    cube[:len(cube)/2],
		"index":  strings.Replace(cube, "<p>0 3 2 1 ", "<p>0 3 2 9 ", 1),
		"source": strings.Replace(cube, `count="8" stride="3"`, `count="9" stride="3"`, 1),
		"cycle":  strings.Replace(cube, `<node id="again">`, `<node id="again"><instance_node url="#again"/>`, 1),
		"geometry": strings.Replace(cube, `<instance_geometry url="#cube"><bind_material><technique_common>
            <instance_material symbol="sides"`, `<instance_geometry url="#gone"><bind_material><technique_common>
            <instance_material symbol="sides"`, 1),
		"transform": strings.Replace(cube, "<scale>2 2 2</scale>", "<scale>2 2</scale>", 1),
		"number":    strings.Replace(cube, "0 0 1 0 1 1 0 1", "0 0 one 0 1 1 0 1", 1),
	} {
		if _, err := Read(dochelper.DAE, []byte(src), NoFiles); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v, want damaged", name, err)
		}
	}
	if _, err := Read(dochelper.DAE, []byte(`<COLLADA><library_geometries/></COLLADA>`), NoFiles); !errors.Is(err, ErrEmpty) {
		t.Errorf("a document of no scene: %v, want nothing to draw", err)
	}
}

func FuzzDAE(f *testing.F) {
	f.Add([]byte(daeCube("x.png")))
	f.Fuzz(func(t *testing.T, data []byte) { fuzzModel(t, dochelper.DAE, data) })
}
