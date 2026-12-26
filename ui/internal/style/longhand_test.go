package style

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// fill sets every leaf under v to a value no other leaf holds and no
// zero value equals, so a copy of any one field shows.
func fill(t *testing.T, v reflect.Value, n *int) {
	t.Helper()
	*n++
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n%100 + 1))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v.SetUint(uint64(*n%100 + 1))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	case reflect.String:
		v.SetString(fmt.Sprint("s", *n))
	case reflect.Array:
		for i := range v.Len() {
			fill(t, v.Index(i), n)
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(t, v.Index(0), n)
	case reflect.Pointer:
		if v.Type() == reflect.TypeFor[*Values]() {
			v.Set(reflect.New(v.Type().Elem()))
			return
		}
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), n)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() || v.Field(i).CanSet() {
				fill(t, v.Field(i), n)
			}
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
	case reflect.Func, reflect.Interface:
	default:
		t.Fatalf("fill: no value for a %s", v.Type())
	}
}

func filledValues(t *testing.T) *Values { return filledFrom(t, 0) }

// filledFrom fills a Values from the leaf count n, so two fills from
// counts apart hold different values in every leaf but the booleans.
func filledFrom(t *testing.T, n int) *Values {
	t.Helper()
	var v Values
	fill(t, reflect.ValueOf(&v).Elem(), &n)
	v.Shadow.N, v.TextShadow.N = len(v.Shadow.Layers), len(v.TextShadow.Layers)
	return &v
}

// writesOnly reports whether write changes dst within the places of the
// covered longhands only, and changes something there.
func writesOnly(t *testing.T, covers PropSet, write func(dst *Values)) (inside, outside bool) {
	t.Helper()
	dst, before := filledFrom(t, 37), filledFrom(t, 37)
	write(dst)
	inside = !reflect.DeepEqual(dst, before)
	covers.Each(func(p Prop) { copyProp(dst, before, p) })
	return inside, !reflect.DeepEqual(dst, before)
}

// Every longhand has a place in Values, and copying it moves a value:
// a longhand without one would cascade to nothing.
func TestEveryLonghandCopiesItsOwnValue(t *testing.T) {
	src := filledValues(t)
	for p := range numProps {
		if longhands[p] == nil {
			t.Errorf("longhand %d has no place in Values", p)
			continue
		}
		var dst Values
		copyProp(&dst, src, p)
		if reflect.DeepEqual(dst, Values{}) {
			t.Errorf("copying longhand %d moved nothing", p)
		}
	}
}

// A kept longhand loads back exactly what copying it from the parsed
// Values writes, and nothing beside it: a declaration's parse-time
// value applies as its parse would.
func TestAKeptLonghandLoadsWhatCopyingItWrites(t *testing.T) {
	src := filledValues(t)
	var k keeps
	for p := range numProps {
		kept := k.keepCovered(setOf(p), src)
		if len(kept) != 1 {
			t.Fatalf("longhand %d kept %d values", p, len(kept))
		}
		var copied, loaded Values
		copyProp(&copied, src, p)
		longhands[p].load(&loaded, kept[0])
		if !reflect.DeepEqual(copied, loaded) {
			t.Errorf("longhand %d loads a value its copy does not write", p)
		}
	}
}

// A shorthand keeps one value per longhand it covers, in Prop order, and
// each loads its own longhand alone.
func TestAShorthandKeepsEachLonghandApart(t *testing.T) {
	src := filledValues(t)
	var k keeps
	covers := setOf(PropMarginTop, PropMarginLeft, PropBorderTopColor, PropVerticalAlign)
	kept := k.keepCovered(covers, src)
	if len(kept) != 4 {
		t.Fatalf("kept %d values for 4 longhands", len(kept))
	}
	covers.Each(func(p Prop) {
		var want, got Values
		copyProp(&want, src, p)
		longhands[p].load(&got, kept[covers.rank(p)])
		if !reflect.DeepEqual(want, got) {
			t.Errorf("longhand %d loads another longhand's value", p)
		}
	})
}

func TestRankCountsTheMembersBefore(t *testing.T) {
	s := setOf(PropColor, PropMarginTop, PropDisplay, PropBorderImageRepeat)
	for p, want := range map[Prop]int{PropColor: 0, PropMarginTop: 1, PropDisplay: 2, PropBorderImageRepeat: 3, PropOpacity: 1} {
		if got := s.rank(p); got != want {
			t.Errorf("rank(%d) = %d, want %d", p, got, want)
		}
	}
}

// A var-free declaration's parse-time value computes the same style as
// parsing it per node: the computed Values match with the kept values
// and with every declaration parsed afresh.
func TestKeptValuesComputeLikeAFreshParse(t *testing.T) {
	css := `
		box { display: flex; flex-direction: column; gap: 4px 6px; padding: 1px 2px 3px 4px;
			margin: 2px auto 0 3px; border: 2px solid #102030; border-radius: 4px 5px;
			outline: 1px dashed #405060; outline-offset: 2px; background: linear-gradient(#111, #222) no-repeat 2px 3px / 10px 12px;
			box-shadow: 0 1px 2px #000000, inset 0 0 0 1px #ff0000; filter: brightness(0.5) blur(2px);
			transform: rotate(10deg) translate(2px, 3px); transform-origin: 10% 20px;
			line-height: 1.5; vertical-align: 3px; scrollbar-color: #101010 #202020; accent-color: #303030;
			border-spacing: 2px 3px; border-image: linear-gradient(#000, #fff) 10 fill / 2px / 1px round;
			font-family: Inter, sans-serif; font-size: 13px; font-weight: 600; letter-spacing: 1px;
			transition: opacity 120ms ease-in 10ms, color 1s; animation: spin 2s linear infinite;
			width: 100px; max-height: 50%; inset: 1px 2px; z-index: 3; opacity: 0.75;
			grid-template-columns: 1fr 2fr; grid-column: 1 / 3; cursor: pointer; text-align: center;
			color: #a0b0c0; caret-color: #c0b0a0; text-decoration: underline wavy #123456;
			scroll-margin: 1px 2px; scroll-padding: 3px; overscroll-behavior: contain none;
			mask: linear-gradient(#000, transparent) center / cover no-repeat; clip-path: circle(40%); }
		label { padding-top: 7px; color: #010203; text-shadow: 1px 1px 2px #000000; }
	`
	root := el("box")
	child := root.add("label")
	layers := []Layer{{Sheet: parseOne(t, css), Priority: PriorityApplication}}
	var kept [2]Values
	computeKeptAndFresh := func(out *[2]Values) {
		var sc Scratch
		Compute(layers, root, nil, nil, Env{Rem: 16}, &sc, &out[0])
		Compute(layers, child, &out[0], nil, Env{Rem: 16}, &sc, &out[1])
	}
	computeKeptAndFresh(&kept)
	n := 0
	for _, r := range layers[0].Sheet.rules {
		for i := range r.block.decls {
			if r.block.decls[i].pre != nil {
				r.block.decls[i].pre = nil
				n++
			}
		}
	}
	if n < 40 {
		t.Fatalf("only %d declarations kept a parse-time value", n)
	}
	var fresh [2]Values
	computeKeptAndFresh(&fresh)
	for i := range kept {
		if !kept[i].Equal(&fresh[i]) {
			t.Errorf("node %d computes differently from kept values:\nkept  %+v\nfresh %+v", i, kept[i].Scalars, fresh[i].Scalars)
		}
	}
}

// Copying a longhand into a Values on the stack keeps it there: a
// compute that writes initial values, a root's compute and comparing a
// longhand without its own comparison allocate nothing.
func TestCopyingLonghandsAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	s := parseOne(t, `box { border-top-color: initial; opacity: initial; color: #102030; }`)
	root := el("box")
	layers := []Layer{{Sheet: s, Priority: PriorityApplication}}
	var sc Scratch
	var v Values
	Compute(layers, root, nil, nil, Env{Rem: 16}, &sc, &v)
	if !v.Has(PropBorderTopColor) || !v.Has(PropOpacity) {
		t.Fatal("the initial keywords set nothing")
	}
	if got := testbuild.AllocsPerRun(100, func() { Compute(layers, root, nil, &v, Env{Rem: 16}, &sc, &v) }); got != 0 {
		t.Errorf("computing initial values allocated %v times per run", got)
	}
	if longhandEq(PropFontFamily) != nil {
		t.Fatal("font-family has its own comparison; pick a longhand without one")
	}
	a, b := filledValues(t), filledValues(t)
	if !EqualLonghand(a, b, PropFontFamily) {
		t.Fatal("equal font families compare unequal")
	}
	if got := testbuild.AllocsPerRun(100, func() { EqualLonghand(a, b, PropFontFamily) }); got != 0 {
		t.Errorf("comparing a longhand allocated %v times per run", got)
	}
	b.FontFamily = "other"
	if EqualLonghand(a, b, PropFontFamily) {
		t.Error("different font families compare equal")
	}
}

// Every interpolation, composition and comparison reaches its longhand
// through the place longhands gives it: it writes and reads that place
// and nothing beside it.
func TestInterpolationStaysInItsLonghandsPlace(t *testing.T) {
	a, b := filledFrom(t, 0), filledFrom(t, 71)
	smooth := 0
	for p := range numProps {
		ip := &interps[p]
		if ip.lerp != nil {
			ok := false
			inside, outside := writesOnly(t, setOf(p), func(dst *Values) { ok = ip.lerp(dst, a, b, 0.5) })
			if outside {
				t.Errorf("interpolating longhand %d writes outside its place", p)
			}
			if ok && !inside {
				t.Errorf("interpolating longhand %d wrote nothing", p)
			}
			if ok {
				smooth++
			}
		}
		if ip.add != nil {
			if _, outside := writesOnly(t, setOf(p), func(dst *Values) { ip.add(dst, a) }); outside {
				t.Errorf("composing longhand %d writes outside its place", p)
			}
		}
		eq := longhandEq(p)
		if eq == nil {
			continue
		}
		elsewhere := *b
		copyProp(&elsewhere, a, p)
		if !eq(a, &elsewhere) {
			t.Errorf("comparing longhand %d reads outside its place", p)
		}
		here := *a
		copyProp(&here, &Values{}, p)
		if eq(a, &here) {
			t.Errorf("comparing longhand %d does not read its place", p)
		}
	}
	if smooth < 30 {
		t.Fatalf("only %d longhands interpolated between the filled values", smooth)
	}
}

// A property that sets its longhands through their places writes those
// longhands and nothing else.
func TestAPropertyParserWritesOnlyTheLonghandsItCovers(t *testing.T) {
	for _, d := range []string{
		"color: #102030", "padding: 1px 2px 3px 4px", "padding-left: 3px", "margin-top: auto",
		"border-width: 1px 2px", "border-bottom-style: dashed", "border-top-left-radius: 4px",
		"outline-offset: -2px", "scroll-margin: 5px", "scroll-padding-top: 6px",
		"transition-duration: 1s, 2s", "transition-timing-function: linear", "animation-direction: reverse",
		"position: absolute", "top: 3px", "width: 50%", "flex-grow: 2", "order: 4", "row-gap: 7px",
		"align-self: center", "grid-template-columns: 1fr 2fr", "grid-auto-rows: 20px",
		"grid-row-start: 2", "grid-column: 1 / 3", "justify-self: end",
	} {
		name, val, _ := strings.Cut(d, ": ")
		def, ok := propTable[name]
		if !ok {
			t.Fatalf("no property %s", name)
		}
		cx := ctx{rem: parseRem, em: parseRem, weight: 400}
		parsed := false
		inside, outside := writesOnly(t, def.covers, func(dst *Values) { parsed = def.parse(tokenize(val), &cx, dst) })
		if !parsed {
			t.Fatalf("%s did not parse", d)
		}
		if !inside {
			t.Errorf("%s wrote nothing", d)
		}
		if outside {
			t.Errorf("%s writes outside the longhands it covers", d)
		}
	}
}
