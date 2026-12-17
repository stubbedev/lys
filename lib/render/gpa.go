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
	attach     *gpaAttachment
	weight     gpaWeight
	pose       *gpaPose
	opaque     bool
}

type gpaAttachment struct {
	target int
	pos    float64
	moving []float64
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

var gpaStatefulAttrs = []string{"state-names", "state", "states", "transition-type", "animation-direction", "attach-to"}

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

const (
	gpaIDNotShape = -1 - iota
	gpaIDDuplicate
)

type gpaPendingAttachment struct {
	path int
	id   string
	pos  float64
}

type gpaParser struct {
	doc     *gpaDoc
	depth   int
	defs    int
	ids     map[string]int
	pending []gpaPendingAttachment
}

func parseGPA(data []byte) (*gpaDoc, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict = false
	ps := &gpaParser{doc: &gpaDoc{}, ids: make(map[string]int)}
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
			ps.depth--
			if t.Name.Local == "defs" {
				ps.defs--
			}
		case xml.StartElement:
			ps.depth++
			if err := ps.enter(d, t); err != nil {
				return nil, err
			}
		}
	}
	if ps.doc.stateNames == nil && len(ps.doc.paths) == 0 {
		return nil, errors.New("render: parse gpa: no svg root")
	}
	if err := ps.attach(); err != nil {
		return nil, err
	}
	return ps.doc, nil
}

func (ps *gpaParser) enter(d *xml.Decoder, t xml.StartElement) error {
	doc := ps.doc
	name := t.Name.Local
	shape := ps.depth > 1 && ps.defs == 0 && svgShape(name)
	ps.recordID(t.Attr, shape)
	switch {
	case ps.depth == 1:
		return doc.readRoot(t)
	case name == "metadata" || name == "clipPath":
		return ps.skip(d, name)
	case name == "use":
		return errors.New("render: parse gpa: <use> is not supported in a stateful icon")
	case name == "defs":
		ps.defs++
	case shape:
		p, attach, err := doc.readPath(t.Attr)
		if err != nil {
			return fmt.Errorf("render: parse gpa: <%s> #%d: %w", name, len(doc.paths), err)
		}
		if attach != nil {
			ps.pending = append(ps.pending, *attach)
		}
		doc.paths = append(doc.paths, p)
	}
	return nil
}

func (ps *gpaParser) skip(d *xml.Decoder, name string) error {
	if err := d.Skip(); err != nil {
		return fmt.Errorf("render: parse gpa: skip <%s>: %w", name, err)
	}
	ps.depth--
	return nil
}

func (ps *gpaParser) recordID(attrs []xml.Attr, shape bool) {
	var id string
	found := false
	for _, a := range attrs {
		if a.Name.Local == "id" && a.Name.Space == "" {
			id, found = a.Value, true
		}
	}
	if !found {
		return
	}
	if _, dup := ps.ids[id]; dup {
		ps.ids[id] = gpaIDDuplicate
		return
	}
	ps.ids[id] = gpaIDNotShape
	if shape {
		ps.ids[id] = len(ps.doc.paths)
	}
}

func (ps *gpaParser) attach() error {
	attached := make(map[int]bool, len(ps.pending))
	for _, a := range ps.pending {
		attached[a.path] = true
	}
	for _, a := range ps.pending {
		target, ok := ps.ids[a.id]
		var err error
		switch {
		case !ok:
			err = fmt.Errorf("no element has id %q", a.id)
		case target == gpaIDNotShape:
			err = fmt.Errorf("the element with id %q is not a drawn shape", a.id)
		case target == gpaIDDuplicate:
			err = fmt.Errorf("id %q names more than one element", a.id)
		case attached[target]:
			err = fmt.Errorf("shape #%d with id %q is itself attached", target, a.id)
		case ps.doc.paths[target].pose != nil:
			err = fmt.Errorf("shape #%d with id %q changes pose, so it has no one track to ride", target, a.id)
		}
		if err != nil {
			return fmt.Errorf("render: parse gpa: shape #%d: gpa:attach-to=%q: %w", a.path, a.id, err)
		}
		t := ps.doc.paths[target]
		ps.doc.paths[a.path].attach = &gpaAttachment{target: target, pos: a.pos, moving: t.movingPoints(a.pos)}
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

// gpaDuration reads a duration into dst: a time in s or ms, not negative.
func gpaDuration(dst *time.Duration) func(string) error {
	return func(v string) error {
		d, err := gpaTime(v)
		if err == nil && d < 0 {
			err = errors.New("negative")
		}
		if err != nil {
			return err
		}
		*dst = d
		return nil
	}
}

// gpaDelay reads a delay into dst: a time in s or ms, negative to start
// part of the way in.
func gpaDelay(dst *time.Duration) func(string) error {
	return func(v string) error {
		d, err := gpaTime(v)
		if err != nil {
			return err
		}
		*dst = d
		return nil
	}
}

func gpaTime(v string) (time.Duration, error) {
	unit, scale := "s", float64(time.Second)
	if strings.HasSuffix(v, "ms") {
		unit, scale = "ms", float64(time.Millisecond)
	}
	f, err := strconv.ParseFloat(strings.TrimSuffix(v, unit), 64)
	if err != nil || !strings.HasSuffix(v, unit) || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, errors.New("not a time in s or ms")
	}
	return time.Duration(f * scale), nil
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

func (doc *gpaDoc) readPath(attrs []xml.Attr) (gpaPath, *gpaPendingAttachment, error) {
	p := gpaPath{states: gpaAllStates, animation: gpaAnimationSpec{repeat: math.Inf(1), segment: gpaSegmentShare}}
	r := gpaAttrReader{attrs: attrs}
	r.read("states", func(v string) (err error) { p.states, err = doc.states(v); return err })
	r.read("transition-type", gpaEnum(gpaTransitionNames[:], &p.transition.kind))
	r.read("transition-duration", gpaDuration(&p.transition.duration))
	r.read("transition-delay", gpaDelay(&p.transition.delay))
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
	r.read("animation-duration", gpaDuration(&p.animation.duration))
	r.read("animation-repeat", gpaRepeat(&p.animation.repeat))
	r.read("animation-easing", gpaEnum(gpaEasingNames[:], &p.animation.easing))
	r.read("animation-segment", gpaUnit(&p.animation.segment))
	var attach *gpaPendingAttachment
	r.read("attach-to", func(v string) error { attach = &gpaPendingAttachment{path: len(doc.paths), id: v}; return nil })
	r.read("attach-pos", func(v string) error {
		if attach == nil {
			return errors.New("without gpa:attach-to")
		}
		return gpaUnit(&attach.pos)(v)
	})
	if r.err != nil {
		return gpaPath{}, nil, r.err
	}
	if !automatic {
		p.animation.direction = gpaDirectionNone
	}
	if err := doc.readLys(attrs, &p); err != nil {
		return gpaPath{}, nil, err
	}
	if p.pose != nil && attach != nil {
		return gpaPath{}, nil, errors.New("a posed shape cannot ride another")
	}
	if p.opaque && attach != nil {
		return gpaPath{}, nil, errors.New("an opaque shape cannot ride another")
	}
	return p, attach, nil
}
