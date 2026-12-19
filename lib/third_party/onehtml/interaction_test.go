package onehtml

import (
	"slices"
	"strings"
	"testing"
)

var interactionProps = []string{"color", "background-color", "text-decoration-line", "font-weight"}

const interactionBody = `<div id="d"><p id="p1"><a id="a" href="#">link</a> <span id="s">after</span></p><p id="p2">two</p></div><p id="p3">three</p>`

func interactionDoc(t *testing.T, css string) *Document {
	t.Helper()
	d, err := Parse(strings.NewReader(`<style>` + css + `</style>` + interactionBody))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ids(touched []Node) []string {
	var out []string
	for _, n := range touched {
		id, _ := n.Get("id")
		if id != "" {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func TestWithInteractionRestylesWhatTheStateReachesAsAFreshCascadeWould(t *testing.T) {
	cases := []struct {
		name, css, from, to string
		touched             []string
	}{
		{"no rule reads the state", `a{color:blue}`, "", "a", nil},
		{"the hovered element and its ancestors", `a:hover{color:red}`, "", "a", []string{"a", "d", "p1"}},
		{"moving off it", `a:hover{color:red}`, "a", "p3", []string{"a", "d", "p1", "p3"}},
		{"an ancestor's state reaches its descendants", `div:hover p{color:red}`, "", "p2", []string{"a", "d", "p1", "p2", "p3", "s"}},
		{"a sibling's state reaches the siblings after it", `a:hover ~ span{font-weight:700}`, "", "a", []string{"a", "d", "p1", "p2", "p3", "s"}},
		{"has() reaches the ancestors, and a restyled one its descendants", `p:has(a:hover){background-color:red}`, "", "a", []string{"a", "d", "p1", "s"}},
		{"focus-within reaches up", `p:focus-within{color:red}`, "", "a", []string{"a", "d", "p1", "s"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := interactionDoc(t, c.css)
			state := func(id string) Node {
				if id == "" {
					return Node{}
				}
				return d.ElementByID(id)
			}
			ctx := StyleContext{Hover: state(c.from)}
			to := StyleContext{Hover: state(c.to)}
			if strings.Contains(c.css, "focus") {
				ctx, to = StyleContext{Focus: state(c.from)}, StyleContext{Focus: state(c.to)}
			}
			before := d.Style(WithStyleContext(ctx))
			for n := range d.Nodes() {
				before.ComputedStyle(n)
			}
			after, touched, all := before.WithInteraction(to)
			if all {
				t.Fatal("a change of the interaction state alone restyled every element")
			}
			if got := ids(touched); !slices.Equal(got, c.touched) {
				t.Errorf("touched %v, want %v", got, c.touched)
			}
			fresh := d.Style(WithStyleContext(to))
			for n := range d.Nodes() {
				if n.Kind() != ElementNode {
					continue
				}
				for _, p := range interactionProps {
					if got, want := after.ComputedStyle(n).Get(p), fresh.ComputedStyle(n).Get(p); got != want {
						t.Errorf("<%s>'s %s is %q, a fresh cascade gives %q", n.Name(), p, got, want)
					}
				}
			}
		})
	}
}

func TestWithInteractionRestylesEverythingWhenMoreThanTheStateChanged(t *testing.T) {
	d := interactionDoc(t, `a:hover{color:red}`)
	before := d.Style(WithStyleContext(StyleContext{ViewportWidth: 800}))
	after, touched, all := before.WithInteraction(StyleContext{ViewportWidth: 600, Hover: d.ElementByID("a")})
	if !all || touched != nil {
		t.Errorf("a new viewport width as well restyled all %v, touched %v; want all, none listed", all, ids(touched))
	}
	if got := after.ComputedStyle(d.ElementByID("a")).Get("color"); got != "rgb(255, 0, 0)" {
		t.Errorf("the hovered link is %q", got)
	}
}
