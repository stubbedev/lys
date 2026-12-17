package render

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/math/fixed"

	"github.com/stubbedev/lys/lib/third_party/oksvg"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const (
	lysNamespace = "https://github.com/stubbedev/lys/icon"
	lysPrefix    = "lys"
)

func isLysName(n xml.Name) bool { return n.Space == lysNamespace || n.Space == lysPrefix }

func lysAttr(attrs []xml.Attr, local string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Local == local && isLysName(a.Name) {
			return strings.TrimSpace(a.Value), true
		}
	}
	return "", false
}

type gpaWeight struct {
	only   bool
	weight StrokeWeight
}

func (w gpaWeight) drawnAt(weight StrokeWeight) bool { return !w.only || w.weight == weight }

type gpaTrim struct{ from, to float64 }

var gpaWhole = gpaTrim{0, 1}

func (t gpaTrim) lerp(u gpaTrim, v float64) gpaTrim {
	return gpaTrim{t.from + float64((u.from-t.from)*v), t.to + float64((u.to-t.to)*v)}
}

func (t gpaTrim) intervals() [][2]float64 {
	if t.to <= 1 {
		return [][2]float64{{t.from, t.to}}
	}
	return [][2]float64{{0, t.to - 1}, {t.from, 1}}
}

func (t gpaTrim) clip(ivs [][2]float64) [][2]float64 {
	var out [][2]float64
	for _, keep := range t.intervals() {
		for _, iv := range ivs {
			lo, hi := max(iv[0], keep[0]), min(iv[1], keep[1])
			if hi-lo > gpaIntervalSlop {
				out = append(out, [2]float64{lo, hi})
			}
		}
	}
	return out
}

func parseTrim(v string) (gpaTrim, error) {
	f := strings.Fields(v)
	if len(f) != 2 {
		return gpaTrim{}, errors.New("not two fractions of the path's length")
	}
	from, err1 := strconv.ParseFloat(f[0], 64)
	to, err2 := strconv.ParseFloat(f[1], 64)
	switch {
	case err1 != nil || err2 != nil:
		return gpaTrim{}, errors.New("not two numbers")
	case from < 0 || from >= 1 || to < from || to-from > 1:
		return gpaTrim{}, errors.New("want 0 <= from < 1 and from <= to <= from+1")
	}
	return gpaTrim{from, to}, nil
}

type gpaPose struct {
	states uint64
	d      string
	trim   gpaTrim
	tween  gpaTransitionSpec
}

func (p gpaPath) poseIn(state int) int {
	if p.pose != nil && p.pose.states&(1<<uint(state)) != 0 {
		return 1
	}
	return 0
}

func (p gpaPath) trimOf(pose int) gpaTrim {
	if pose == 0 {
		return gpaWhole
	}
	return p.pose.trim
}

func (p gpaPath) posing() bool { return p.pose != nil && p.pose.tween.duration > 0 }

func (doc *gpaDoc) readLys(attrs []xml.Attr, p *gpaPath) error {
	var err error
	read := func(local string, parse func(string) error) {
		v, ok := lysAttr(attrs, local)
		if !ok || err != nil {
			return
		}
		if e := parse(v); e != nil {
			err = fmt.Errorf("lys:%s=%q: %w", local, v, e)
		}
	}
	read("weight", func(v string) error {
		w, ok := ParseStrokeWeight(v)
		if !ok {
			return errors.New("unknown weight")
		}
		p.weight = gpaWeight{only: true, weight: w}
		return nil
	})
	read("opaque", func(v string) (e error) { p.opaque, e = strconv.ParseBool(v); return e })
	pose := gpaPose{trim: gpaWhole}
	posed := false
	read("pose-states", func(v string) (e error) { posed = true; pose.states, e = doc.states(v); return e })
	read("pose-d", func(v string) error { pose.d = v; return nil })
	read("pose-trim", func(v string) (e error) { pose.trim, e = parseTrim(v); return e })
	read("pose-duration", gpaDuration(&pose.tween.duration))
	read("pose-delay", gpaDuration(&pose.tween.delay))
	read("pose-easing", gpaEnum(gpaEasingNames[:], &pose.tween.easing))
	if err != nil {
		return err
	}
	if !posed {
		for _, local := range []string{"pose-d", "pose-trim", "pose-duration", "pose-delay", "pose-easing"} {
			if _, ok := lysAttr(attrs, local); ok {
				return fmt.Errorf("lys:%s without lys:pose-states", local)
			}
		}
		return nil
	}
	switch {
	case pose.states == 0:
		return errors.New("lys:pose-states names no state")
	case p.animates():
		return errors.New("a posed shape cannot also animate")
	}
	p.pose = &pose
	return nil
}

func posedPath(base *oksvg.SvgPath, d string) (rasterx.Path, error) {
	if d == "" {
		return base.Path, nil
	}
	var c oksvg.PathCursor
	if err := c.CompilePath(d); err != nil {
		return nil, fmt.Errorf("lys:pose-d: %w", err)
	}
	if !sameCommands(base.Path, c.Path) {
		return nil, errors.New("lys:pose-d does not have the commands of d, so the two cannot be blended")
	}
	return c.Path, nil
}

func sameCommands(a, b rasterx.Path) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); {
		if a[i] != b[i] {
			return false
		}
		i += commandSpan(rasterx.PathCommand(a[i]))
	}
	return true
}

func commandSpan(c rasterx.PathCommand) int {
	switch c {
	case rasterx.PathMoveTo, rasterx.PathLineTo:
		return 3
	case rasterx.PathQuadTo:
		return 5
	case rasterx.PathCubicTo:
		return 7
	}
	return 1
}

func lerpPath(a, b rasterx.Path, v float64) rasterx.Path {
	out := make(rasterx.Path, len(a))
	for i := 0; i < len(a); {
		span := commandSpan(rasterx.PathCommand(a[i]))
		out[i] = a[i]
		for k := 1; k < span; k++ {
			x, y := float64(a[i+k]), float64(b[i+k])
			out[i+k] = fixed.Int26_6(math.Round(x + float64((y-x)*v)))
		}
		i += span
	}
	return out
}
