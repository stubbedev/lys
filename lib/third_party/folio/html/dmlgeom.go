package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// DrawingML geometry: a custom geometry's guides and paths evaluated
// as the specification defines them (ECMA-376 20.1.9), and the preset
// geometries Office draws most, each written here as the outline it
// draws over its box. Angles in guides are in 60000ths of a degree.

// geomPath is one path of a geometry in box pixels: its SVG data, and
// whether it is filled and stroked.
type geomPath struct {
	d              string
	filled, stroke bool
}

// geomEnv evaluates a geometry's guides over a w by h box.
type geomEnv struct {
	vals map[string]float64
}

// newGeomEnv is the environment of a w by h box with its built-in
// guides.
func newGeomEnv(w, h float64) *geomEnv {
	ss, ls := math.Min(w, h), math.Max(w, h)
	e := &geomEnv{vals: map[string]float64{
		"w": w, "h": h, "l": 0, "t": 0, "r": w, "b": h, "hc": float64(w / 2), "vc": float64(h / 2),
		"ss": ss, "ls": ls, "wd2": float64(w / 2), "hd2": float64(h / 2), "wd3": float64(w / 3), "hd3": float64(h / 3), "wd4": float64(w / 4), "hd4": float64(h / 4),
		"wd5": float64(w / 5), "hd5": float64(h / 5), "wd6": float64(w / 6), "hd6": float64(h / 6), "wd8": float64(w / 8), "hd8": float64(h / 8), "wd10": float64(w / 10), "hd10": float64(h / 10),
		"wd12": float64(w / 12), "wd32": float64(w / 32), "ssd2": float64(ss / 2), "ssd4": float64(ss / 4), "ssd6": float64(ss / 6), "ssd8": float64(ss / 8), "ssd16": float64(ss / 16), "ssd32": float64(ss / 32),
		"cd2": 10800000, "cd4": 5400000, "cd8": 2700000, "3cd4": 16200000, "3cd8": 8100000, "5cd8": 13500000, "7cd8": 18900000,
	}}
	return e
}

// value is a guide argument: a number or a guide's name.
func (e *geomEnv) value(a string) float64 {
	if v, err := strconv.ParseFloat(a, 64); err == nil {
		return v
	}
	return e.vals[a]
}

// angle is a guide value in 60000ths of a degree as radians.
func angle(v float64) float64 { return float64(float64(float64(v/60000)*math.Pi) / 180) }

// eval evaluates a guide formula (ECMA-376 20.1.10.29).
func (e *geomEnv) eval(fmla string) float64 {
	f := strings.Fields(fmla)
	if len(f) == 0 {
		return 0
	}
	arg := func(i int) float64 {
		if i < len(f) {
			return e.value(f[i])
		}
		return 0
	}
	x, y, z := arg(1), arg(2), arg(3)
	switch f[0] {
	case "val":
		return x
	case "*/":
		if z == 0 {
			return 0
		}
		return float64(x*y) / z
	case "+-":
		return x + y - z
	case "+/":
		if z == 0 {
			return 0
		}
		return (x + y) / z
	case "?:":
		if x > 0 {
			return y
		}
		return z
	case "abs":
		return math.Abs(x)
	case "at2":
		return float64(float64(float64(gomath.Atan2(y, x)*180)/math.Pi) * 60000)
	case "cat2":
		return float64(x * gomath.Cos(gomath.Atan2(z, y)))
	case "sat2":
		return float64(x * gomath.Sin(gomath.Atan2(z, y)))
	case "cos":
		return float64(x * gomath.Cos(angle(y)))
	case "sin":
		return float64(x * gomath.Sin(angle(y)))
	case "tan":
		return float64(x * gomath.Tan(angle(y)))
	case "max":
		return math.Max(x, y)
	case "min":
		return math.Min(x, y)
	case "mod":
		return math.Sqrt(float64(x*x) + float64(y*y) + float64(z*z))
	case "pin":
		return math.Max(x, math.Min(y, z))
	case "sqrt":
		return math.Sqrt(math.Max(x, 0))
	}
	return 0
}

// guides evaluates a list of guides (avLst, gdLst) in order.
func (e *geomEnv) guides(list *xnode) {
	for _, gd := range list.all("gd") {
		e.vals[gd.at("name")] = e.eval(gd.at("fmla"))
	}
}

// geomCmd is a command of a geometry's path in box pixels: a move or a
// line to pts[0], a cubic curve through pts[0] and pts[1] to pts[2], a
// quadratic one through pts[0] to pts[1], an arc of radii wr and hr from
// angle st sweeping sw, or a close.
type geomCmd struct {
	kind           string
	pts            [3][2]float64
	wr, hr, st, sw float64
}

// geomCmds is a path of a geometry: its commands, and whether it is
// filled and stroked.
type geomCmds struct {
	cmds           []geomCmd
	filled, stroke bool
}

// customCommands are a custom geometry's paths (ECMA-376 20.1.9) over a
// w by h box, its guides evaluated, its adjust values those of adj where
// it gives them, as commands in box pixels.
func customCommands(geom, adj *xnode, w, h float64) []geomCmds {
	e := newGeomEnv(w, h)
	e.guides(geom.child("avLst"))
	e.guides(adj)
	e.guides(geom.child("gdLst"))
	var out []geomCmds
	for _, p := range geom.child("pathLst").all("path") {
		pw, ph := w, h
		if v, err := strconv.ParseFloat(p.at("w"), 64); err == nil && v > 0 {
			pw = v
		}
		if v, err := strconv.ParseFloat(p.at("h"), 64); err == nil && v > 0 {
			ph = v
		}
		sx, sy := w/pw, h/ph
		pt := func(n *xnode) [2]float64 {
			return [2]float64{float64(e.value(n.at("x")) * sx), float64(e.value(n.at("y")) * sy)}
		}
		var cmds []geomCmd
		for _, c := range p.kids {
			pts := c.all("pt")
			var cmd geomCmd
			switch c.name {
			case "moveTo", "lnTo":
				if len(pts) == 0 {
					continue
				}
				cmd = geomCmd{kind: map[string]string{"moveTo": "M", "lnTo": "L"}[c.name], pts: [3][2]float64{pt(pts[0])}}
			case "cubicBezTo":
				if len(pts) < 3 {
					continue
				}
				cmd = geomCmd{kind: "C", pts: [3][2]float64{pt(pts[0]), pt(pts[1]), pt(pts[2])}}
			case "quadBezTo":
				if len(pts) < 2 {
					continue
				}
				cmd = geomCmd{kind: "Q", pts: [3][2]float64{pt(pts[0]), pt(pts[1])}}
			case "arcTo":
				cmd = geomCmd{kind: "A", wr: float64(e.value(c.at("wR")) * sx), hr: float64(e.value(c.at("hR")) * sy), st: e.value(c.at("stAng")), sw: e.value(c.at("swAng"))}
			case "close":
				cmd = geomCmd{kind: "Z"}
			default:
				continue
			}
			cmds = append(cmds, cmd)
		}
		out = append(out, geomCmds{cmds: cmds, filled: p.at("fill") != "none", stroke: p.at("stroke") != "0" && p.at("stroke") != "false"})
	}
	return out
}

// custom is a custom geometry's paths over a w by h box.
func customPaths(geom *xnode, w, h float64) []geomPath {
	var out []geomPath
	for _, p := range customCommands(geom, nil, w, h) {
		var b strings.Builder
		var cx, cy float64
		for _, c := range p.cmds {
			switch c.kind {
			case "M", "L":
				cx, cy = c.pts[0][0], c.pts[0][1]
				b.WriteString(c.kind + f2(cx) + " " + f2(cy))
			case "C":
				b.WriteString("C" + f2(c.pts[0][0]) + " " + f2(c.pts[0][1]) + " " + f2(c.pts[1][0]) + " " + f2(c.pts[1][1]) + " " + f2(c.pts[2][0]) + " " + f2(c.pts[2][1]))
				cx, cy = c.pts[2][0], c.pts[2][1]
			case "Q":
				b.WriteString("Q" + f2(c.pts[0][0]) + " " + f2(c.pts[0][1]) + " " + f2(c.pts[1][0]) + " " + f2(c.pts[1][1]))
				cx, cy = c.pts[1][0], c.pts[1][1]
			case "A":
				var d string
				d, cx, cy = arcTo(cx, cy, c.wr, c.hr, c.st, c.sw)
				b.WriteString(d)
			case "Z":
				b.WriteString("Z")
			}
		}
		out = append(out, geomPath{d: b.String(), filled: p.filled, stroke: p.stroke})
	}
	return out
}

// polyline is a path's commands as the points of a line through them,
// each curve and arc in n pieces; a close is left out.
func (p geomCmds) polyline(n int) [][2]float64 {
	var out [][2]float64
	var cx, cy float64
	for _, c := range p.cmds {
		switch c.kind {
		case "M", "L":
			cx, cy = c.pts[0][0], c.pts[0][1]
			out = append(out, [2]float64{cx, cy})
		case "C", "Q":
			p0 := [2]float64{cx, cy}
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				var x, y float64
				if c.kind == "C" {
					u := 1 - t
					a, b2, c2, d := float64(u*u)*u, float64(3*u*u)*t, float64(3*u*t)*t, float64(t*t)*t
					x = float64(a*p0[0]) + float64(b2*c.pts[0][0]) + float64(c2*c.pts[1][0]) + float64(d*c.pts[2][0])
					y = float64(a*p0[1]) + float64(b2*c.pts[0][1]) + float64(c2*c.pts[1][1]) + float64(d*c.pts[2][1])
				} else {
					u := 1 - t
					a, b2, d := float64(u*u), float64(2*u)*t, float64(t*t)
					x = float64(a*p0[0]) + float64(b2*c.pts[0][0]) + float64(d*c.pts[1][0])
					y = float64(a*p0[1]) + float64(b2*c.pts[0][1]) + float64(d*c.pts[1][1])
				}
				out = append(out, [2]float64{x, y})
			}
			cx, cy = out[len(out)-1][0], out[len(out)-1][1]
		case "A":
			if c.wr <= 0 || c.hr <= 0 {
				continue
			}
			sx, sy := arcPoint(c.wr, c.hr, c.st)
			ox, oy := cx-sx, cy-sy
			for i := 1; i <= n; i++ {
				x, y := arcPoint(c.wr, c.hr, c.st+float64(c.sw*float64(i))/float64(n))
				out = append(out, [2]float64{ox + x, oy + y})
			}
			cx, cy = out[len(out)-1][0], out[len(out)-1][1]
		}
	}
	return out
}

// arcPoint is the point at angle a (in 60000ths of a degree, as
// DrawingML measures it) of the ellipse of radii wr and hr about its
// centre.
func arcPoint(wr, hr, a float64) (float64, float64) {
	t := angle(a)
	k := gomath.Atan2(float64(wr*gomath.Sin(t)), float64(hr*gomath.Cos(t)))
	return float64(wr * gomath.Cos(k)), float64(hr * gomath.Sin(k))
}

// arcTo is the SVG for DrawingML's arcTo from the current point cx, cy:
// an arc of the ellipse of radii wr, hr from angle st sweeping sw (in
// 60000ths of a degree, clockwise), the point it ends at with it.
func arcTo(cx, cy, wr, hr, st, sw float64) (string, float64, float64) {
	if wr <= 0 || hr <= 0 {
		return "", cx, cy
	}
	pa := func(a float64) (float64, float64) { return arcPoint(wr, hr, a) }
	sx, sy := pa(st)
	ox, oy := cx-sx, cy-sy
	ex, ey := pa(st + sw)
	ex, ey = ox+ex, oy+ey
	large, sweep := "0", "1"
	if math.Abs(sw) > 10800000 {
		large = "1"
	}
	if sw < 0 {
		sweep = "0"
	}
	if math.Abs(sw) >= 21600000 {
		mx, my := pa(st + float64(sw/2))
		mx, my = ox+mx, oy+my
		return "A" + f2(wr) + " " + f2(hr) + " 0 0 " + sweep + " " + f2(mx) + " " + f2(my) +
			"A" + f2(wr) + " " + f2(hr) + " 0 0 " + sweep + " " + f2(ex) + " " + f2(ey), ex, ey
	}
	return "A" + f2(wr) + " " + f2(hr) + " 0 " + large + " " + sweep + " " + f2(ex) + " " + f2(ey), ex, ey
}

// presetPaths are the paths of preset geometry prst over a w by h box
// with its adjust values adj (100000ths, as the file gives them); a
// preset not written here draws as its box.
func presetPaths(prst string, adj map[string]float64, w, h float64) []geomPath {
	a := func(name string, def float64) float64 {
		if v, ok := adj[name]; ok {
			return v
		}
		return def
	}
	ss := math.Min(w, h)
	poly := func(pts ...float64) []geomPath {
		var b strings.Builder
		for i := 0; i+1 < len(pts); i += 2 {
			if i == 0 {
				b.WriteString("M")
			} else {
				b.WriteString("L")
			}
			b.WriteString(f2(pts[i]) + " " + f2(pts[i+1]))
		}
		b.WriteString("Z")
		return []geomPath{{d: b.String(), filled: true, stroke: true}}
	}
	line := func(d string) []geomPath { return []geomPath{{d: d, stroke: true}} }
	regular := func(n int, rot float64) []geomPath {
		var pts []float64
		for i := range n {
			t := rot + float64(float64(float64(i)*2)*math.Pi)/float64(n)
			pts = append(pts, float64(w/2)+float64(float64(w/2)*gomath.Sin(t)), float64(h/2)-float64(float64(h/2)*gomath.Cos(t)))
		}
		return poly(pts...)
	}
	star := func(n int, inner float64) []geomPath {
		var pts []float64
		for i := range 2 * n {
			r := 1.0
			if i%2 == 1 {
				r = inner
			}
			t := float64(float64(i)*math.Pi) / float64(n)
			pts = append(pts, float64(w/2)+float64(float64(float64(w/2)*r)*gomath.Sin(t)), float64(h/2)-float64(float64(float64(h/2)*r)*gomath.Cos(t)))
		}
		return poly(pts...)
	}
	switch prst {
	case "rect", "flowChartProcess", "":
		return poly(0, 0, w, 0, w, h, 0, h)
	case "roundRect", "flowChartAlternateProcess":
		r := float64(float64(ss*a("adj", 16667)) / 100000)
		return []geomPath{{d: roundRectPath(w, h, r, r, r, r), filled: true, stroke: true}}
	case "round1Rect":
		r := float64(float64(ss*a("adj", 16667)) / 100000)
		return []geomPath{{d: roundRectPath(w, h, 0, r, 0, 0), filled: true, stroke: true}}
	case "round2SameRect":
		r1, r2 := float64(float64(ss*a("adj1", 16667))/100000), float64(float64(ss*a("adj2", 0))/100000)
		return []geomPath{{d: roundRectPath(w, h, r1, r1, r2, r2), filled: true, stroke: true}}
	case "round2DiagRect":
		r1, r2 := float64(float64(ss*a("adj1", 16667))/100000), float64(float64(ss*a("adj2", 0))/100000)
		return []geomPath{{d: roundRectPath(w, h, r1, r2, r1, r2), filled: true, stroke: true}}
	case "snip1Rect":
		s := float64(float64(ss*a("adj", 16667)) / 100000)
		return poly(0, 0, w-s, 0, w, s, w, h, 0, h)
	case "snip2SameRect":
		s := float64(float64(ss*a("adj1", 16667)) / 100000)
		return poly(s, 0, w-s, 0, w, s, w, h, 0, h, 0, s)
	case "ellipse", "flowChartConnector":
		return []geomPath{{d: "M0 " + f2(float64(h/2)) + "A" + f2(float64(w/2)) + " " + f2(float64(h/2)) + " 0 1 1 " + f2(w) + " " + f2(float64(h/2)) + "A" + f2(float64(w/2)) + " " + f2(float64(h/2)) + " 0 1 1 0 " + f2(float64(h/2)) + "Z", filled: true, stroke: true}}
	case "triangle", "flowChartExtract":
		x := float64(float64(w*a("adj", 50000)) / 100000)
		return poly(x, 0, w, h, 0, h)
	case "flowChartMerge":
		return poly(0, 0, w, 0, float64(w/2), h)
	case "rtTriangle":
		return poly(0, 0, w, h, 0, h)
	case "diamond", "flowChartDecision":
		return poly(float64(w/2), 0, w, float64(h/2), float64(w/2), h, 0, float64(h/2))
	case "parallelogram", "flowChartInputOutput":
		x := float64(float64(ss*a("adj", 25000)) / 100000)
		if prst == "flowChartInputOutput" {
			x = float64(w / 5)
		}
		return poly(x, 0, w, 0, w-x, h, 0, h)
	case "trapezoid", "flowChartManualOperation":
		x := float64(float64(ss*a("adj", 25000)) / 100000)
		if prst == "flowChartManualOperation" {
			return poly(0, 0, w, 0, float64(w*0.8), h, float64(w*0.2), h)
		}
		return poly(x, 0, w-x, 0, w, h, 0, h)
	case "pentagon":
		return regular(5, 0)
	case "hexagon", "flowChartPreparation":
		x := float64(float64(ss*a("adj", 25000)) / 100000)
		if prst == "flowChartPreparation" {
			x = float64(w / 5)
		}
		return poly(x, 0, w-x, 0, w, float64(h/2), w-x, h, x, h, 0, float64(h/2))
	case "heptagon":
		return regular(7, 0)
	case "octagon":
		x := float64(float64(ss*a("adj", 29289)) / 100000)
		return poly(x, 0, w-x, 0, w, x, w, h-x, w-x, h, x, h, 0, h-x, 0, x)
	case "decagon":
		return regular(10, math.Pi/10)
	case "dodecagon":
		return regular(12, math.Pi/12)
	case "star4":
		return star(4, float64(a("adj", 12500)/50000))
	case "star5":
		return star(5, 0.382)
	case "star6":
		return star(6, 0.577)
	case "star7":
		return star(7, 0.6)
	case "star8":
		return star(8, float64(a("adj", 38250)/50000))
	case "star10":
		return star(10, 0.7)
	case "star12":
		return star(12, float64(a("adj", 37500)/50000))
	case "star16":
		return star(16, float64(a("adj", 37500)/50000))
	case "star24":
		return star(24, float64(a("adj", 37500)/50000))
	case "star32":
		return star(32, float64(a("adj", 37500)/50000))
	case "plus", "flowChartSummingJunction", "flowChartOr":
		x := float64(float64(ss*a("adj", 25000)) / 100000)
		if prst != "plus" {
			p := presetPaths("ellipse", nil, w, h)
			p = append(p, geomPath{d: "M" + f2(float64(w/2)) + " 0V" + f2(h) + "M0 " + f2(float64(h/2)) + "H" + f2(w), stroke: true})
			return p
		}
		return poly(x, 0, w-x, 0, w-x, x, w, x, w, h-x, w-x, h-x, w-x, h, x, h, x, h-x, 0, h-x, 0, x, x, x)
	case "rightArrow", "leftArrow", "upArrow", "downArrow":
		return arrow(prst, w, h, a("adj1", 50000), a("adj2", 50000))
	case "leftRightArrow":
		t, hd := float64(float64(h*a("adj1", 50000))/200000), math.Min(float64(float64(ss*a("adj2", 50000))/100000), float64(w/2))
		return poly(0, float64(h/2), hd, 0, hd, float64(h/2)-t, w-hd, float64(h/2)-t, w-hd, 0, w, float64(h/2), w-hd, h, w-hd, float64(h/2)+t, hd, float64(h/2)+t, hd, h)
	case "upDownArrow":
		t, hd := float64(float64(w*a("adj1", 50000))/200000), math.Min(float64(float64(ss*a("adj2", 50000))/100000), float64(h/2))
		return poly(float64(w/2), 0, w, hd, float64(w/2)+t, hd, float64(w/2)+t, h-hd, w, h-hd, float64(w/2), h, 0, h-hd, float64(w/2)-t, h-hd, float64(w/2)-t, hd, 0, hd)
	case "chevron":
		x := math.Min(float64(float64(ss*a("adj", 50000))/100000), w)
		return poly(0, 0, w-x, 0, w, float64(h/2), w-x, h, 0, h, x, float64(h/2))
	case "homePlate", "flowChartOffpageConnector":
		x := math.Min(float64(float64(ss*a("adj", 50000))/100000), w)
		if prst == "flowChartOffpageConnector" {
			return poly(0, 0, w, 0, w, float64(h*0.8), float64(w/2), h, 0, float64(h*0.8))
		}
		return poly(0, 0, w-x, 0, w, float64(h/2), w-x, h, 0, h)
	case "notchedRightArrow":
		t := float64(float64(h*a("adj1", 50000)) / 200000)
		hd := math.Min(float64(float64(ss*a("adj2", 50000))/100000), w)
		return poly(0, float64(h/2)-t, w-hd, float64(h/2)-t, w-hd, 0, w, float64(h/2), w-hd, h, w-hd, float64(h/2)+t, 0, float64(h/2)+t, float64(t*0.8), float64(h/2))
	case "flowChartTerminator":
		r := math.Min(float64(h/2), float64(w/2))
		return []geomPath{{d: roundRectPath(w, h, r, r, r, r), filled: true, stroke: true}}
	case "flowChartDocument":
		return []geomPath{{d: "M0 0H" + f2(w) + "V" + f2(float64(h*0.83)) + "C" + f2(float64(w*0.67)) + " " + f2(float64(h*0.7)) + " " + f2(float64(w*0.33)) + " " + f2(float64(h*1.0)) + " 0 " + f2(float64(h*0.88)) + "Z", filled: true, stroke: true}}
	case "flowChartPredefinedProcess":
		p := poly(0, 0, w, 0, w, h, 0, h)
		return append(p, geomPath{d: "M" + f2(float64(w/8)) + " 0V" + f2(h) + "M" + f2(w-float64(w/8)) + " 0V" + f2(h), stroke: true})
	case "flowChartManualInput":
		return poly(0, float64(h/5), w, 0, w, h, 0, h)
	case "flowChartPunchedCard":
		return poly(float64(w/5), 0, w, 0, w, h, 0, h, 0, float64(h/5))
	case "flowChartDelay":
		return []geomPath{{d: "M0 0H" + f2(float64(w/2)) + "A" + f2(float64(w/2)) + " " + f2(float64(h/2)) + " 0 0 1 " + f2(float64(w/2)) + " " + f2(h) + "H0Z", filled: true, stroke: true}}
	case "can", "flowChartMagneticDisk":
		ry := math.Min(float64(float64(float64(ss*a("adj", 25000))/100000)/2), float64(h/2))
		d := "M0 " + f2(ry) + "A" + f2(float64(w/2)) + " " + f2(ry) + " 0 0 1 " + f2(w) + " " + f2(ry) + "V" + f2(h-ry) +
			"A" + f2(float64(w/2)) + " " + f2(ry) + " 0 0 1 0 " + f2(h-ry) + "Z"
		top := "M0 " + f2(ry) + "A" + f2(float64(w/2)) + " " + f2(ry) + " 0 0 0 " + f2(w) + " " + f2(ry)
		return []geomPath{{d: d, filled: true, stroke: true}, {d: top, stroke: true}}
	case "cube":
		d := float64(float64(ss*a("adj", 25000)) / 100000)
		return []geomPath{
			{d: "M0 " + f2(d) + "L" + f2(d) + " 0H" + f2(w) + "V" + f2(h-d) + "L" + f2(w-d) + " " + f2(h) + "H0Z", filled: true, stroke: true},
			{d: "M0 " + f2(d) + "H" + f2(w-d) + "V" + f2(h) + "M" + f2(w-d) + " " + f2(d) + "L" + f2(w) + " 0", stroke: true},
		}
	case "donut", "noSmoking":
		t := float64(float64(ss*a("adj", 25000)) / 100000)
		o := presetPaths("ellipse", nil, w, h)[0].d
		in := "M" + f2(t) + " " + f2(float64(h/2)) + "A" + f2(float64(w/2)-t) + " " + f2(float64(h/2)-t) + " 0 1 0 " + f2(w-t) + " " + f2(float64(h/2)) + "A" + f2(float64(w/2)-t) + " " + f2(float64(h/2)-t) + " 0 1 0 " + f2(t) + " " + f2(float64(h/2)) + "Z"
		return []geomPath{{d: o + in, filled: true, stroke: true}}
	case "frame":
		t := float64(float64(ss*a("adj1", 12500)) / 100000)
		return []geomPath{{d: "M0 0H" + f2(w) + "V" + f2(h) + "H0Z" + "M" + f2(t) + " " + f2(t) + "V" + f2(h-t) + "H" + f2(w-t) + "V" + f2(t) + "Z", filled: true, stroke: true}}
	case "heart":
		return []geomPath{{d: "M" + f2(float64(w/2)) + " " + f2(float64(h/4)) + "C" + f2(float64(w*0.83)) + " " + f2(float64(h*-0.2)) + " " + f2(float64(w*1.3)) + " " + f2(float64(h*0.4)) + " " + f2(float64(w/2)) + " " + f2(h) +
			"C" + f2(float64(w*-0.3)) + " " + f2(float64(h*0.4)) + " " + f2(float64(w*0.17)) + " " + f2(float64(h*-0.2)) + " " + f2(float64(w/2)) + " " + f2(float64(h/4)) + "Z", filled: true, stroke: true}}
	case "lightningBolt":
		f := func(x, y float64) (float64, float64) {
			return float64(float64(w*x) / 21600), float64(float64(h*y) / 21600)
		}
		var pts []float64
		for _, p := range [][2]float64{{8458, 0}, {12722, 6223}, {11165, 6840}, {16478, 11799}, {14958, 12410}, {21600, 21600}, {10368, 14117}, {12224, 13379}, {5203, 8670}, {7106, 7914}, {0, 3732}} {
			x, y := f(p[0], p[1])
			pts = append(pts, x, y)
		}
		return poly(pts...)
	case "wedgeRectCallout", "wedgeRoundRectCallout", "wedgeEllipseCallout":
		tx, ty := float64(w/2)+float64(float64(w*a("adj1", -20833))/100000), float64(h/2)+float64(float64(h*a("adj2", 62500))/100000)
		var body string
		switch prst {
		case "wedgeRectCallout":
			body = "M0 0H" + f2(w) + "V" + f2(h) + "H0Z"
		case "wedgeRoundRectCallout":
			r := float64(float64(ss*a("adj3", 16667)) / 100000)
			body = roundRectPath(w, h, r, r, r, r)
		default:
			body = presetPaths("ellipse", nil, w, h)[0].d
		}
		bx := math.Max(float64(w*0.25), math.Min(float64(w*0.75), tx))
		by := math.Max(float64(h*0.25), math.Min(float64(h*0.75), ty))
		wedge := "M" + f2(bx-float64(w/12)) + " " + f2(by) + "L" + f2(tx) + " " + f2(ty) + "L" + f2(bx+float64(w/12)) + " " + f2(by) + "Z"
		return []geomPath{{d: body, filled: true, stroke: true}, {d: wedge, filled: true, stroke: true}}
	case "line", "straightConnector1":
		return line("M0 0L" + f2(w) + " " + f2(h))
	case "bentConnector2":
		return line("M0 0H" + f2(w) + "V" + f2(h))
	case "bentConnector3":
		x := float64(float64(w*a("adj1", 50000)) / 100000)
		return line("M0 0H" + f2(x) + "V" + f2(h) + "H" + f2(w))
	case "bentConnector4":
		x, y := float64(float64(w*a("adj1", 50000))/100000), float64(float64(h*a("adj2", 50000))/100000)
		return line("M0 0H" + f2(x) + "V" + f2(y) + "H" + f2(w) + "V" + f2(h))
	case "curvedConnector2":
		return line("M0 0C" + f2(float64(w/2)) + " 0 " + f2(w) + " " + f2(float64(h/2)) + " " + f2(w) + " " + f2(h))
	case "curvedConnector3", "curvedConnector4", "curvedConnector5":
		x := float64(float64(w*a("adj1", 50000)) / 100000)
		return line("M0 0C" + f2(x) + " 0 " + f2(x) + " " + f2(h) + " " + f2(w) + " " + f2(h))
	case "arc":
		st, en := a("adj1", 16200000), a("adj2", 0)
		sw := math.Mod(en-st+21600000, 21600000)
		x0, y0 := ellipsePoint(w, h, st)
		d, _, _ := arcTo(x0, y0, float64(w/2), float64(h/2), st, sw)
		return line("M" + f2(x0) + " " + f2(y0) + d)
	case "pie", "chord":
		st, en := a("adj1", 0), a("adj2", 16200000)
		sw := math.Mod(en-st+21600000, 21600000)
		x0, y0 := ellipsePoint(w, h, st)
		d, _, _ := arcTo(x0, y0, float64(w/2), float64(h/2), st, sw)
		if prst == "pie" {
			return []geomPath{{d: "M" + f2(float64(w/2)) + " " + f2(float64(h/2)) + "L" + f2(x0) + " " + f2(y0) + d + "Z", filled: true, stroke: true}}
		}
		return []geomPath{{d: "M" + f2(x0) + " " + f2(y0) + d + "Z", filled: true, stroke: true}}
	case "blockArc":
		st, en := a("adj1", 10800000), a("adj2", 0)
		t := float64(float64(ss*a("adj3", 25000)) / 100000)
		sw := math.Mod(en-st+21600000, 21600000)
		x0, y0 := ellipsePoint(w, h, st)
		outer, _, _ := arcTo(x0, y0, float64(w/2), float64(h/2), st, sw)
		iw, ih := math.Max(w-float64(2*t), 0), math.Max(h-float64(2*t), 0)
		ix, iy := ellipsePoint(iw, ih, st+sw)
		inner, _, _ := arcTo(ix+t, iy+t, float64(iw/2), float64(ih/2), st+sw, -sw)
		return []geomPath{{d: "M" + f2(x0) + " " + f2(y0) + outer + "L" + f2(ix+t) + " " + f2(iy+t) + inner + "Z", filled: true, stroke: true}}
	case "bracketPair":
		r := float64(float64(ss*a("adj", 16667)) / 100000)
		return line("M" + f2(r) + " " + f2(h) + "A" + f2(r) + " " + f2(r) + " 0 0 1 0 " + f2(h-r) + "V" + f2(r) + "A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(r) + " 0" +
			"M" + f2(w-r) + " 0A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(w) + " " + f2(r) + "V" + f2(h-r) + "A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(w-r) + " " + f2(h))
	case "foldedCorner":
		d := float64(float64(ss*a("adj", 16667)) / 100000)
		return []geomPath{{d: "M0 0H" + f2(w) + "V" + f2(h-d) + "L" + f2(w-d) + " " + f2(h) + "H0Z", filled: true, stroke: true},
			{d: "M" + f2(w-d) + " " + f2(h) + "L" + f2(w-float64(d*0.8)) + " " + f2(h-float64(d*0.8)) + "L" + f2(w) + " " + f2(h-d), stroke: true}}
	case "plaque":
		r := float64(float64(ss*a("adj", 16667)) / 100000)
		return []geomPath{{d: "M" + f2(r) + " 0H" + f2(w-r) + "A" + f2(r) + " " + f2(r) + " 0 0 0 " + f2(w) + " " + f2(r) + "V" + f2(h-r) +
			"A" + f2(r) + " " + f2(r) + " 0 0 0 " + f2(w-r) + " " + f2(h) + "H" + f2(r) + "A" + f2(r) + " " + f2(r) + " 0 0 0 0 " + f2(h-r) +
			"V" + f2(r) + "A" + f2(r) + " " + f2(r) + " 0 0 0 " + f2(r) + " 0Z", filled: true, stroke: true}}
	}
	return poly(0, 0, w, 0, w, h, 0, h)
}

// ellipsePoint is the point at angle a (60000ths of a degree) of the
// ellipse inscribed in a w by h box, as DrawingML measures it.
func ellipsePoint(w, h, a float64) (float64, float64) {
	t := angle(a)
	k := gomath.Atan2(float64(float64(w/2)*gomath.Sin(t)), float64(float64(h/2)*gomath.Cos(t)))
	return float64(w/2) + float64(float64(w/2)*gomath.Cos(k)), float64(h/2) + float64(float64(h/2)*gomath.Sin(k))
}

// roundRectPath is a w by h rectangle whose corners, from the top left
// clockwise, are rounded by r1 to r4.
func roundRectPath(w, h, r1, r2, r3, r4 float64) string {
	corner := func(r, x, y float64) string {
		if r <= 0 {
			return ""
		}
		return "A" + f2(r) + " " + f2(r) + " 0 0 1 " + f2(x) + " " + f2(y)
	}
	return "M" + f2(r1) + " 0H" + f2(w-r2) + corner(r2, w, r2) + "V" + f2(h-r3) + corner(r3, w-r3, h) +
		"H" + f2(r4) + corner(r4, 0, h-r4) + "V" + f2(r1) + corner(r1, r1, 0) + "Z"
}

// arrow is a block arrow pointing as prst names it: a shaft adj1
// (100000ths) as thick as the box across, and a head adj2 of the
// shorter side long.
func arrow(prst string, w, h, adj1, adj2 float64) []geomPath {
	across, along := h, w
	if prst == "upArrow" || prst == "downArrow" {
		across, along = w, h
	}
	t := float64(float64(across*adj1) / 200000)
	hd := math.Min(float64(float64(math.Min(w, h)*adj2)/100000), along)
	c := float64(across / 2)
	pts := [][2]float64{{0, c - t}, {along - hd, c - t}, {along - hd, 0}, {along, c}, {along - hd, across}, {along - hd, c + t}, {0, c + t}}
	var b strings.Builder
	for i, p := range pts {
		x, y := p[0], p[1]
		switch prst {
		case "leftArrow":
			x = along - x
		case "downArrow":
			x, y = y, x
		case "upArrow":
			x, y = y, along-x
		}
		if i == 0 {
			b.WriteString("M")
		} else {
			b.WriteString("L")
		}
		b.WriteString(f2(x) + " " + f2(y))
	}
	return []geomPath{{d: b.String() + "Z", filled: true, stroke: true}}
}

// presetExtent is the box preset geometry prst reaches over a w by h
// box: the box itself, or past it for a callout's pointer.
func presetExtent(prst string, adj map[string]float64, w, h float64) (x0, y0, x1, y1 float64) {
	switch prst {
	case "wedgeRectCallout", "wedgeRoundRectCallout", "wedgeEllipseCallout":
		a := func(name string, def float64) float64 {
			if v, ok := adj[name]; ok {
				return v
			}
			return def
		}
		tx, ty := float64(w/2)+float64(float64(w*a("adj1", -20833))/100000), float64(h/2)+float64(float64(h*a("adj2", 62500))/100000)
		return math.Min(0, tx), math.Min(0, ty), math.Max(w, tx), math.Max(h, ty)
	}
	return 0, 0, w, h
}
