// Package animated builds lys's animated icons: GTK symbolic icons with
// states, generated from the strokes of the bundled Lucide icons by one
// recipe per module. Each recipe places strokes in the module's states
// (config.IconState), lit or dimmed, and says how each one comes and
// goes. The output is committed beside the bundled icons; Write
// regenerates it and a test holds the committed files to a fresh run.
package animated

//go:generate go run ../../cmd/animated-icons ../../resources/icons/hicolor/scalable/actions

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/atomicfile"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources"
)

// Transition is how a stroke comes and goes when the state changes.
type Transition uint8

const (
	// Cut shows and hides the stroke at once.
	Cut Transition = iota
	// Draw draws the stroke on from its origin, and off back to it.
	Draw
	// Fade fades the stroke in and out.
	Fade
)

// Easing is a motion's timing curve, GTK's names.
type Easing uint8

const (
	// Linear moves at one speed.
	Linear Easing = iota
	// EaseOut starts fast and settles.
	EaseOut
	// EaseInOut starts and ends slow.
	EaseInOut
)

// Direction is a looping motion, GTK's animation directions.
type Direction uint8

const (
	// InOut draws the stroke on from its origin, then off away from it.
	InOut Direction = iota + 1
	// Segment runs a short piece of the stroke along it.
	Segment
)

// Origin is where along a stroke a draw starts.
type Origin uint8

const (
	// FromStart starts at the stroke's first point.
	FromStart Origin = iota
	// FromEnd starts at the stroke's last point.
	FromEnd
	// FromMiddle starts halfway along and grows both ways.
	FromMiddle
	// FromHub starts at whichever end lies nearer the icon's center, so
	// rays and side marks grow outward.
	FromHub
)

// Stroke is one stroke of a bundled Lucide icon: the icon's name
// without prefix and suffix, and the stroke's index in its source.
type Stroke struct {
	Icon string
	Path int
}

// Motion is a stroke's coming and going.
type Motion struct {
	Transition Transition
	Duration   time.Duration
	Delay      time.Duration
	Easing     Easing
	Origin     Origin
}

// Loop is a motion that repeats for as long as the stroke's state
// lasts. Recipes loop only in states that pass (acquiring, searching,
// connecting): a looping icon repaints every frame.
type Loop struct {
	Direction Direction
	Duration  time.Duration
	Easing    Easing
	Segment   float64
}

// Layer is a stroke placed in some of a family's states.
type Layer struct {
	Stroke Stroke
	States []config.IconState
	Dim    bool
	Motion Motion
	Loop   *Loop
}

// Family is one module's animated icon.
type Family struct {
	Name    string
	States  []config.IconState
	Initial config.IconState
	Layers  []Layer
}

const (
	sourcePrefix = "ld-"
	sourceSuffix = "-symbolic.svg"
	dimOpacity   = "0.35"
	iconCenter   = 8.0
)

var (
	transitionNames = [...]string{Cut: "none", Draw: "animate", Fade: "fade"}
	easingNames     = [...]string{Linear: "linear", EaseOut: "ease-out", EaseInOut: "ease-in-out"}
	directionNames  = [...]string{InOut: "in-out", Segment: "segment"}
)

// FileName is the family's file in the bundled icons directory.
func (f Family) FileName() string { return f.Name + ".svg" }

type sourceStroke struct {
	d, width, cap, join, miter string
}

// Sources reads the stroke source of bundled icons.
type Sources struct {
	fsys  fs.FS
	dir   string
	cache map[string][]sourceStroke
}

// BundledSources reads the icons desktop/resources embeds.
func BundledSources() *Sources {
	return &Sources{fsys: resources.Icons, dir: resources.IconsDir, cache: map[string][]sourceStroke{}}
}

func (s *Sources) strokes(icon string) ([]sourceStroke, error) {
	if got, ok := s.cache[icon]; ok {
		return got, nil
	}
	file := sourcePrefix + icon + sourceSuffix
	data, err := fs.ReadFile(s.fsys, path.Join(s.dir, file))
	if err != nil {
		return nil, fmt.Errorf("read the stroke source %s: %w", file, err)
	}
	strokes, err := parseStrokeSource(data)
	if err != nil {
		return nil, fmt.Errorf("parse the stroke source %s: %w", file, err)
	}
	s.cache[icon] = strokes
	return strokes, nil
}

func parseStrokeSource(data []byte) ([]sourceStroke, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	inMetadata := false
	var out []sourceStroke
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "metadata" {
				inMetadata = true
			}
			if inMetadata && t.Name.Local == "path" {
				s := sourceStroke{}
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "d":
						s.d = a.Value
					case "stroke-width":
						s.width = a.Value
					case "stroke-linecap":
						s.cap = a.Value
					case "stroke-linejoin":
						s.join = a.Value
					case "stroke-miterlimit":
						s.miter = a.Value
					}
				}
				if s.width == "" {
					return nil, fmt.Errorf("path %d is filled, not stroked", len(out))
				}
				out = append(out, s)
			}
		case xml.EndElement:
			if t.Name.Local == "metadata" {
				inMetadata = false
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no stroke source in <metadata>")
	}
	return out, nil
}

// Render writes the family as a GTK symbolic icon with states.
func (f Family) Render(src *Sources) ([]byte, error) {
	if err := f.check(); err != nil {
		return nil, fmt.Errorf("family %s: %w", f.Name, err)
	}
	names := make([]string, len(f.States))
	for i, s := range f.States {
		names[i] = string(s)
	}
	var b bytes.Buffer
	b.WriteString("<svg xmlns='http://www.w3.org/2000/svg' xmlns:gpa='https://www.gtk.org/grappa'\n")
	b.WriteString("     width='16' height='16' viewBox='0 0 16 16' gpa:version='1'\n")
	fmt.Fprintf(&b, "     gpa:state-names='%s' gpa:state='%s'>\n", strings.Join(names, " "), f.Initial)
	for i, l := range f.Layers {
		strokes, err := src.strokes(l.Stroke.Icon)
		if err != nil {
			return nil, fmt.Errorf("family %s layer %d: %w", f.Name, i, err)
		}
		if l.Stroke.Path < 0 || l.Stroke.Path >= len(strokes) {
			return nil, fmt.Errorf("family %s layer %d: %s has %d strokes, no stroke %d", f.Name, i, l.Stroke.Icon, len(strokes), l.Stroke.Path)
		}
		if err := writeLayer(&b, l, strokes[l.Stroke.Path]); err != nil {
			return nil, fmt.Errorf("family %s layer %d: %w", f.Name, i, err)
		}
	}
	b.WriteString("</svg>\n")
	return b.Bytes(), nil
}

func (f Family) check() error {
	if !slices.Contains(f.States, f.Initial) {
		return fmt.Errorf("initial state %q is not one of its states", f.Initial)
	}
	shown := map[config.IconState]bool{}
	for i, l := range f.Layers {
		if len(l.States) == 0 {
			return fmt.Errorf("layer %d is in no state", i)
		}
		for _, s := range l.States {
			if !slices.Contains(f.States, s) {
				return fmt.Errorf("layer %d is in state %q, which the family does not declare", i, s)
			}
			shown[s] = true
		}
		if l.Loop != nil && l.Loop.Duration <= 0 {
			return fmt.Errorf("layer %d loops with no duration", i)
		}
	}
	for i, s := range f.States {
		if slices.Contains(f.States[:i], s) {
			return fmt.Errorf("state %q is declared twice", s)
		}
		if !shown[s] {
			return fmt.Errorf("state %q shows no stroke", s)
		}
	}
	return nil
}

func writeLayer(b *bytes.Buffer, l Layer, s sourceStroke) error {
	states := make([]string, len(l.States))
	for i, st := range l.States {
		states[i] = string(st)
	}
	fmt.Fprintf(b, "  <path d='%s' fill='none' stroke='rgb(0,0,0)' stroke-width='%s' stroke-linecap='%s' stroke-linejoin='%s' stroke-miterlimit='%s'", s.d, s.width, s.cap, s.join, s.miter)
	if l.Dim {
		b.WriteString(" stroke-opacity='" + dimOpacity + "'")
	}
	b.WriteString("\n        gpa:stroke='foreground' gpa:states='" + strings.Join(states, " ") + "'")
	if m := l.Motion; m.Transition != Cut {
		origin, err := m.Origin.along(s.d)
		if err != nil {
			return err
		}
		fmt.Fprintf(b, "\n        gpa:transition-type='%s' gpa:transition-duration='%s' gpa:transition-easing='%s'",
			transitionNames[m.Transition], millis(m.Duration), easingNames[m.Easing])
		if m.Delay != 0 {
			b.WriteString(" gpa:transition-delay='" + millis(m.Delay) + "'")
		}
		if origin != 0 {
			b.WriteString(" gpa:origin='" + strconv.FormatFloat(origin, 'f', -1, 64) + "'")
		}
	}
	if p := l.Loop; p != nil {
		fmt.Fprintf(b, "\n        gpa:animation-type='automatic' gpa:animation-direction='%s' gpa:animation-duration='%s' gpa:animation-repeat='indefinite' gpa:animation-easing='%s'",
			directionNames[p.Direction], millis(p.Duration), easingNames[p.Easing])
		if p.Direction == Segment {
			b.WriteString(" gpa:animation-segment='" + strconv.FormatFloat(p.Segment, 'f', -1, 64) + "'")
		}
	}
	b.WriteString("/>\n")
	return nil
}

func millis(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) + "ms" }

func (o Origin) along(d string) (float64, error) {
	switch o {
	case FromStart:
		return 0, nil
	case FromEnd:
		return 1, nil
	case FromMiddle:
		return 0.5, nil
	}
	first, last, err := endpoints(d)
	if err != nil {
		return 0, err
	}
	if distance(last) < distance(first) {
		return 1, nil
	}
	return 0, nil
}

func distance(p [2]float64) float64 {
	dx, dy := p[0]-iconCenter, p[1]-iconCenter
	return float64(dx*dx) + float64(dy*dy)
}

func endpoints(d string) (first, last [2]float64, err error) {
	var nums []float64
	for f := range strings.FieldsFuncSeq(d, func(r rune) bool { return r == ' ' || r == ',' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') }) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return first, last, fmt.Errorf("path data %q: %w", d, err)
		}
		nums = append(nums, v)
	}
	if len(nums) < 4 || strings.ContainsAny(d, "Zz") {
		return first, last, fmt.Errorf("path data %q has no two ends to grow from", d)
	}
	return [2]float64{nums[0], nums[1]}, [2]float64{nums[len(nums)-2], nums[len(nums)-1]}, nil
}

// Write renders every family into dir, each file replaced atomically.
func Write(dir string, src *Sources) error {
	for _, f := range Families() {
		data, err := f.Render(src)
		if err != nil {
			return err
		}
		if err := atomicfile.WriteFile(filepath.Join(dir, f.FileName()), data, 0o644); err != nil {
			return fmt.Errorf("write the animated icon %s: %w", f.FileName(), err)
		}
	}
	return nil
}
