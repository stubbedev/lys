package style

import (
	"strings"
	"testing"
)

// textSamples are values of longhands in the spelling Values.Text gives
// them, several of a longhand behind a bar.
const textSamples = `
color: #102030 | #1020307f
background-color: #ffffff
background-image: linear-gradient(90deg, #102030 0%, 30%, #405060 100%) | none | -lys-grain(0.2) | url("file:///a.png"), radial-gradient(circle closest-side at 50% 25%, #102030, #405060 12px) | repeating-conic-gradient(from 30deg at 50% 50%, #102030 0%, #405060 50%) | radial-gradient(ellipse 10px 20px at 50% 50%, #102030, #405060)
background-size: cover | contain, 10px auto | auto
background-position: 50% 0px | right 4px top 25%
background-repeat: repeat no-repeat | space space, round round
background-clip: border-box, content-box
background-origin: padding-box
background-attachment: fixed
border-image-source: linear-gradient(180deg, #102030, #405060)
border-image-slice: 10 20% 10 20% fill
border-image-width: 1 2px 30% auto
border-image-outset: 0 2px 0 1
border-image-repeat: stretch round
opacity: 0.25
container-type: inline-size
container-name: a b
filter: blur(2px) brightness(0.5) hue-rotate(90deg) | drop-shadow(1px 2px 3px #102030) | none
backdrop-filter: blur(4px) saturate(1.5) -lys-refract(8px 3px)
padding-top: 1px
padding-right: 2px
padding-bottom: 3px
padding-left: 4px
margin-top: auto | -3px
margin-right: 5px
margin-bottom: 6px
margin-left: auto
border-top-width: 1px
border-right-width: 2px
border-bottom-width: 3px
border-left-width: 4px
border-top-style: solid
border-right-style: dashed
border-bottom-style: outset
border-left-style: none
border-top-color: #010203
border-right-color: #040506
border-bottom-color: #070809
border-left-color: #0a0b0c
border-top-left-radius: 1px
border-top-right-radius: 2px
border-bottom-right-radius: 3px
border-bottom-left-radius: 4px
box-shadow: 1px 2px 3px #102030, 0px 1px 2px 4px #405060 inset | none
outline-width: 2px
outline-style: auto | dotted
outline-color: auto | #102030
outline-offset: -2px
border-spacing: 3px 4px
font-family: "Some Sans"
font-size: 13.5px
font-weight: 650
font-style: italic
letter-spacing: 0.5px
line-height: 1.5 | 20px | normal
font-feature-settings: "ss01" 0, "tnum" 1 | normal
font-variation-settings: "wdth" 80.5, "wght" 650
transform: rotate(10deg) scale(1, 2) translate(3px, 4px) | skew(1deg, 2deg) matrix(1, 0, 0, 1, 5, 6) | perspective(100px) rotateX(10deg) rotateY(20deg) translateZ(5px) | none
transform-origin: 50% 0px
text-transform: uppercase
-gtk-icon-size: 16px
transition-property: all, opacity, padding | none
transition-duration: 0.2s, 1s
transition-timing-function: ease-in-out, cubic-bezier(0.3, 0.1, 0.7, 1.4), steps(3, jump-start), -lys-spring(0.2), linear(0 0%, 0.5 25%, 1 100%)
transition-delay: -0.5s
transition-behavior: normal, allow-discrete
animation-name: spin, none
animation-play-state: running, paused
animation-duration: 1.5s
animation-delay: 0s
animation-direction: alternate-reverse
animation-fill-mode: both
animation-timing-function: linear
animation-iteration-count: infinite, 2.5
animation-composition: add
-gtk-icon-transform: rotate(45deg)
-gtk-icon-source: -gtk-icontheme("object-select-symbolic") | none
-gtk-icon-palette: success #102030
caret-color: auto | #102030
text-decoration-line: line-through underline | none
text-decoration-style: wavy
text-decoration-color: #102030
text-shadow: 1px 1px 2px #102030
font-palette: dark
overflow-wrap: anywhere
cursor: pointer | url("file:///c.png") 3 4, crosshair | auto
pointer-events: none
user-select: contain
caret-shape: underscore
accent-color: auto | #102030
appearance: none
touch-action: pan-y | auto | none | pan-x
text-align: justify
text-indent: 12px
white-space: pre-line
word-break: keep-all
line-break: anywhere
hyphens: auto
word-spacing: 2px
vertical-align: text-bottom | 3px | 50%
line-clamp: none | 3
text-overflow: ellipsis
font-variant-caps: titling-caps
font-variant-numeric: slashed-zero tabular-nums | normal
font-variant-ligatures: contextual no-common-ligatures
font-variant-east-asian: jis78 ruby
font-variant-position: super
font-variant-alternates: historical-forms
font-synthesis: style weight | none
font-optical-sizing: auto
direction: rtl
unicode-bidi: plaintext
writing-mode: vertical-lr
mix-blend-mode: soft-light
isolation: isolate
clip-path: inset(1px 2% 3px 4% round 5px) | circle(30% at 50% 4px) | ellipse(10px 20% at 50% 50%) | polygon(0px 0px, 100% 0px, 50% 100%) | path("M0 0") | none
mask-image: linear-gradient(0deg, #000000, #00000000)
mask-position: 0px 50%
mask-size: 10px 50%
mask-repeat: no-repeat repeat
mask-mode: luminance
perspective: 200px | none
transform-style: preserve-3d
backface-visibility: hidden
-lys-layout-motion: snappy
scroll-behavior: smooth
scroll-margin-top: 1px
scroll-margin-right: 2px
scroll-margin-bottom: -3px
scroll-margin-left: 4px
scroll-padding-top: 1px
scroll-padding-right: 2px
scroll-padding-bottom: 3px
scroll-padding-left: 4px
scroll-snap-type: x mandatory | both proximity | y proximity | none
scroll-snap-align: start center
scroll-snap-stop: always
overscroll-behavior-x: contain
overscroll-behavior-y: none
scrollbar-color: #102030 #405060 | auto
scrollbar-width: thin
scrollbar-gutter: stable both-edges | stable | auto
display: inline-flex
position: sticky
top: auto
right: 10%
bottom: calc(50% + -4px)
left: -3px
z-index: -2
width: 120px
height: min-content
min-width: max-content
min-height: 40px
max-width: none
max-height: fit-content(50%) | fit-content
box-sizing: border-box
aspect-ratio: 1.5 | auto
flex-direction: column-reverse
flex-wrap: wrap
justify-content: space-between
align-items: last baseline
align-self: safe center
align-content: stretch
flex-grow: 2
flex-shrink: 0.5
flex-basis: content
order: 3
row-gap: 4px
column-gap: 5%
overflow-x: hidden
overflow-y: scroll
visibility: collapse
float: inline-start
clear: both
grid-template-columns: [a b] 1fr [c] minmax(10px, 2fr) auto | 10px repeat(auto-fill, [x] 20px) 5% | subgrid | none
grid-template-rows: fit-content(40px) min-content
grid-template-areas: "a a ." "b b c" | none
grid-auto-columns: 20px 1fr
grid-auto-rows: minmax(auto, 30px)
grid-auto-flow: column dense
grid-column-start: span 2 name
grid-column-end: -1
grid-row-start: area
grid-row-end: auto
justify-items: start
justify-self: end
object-fit: scale-down
object-position: 100% 2px
`

// Every longhand's computed value is written as CSS that computes to it
// again, in the spelling the inspector shows.
func TestAComputedValueIsWrittenAsTheCSSThatParsesToIt(t *testing.T) {
	seen := PropSet{}
	for line := range strings.Lines(strings.TrimSpace(textSamples)) {
		name, values, _ := strings.Cut(strings.TrimSpace(line), ": ")
		def, ok := propTable[name]
		if !ok || def.covers.Len() != 1 {
			t.Fatalf("%s is no longhand", name)
		}
		def.covers.Each(func(p Prop) {
			seen = seen.With(p)
			if got := p.Name(); got != name {
				t.Errorf("longhand %s is named %q", name, got)
			}
			for want := range strings.SplitSeq(values, " | ") {
				v := parsedLonghand(t, name, want)
				got := v.Text(p)
				if got != want {
					t.Errorf("%s: %s is written %q", name, want, got)
				}
				if again := parsedLonghand(t, name, got); !EqualLonghand(again, v, p) {
					t.Errorf("%s: %q does not compute to what it was written from", name, got)
				}
			}
		})
	}
	allProps.AndNot(seen).Each(func(p Prop) { t.Errorf("no sample of %s", p.Name()) })
}

func parsedLonghand(t *testing.T, name, value string) *Values {
	t.Helper()
	v := initialValues()
	cx := ctx{rem: parseRem, em: parseRem, weight: 400}
	if !propTable[name].parse(tokenize(value), &cx, &v) {
		t.Fatalf("%s: %s does not parse", name, value)
	}
	return &v
}

// A listing holds the longhands asked for and no other, by name.
func TestAListingHoldsTheLonghandsOfItsSet(t *testing.T) {
	v := parsedLonghand(t, "padding", "3px")
	got := v.Listing(SetOf(PropPaddingTop, PropPaddingLeft))
	want := []Computed{{"padding-left", "3px"}, {"padding-top", "3px"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("listing %v, want %v", got, want)
	}
}
