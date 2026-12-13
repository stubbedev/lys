package model

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// The layout of a binary STL file: an 80-byte header, a uint32 count of
// triangles, then each triangle's normal, three corners and a 16-bit
// attribute, in 50 bytes.
const (
	stlHeader   = 80
	stlTriangle = 50
)

// stl reads an STL file, binary or ASCII, held Z up and lit flat: the
// normals it lists are often wrong, so each triangle's own is used. A
// binary file's triangles take the colour their attribute gives in
// either convention, VisCAM's and SolidView's (bit 15 set) or
// Materialise's (a COLOR= header, bit 15 clear).
func (r *reader) stl(data []byte) error {
	r.m.up = ZUp
	binaryLen, isBinary := stlBinaryLen(data)
	switch {
	case isBinary && binaryLen == len(data):
		return r.stlBinary(data)
	case bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("solid")):
		return r.stlASCII(data)
	case isBinary:
		return r.stlBinary(data)
	}
	return fmt.Errorf("%w: %d bytes, neither an ASCII nor a binary STL file", ErrDamaged, len(data))
}

// stlBinaryLen is the length a binary STL file of data's count of
// triangles takes, false where data cannot hold them.
func stlBinaryLen(data []byte) (int, bool) {
	if len(data) < stlHeader+4 {
		return 0, false
	}
	n := int64(binary.LittleEndian.Uint32(data[stlHeader:]))
	end := stlHeader + 4 + n*stlTriangle
	return int(end), end <= int64(len(data))
}

func (r *reader) stlBinary(data []byte) error {
	n := int(binary.LittleEndian.Uint32(data[stlHeader:]))
	materialise := bytes.Contains(data[:stlHeader], []byte("COLOR="))
	base := r.m.material(defaultGrey, -1)
	if materialise {
		if i := bytes.Index(data[:stlHeader], []byte("COLOR=")) + 6; i+3 <= stlHeader {
			c := data[i : i+3]
			r.m.mats[base].color = srgb(float64(c[0])/255, float64(c[1])/255, float64(c[2])/255)
		}
	}
	colored := r.m.material(white, -1)
	for t := range n {
		rec := data[stlHeader+4+t*stlTriangle:]
		var p [3]vec3
		for c := range 3 {
			for k := range 3 {
				p[c][k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(rec[12+c*12+k*4:])))
			}
		}
		col, own := stlColor(binary.LittleEndian.Uint16(rec[48:]), materialise)
		mat := base
		if own {
			mat = colored
		}
		if err := r.flatTriangle(p, col, mat); err != nil {
			return fmt.Errorf("triangle %d: %w", t, err)
		}
	}
	return nil
}

// stlColor is the colour a binary STL triangle's attribute gives, false
// for none: 5 bits each of red, green and blue, red highest with bit 15
// set (VisCAM, SolidView) or lowest with it clear (Materialise).
func stlColor(attr uint16, materialise bool) (rgb, bool) {
	set := attr&0x8000 != 0
	if set == materialise {
		return white, false
	}
	c := [3]float64{float64(attr>>10&31) / 31, float64(attr>>5&31) / 31, float64(attr&31) / 31}
	if materialise {
		c[0], c[2] = c[2], c[0]
	}
	return srgb(c[0], c[1], c[2]), true
}

// flatTriangle adds the triangle of the corners p, of colour c, lit
// flat.
func (r *reader) flatTriangle(p [3]vec3, c rgb, mat uint32) error {
	var vs [3]uint32
	for i := range 3 {
		v, err := r.m.vertex(identity, p[i], vec3{}, c, [2]float32{})
		if err != nil {
			return err
		}
		vs[i] = v
	}
	return r.m.triangle(vs[0], vs[1], vs[2], mat)
}

// stlASCII reads an ASCII STL file's facets: each outer loop's
// vertices, a polygon where it lists more than three.
func (r *reader) stlASCII(data []byte) error {
	mat := r.m.material(defaultGrey, -1)
	var fs [][]byte
	var nums []float64
	var loop []uint32
	inLoop := false
	for n, line := range lines(data) {
		fs = fields(line, fs)
		if len(fs) == 0 {
			continue
		}
		var err error
		switch string(fs[0]) {
		case "outer":
			inLoop, loop = true, loop[:0]
		case "vertex":
			if !inLoop {
				err = fmt.Errorf("%w: a vertex outside a loop", ErrDamaged)
				break
			}
			if nums, err = numbers(fs[1:], nums); err == nil && len(nums) != 3 {
				err = fmt.Errorf("%w: a vertex of %d numbers", ErrDamaged, len(nums))
			}
			if err == nil {
				var v uint32
				v, err = r.m.vertex(identity, vec3{nums[0], nums[1], nums[2]}, vec3{}, white, [2]float32{})
				loop = append(loop, v)
			}
		case "endloop":
			if len(loop) < 3 {
				err = fmt.Errorf("%w: a loop of %d vertices", ErrDamaged, len(loop))
			} else {
				err = r.m.polygon(loop, mat)
			}
			inLoop = false
		}
		if err != nil {
			return fmt.Errorf("line %d: %w", n+1, err)
		}
	}
	if inLoop {
		return fmt.Errorf("%w: a loop that does not end", ErrDamaged)
	}
	return nil
}
