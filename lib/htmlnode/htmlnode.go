// Package htmlnode asks an element of an HTML tree what its own attributes
// say.
package htmlnode

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// Attribute is n's attribute key, "" for one it does not have.
func Attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

// hiding are the declarations that hide an element.
var hiding = map[string]string{"display": "none", "visibility": "hidden", "mso-hide": "all"}

// Hides reports whether n says in its own attributes that it does not show.
func Hides(n *html.Node) bool {
	if slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Namespace == "" && a.Key == "hidden" }) {
		return true
	}
	for decl := range strings.SplitSeq(strings.ToLower(Attribute(n, "style")), ";") {
		property, value, _ := strings.Cut(decl, ":")
		value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(value), "!important"))
		if hidden, ok := hiding[strings.TrimSpace(property)]; ok && value == hidden {
			return true
		}
	}
	return false
}
