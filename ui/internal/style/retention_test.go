package style

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/stubbedev/lys/lib/testbuild"
)

const retentionCSS = `
@define-color accent #336699;
@property --gap { syntax: "<length>"; inherits: false; initial-value: 4px; }
.box > .child:hover, .other .deep .selector { color: @accent; margin: var(--gap) 2px; }
`

func TestASheetDoesNotKeepTheTokenStreamAlive(t *testing.T) {
	sheet, stream := func() (*Sheet, weak.Pointer[token]) {
		toks := tokenize(retentionCSS)
		p := parser{src: retentionCSS, cq: -1}
		p.stylesheet(toks)
		return &p.sheet, weak.Make(&toks[0])
	}()
	runtime.GC()
	if stream.Value() != nil {
		t.Error("the parsed sheet still holds the token stream")
	}
	if len(sheet.rules) == 0 {
		t.Fatal("no rules parsed")
	}
	found := false
	for _, r := range sheet.rules {
		for _, d := range r.block.decls {
			found = found || d.name == "margin"
			if cap(d.val) != len(d.val) {
				t.Errorf("%s value has capacity %d past its %d tokens", d.name, cap(d.val), len(d.val))
			}
		}
	}
	if !found {
		t.Error("the margin declaration was not kept")
	}
	runtime.KeepAlive(sheet)
}

func TestKeptValuesAreIndependent(t *testing.T) {
	var p parser
	a, b := p.keep([]token{{s: "a"}}), p.keep([]token{{s: "b"}})
	a = append(a, token{s: "grown"})
	if b[0].s != "b" || a[0].s != "a" {
		t.Errorf("a growing value overwrote its neighbour: a %v b %v", a, b)
	}
	large := make([]token, slabMaxBytes)
	if got := p.keep(large); len(got) != len(large) {
		t.Errorf("a value over one chunk kept %d of %d tokens", len(got), len(large))
	}
	if got := p.keep([]token{}); got == nil {
		t.Error("an empty value kept as no value")
	}
	if got := p.keep(nil); got != nil {
		t.Errorf("no value kept as %v", got)
	}
}

func TestParsedValuesStillResolveAfterTheStreamIsGone(t *testing.T) {
	sheet := Parse(strings.ReplaceAll(retentionCSS, "@accent", "#112233"))
	runtime.GC()
	for _, r := range sheet.rules {
		for _, d := range r.block.decls {
			if len(d.val) == 0 {
				t.Errorf("%s lost its value", d.name)
			}
		}
	}
}

// wholeValues is the size of one Values, what a kept value used to
// cost.
const wholeValues = int64(unsafe.Sizeof(Values{}))

// retained is the heap bytes build's result holds once collected.
func retained(build func() any) int64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&before)
	x := build()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(x)
	return int64(after.HeapAlloc) - int64(before.HeapAlloc)
}

// A keyframe stop keeps the values of the longhands it declares, not a
// whole Values: a sheet of many stops retains a few hundred bytes each.
func TestKeyframeStopsKeepOnlyTheirLonghands(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const stops = 400
	var css strings.Builder
	css.WriteString("@keyframes k {\n")
	for i := range stops {
		fmt.Fprintf(&css, "%g%% { opacity: 0.%d; color: #%06x; transform: rotate(%ddeg); }\n", float64(i)*100/stops, i%10, i, i)
	}
	css.WriteString("}\n")
	src := css.String()
	var sheet *Sheet
	got := retained(func() any { sheet = Parse(src); return sheet })
	if kf := sheet.Keyframes("k"); kf == nil || len(kf.Frames) != stops {
		t.Fatal("the keyframes did not parse into every stop")
	}
	if perStop := got / stops; perStop > wholeValues/3 {
		t.Errorf("a sheet retains %d bytes per keyframe stop, want under a third of a %d-byte Values", perStop, wholeValues)
	}
}

// A cached var() substitution keeps the values of the longhands its
// declaration covers, not a whole Values.
func TestVarSubstitutionsKeepOnlyTheirLonghands(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const decls = 200
	var css strings.Builder
	for i := range decls {
		fmt.Fprintf(&css, "box.c%d { --w: %dpx; padding-top: var(--w); }\n", i, i)
	}
	layers := []Layer{{Sheet: Parse(css.String()), Priority: PriorityApplication}}
	compute := func() {
		var sc Scratch
		var v Values
		for i := range decls {
			Compute(layers, el("box", fmt.Sprintf("c%d", i)), nil, nil, Env{Rem: 16}, &sc, &v)
			if v.Padding.Top != i {
				t.Fatalf("box.c%d computed padding-top %d", i, v.Padding.Top)
			}
		}
	}
	got := retained(func() any { compute(); return layers })
	cached := 0
	for _, r := range layers[0].Sheet.rules {
		for _, d := range r.block.decls {
			if d.subs != nil && !d.custom {
				for i := range d.subs.ways {
					if p := d.subs.ways[i].Load(); p != nil && p.ok {
						cached++
					}
				}
			}
		}
	}
	if cached != decls {
		t.Fatalf("%d substitutions cached, want one per declaration, %d", cached, decls)
	}
	if perDecl := got / decls; perDecl > wholeValues/10 {
		t.Errorf("computing retains %d bytes per cached substitution, want under a tenth of a %d-byte Values", perDecl, wholeValues)
	}
}

// However a stylesheet is broken, reading it a rule at a time gives the tokens
// that reading all of it does, and ends between its outermost blocks.
func TestTheRulesOfASheetAreAllOfItsTokens(t *testing.T) {
	for css, want := range map[string]int{
		"":                                      0,
		" /* only */ ":                          1,
		"a { b: c } d { e: f(g) }":              2,
		"@media x { a { } b { } } c { }\n":      3,
		"@define-color a red; b { }":            1,
		"a { b: ( } c { } ) } d { }":            2,
		"} a { } ( { } ) b { }":                 2,
		"a { b: '}' } c {":                      2,
		"@layer a; @import 'x'; b { &:c { } } ": 2,
	} {
		var got []token
		n := 0
		for ts := range eachRule(css) {
			got = append(got, ts...)
			n++
		}
		if all := tokenize(css); !slices.Equal(got, all) || n != want {
			t.Errorf("%q is %d rules of %v, want %d of %v", css, n, got, want, all)
		}
	}
}
