package model

import (
	"bytes"
	"fmt"
	"path"
)

// objFile is an OBJ file being read: the positions, colours, texture
// coordinates and normals it lists, the vertex each position alone has
// become, its materials by name and the one its faces take.
type objFile struct {
	pos     []vec3
	color   []rgb
	uv      [][2]float32
	normal  []vec3
	plain   []uint32
	byName  map[string]uint32
	current uint32
}

// obj reads a Wavefront OBJ file: v (with an RGB colour where it lists
// one), vt, vn and f, its polygons' corners counted from the start or,
// negative, back from the last; mtllib and usemtl naming its MTL
// materials, their colour (Kd) and texture (map_Kd). A corner without
// a normal is lit flat.
func (r *reader) obj(data []byte) error {
	o := objFile{byName: make(map[string]uint32)}
	o.current = r.m.material(defaultGrey, -1)
	var fs [][]byte
	var vs []uint32
	var nums []float64
	for n, line := range lines(data) {
		fs = fields(withoutComment(line), fs)
		if len(fs) == 0 {
			continue
		}
		var err error
		switch string(fs[0]) {
		case "v":
			err = o.vertex(fs[1:], &nums, r.m.lim.vertices)
		case "vt":
			err = o.texcoord(fs[1:], &nums)
		case "vn":
			if nums, err = numbers(fs[1:], nums); err == nil && len(nums) != 3 {
				err = fmt.Errorf("%w: a normal of %d numbers", ErrDamaged, len(nums))
			}
			if err == nil {
				o.normal = append(o.normal, vec3{nums[0], nums[1], nums[2]})
			}
		case "f", "fo":
			if vs, err = r.objFace(&o, fs[1:], vs[:0]); err == nil {
				err = r.m.polygon(vs, o.current)
			}
		case "mtllib":
			for _, name := range fs[1:] {
				r.mtl(&o, string(name))
			}
		case "usemtl":
			if len(fs) > 1 {
				o.current = o.use(&r.m, string(fs[1]))
			}
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", n+1, err)
		}
	}
	return nil
}

// vertex reads a v line: a position, and a colour after it where there
// is one.
func (o *objFile) vertex(fs [][]byte, nums *[]float64, lim int) error {
	v, err := numbers(fs, *nums)
	*nums = v
	if err != nil {
		return err
	}
	if len(v) < 3 {
		return fmt.Errorf("%w: a vertex of %d numbers", ErrDamaged, len(v))
	}
	if len(o.pos) >= lim {
		return fmt.Errorf("%w: more than %d positions", ErrTooLarge, lim)
	}
	o.pos = append(o.pos, vec3{v[0], v[1], v[2]})
	c := white
	if len(v) >= 6 {
		c = srgb(v[3], v[4], v[5])
	}
	o.color = append(o.color, c)
	o.plain = append(o.plain, noVertex)
	return nil
}

// texcoord reads a vt line: u, and v where it lists one, turned so 0
// is the texture's top.
func (o *objFile) texcoord(fs [][]byte, nums *[]float64) error {
	v, err := numbers(fs[:min(len(fs), 2)], *nums)
	*nums = v
	if err != nil {
		return err
	}
	if len(v) == 0 {
		return fmt.Errorf("%w: a texture coordinate of no numbers", ErrDamaged)
	}
	v = append(v, 0)
	o.uv = append(o.uv, [2]float32{float32(v[0]), float32(1 - v[1])})
	return nil
}

// noVertex marks a position that has become no vertex yet.
const noVertex = ^uint32(0)

// use is the material named name, a new one of the default colour for a
// name no library defined.
func (o *objFile) use(m *Mesh, name string) uint32 {
	if mat, ok := o.byName[name]; ok {
		return mat
	}
	mat := m.material(defaultGrey, -1)
	o.byName[name] = mat
	return mat
}

// objFace reads a face's corners, each v, v/vt, v//vn or v/vt/vn, as
// vertices appended to vs: a corner of a position alone shares the
// vertex that position became.
func (r *reader) objFace(o *objFile, corners [][]byte, vs []uint32) ([]uint32, error) {
	if len(corners) < 3 {
		return nil, fmt.Errorf("%w: a face of %d corners", ErrDamaged, len(corners))
	}
	for _, c := range corners {
		parts := bytes.SplitN(c, []byte{'/'}, 3)
		p, err := objIndex(parts[0], len(o.pos))
		if err != nil {
			return nil, err
		}
		uv, n := [2]float32{}, vec3{}
		plain := true
		if len(parts) > 1 && len(parts[1]) > 0 {
			i, err := objIndex(parts[1], len(o.uv))
			if err != nil {
				return nil, err
			}
			uv, plain = o.uv[i], false
		}
		if len(parts) > 2 && len(parts[2]) > 0 {
			i, err := objIndex(parts[2], len(o.normal))
			if err != nil {
				return nil, err
			}
			n, plain = o.normal[i], false
		}
		if plain && o.plain[p] != noVertex {
			vs = append(vs, o.plain[p])
			continue
		}
		v, err := r.m.vertex(identity, attribs{pos: o.pos[p], normal: n, color: o.color[p], uv: uv})
		if err != nil {
			return nil, err
		}
		if plain {
			o.plain[p] = v
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// objIndex is an OBJ index of one of n elements, from 1, or negative
// back from the last, as an index from 0.
func objIndex(b []byte, n int) (int, error) {
	i, err := integer(b)
	if err != nil {
		return 0, err
	}
	switch {
	case i > 0 && i <= n:
		return i - 1, nil
	case i < 0 && -i <= n:
		return n + i, nil
	}
	return 0, fmt.Errorf("%w: the index %d of %d", ErrDamaged, i, n)
}

// mtl reads the MTL library name beside the model into o's materials:
// newmtl, Kd and map_Kd. A library that does not read leaves the
// materials it would define their default colour, and is kept among
// what was left out.
func (r *reader) mtl(o *objFile, name string) {
	data, err := r.file(name)
	if err != nil {
		r.leaveOut(fmt.Errorf("model: the material library %s: %w", name, err))
		return
	}
	dir := path.Dir(name)
	var fs [][]byte
	var nums []float64
	mat, defined := uint32(0), false
	for n, line := range lines(data) {
		fs = fields(withoutComment(line), fs)
		if len(fs) < 2 {
			continue
		}
		switch string(fs[0]) {
		case "newmtl":
			mat, defined = o.use(&r.m, string(bytes.Join(fs[1:], []byte{' '}))), true
		case "Kd":
			if !defined {
				continue
			}
			nums, err = numbers(fs[1:min(len(fs), 4)], nums)
			if err == nil && len(nums) == 3 {
				r.m.mats[mat].color = linear(nums[0], nums[1], nums[2])
				continue
			}
			r.leaveOut(fmt.Errorf("model: %s line %d: a colour that does not read: %w", name, n+1, err))
		case "map_Kd":
			if defined {
				r.m.mats[mat].texture = r.textureFile(path.Join(dir, string(fs[len(fs)-1])))
			}
		}
	}
}
