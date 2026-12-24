package onehtml

import (
	"strings"
	"testing"
)

func styled(t *testing.T, html string) *Styles {
	t.Helper()
	d, err := Parse(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return d.Style()
}

func computed(t *testing.T, s *Styles, id, property string) string {
	t.Helper()
	n := s.doc.ElementByID(id)
	if !n.Valid() {
		t.Fatalf("no element #%s", id)
	}
	return s.ComputedStyle(n).Get(property)
}

const (
	redColor   = "rgb(255, 0, 0)"
	blackColor = "rgb(0, 0, 0)"
	blueColor  = "rgb(0, 0, 255)"
	grayColor  = "rgb(128, 128, 128)"
	noColor    = "rgba(0, 0, 0, 0)"
)

func TestABackgroundAttributeIsAPictureBehindTheBodyAndTheTablesParts(t *testing.T) {
	const picture = `url("cid:a\"b")`
	elements := map[string]string{
		"table": `<table id=x ATTR><tr><td>x</table>`,
		"thead": `<table><thead id=x ATTR><tr><td>x</table>`,
		"tbody": `<table><tbody id=x ATTR><tr><td>x</table>`,
		"tfoot": `<table><tfoot id=x ATTR><tr><td>x</table>`,
		"tr":    `<table><tr id=x ATTR><td>x</table>`,
		"td":    `<table><tr><td id=x ATTR>x</table>`,
		"th":    `<table><tr><th id=x ATTR>x</table>`,
		"body":  `<body id=x ATTR>x`,
	}
	for element, html := range elements {
		for attr, want := range map[string]string{
			`background=' cid:a"b '`: picture,
			`background=""`:          "none",
			`background=" "`:         "none",
			`background='cid:a"b' style="background-image:none"`: "none",
			`background="a);color:red"`:                          `url("a);color:red")`,
		} {
			if got := computed(t, styled(t, strings.Replace(html, "ATTR", attr, 1)), "x", "background-image"); got != want {
				t.Errorf("<%s %s> has background-image %s, want %s", element, attr, got, want)
			}
		}
	}
	for _, html := range []string{`<div id=x background=a.png>`, `<p id=x background=a.png>`} {
		if got := computed(t, styled(t, html), "x", "background-image"); got != "none" {
			t.Errorf("%s has background-image %s, want none", html, got)
		}
	}
}

func TestABorderColorAttributeColoursTheTablesAndItsCellsBorders(t *testing.T) {
	for name, c := range map[string]struct{ table, cell, tableBorder, cellBorder string }{
		"both":                      {`border=1 bordercolor=red`, ``, "solid " + redColor, "solid " + redColor},
		"a legacy colour":           {`border bordercolor=ff0000`, ``, "solid " + redColor, "solid " + redColor},
		"the table's own style":     {`border=1 bordercolor=red style="border-color:blue"`, ``, "solid " + blueColor, "solid " + blueColor},
		"the cell's own style":      {`border=1 bordercolor=red`, `style="border:1px dotted blue"`, "solid " + redColor, "dotted " + blueColor},
		"the cell's own attribute":  {`border=1`, `bordercolor=red`, "outset " + blackColor, "inset " + blackColor},
		"no border":                 {`bordercolor=red`, ``, "none " + redColor, "none " + blackColor},
		"a border of nothing":       {`border=0 bordercolor=red`, ``, "none " + redColor, "none " + blackColor},
		"an empty colour":           {`border=1 bordercolor=""`, ``, "outset " + blackColor, "inset " + blackColor},
		"rules keep to their lines": {`border=1 bordercolor=red rules=rows`, ``, "", "none " + redColor},
		"the text's colour":         {`border=1 style="color:red"`, `style="color:blue"`, "outset " + redColor, "inset " + blueColor},
		"rules in the text's":       {`rules=all style="color:red"`, `style="color:blue"`, "hidden " + redColor, "solid " + blueColor},
		"no such rules":             {`border=1 rules=x`, ``, "outset " + blackColor, "inset " + blackColor},
	} {
		s := styled(t, `<!DOCTYPE html><table id=t `+c.table+`><tr><td id=c `+c.cell+`>x</table>`)
		for id, want := range map[string]string{"t": c.tableBorder, "c": c.cellBorder} {
			got := computed(t, s, id, "border-left-style") + " " + computed(t, s, id, "border-left-color")
			if want != "" && got != want {
				t.Errorf("%s: #%s has a border %s, want %s", name, id, got, want)
			}
		}
	}
}

func TestAFrameAttributeDrawsItsSidesAsPlainLines(t *testing.T) {
	for attrs, want := range map[string]string{
		`frame=box`:                          "solid 1px, solid 1px, solid 1px, solid 1px",
		`frame=border`:                       "solid 1px, solid 1px, solid 1px, solid 1px",
		`frame=void`:                         "hidden 0px, hidden 0px, hidden 0px, hidden 0px",
		`frame=ABOVE`:                        "solid 1px, hidden 0px, hidden 0px, hidden 0px",
		`frame=below`:                        "hidden 0px, hidden 0px, solid 1px, hidden 0px",
		`frame=hsides`:                       "solid 1px, hidden 0px, solid 1px, hidden 0px",
		`frame=lhs`:                          "hidden 0px, hidden 0px, hidden 0px, solid 1px",
		`frame=rhs`:                          "hidden 0px, solid 1px, hidden 0px, hidden 0px",
		`frame=vsides`:                       "hidden 0px, solid 1px, hidden 0px, solid 1px",
		`frame=lhs border=4`:                 "hidden 0px, hidden 0px, hidden 0px, solid 4px",
		`frame=lhs border=4 bordercolor=red`: "hidden 0px, hidden 0px, hidden 0px, solid 4px",
		`frame=box border=0`:                 "solid 0px, solid 0px, solid 0px, solid 0px",
		`frame=x`:                            "none 0px, none 0px, none 0px, none 0px",
		`frame=x border=2`:                   "outset 2px, outset 2px, outset 2px, outset 2px",
		`frame=box style="border:none"`:      "none 0px, none 0px, none 0px, none 0px",
	} {
		s := styled(t, `<table id=x `+attrs+`><tr><td>x</table>`)
		var sides []string
		for _, side := range []string{"top", "right", "bottom", "left"} {
			sides = append(sides, computed(t, s, "x", "border-"+side+"-style")+" "+computed(t, s, "x", "border-"+side+"-width"))
		}
		if got := strings.Join(sides, ", "); got != want {
			t.Errorf("<table %s> has the borders %s, want %s", attrs, got, want)
		}
	}
}

func TestAColourSaysWhetherItIsTheTexts(t *testing.T) {
	s := styled(t, `<div style="color:red;border:1px solid"><p id=none>x<p id=own style="border-color:red">x`+
		`<p id=named style="border-color:CurrentColor">x<p id=inherits style="border-color:inherit">x</div>`)
	for id, want := range map[string]bool{"none": true, "own": false, "named": true, "inherits": true} {
		if got := s.ComputedStyle(s.doc.ElementByID(id)).IsCurrentColor("border-top-color"); got != want {
			t.Errorf("#%s: IsCurrentColor is %v, want %v", id, got, want)
		}
	}
	for _, property := range []string{"color", "border-top-width", "nonsense"} {
		if s.ComputedStyle(s.doc.ElementByID("none")).IsCurrentColor(property) {
			t.Errorf("IsCurrentColor(%q) is true", property)
		}
	}
}

func TestARulesColourFillsIt(t *testing.T) {
	for attrs, want := range map[string][2]string{
		``:                                    {grayColor, noColor},
		`color=red`:                           {redColor, redColor},
		`color=red noshade`:                   {redColor, redColor},
		`noshade`:                             {grayColor, grayColor},
		`color=""`:                            {grayColor, noColor},
		`color=red style="color:blue"`:        {redColor, redColor},
		`color=red style="border-color:blue"`: {blueColor, redColor},
		`color=red style="background:blue"`:   {redColor, blueColor},
	} {
		s := styled(t, `<hr id=x `+attrs+`>`)
		if got := [2]string{computed(t, s, "x", "border-top-color"), computed(t, s, "x", "background-color")}; got != want {
			t.Errorf("<hr %s> has the border and ground %q, want %q", attrs, got, want)
		}
	}
}

func TestACellFollowsAChangeOfItsTablesBorderAttributes(t *testing.T) {
	for _, attr := range [][2]string{{"border", "0"}, {"bordercolor", ""}, {"rules", "none"}} {
		s := styled(t, `<table id=t border=1 bordercolor=red><tr><td id=c>x</table>`)
		computed(t, s, "c", "border-left-style")
		e := s.doc.Edit()
		if err := e.SetAttribute(s.doc.ElementByID("t"), attr[0], attr[1]); err != nil {
			t.Fatal(err)
		}
		after, err := s.Restyle(e.Commit())
		if err != nil {
			t.Fatal(err)
		}
		if got, want := computed(t, after, "c", "border-left-style"), computed(t, after.doc.Style(), "c", "border-left-style"); got != want || got == "solid" {
			t.Errorf("with %s=%q a cell restyles to a border %s, want %s", attr[0], attr[1], got, want)
		}
	}
}

func TestAnAlignAttributeIsTheTextAlignBrowsersGiveIt(t *testing.T) {
	for value, want := range map[string]string{
		"left": "-webkit-left", "RIGHT": "-webkit-right", "center": "-webkit-center", "middle": "-webkit-center",
		"justify": "justify", " center ": "center", "": "start", "char": "start",
	} {
		for _, html := range []string{
			`<div id=x ALIGN>`, `<p id=x ALIGN>`, `<table><tr id=x ALIGN><td>x</table>`, `<table><td id=x ALIGN></table>`,
			`<table><thead id=x ALIGN><td></table>`, `<table><tbody id=x ALIGN><td></table>`, `<table><tfoot id=x ALIGN><td></table>`,
		} {
			html = standardDoctype + strings.Replace(html, "ALIGN", `align="`+value+`"`, 1)
			if got := computed(t, styled(t, html), "x", "text-align"); got != want {
				t.Errorf("%s has text-align %s, want %s", html, got, want)
			}
		}
	}
	const aligned = `<style>#x{text-align:left}</style><div id=x align=right>`
	if got := computed(t, styled(t, aligned), "x", "text-align"); got != "left" {
		t.Errorf("under a style sheet's left it is %s", got)
	}
}
