package html

import (
	"strconv"
	"strings"
)

// wordMaxLevels is how many levels a Word list has.
const wordMaxLevels = 9

// wordMaxLists bounds the lists a document's numbering may define.
const wordMaxLists = 1 << 12

// wordLevel is one level of a Word list: how its number is written
// (numFmt, lvlText, isLgl), what it counts from, after which levels it
// starts again, what follows it, how it is aligned, and the paragraph and
// run properties it gives its paragraphs and its number.
type wordLevel struct {
	format, text string
	start        int
	// restart is the level (from one) after whose use this one counts
	// again, wordRestartAny after any above it, 0 never.
	restart       int
	suffix, align string
	legal         bool
	pPr, rPr      *xnode
}

// wordRestartAny is a level counting again after any level above it.
const wordRestartAny = -1

// wordList is a list a paragraph names (w:num): the abstract list it
// counts with and its levels, as its overrides leave them, and the
// numbers its overrides start levels at.
type wordList struct {
	abstract string
	levels   [wordMaxLevels]wordLevel
	starts   map[int]int
}

// wordCount is where an abstract list's count is: each level's number,
// and whether it has counted since it last started again.
type wordCount struct {
	n       [wordMaxLevels]int
	counted [wordMaxLevels]bool
}

// wordLists are a document's lists by identifier, and the count of each
// abstract list, which every list on it shares, and the lists whose
// start overrides have been applied.
type wordLists struct {
	lists   map[string]*wordList
	counts  map[string]*wordCount
	started map[string]bool
}

// readWordLists reads the numbering part of a document: its abstract
// lists' levels and the lists that use them.
func readWordLists(o *ooxml) wordLists {
	w := wordLists{lists: map[string]*wordList{}, counts: map[string]*wordCount{}, started: map[string]bool{}}
	root, err := o.part("word/numbering.xml")
	if err != nil {
		return w
	}
	abstract := map[string][wordMaxLevels]wordLevel{}
	for _, a := range root.all("abstractNum") {
		var levels [wordMaxLevels]wordLevel
		for i := range levels {
			levels[i] = wordLevel{format: "decimal", start: 1, restart: wordRestartAny, suffix: "tab"}
		}
		for _, l := range a.all("lvl") {
			at, err := strconv.Atoi(l.at("ilvl"))
			if err != nil || at < 0 || at >= wordMaxLevels {
				continue
			}
			levels[at] = readWordLevel(l, levels[at])
		}
		abstract[a.at("abstractNumId")] = levels
	}
	for _, n := range root.all("num") {
		a, _ := n.val("abstractNumId")
		levels, ok := abstract[a]
		if !ok || len(w.lists) >= wordMaxLists {
			continue
		}
		l := &wordList{abstract: a, levels: levels, starts: map[int]int{}}
		for _, ov := range n.all("lvlOverride") {
			at, err := strconv.Atoi(ov.at("ilvl"))
			if err != nil || at < 0 || at >= wordMaxLevels {
				continue
			}
			if s, ok := ov.num("startOverride"); ok {
				l.starts[at] = int(s)
			}
			if lvl := ov.child("lvl"); lvl != nil {
				l.levels[at] = readWordLevel(lvl, l.levels[at])
			}
		}
		w.lists[n.at("numId")] = l
	}
	return w
}

// readWordLevel reads a level's definition over what it has from def.
func readWordLevel(l *xnode, def wordLevel) wordLevel {
	v := def
	if f, ok := l.val("numFmt"); ok {
		v.format = f
	}
	if t, ok := l.val("lvlText"); ok {
		v.text = t
	}
	if n, ok := l.num("start"); ok {
		v.start = int(n)
	}
	if n, ok := l.num("lvlRestart"); ok {
		v.restart = int(n)
	}
	if s, ok := l.val("suff"); ok {
		v.suffix = s
	}
	if j, ok := l.val("lvlJc"); ok {
		v.align = j
	}
	v.legal = l.on("isLgl")
	if p := l.child("pPr"); p != nil {
		v.pPr = p
	}
	if r := l.child("rPr"); r != nil {
		v.rPr = r
	}
	return v
}

// numbering is the list and level a paragraph is numbered at: its own
// numbering properties, else its style's or a style it is based on;
// false for a paragraph not numbered, or whose list numId 0 takes away.
func (c *docx) numbering(pPr *xnode, style string) (string, int, bool) {
	numPr := pPr.child("numPr")
	for i, s := 0, style; numPr == nil && s != "" && i < ooxmlMaxDepth; i++ {
		v, ok := c.styles[s]
		if !ok {
			break
		}
		numPr, s = v.pPr.child("numPr"), v.base
	}
	id, ok := numPr.val("numId")
	if !ok || id == "0" {
		return "", 0, false
	}
	if _, known := c.lists.lists[id]; !known {
		return "", 0, false
	}
	level := 0
	if n, ok := numPr.num("ilvl"); ok && n >= 0 && n < wordMaxLevels {
		level = int(n)
	}
	return id, level, true
}

// count counts a paragraph at level of list id and is the numbers of
// the levels down to it: the level counts on, the levels below it that
// start again after it do, and a list's start overrides set its levels
// the first time it counts.
func (w wordLists) count(id string, level int) [wordMaxLevels]int {
	l := w.lists[id]
	cnt, ok := w.counts[l.abstract]
	if !ok {
		cnt = &wordCount{}
		w.counts[l.abstract] = cnt
	}
	if !w.started[id] {
		w.started[id] = true
		for at, s := range l.starts {
			cnt.n[at], cnt.counted[at] = s-1, true
		}
	}
	if !cnt.counted[level] {
		cnt.n[level], cnt.counted[level] = l.levels[level].start-1, true
	}
	cnt.n[level]++
	for below := level + 1; below < wordMaxLevels; below++ {
		if r := l.levels[below].restart; r == wordRestartAny || r > 0 && level < r {
			cnt.counted[below] = false
		}
	}
	out := cnt.n
	for at := range level {
		if !cnt.counted[at] {
			out[at] = l.levels[at].start
		}
	}
	return out
}

// listMarker is the number or bullet a paragraph's list gives it, as
// markup starting the paragraph, and the CSS the level sets the
// paragraph out with: its indents, which the paragraph's own override;
// "" for a paragraph in no list.
func (c *docx) listMarker(pPr *xnode, style string) (string, string) {
	id, level, ok := c.numbering(pPr, style)
	if !ok {
		return "", ""
	}
	lv := c.lists.lists[id].levels[level]
	text := wordLevelText(c.lists.lists[id].levels, level, c.lists.count(id, level))
	rules := c.rules(lv.pPr, nil)
	hanging := 0.0
	if ind := lv.pPr.child("ind"); ind != nil {
		hanging, _ = indentAt(ind, "hanging")
	}
	if ind := pPr.child("ind"); ind != nil {
		if v, ok := indentAt(ind, "hanging"); ok {
			hanging = v
		} else if _, ok := indentAt(ind, "firstLine"); ok {
			hanging = 0
		}
	}
	font := lv.rPr.child("rFonts").at("ascii")
	marker := lv.rPr
	if symbolFont(font) {
		text, marker = wordSymbols(font, text), nil
	}
	return markerBox(text, lv, hanging, c.rules(nil, marker)), rules
}

// markerBox is the markup of a list number or bullet: its text hung in
// the paragraph's hanging indent when a tab follows it, a space after it
// when one does, aligned as its level says, in the CSS of its own run
// properties; "" for no text.
func markerBox(text string, lv wordLevel, hanging float64, css string) string {
	if text == "" {
		return ""
	}
	box := []string{"display:inline-block", "text-indent:0"}
	after := ""
	switch {
	case lv.suffix == "tab" && hanging > 0:
		box = append(box, "min-width:"+px(hanging)+"px")
	case lv.suffix != "nothing":
		after = " "
	}
	switch lv.align {
	case "right", "end":
		box = append(box, "text-align:right")
	case "center":
		box = append(box, "text-align:center")
	}
	if css != "" {
		box = append(box, css)
	}
	return `<span class="list-marker" style="` + esc(strings.Join(box, ";")) + `">` + esc(text) + `</span>` + after
}

// wordLevelText is the text of level's lvlText with each %n written as
// level n's number in its format; a legal level writes them all in
// decimal.
func wordLevelText(levels [wordMaxLevels]wordLevel, level int, n [wordMaxLevels]int) string {
	lv := levels[level]
	if lv.format == "bullet" {
		return lv.text
	}
	var b strings.Builder
	t := lv.text
	for i := 0; i < len(t); i++ {
		if t[i] != '%' || i+1 == len(t) || t[i+1] < '1' || t[i+1] > '9' {
			b.WriteByte(t[i])
			continue
		}
		at := int(t[i+1] - '1')
		i++
		format := levels[at].format
		if lv.legal {
			format = "decimal"
		}
		b.WriteString(wordNumber(format, n[at]))
	}
	return b.String()
}

// wordNumber is n in a Word number format (ST_NumberFormat); a format
// not drawn here is decimal.
func wordNumber(format string, n int) string {
	switch format {
	case "none":
		return ""
	case "decimalZero":
		if n >= 0 && n < 10 {
			return "0" + strconv.Itoa(n)
		}
	case "upperRoman":
		return romanNumber(n)
	case "lowerRoman":
		return strings.ToLower(romanNumber(n))
	case "upperLetter":
		return wordLetters(n)
	case "lowerLetter":
		return strings.ToLower(wordLetters(n))
	case "ordinal":
		return strconv.Itoa(n) + ordinalSuffix(n)
	}
	return strconv.Itoa(n)
}

// wordLetters is n as Word letters it: A to Z, then AA to ZZ, then AAA.
func wordLetters(n int) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	return strings.Repeat(string(rune('A'+(n-1)%26)), (n-1)/26+1)
}

// ordinalSuffix is the English suffix of ordinal n.
func ordinalSuffix(n int) string {
	if n%100 >= 11 && n%100 <= 13 {
		return "th"
	}
	switch n % 10 {
	case 1:
		return "st"
	case 2:
		return "nd"
	case 3:
		return "rd"
	}
	return "th"
}

// wordSymbols is text in a symbol font as the Unicode characters it
// looks like: Word writes a symbol font's characters at private codes
// U+F000 up, which the font's own codes follow.
func wordSymbols(font, text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= 0xF000 && r <= 0xF0FF {
			r -= 0xF000
		}
		b.WriteString(symbolChar(font, string(r)))
	}
	return b.String()
}
