package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// maxShapeCommands bounds the commands of one shape() so that a hostile
// style sheet cannot make every paint walk an unbounded list.
const maxShapeCommands = 16384

// shapeFunctionPath appends the path of a shape() function (CSS Shapes 2
// section 3.4) to pb. arg is the text between the parentheses, without the
// optional leading fill rule; ref is the reference box that percentages and
// the origin are measured against. It reports false when the text is not a
// valid shape().
func shapeFunctionPath(pb *PathBuilder, arg string, ref Rect) bool {
	return shapeFunctionPathOpen(pb, arg, ref, true)
}

// shapeFunctionPathOpen is shapeFunctionPath; fill says whether a trailing
// open subpath is closed, as it is to be filled. A motion path leaves it open
// so that it ends where its last command does (Motion Path 1 section 2.1).
func shapeFunctionPathOpen(pb *PathBuilder, arg string, ref Rect, fill bool) bool {
	parts := paintSplit(arg, ',')
	if len(parts) < 2 || len(parts) > maxShapeCommands+1 {
		return false
	}
	head := fieldsTop(parts[0])
	if len(head) < 2 || head[0] != "from" {
		return false
	}
	sp := shapePen{pb: pb, ref: ref}
	fx, fy := parsePosPair(head[1:])
	sp.cx, sp.cy = ref.X+fx.Resolve(ref.W), ref.Y+fy.Resolve(ref.H)
	sp.sx, sp.sy = sp.cx, sp.cy
	sp.lx, sp.ly = sp.cx, sp.cy
	for _, part := range parts[1:] {
		if !sp.command(fieldsTop(part)) {
			return false
		}
	}
	if sp.open && fill {
		// A shape is filled as if every open subpath were closed.
		sp.pb.Close()
	}
	return true
}

// shapePen is the state of a shape() while its commands are applied.
type shapePen struct {
	pb  *PathBuilder
	ref Rect
	// cx, cy is the current point; sx, sy the start of the subpath; lx, ly the
	// last control point and lastKind its kind (0 none, 1 quadratic, 2 cubic),
	// which smooth reflects.
	cx, cy, sx, sy, lx, ly float64
	lastKind               int
	open                   bool
}

func (sp *shapePen) moveStart() {
	if !sp.open {
		sp.pb.MoveTo(sp.cx, sp.cy)
		sp.sx, sp.sy = sp.cx, sp.cy
		sp.open = true
	}
}

// pair reads an x y offset pair of lengths and percentages of the box.
func (sp *shapePen) pair(f []string) (x, y float64, ok bool) {
	if len(f) != 2 {
		return 0, 0, false
	}
	lx, ok1 := ParseLength(f[0])
	ly, ok2 := ParseLength(f[1])
	if !ok1 || !ok2 || !lx.IsLengthPercentage() || !ly.IsLengthPercentage() {
		return 0, 0, false
	}
	return lx.Resolve(sp.ref.W), ly.Resolve(sp.ref.H), true
}

// target reads the end point of a command: "to <position>" or "by
// <offset>", as an absolute point.
func (sp *shapePen) target(by bool, f []string) (x, y float64, ok bool) {
	if by {
		dx, dy, ok := sp.pair(f)
		return sp.cx + dx, sp.cy + dy, ok
	}
	if len(f) != 2 {
		return 0, 0, false
	}
	px, py := parsePosPair(f)
	return sp.ref.X + px.Resolve(sp.ref.W), sp.ref.Y + py.Resolve(sp.ref.H), true
}

// control reads one control point. In a "by" command it is an offset from
// the start of the command, from its end or from the box origin as "from"
// says; in a "to" command it is a position in the box.
func (sp *shapePen) control(by bool, text string, ex, ey float64) (x, y float64, ok bool) {
	f := fieldsTop(text)
	// Without a "from" clause an offset is from the start of the command, for
	// the second control point as for the first.
	base := 0 // 0 start, 1 end, 2 origin
	if n := len(f); n >= 2 && f[n-2] == "from" {
		// A "from" clause makes the point an offset even in a "to" command.
		by = true
		switch f[n-1] {
		case "start":
			base = 0
		case "end":
			base = 1
		case "origin":
			base = 2
		default:
			return 0, 0, false
		}
		f = f[:n-2]
	}
	if !by {
		if len(f) != 2 {
			return 0, 0, false
		}
		px, py := parsePosPair(f)
		return sp.ref.X + px.Resolve(sp.ref.W), sp.ref.Y + py.Resolve(sp.ref.H), true
	}
	dx, dy, ok := sp.pair(f)
	if !ok {
		return 0, 0, false
	}
	switch base {
	case 0:
		return sp.cx + dx, sp.cy + dy, true
	case 1:
		return ex + dx, ey + dy, true
	}
	return sp.ref.X + dx, sp.ref.Y + dy, true
}

// command applies one command given as its words.
func (sp *shapePen) command(f []string) bool {
	if len(f) == 0 {
		return false
	}
	if f[0] == "close" {
		if len(f) != 1 {
			return false
		}
		if sp.open {
			sp.pb.Close()
			sp.open = false
			sp.cx, sp.cy = sp.sx, sp.sy
		}
		sp.lastKind = 0
		return true
	}
	if len(f) < 3 || (f[1] != "to" && f[1] != "by") {
		return false
	}
	by := f[1] == "by"
	args := f[2:]
	switch f[0] {
	case "move":
		x, y, ok := sp.target(by, args)
		if !ok {
			return false
		}
		if sp.open {
			sp.open = false
		}
		sp.cx, sp.cy = x, y
		sp.pb.MoveTo(x, y)
		sp.sx, sp.sy = x, y
		sp.open = true
		sp.lastKind = 0
	case "line":
		x, y, ok := sp.target(by, args)
		if !ok {
			return false
		}
		sp.moveStart()
		sp.pb.LineTo(x, y)
		sp.cx, sp.cy, sp.lastKind = x, y, 0
	case "hline", "vline":
		if len(args) != 1 {
			return false
		}
		horiz := f[0] == "hline"
		x, y := sp.cx, sp.cy
		if by {
			l, ok := ParseLength(args[0])
			if !ok || !l.IsLengthPercentage() {
				return false
			}
			if horiz {
				x += l.Resolve(sp.ref.W)
			} else {
				y += l.Resolve(sp.ref.H)
			}
		} else {
			var px, py Length
			if horiz {
				px, _ = parsePosPair([]string{args[0], "center"})
				x = sp.ref.X + px.Resolve(sp.ref.W)
			} else {
				_, py = parsePosPair([]string{"center", args[0]})
				y = sp.ref.Y + py.Resolve(sp.ref.H)
			}
		}
		sp.moveStart()
		sp.pb.LineTo(x, y)
		sp.cx, sp.cy, sp.lastKind = x, y, 0
	case "curve", "smooth":
		return sp.curve(f[0] == "smooth", by, args)
	case "arc":
		return sp.arc(by, args)
	default:
		return false
	}
	return true
}

// curve applies a curve or smooth command (CSS Shapes 2 section 3.4.2).
func (sp *shapePen) curve(smooth, by bool, args []string) bool {
	w := -1
	for i, a := range args {
		if a == "with" {
			w = i
			break
		}
	}
	end := args
	var with []string
	if w >= 0 {
		end, with = args[:w], args[w+1:]
	}
	if w < 0 && !smooth {
		return false
	}
	ex, ey, ok := sp.target(by, end)
	if !ok {
		return false
	}
	// The control points are separated by "/"; the words are joined back
	// so that each point keeps its own "from" clause.
	var cps []string
	cur := ""
	for _, t := range with {
		if t == "/" {
			cps = append(cps, cur)
			cur = ""
			continue
		}
		if cur != "" {
			cur += " "
		}
		cur += t
	}
	if len(with) > 0 {
		cps = append(cps, cur)
	}
	sx, sy := sp.cx, sp.cy
	sp.moveStart()
	switch {
	case smooth:
		if len(cps) > 1 {
			return false
		}
		c1x, c1y := sx, sy
		if sp.lastKind != 0 {
			c1x, c1y = 2*sx-sp.lx, 2*sy-sp.ly
		}
		if len(cps) == 1 {
			c2x, c2y, ok := sp.control(by, cps[0], ex, ey)
			if !ok {
				return false
			}
			sp.pb.CubicTo(c1x, c1y, c2x, c2y, ex, ey)
			sp.lx, sp.ly, sp.lastKind = c2x, c2y, 2
		} else {
			sp.pb.QuadTo(c1x, c1y, ex, ey)
			sp.lx, sp.ly, sp.lastKind = c1x, c1y, 1
		}
	case len(cps) == 1:
		c1x, c1y, ok := sp.control(by, cps[0], ex, ey)
		if !ok {
			return false
		}
		sp.pb.QuadTo(c1x, c1y, ex, ey)
		sp.lx, sp.ly, sp.lastKind = c1x, c1y, 1
	case len(cps) == 2:
		c1x, c1y, ok1 := sp.control(by, cps[0], ex, ey)
		c2x, c2y, ok2 := sp.control(by, cps[1], ex, ey)
		if !ok1 || !ok2 {
			return false
		}
		sp.pb.CubicTo(c1x, c1y, c2x, c2y, ex, ey)
		sp.lx, sp.ly, sp.lastKind = c2x, c2y, 2
	default:
		return false
	}
	sp.cx, sp.cy = ex, ey
	return true
}

// arc applies an arc command: "arc to|by <end> of <rx> [<ry>] [cw|ccw]
// [large|small] [rotate <angle>]".
func (sp *shapePen) arc(by bool, args []string) bool {
	o := -1
	for i, a := range args {
		if a == "of" {
			o = i
			break
		}
	}
	if o < 0 {
		return false
	}
	ex, ey, ok := sp.target(by, args[:o])
	if !ok {
		return false
	}
	// Percentage radii are of the normalized diagonal of the box.
	diag := math.Sqrt((float64(sp.ref.W*sp.ref.W) + float64(sp.ref.H*sp.ref.H)) / 2)
	var rs []float64
	sweep, large, rot := false, false, 0.0
	rest := args[o+1:]
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "cw":
			sweep = true
		case "ccw":
			sweep = false
		case "large":
			large = true
		case "small":
			large = false
		case "rotate":
			if i+1 >= len(rest) {
				return false
			}
			i++
			a, ok := parseAngleDeg(rest[i])
			if !ok {
				return false
			}
			rot = a
		default:
			l, ok := ParseLength(rest[i])
			if !ok || !l.IsLengthPercentage() || len(rs) == 2 {
				return false
			}
			rs = append(rs, l.Resolve(diag))
		}
	}
	if len(rs) == 0 {
		return false
	}
	if len(rs) == 1 {
		rs = append(rs, rs[0])
	}
	sp.moveStart()
	arcToCubics(sp.pb, sp.cx, sp.cy, ex, ey, rs[0], rs[1], rot, large, sweep)
	sp.cx, sp.cy, sp.lastKind = ex, ey, 0
	return true
}

// arcToCubics appends an elliptical arc from (x0, y0) to (x1, y1) as cubic
// curves (SVG 1.1 appendix F.6 endpoint-to-centre conversion, which CSS
// Shapes 2 uses for arc commands).
func arcToCubics(pb *PathBuilder, x0, y0, x1, y1, rx, ry, rotDeg float64, large, sweep bool) {
	if x0 == x1 && y0 == y1 {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		pb.LineTo(x1, y1)
		return
	}
	sin, cos := gomath.Sincos(rotDeg * math.Pi / 180)
	dx, dy := (x0-x1)/2, (y0-y1)/2
	px, py := float64(cos*dx)+float64(sin*dy), float64(-sin*dx)+float64(cos*dy)
	if l := px*px/(rx*rx) + py*py/(ry*ry); l > 1 {
		s := math.Sqrt(l)
		rx, ry = rx*s, ry*s
	}
	num := float64(rx*rx*ry*ry) - float64(rx*rx*py*py) - float64(ry*ry*px*px)
	den := float64(rx*rx*py*py) + float64(ry*ry*px*px)
	k := 0.0
	if den != 0 && num > 0 {
		k = math.Sqrt(num / den)
	}
	if large == sweep {
		k = -k
	}
	cxp, cyp := k*rx*py/ry, -k*ry*px/rx
	cx := float64(cos*cxp) - float64(sin*cyp) + float64((x0+x1)/2)
	cy := float64(sin*cxp) + float64(cos*cyp) + float64((y0+y1)/2)
	ang := func(ux, uy, vx, vy float64) float64 {
		return gomath.Atan2(float64(ux*vy)-float64(uy*vx), float64(ux*vx)+float64(uy*vy))
	}
	t1 := ang(1, 0, (px-cxp)/rx, (py-cyp)/ry)
	dt := ang((px-cxp)/rx, (py-cyp)/ry, (-px-cxp)/rx, (-py-cyp)/ry)
	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	step := dt / float64(n)
	alpha := 4.0 / 3.0 * gomath.Tan(step/4)
	pt := func(t float64) (x, y, dxt, dyt float64) {
		s, c := gomath.Sincos(t)
		x = cx + float64(rx*c*cos) - float64(ry*s*sin)
		y = cy + float64(rx*c*sin) + float64(ry*s*cos)
		dxt = float64(-rx*s*cos) - float64(ry*c*sin)
		dyt = float64(-rx*s*sin) + float64(ry*c*cos)
		return
	}
	ax, ay, adx, ady := pt(t1)
	for i := 0; i < n; i++ {
		t2 := t1 + float64(step*float64(i+1))
		bx, by, bdx, bdy := pt(t2)
		if i == n-1 {
			bx, by = x1, y1
		}
		pb.CubicTo(ax+float64(alpha*adx), ay+float64(alpha*ady), bx-float64(alpha*bdx), by-float64(alpha*bdy), bx, by)
		ax, ay, adx, ady = bx, by, bdx, bdy
	}
}
