package lut

// grid is a table of three values at each point of a grid over its
// inputs, the first input varying slowest, interpolated between as
// Little CMS interpolates: one input linearly, three tetrahedrally, and
// four linearly between the tetrahedral interpolations of the two grid
// planes about the first.
type grid struct {
	sides   []int
	strides []int
	values  []float32
}

// newGrid reads the grid of sides points over its inputs, three values a
// point, size bytes a value, from off.
func newGrid(sides []int, off, size int, at func(int) float32) *grid {
	g := &grid{sides: sides, strides: make([]int, len(sides))}
	stride := 3
	for i := len(sides) - 1; i >= 0; i-- {
		g.strides[i] = stride
		stride *= sides[i]
	}
	g.values = make([]float32, stride)
	for i := range g.values {
		g.values[i] = at(off + size*i)
	}
	return g
}

func (*grid) outputs() int { return 3 }

func (g *grid) apply(in, out []float32) {
	var v [3]float32
	g.at(0, 0, in, &v)
	copy(out, v[:])
}

// cell is where v, in 0..1, falls along a side of n points: the point
// below it and how far past it, 0..1.
func cell(v float32, n int) (int, float32) {
	x := float32(v * float32(n-1))
	i := int(x)
	if i >= n-1 {
		return n - 1, 0
	}
	return i, x - float32(i)
}

// at interpolates the grid from base, the values at in's first
// dimension dim, into out.
func (g *grid) at(dim, base int, in []float32, out *[3]float32) {
	switch len(g.sides) - dim {
	case 3:
		g.tetrahedral(dim, base, in, out)
		return
	case 1:
		i, f := cell(in[dim], g.sides[dim])
		p := base + i*g.strides[dim]
		next := p
		if f > 0 {
			next += g.strides[dim]
		}
		for k := range out {
			out[k] = lerp(g.values[p+k], g.values[next+k], f)
		}
		return
	}
	i, f := cell(in[dim], g.sides[dim])
	var lo, hi [3]float32
	p := base + i*g.strides[dim]
	g.at(dim+1, p, in, &lo)
	if f == 0 {
		*out = lo
		return
	}
	g.at(dim+1, p+g.strides[dim], in, &hi)
	for k := range out {
		out[k] = lerp(lo[k], hi[k], f)
	}
}

// tetrahedral interpolates the last three dimensions within the
// tetrahedron of the cell that holds the point.
func (g *grid) tetrahedral(dim, base int, in []float32, out *[3]float32) {
	x, rx := cell(in[dim], g.sides[dim])
	y, ry := cell(in[dim+1], g.sides[dim+1])
	z, rz := cell(in[dim+2], g.sides[dim+2])
	p := base + x*g.strides[dim] + y*g.strides[dim+1] + z*g.strides[dim+2]
	var dx, dy, dz int
	if rx > 0 {
		dx = g.strides[dim]
	}
	if ry > 0 {
		dy = g.strides[dim+1]
	}
	if rz > 0 {
		dz = g.strides[dim+2]
	}
	v := g.values
	for k := range out {
		c0 := v[p+k]
		var c1, c2, c3 float32
		switch {
		case rx >= ry && ry >= rz:
			c1 = v[p+dx+k] - c0
			c2 = v[p+dx+dy+k] - v[p+dx+k]
			c3 = v[p+dx+dy+dz+k] - v[p+dx+dy+k]
		case rx >= rz && rz >= ry:
			c1 = v[p+dx+k] - c0
			c2 = v[p+dx+dy+dz+k] - v[p+dx+dz+k]
			c3 = v[p+dx+dz+k] - v[p+dx+k]
		case rz >= rx && rx >= ry:
			c1 = v[p+dx+dz+k] - v[p+dz+k]
			c2 = v[p+dx+dy+dz+k] - v[p+dx+dz+k]
			c3 = v[p+dz+k] - c0
		case ry >= rx && rx >= rz:
			c1 = v[p+dx+dy+k] - v[p+dy+k]
			c2 = v[p+dy+k] - c0
			c3 = v[p+dx+dy+dz+k] - v[p+dx+dy+k]
		case ry >= rz && rz >= rx:
			c1 = v[p+dx+dy+dz+k] - v[p+dy+dz+k]
			c2 = v[p+dy+k] - c0
			c3 = v[p+dy+dz+k] - v[p+dy+k]
		default:
			c1 = v[p+dx+dy+dz+k] - v[p+dy+dz+k]
			c2 = v[p+dy+dz+k] - v[p+dz+k]
			c3 = v[p+dz+k] - c0
		}
		out[k] = c0 + float32(c1*rx) + float32(c2*ry) + float32(c3*rz)
	}
}

func lerp(a, b, f float32) float32 { return a + float32((b-a)*f) }
