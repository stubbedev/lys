package onehtml

import (
	"strings"
	"testing"
)

const (
	quirksDoctype   = ``
	standardDoctype = `<!DOCTYPE html>`
	limitedDoctype  = `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">`
)

// sources writes a declaration in each place an author does.
func sources(declaration string) map[string]string {
	return map[string]string{
		"a style attribute": `<div id=x style="` + declaration + `">`,
		"a style sheet":     `<style>#x{` + declaration + `}</style><div id=x>`,
	}
}

func TestQuirksModeTakesALengthWithoutAUnit(t *testing.T) {
	for property, read := range map[string]string{
		"background-position": "background-position-x", "border-spacing": "border-spacing",
		"border-top-width": "", "border-right-width": "", "border-bottom-width": "", "border-left-width": "",
		"border-width": "border-left-width", "bottom": "", "font-size": "", "height": "", "left": "",
		"letter-spacing": "", "margin-right": "", "margin-left": "", "margin-top": "", "margin-bottom": "",
		"margin": "margin-left", "max-height": "", "max-width": "", "min-height": "", "min-width": "",
		"padding-top": "", "padding-bottom": "", "padding-left": "", "padding-right": "", "padding": "padding-left",
		"right": "", "text-indent": "", "top": "", "vertical-align": "", "width": "", "word-spacing": "",
	} {
		if read == "" {
			read = property
		}
		for place, html := range sources("border-style:solid;position:absolute;" + property + ":7") {
			if got := computed(t, styled(t, quirksDoctype+html), "x", read); !strings.HasPrefix(got, "7px") {
				t.Errorf("%s:7 in %s has %s %s in quirks mode, want 7px", property, place, read, got)
			}
			for _, doctype := range []string{standardDoctype, limitedDoctype} {
				if got := computed(t, styled(t, doctype+html), "x", read); strings.HasPrefix(got, "7px") {
					t.Errorf("%s:7 in %s has %s %s after %q", property, place, read, got, doctype)
				}
			}
		}
	}
}

func TestQuirksModeTakesAHexColourWithoutItsHash(t *testing.T) {
	for property, read := range map[string]string{
		"background-color": "", "border-color": "border-left-color", "border-top-color": "", "border-right-color": "",
		"border-bottom-color": "", "border-left-color": "", "color": "",
	} {
		if read == "" {
			read = property
		}
		for place, html := range sources(property + ":ff9900") {
			const want = "rgb(255, 153, 0)"
			if got := computed(t, styled(t, quirksDoctype+html), "x", read); got != want {
				t.Errorf("%s:ff9900 in %s has %s %s in quirks mode, want %s", property, place, read, got, want)
			}
			for _, doctype := range []string{standardDoctype, limitedDoctype} {
				if got := computed(t, styled(t, doctype+html), "x", read); got == want {
					t.Errorf("%s:ff9900 in %s has %s %s after %q", property, place, read, got, doctype)
				}
			}
		}
	}
}

func TestTheValuesQuirksModeTakes(t *testing.T) {
	for _, c := range []struct{ declaration, read, want string }{
		{"padding:10 20", "padding-left", "20px"},
		{"padding:10/**/20", "padding-left", "20px"},
		{"margin:5 auto 2em", "margin-top", "5px"},
		{"margin:-5", "margin-left", "-5px"},
		{"width:1.5", "width", "1.5px"},
		{"WIDTH:7 !important;width:9px", "width", "7px"},
		{"width:0", "width", "0px"},
		{"clip:rect(0 30 20px 1)", "clip", "rect(0px, 30px, 20px, 1px)"},
		{"clip:rect(0, 30, 20px, 1)", "clip", "rect(0px, 30px, 20px, 1px)"},
		{"color:F90", "color", "rgb(255, 153, 0)"},
		{"color:112233", "color", "rgb(17, 34, 51)"},
		{"color:123", "color", "rgb(0, 1, 35)"},
		{"color:12ab", "color", "rgb(0, 18, 171)"},
		{"color:00ff00", "color", "rgb(0, 255, 0)"},
		{"border-color:f00 00f", "border-left-color", "rgb(0, 0, 15)"},
		{"border-color:f00 ff", "border-top-color", blackColor},

		{"width:-5", "width", "auto"},
		{"width:calc(20)", "width", "auto"},
		{"width:max(10, 20)", "width", "auto"},
		{"line-height:4px;line-height:3", "line-height", "48px"},
		{"border:3 solid", "border-left-width", "0px"},
		{"font:20 serif", "font-size", "16px"},
		{"inset:5", "left", "auto"},
		{"margin-inline:5", "margin-left", "0px"},
		{"outline-width:5;outline-style:solid", "outline-width", "3px"},
		{"background:ff9900", "background-color", noColor},
		{"border-left:1px solid ff9900", "border-left-color", blackColor},
		{"outline-color:ff9900", "outline-color", blackColor},
		{"color:ff99", "color", blackColor},
		{"color:ff99000", "color", blackColor},
		{"color:-123", "color", blackColor},
		{"color:1.5", "color", blackColor},
		{"color:1234567", "color", blackColor},
		{"color:00e100", "color", blackColor},
		{"color:gg9900", "color", blackColor},
		{"color:color-mix(in srgb, ff9900, ff9900)", "color", blackColor},
	} {
		for place, html := range sources(c.declaration) {
			if got := computed(t, styled(t, quirksDoctype+html), "x", c.read); got != c.want {
				t.Errorf("%s in %s has %s %s, want %s", c.declaration, place, c.read, got, c.want)
			}
		}
	}
}

func TestSupportsAsksForStandardValuesInQuirksMode(t *testing.T) {
	const rule = `<style>@supports (width:7) or (color:ff9900){#x{width:9px}}</style><div id=x>`
	if got := computed(t, styled(t, quirksDoctype+rule), "x", "width"); got != "auto" {
		t.Errorf("the width is %s, want auto", got)
	}
}

func TestClipTakesAZeroWithoutAUnitInEveryMode(t *testing.T) {
	const nothing = "rect(0px, 0px, 0px, 0px)"
	for value, want := range map[string]string{
		"rect(0 0 0 0)":             nothing,
		"rect(0,0,0,0)":             nothing,
		"rect(0px, 0, auto, 0)":     "rect(0px, 0px, auto, 0px)",
		"rect(5 0 0 0)":             "auto",
		"rect(calc(0), 0, 0, 0)":    "auto",
		"rect(0, 0, 0)":             "auto",
		"rect(0%, 0, 0, 0)":         "auto",
		"rect(0px 0px 0px 0px) 0px": "auto",
	} {
		for place, html := range sources("clip:" + value) {
			if got := computed(t, styled(t, standardDoctype+html), "x", "clip"); got != want {
				t.Errorf("clip:%s in %s is %s, want %s", value, place, got, want)
			}
		}
	}
}
