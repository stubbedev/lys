package html

import (
	"slices"
	"strconv"
	"strings"
)

// wordTabEvery is Word's interval between default tab stops, in twips.
const wordTabEvery = 720

// readSettings reads what the document's settings say of its layout:
// whether even pages take headers of their own, and the interval of
// default tab stops.
func (c *docx) readSettings() {
	c.tabEvery = wordTabEvery / twipsPerPixel
	root, err := c.o.part("word/settings.xml")
	if err != nil {
		return
	}
	c.evenOdd = root.on("evenAndOddHeaders")
	if n, ok := root.num("defaultTabStop"); ok && n > 0 {
		c.tabEvery = float64(n / twipsPerPixel)
	}
}

// hasRunTab reports a tab in a paragraph's runs, not in those of its
// text boxes.
func hasRunTab(n *xnode, depth int) bool {
	if depth > ooxmlMaxDepth {
		return false
	}
	for _, k := range n.kids {
		switch k.name {
		case "pPr", "txbxContent":
		case "tab":
			return true
		default:
			if hasRunTab(k, depth+1) {
				return true
			}
		}
	}
	return false
}

// wordTabAligns are the CSS alignments of Word's tab stops; a bar or a
// list tab stop is no place text goes to.
var wordTabAligns = map[string]string{"left": "left", "start": "left", "right": "right", "end": "right", "center": "center", "decimal": "decimal"}

// wordTabLeaders are the CSS leaders of Word's.
var wordTabLeaders = map[string]string{"dot": "dot", "hyphen": "hyphen", "underscore": "underscore", "heavy": "heavy", "middleDot": "middle-dot"}

// tabRules is the CSS of a paragraph's tab stops: its styles' and then
// its own, a stop cleared at a position taking an earlier one away,
// placed from its left indent, and Word's default stops past them.
func (c *docx) tabRules(pPr *xnode, style string) string {
	var chain []*xnode
	for i, s := 0, style; s != "" && i < ooxmlMaxDepth; i++ {
		v, ok := c.styles[s]
		if !ok {
			break
		}
		chain, s = append(chain, v.pPr), v.base
	}
	slices.Reverse(chain)
	chain = append(chain, pPr)
	stops := map[float64]*xnode{}
	for _, p := range chain {
		for _, t := range p.child("tabs").all("tab") {
			pos, err := strconv.ParseFloat(t.at("pos"), 64)
			if err != nil {
				continue
			}
			if t.at("val") == "clear" {
				delete(stops, pos)
				continue
			}
			stops[pos] = t
		}
	}
	left := c.leftIndent(pPr, style)
	var out []string
	for _, pos := range slices.Sorted(func(yield func(float64) bool) {
		for k := range stops {
			if !yield(k) {
				return
			}
		}
	}) {
		t := stops[pos]
		align, ok := wordTabAligns[t.at("val")]
		if !ok {
			continue
		}
		leader, ok := wordTabLeaders[t.at("leader")]
		if !ok {
			leader = "none"
		}
		out = append(out, px(round2(float64(pos/twipsPerPixel)-left))+"px "+align+" "+leader)
	}
	rules := "-lys-tab-interval:" + px(round2(c.tabEvery)) + "px " + px(left) + "px"
	if len(out) > 0 {
		rules = "-lys-tab-stops:" + strings.Join(out, ", ") + ";" + rules
	}
	return rules
}

// leftIndent is a paragraph's left indent, in CSS pixels: its own, else
// its list level's, else its style's or a style it is based on.
func (c *docx) leftIndent(pPr *xnode, style string) float64 {
	if v, ok := indentAt(pPr.child("ind"), "left", "start"); ok {
		return v
	}
	if id, level, ok := c.numbering(pPr, style); ok {
		if v, ok := indentAt(c.lists.lists[id].levels[level].pPr.child("ind"), "left", "start"); ok {
			return v
		}
	}
	for i, s := 0, style; s != "" && i < ooxmlMaxDepth; i++ {
		v, ok := c.styles[s]
		if !ok {
			break
		}
		if l, ok := indentAt(v.pPr.child("ind"), "left", "start"); ok {
			return l
		}
		s = v.base
	}
	return 0
}
