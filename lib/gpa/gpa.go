// Package gpa reads the attributes GTK gives a symbolic icon to say how
// its paths look in each state and move between them.
package gpa

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

const (
	namespace = "https://www.gtk.org/grappa"
	prefix    = "gpa"
	version   = "1"
)

func isName(n xml.Name) bool { return n.Space == namespace || n.Space == prefix }

// Attr is the value of the attribute called local in GTK's namespace.
func Attr(attrs []xml.Attr, local string) (string, bool) {
	for _, a := range attrs {
		if a.Name.Local == local && isName(a.Name) {
			return strings.TrimSpace(a.Value), true
		}
	}
	return "", false
}

// CheckVersion refuses the attributes of an SVG's root that do not
// declare the format version that has states.
func CheckVersion(attrs []xml.Attr) error {
	if v, _ := Attr(attrs, "version"); v != version {
		return fmt.Errorf("gpa:version is %q, want %q", v, version)
	}
	return nil
}

// IsStateful reports whether data is a GTK symbolic icon of format
// version 1 that declares states, transitions or animations.
func IsStateful(data []byte) bool {
	if !bytes.Contains(data, []byte(namespace)) {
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
		if root && CheckVersion(t.Attr) != nil {
			return false
		}
		root = false
		if declaresState(t.Attr) {
			return true
		}
	}
}

func declaresState(attrs []xml.Attr) bool {
	for _, name := range [...]string{"state-names", "state", "states", "transition-type", "animation-direction", "attach-to"} {
		if _, ok := Attr(attrs, name); ok {
			return true
		}
	}
	return false
}
