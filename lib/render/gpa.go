package render

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/motion"
)

const (
	gpaNamespace    = "https://www.gtk.org/grappa"
	gpaPrefix       = "gpa"
	gpaMaxStates    = 64
	gpaAllStates    = ^uint64(0)
	gpaVersion      = "1"
	gpaSegmentShare = 0.2
)

type gpaTransition uint8

const (
	gpaTransitionNone gpaTransition = iota
	gpaTransitionAnimate
	gpaTransitionMorph
	gpaTransitionFade
)

type gpaDirection uint8

const (
	gpaDirectionNone gpaDirection = iota
	gpaDirectionNormal
	gpaDirectionAlternate
	gpaDirectionReverse
	gpaDirectionReverseAlternate
	gpaDirectionInOut
	gpaDirectionInOutAlternate
	gpaDirectionInOutReverse
	gpaDirectionSegment
	gpaDirectionSegmentAlternate
)

type gpaEasing uint8

const (
	gpaEasingLinear gpaEasing = iota
	gpaEasingEaseInOut
	gpaEasingEaseIn
	gpaEasingEaseOut
	gpaEasingEase
)

var gpaTransitionNames = [...]string{
	gpaTransitionNone: "none", gpaTransitionAnimate: "animate", gpaTransitionMorph: "morph", gpaTransitionFade: "fade",
}

var gpaDirectionNames = [...]string{
	gpaDirectionNone: "", gpaDirectionNormal: "normal", gpaDirectionAlternate: "alternate",
	gpaDirectionReverse: "reverse", gpaDirectionReverseAlternate: "reverse-alternate",
	gpaDirectionInOut: "in-out", gpaDirectionInOutAlternate: "in-out-alternate", gpaDirectionInOutReverse: "in-out-reverse",
	gpaDirectionSegment: "segment", gpaDirectionSegmentAlternate: "segment-alternate",
}

var gpaEasingNames = [...]string{
	gpaEasingLinear: "linear", gpaEasingEaseInOut: "ease-in-out", gpaEasingEaseIn: "ease-in", gpaEasingEaseOut: "ease-out", gpaEasingEase: "ease",
}

var gpaEasingControls = [...][4]float64{
	gpaEasingLinear:    {0, 0, 1, 1},
	gpaEasingEaseInOut: {0.42, 0, 0.58, 1},
	gpaEasingEaseIn:    {0.42, 0, 1, 1},
	gpaEasingEaseOut:   {0, 0, 0.58, 1},
	gpaEasingEase:      {0.25, 0.1, 0.25, 1},
}

func (e gpaEasing) at(t float64) float64 {
	if e == gpaEasingLinear {
		return min(max(t, 0), 1)
	}
	c := gpaEasingControls[e]
	return motion.NewCubicBezier(c[0], c[1], c[2], c[3]).Ease(t)
}

type gpaTransitionSpec struct {
	kind     gpaTransition
	duration time.Duration
	delay    time.Duration
	easing   gpaEasing
}

type gpaAnimationSpec struct {
	direction gpaDirection
	duration  time.Duration
	repeat    float64
	easing    gpaEasing
	segment   float64
}

type gpaPath struct {
	states     uint64
	transition gpaTransitionSpec
	animation  gpaAnimationSpec
	origin     float64
}

type gpaDoc struct {
	stateNames []string
	initial    int
	paths      []gpaPath
}

func (p gpaPath) animates() bool {
	return p.animation.direction != gpaDirectionNone && p.animation.duration > 0
}

func (p gpaPath) transitions() bool {
	return p.transition.kind != gpaTransitionNone && p.transition.duration > 0
}

func (p gpaPath) shows(state int) bool { return p.states&(1<<uint(state)) != 0 }

func isGPAName(n xml.Name) bool { return n.Space == gpaNamespace || n.Space == gpaPrefix }

func gpaAttr(attrs []xml.Attr, local string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Local == local && isGPAName(a.Name) {
			return strings.TrimSpace(a.Value), true
		}
	}
	return "", false
}

var gpaStatefulAttrs = []string{"state-names", "state", "states", "transition-type", "animation-direction"}

// IsStatefulSVG reports whether data is a GTK symbolic icon of format
// version 1 that declares states, transitions or animations, the icons
// LoadStatefulSVG plays.
func IsStatefulSVG(data []byte) bool {
	if !bytes.Contains(data, []byte(gpaNamespace)) {
		return false
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	root := true
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		t, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if root {
			if v, ok := gpaAttr(t.Attr, "version"); !ok || v != gpaVersion {
				return false
			}
			root = false
		}
		for _, name := range gpaStatefulAttrs {
			if _, ok := gpaAttr(t.Attr, name); ok {
				return true
			}
		}
	}
}

func parseGPA(data []byte) (*gpaDoc, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	doc := &gpaDoc{}
	depth, defs := 0, 0
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("render: parse gpa: %w", err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			depth--
			if t.Name.Local == "defs" {
				defs--
			}
		case xml.StartElement:
			depth++
			if err := doc.enter(d, t, depth, &defs); err != nil {
				return nil, err
			}
		}
	}
	if doc.stateNames == nil && len(doc.paths) == 0 {
		return nil, errors.New("render: parse gpa: no svg root")
	}
	return doc, nil
}

func (doc *gpaDoc) enter(d *xml.Decoder, t xml.StartElement, depth int, defs *int) error {
	name := t.Name.Local
	switch {
	case depth == 1:
		return doc.readRoot(t)
	case name == "metadata" || name == "clipPath":
		return d.Skip()
	case name == "use":
		return errors.New("render: parse gpa: <use> is not supported in a stateful icon")
	case name == "defs":
		*defs++
	case *defs == 0 && svgShape(name):
		p, err := doc.readPath(t.Attr)
		if err != nil {
			return fmt.Errorf("render: parse gpa: <%s> #%d: %w", name, len(doc.paths), err)
		}
		doc.paths = append(doc.paths, p)
	}
	return nil
}

func (doc *gpaDoc) readRoot(t xml.StartElement) error {
	if t.Name.Local != "svg" {
		return fmt.Errorf("render: parse gpa: root is <%s>, not <svg>", t.Name.Local)
	}
	if v, ok := gpaAttr(t.Attr, "version"); !ok || v != gpaVersion {
		return fmt.Errorf("render: parse gpa: gpa:version is %q, want %q", v, gpaVersion)
	}
	doc.stateNames = []string{}
	if v, ok := gpaAttr(t.Attr, "state-names"); ok {
		names := strings.Fields(v)
		if len(names) > gpaMaxStates {
			return fmt.Errorf("render: parse gpa: %d state names, at most %d", len(names), gpaMaxStates)
		}
		for _, n := range names {
			if n == "all" || n == "none" || n[0] >= '0' && n[0] <= '9' {
				return fmt.Errorf("render: parse gpa: state name %q is a keyword or starts with a digit", n)
			}
		}
		doc.stateNames = names
	}
	if v, ok := gpaAttr(t.Attr, "state"); ok {
		s, err := doc.state(v)
		if err != nil {
			return fmt.Errorf("render: parse gpa: gpa:state: %w", err)
		}
		doc.initial = s
	}
	return nil
}

func (doc *gpaDoc) state(v string) (int, error) {
	for i, n := range doc.stateNames {
		if n == v {
			return i, nil
		}
	}
	n, err := strconv.ParseUint(v, 10, 8)
	if err != nil || n >= gpaMaxStates {
		return 0, fmt.Errorf("%q is neither a state name nor a state 0-%d", v, gpaMaxStates-1)
	}
	return int(n), nil
}

func (doc *gpaDoc) states(v string) (uint64, error) {
	switch v {
	case "all":
		return gpaAllStates, nil
	case "none":
		return 0, nil
	}
	var set uint64
	for f := range strings.FieldsSeq(v) {
		s, err := doc.state(f)
		if err != nil {
			return 0, err
		}
		set |= 1 << uint(s)
	}
	return set, nil
}

type gpaAttrReader struct {
	attrs []xml.Attr
	err   error
}

func (r *gpaAttrReader) read(local string, parse func(string) error) {
	v, ok := gpaAttr(r.attrs, local)
	if !ok || r.err != nil {
		return
	}
	if err := parse(v); err != nil {
		r.err = fmt.Errorf("gpa:%s=%q: %w", local, v, err)
	}
}

func gpaEnum[T ~uint8](names []string, dst *T) func(string) error {
	return func(v string) error {
		for i, n := range names {
			if n != "" && n == v {
				*dst = T(i)
				return nil
			}
		}
		return errors.New("unknown value")
	}
}

func gpaDuration(dst *time.Duration, negative bool) func(string) error {
	return func(v string) error {
		unit, scale := "s", float64(time.Second)
		if strings.HasSuffix(v, "ms") {
			unit, scale = "ms", float64(time.Millisecond)
		}
		f, err := strconv.ParseFloat(strings.TrimSuffix(v, unit), 64)
		switch {
		case err != nil || !strings.HasSuffix(v, unit) || math.IsInf(f, 0) || math.IsNaN(f):
			return errors.New("not a time in s or ms")
		case f < 0 && !negative:
			return errors.New("negative")
		}
		*dst = time.Duration(f * scale)
		return nil
	}
}

func gpaUnit(dst *float64) func(string) error {
	return func(v string) error {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f > 1 {
			return errors.New("not a number from 0 to 1")
		}
		*dst = f
		return nil
	}
}

func gpaRepeat(dst *float64) func(string) error {
	return func(v string) error {
		if v == "indefinite" {
			*dst = math.Inf(1)
			return nil
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || math.IsNaN(f) {
			return errors.New("not a count or indefinite")
		}
		*dst = f
		return nil
	}
}

func (doc *gpaDoc) readPath(attrs []xml.Attr) (gpaPath, error) {
	p := gpaPath{states: gpaAllStates, animation: gpaAnimationSpec{repeat: math.Inf(1), segment: gpaSegmentShare}}
	r := gpaAttrReader{attrs: attrs}
	r.read("states", func(v string) (err error) { p.states, err = doc.states(v); return err })
	r.read("transition-type", gpaEnum(gpaTransitionNames[:], &p.transition.kind))
	r.read("transition-duration", gpaDuration(&p.transition.duration, false))
	r.read("transition-delay", gpaDuration(&p.transition.delay, true))
	r.read("transition-easing", gpaEnum(gpaEasingNames[:], &p.transition.easing))
	r.read("origin", gpaUnit(&p.origin))
	automatic := true
	r.read("animation-type", func(v string) error {
		switch v {
		case "automatic":
		case "none":
			automatic = false
		default:
			return errors.New("unknown value")
		}
		return nil
	})
	r.read("animation-direction", gpaEnum(gpaDirectionNames[:], &p.animation.direction))
	r.read("animation-duration", gpaDuration(&p.animation.duration, false))
	r.read("animation-repeat", gpaRepeat(&p.animation.repeat))
	r.read("animation-easing", gpaEnum(gpaEasingNames[:], &p.animation.easing))
	r.read("animation-segment", gpaUnit(&p.animation.segment))
	if r.err != nil {
		return gpaPath{}, r.err
	}
	if !automatic {
		p.animation.direction = gpaDirectionNone
	}
	if p.transition.kind == gpaTransitionMorph {
		return gpaPath{}, errors.New("gpa:transition-type=\"morph\" is not supported")
	}
	if _, ok := gpaAttr(attrs, "attach-to"); ok {
		return gpaPath{}, errors.New("gpa:attach-to is not supported")
	}
	return p, nil
}
