// Package foldtext compares text by how it is typed in a hurry.
package foldtext

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Plain is s in small letters and without accents, to compare what was typed
// without them by.
func Plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFD.String(strings.ToLower(s)))
}
