package htmlnode

import (
	"testing"

	"golang.org/x/net/html"
)

func TestAnElementHidesWhereItsAttributesSaySo(t *testing.T) {
	for style, want := range map[string]bool{
		"display:none":                         true,
		"color:red; Display : NONE !important": true,
		"visibility:hidden":                    true,
		"mso-hide:all":                         true,
		"display:block":                        false,
		"content:none":                         false,
		"display":                              false,
		"":                                     false,
	} {
		n := &html.Node{Type: html.ElementNode, Data: "p", Attr: []html.Attribute{{Key: "style", Val: style}}}
		if got := Hides(n); got != want {
			t.Errorf("%q hides %v, want %v", style, got, want)
		}
		if got := Attribute(n, "style"); got != style {
			t.Errorf("the style of %q is %q", style, got)
		}
	}
	if !Hides(&html.Node{Attr: []html.Attribute{{Key: "hidden"}}}) {
		t.Error("an element with the attribute hidden shows")
	}
	if Hides(&html.Node{Attr: []html.Attribute{{Namespace: "x", Key: "hidden"}}}) {
		t.Error("an attribute of another namespace hides")
	}
}
