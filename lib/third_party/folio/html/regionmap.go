package html

import (
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The limits a region map is read within: the points of its polygons in
// all, and the bits of one point's compressed value.
const (
	regionMaxPoints = 1 << 18
	pcaMaxBits      = 60
)

// pcaAlphabet are the characters of Bing's Point Compression Algorithm,
// each worth its index.
const pcaAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"

// pcaPoints are the latitude and longitude pairs a ring compressed with
// Bing's Point Compression Algorithm (pcaRings) stands for, at most
// budget of them, which it spends; false for a character outside the
// algorithm's, a value that runs past pcaMaxBits, or one cut short.
func pcaPoints(s string, budget *int) ([][2]float64, bool) {
	var out [][2]float64
	x, y := int64(0), int64(0)
	for i := 0; i < len(s); {
		var n uint64
		for k := 0; ; k += 5 {
			if i >= len(s) || k > pcaMaxBits {
				return nil, false
			}
			b := strings.IndexByte(pcaAlphabet, s[i])
			i++
			if b < 0 {
				return nil, false
			}
			n |= uint64(b&31) << k
			if b < 32 {
				break
			}
		}
		diagonal := uint64((math.Sqrt(float64(8*n+5)) - 1) / 2)
		for diagonal*(diagonal+1)/2 > n {
			diagonal--
		}
		for (diagonal+1)*(diagonal+2)/2 <= n {
			diagonal++
		}
		ny := int64(n - diagonal*(diagonal+1)/2)
		nx := int64(diagonal) - ny
		x += nx>>1 ^ -(nx & 1)
		y += ny>>1 ^ -(ny & 1)
		if *budget <= 0 {
			return nil, false
		}
		*budget--
		out = append(out, [2]float64{float64(y) * 0.00001, float64(x) * 0.00001})
	}
	return out, true
}

// regionEntity is a geographical entity a region map's geography caches:
// its name and its rings, each latitude and longitude pairs.
type regionEntity struct {
	id, name string
	rings    [][][2]float64
}

// regionEntities are the entities the clear geography cache of a region
// map's layout properties holds polygons of (cx:geoCache's cx:clear);
// none for a cache only in Bing's binary form (cx:binary), whose format
// is not published, or no cache.
func regionEntities(pr *xnode) []regionEntity {
	budget := regionMaxPoints
	var out []regionEntity
	clear := pr.child("geography").child("geoCache").child("clear")
	for _, q := range clear.child("geoDataEntityQueryResults").all("geoDataEntityQueryResult") {
		gd := q.child("geoData")
		e := regionEntity{id: gd.at("entityId"), name: gd.at("entityName")}
		for _, p := range gd.child("geoPolygons").all("geoPolygon") {
			for _, ring := range strings.Split(p.at("pcaRings"), ",") {
				if pts, ok := pcaPoints(strings.TrimSpace(ring), &budget); ok && len(pts) > 2 {
					e.rings = append(e.rings, pts)
				}
			}
		}
		if len(e.rings) > 0 {
			out = append(out, e)
		}
	}
	return out
}

// project is where a latitude and longitude lie on a region map's
// projection: Miller's for a map that asks for it, Mercator's for any
// other, both cut at 85 degrees of latitude.
func project(lat, lon float64, miller bool) (float64, float64) {
	phi := math.Max(-85, math.Min(85, lat)) * math.Pi / 180
	if miller {
		return lon, float64(1.25*gomath.Log(gomath.Tan(math.Pi/4+float64(0.4*phi)))) * 180 / math.Pi
	}
	return lon, gomath.Log(gomath.Tan(math.Pi/4+float64(phi/2))) * 180 / math.Pi
}

// regionMap draws a region map (a choropleth) from its data and the
// geography it caches: each entity's polygons filled by its point's
// value between the scale's colours (minColor, midColor and maxColor of
// its valueColors, else from white to the series' colour), entities
// without a value in grey, fitted to the plot, with a legend of the
// scale where the chart shows one; false for a map whose geography is
// not cached in the clear.
func (d *chartDraw) regionMap(s chartexSeries) bool {
	entities := regionEntities(s.pr)
	if len(entities) == 0 {
		return false
	}
	byID, byName := map[string]int{}, map[string]int{}
	for i, e := range entities {
		byID[e.id], byName[strings.ToLower(e.name)] = i, i
	}
	names := innermost(s.data.cats, len(s.data.vals))
	values := make([]float64, len(entities))
	for i := range values {
		values[i] = math.NaN()
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, v := range s.data.vals {
		if math.IsNaN(v) {
			continue
		}
		at, ok := -1, false
		if i < len(s.data.ids) {
			at, ok = byID[s.data.ids[i]]
		}
		if !ok && i < len(names) {
			at, ok = byName[strings.ToLower(names[i])]
		}
		if ok {
			values[at] = v
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
	}
	miller := s.pr.child("geography").at("projectionType") == "miller"
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, e := range entities {
		for _, ring := range e.rings {
			for _, p := range ring {
				x, y := project(p[0], p[1], miller)
				x0, y0, x1, y1 = math.Min(x0, x), math.Min(y0, y), math.Max(x1, x), math.Max(y1, y)
			}
		}
	}
	scale := d.regionScale(s)
	if d.c.legend != "" && !math.IsInf(lo, 0) {
		d.pw -= 60
	}
	k := math.Min(d.pw/math.Max(x1-x0, 1e-9), d.ph/math.Max(y1-y0, 1e-9))
	ox, oy := d.x+float64((d.pw-float64((x1-x0)*k))/2), d.y+float64((d.ph-float64((y1-y0)*k))/2)
	for i, e := range entities {
		fill, stroke := "#f2f2f2", "#bfbfbf"
		if !math.IsNaN(values[i]) {
			t := 1.0
			if hi > lo {
				t = (values[i] - lo) / (hi - lo)
			}
			fill, stroke = scale(t), "#ffffff"
		}
		var path strings.Builder
		for _, ring := range e.rings {
			for j, p := range ring {
				x, y := project(p[0], p[1], miller)
				if j == 0 {
					path.WriteString("M")
				} else {
					path.WriteString("L")
				}
				path.WriteString(f2(ox+float64((x-x0)*k)) + " " + f2(oy+float64((y1-y)*k)))
			}
			path.WriteString("Z")
		}
		d.b.WriteString(`<path d="` + path.String() + `" fill="` + fill + `" fill-rule="evenodd" stroke="` + stroke + `" stroke-width="0.75"/>`)
	}
	if d.c.legend != "" && !math.IsInf(lo, 0) {
		lx, top, h := d.x+d.pw+16, d.y+float64(d.ph/4), float64(d.ph/2)
		d.b.WriteString(`<defs><linearGradient id="regionScale" x1="0" y1="1" x2="0" y2="0"><stop offset="0" stop-color="` + scale(0) +
			`"/><stop offset="0.5" stop-color="` + scale(0.5) + `"/><stop offset="1" stop-color="` + scale(1) + `"/></linearGradient></defs>`)
		d.rect(lx, top, 12, h, "url(#regionScale)", 1)
		d.text(lx+16, top+chartFontPx/2, d.number(hi, s.data.format), "start", chartFontPx, "#595959")
		d.text(lx+16, top+h, d.number(lo, s.data.format), "start", chartFontPx, "#595959")
	}
	return true
}

// regionScale is the colour of a region map's scale a fraction t of the
// way from its least value to its most: between its valueColors' minimum
// and maximum colours, through its middle one where its
// valueColorPositions count three, else from a near white to the
// series' colour.
func (d *chartDraw) regionScale(s chartexSeries) func(t float64) string {
	colors := s.pr.child("valueColors")
	pick := func(name, def string) string {
		if col, _ := d.c.theme.drawingColor(colors.child(name)); col != "" {
			return col
		}
		return def
	}
	lo, hi := pick("minColor", blend(s.color, "#ffffff", 0.1)), pick("maxColor", s.color)
	if s.pr.child("valueColorPositions").at("count") != "3" {
		return func(t float64) string { return blend(hi, lo, t) }
	}
	mid := pick("midColor", blend(lo, hi, 0.5))
	return func(t float64) string {
		if t < 0.5 {
			return blend(mid, lo, 2*t)
		}
		return blend(hi, mid, 2*t-1)
	}
}
