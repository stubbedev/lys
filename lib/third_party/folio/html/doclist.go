package html

import (
	"encoding/binary"
	"strconv"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/symbolfont"
)

// The indexes of the list tables' FibRgFcLcb97 pairs.
const (
	fibPlfLst = 73
	fibPlfLfo = 74
)

// docNumberFormats are the number formats of Word's nfc values; one not
// here is decimal.
var docNumberFormats = map[byte]string{0: "decimal", 1: "upperRoman", 2: "lowerRoman", 3: "upperLetter", 4: "lowerLetter",
	5: "ordinal", 22: "decimalZero", 23: "bullet", 255: "none"}

// docLevelProps are the paragraph and character modifiers a list level
// gives its paragraphs and its number.
type docLevelProps struct {
	papx, chpx []byte
}

// docLists are a document's lists, by the 1-based index of their list
// format override (ilfo): their levels and counts, shared by lists on
// one list, and each level's modifiers.
type docLists struct {
	wordLists
	props map[string][wordMaxLevels]docLevelProps
}

// readLVL reads a list level (LVL, MS-DOC 2.9.150): its LVLF, its
// paragraph and character modifiers and its number text, whose
// characters below 9 stand for the levels' numbers. It reports how many
// bytes the level takes, 0 for one cut short.
func readLVL(b []byte) (wordLevel, docLevelProps, int) {
	le := binary.LittleEndian
	if len(b) < 28 {
		return wordLevel{}, docLevelProps{}, 0
	}
	lv := wordLevel{start: int(int32(le.Uint32(b))), format: "decimal", suffix: "tab", restart: wordRestartAny}
	if f, ok := docNumberFormats[b[4]]; ok {
		lv.format = f
	}
	lv.align = []string{"left", "center", "right", "left"}[b[5]&3]
	lv.legal = b[5]&0x04 != 0
	if b[5]&0x08 != 0 {
		lv.restart = int(b[26])
	}
	lv.suffix = []string{"tab", "space", "nothing", "tab"}[min(b[15], 3)]
	cbChpx, cbPapx := int(b[24]), int(b[25])
	at := 28
	if at+cbPapx+cbChpx+2 > len(b) {
		return wordLevel{}, docLevelProps{}, 0
	}
	props := docLevelProps{papx: b[at : at+cbPapx], chpx: b[at+cbPapx : at+cbPapx+cbChpx]}
	at += cbPapx + cbChpx
	n := int(le.Uint16(b[at:]))
	at += 2
	if at+2*n > len(b) {
		return wordLevel{}, docLevelProps{}, 0
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = le.Uint16(b[at+2*i:])
	}
	at += 2 * n
	for _, r := range utf16.Decode(units) {
		if r < wordMaxLevels && lv.format != "bullet" {
			lv.text += "%" + strconv.Itoa(int(r)+1)
			continue
		}
		lv.text += string(r)
	}
	return lv, props, at
}

// readDocLists reads the list tables (PlfLst, its levels after it, and
// PlfLfo, MS-DOC 2.9.183 and 2.9.182): each list format override as a
// list on its list, with the levels and start numbers it overrides.
func readDocLists(table []byte, info fib) docLists {
	le := binary.LittleEndian
	out := docLists{wordLists: wordLists{lists: map[string]*wordList{}, counts: map[string]*wordCount{}, started: map[string]bool{}},
		props: map[string][wordMaxLevels]docLevelProps{}}
	lst := info.span(table, fibPlfLst)
	if len(lst) < 2 {
		return out
	}
	n := int(int16(le.Uint16(lst)))
	if n <= 0 || 2+28*n > len(lst) {
		return out
	}
	levels := map[uint32][wordMaxLevels]wordLevel{}
	at := int(info.fcLcb[2*fibPlfLst] + info.fcLcb[2*fibPlfLst+1])
	for i := range n {
		lstf := lst[2+28*i:]
		lsid := le.Uint32(lstf)
		count := wordMaxLevels
		if lstf[26]&0x01 != 0 {
			count = 1
		}
		var lvls [wordMaxLevels]wordLevel
		var props [wordMaxLevels]docLevelProps
		for k := range count {
			if at >= len(table) {
				break
			}
			lv, pr, size := readLVL(table[at:])
			if size == 0 {
				break
			}
			lvls[k], props[k] = lv, pr
			at += size
		}
		levels[lsid] = lvls
		out.props[strconv.FormatUint(uint64(lsid), 10)] = props
	}
	lfo := info.span(table, fibPlfLfo)
	if len(lfo) < 4 {
		return out
	}
	m := int(int32(le.Uint32(lfo)))
	if m <= 0 || 4+16*m > len(lfo) || m > wordMaxLists {
		return out
	}
	data := 4 + 16*m
	for i := range m {
		rec := lfo[4+16*i:]
		lsid := le.Uint32(rec)
		lvls, ok := levels[lsid]
		if !ok {
			continue
		}
		list := &wordList{abstract: strconv.FormatUint(uint64(lsid), 10), levels: lvls, starts: map[int]int{}}
		overrides := int(rec[12])
		if data+4 <= len(lfo) {
			data += 4
			for range overrides {
				if data+8 > len(lfo) {
					break
				}
				start := int(int32(le.Uint32(lfo[data:])))
				flags := lfo[data+4]
				level := int(flags & 0x0F)
				data += 8
				if level >= wordMaxLevels {
					continue
				}
				if flags&0x10 != 0 {
					list.starts[level] = start
				}
				if flags&0x20 != 0 && data < len(lfo) {
					lv, _, size := readLVL(lfo[data:])
					if size == 0 {
						break
					}
					list.levels[level] = lv
					data += size
				}
			}
		}
		out.lists[strconv.Itoa(i+1)] = list
	}
	return out
}

// listMarker is the number or bullet of a paragraph in list format
// override ilfo at level ilvl, and the CSS its level sets the paragraph
// out with; "" for a paragraph in no list. own are the paragraph's own
// properties, whose indents override the level's.
func (w *wordBin) listMarker(ilfo, ilvl int, own docPara) (string, string) {
	id := strconv.Itoa(ilfo)
	list, ok := w.lists.lists[id]
	if !ok || ilvl < 0 || ilvl >= wordMaxLevels {
		return "", ""
	}
	lv := list.levels[ilvl]
	props := w.lists.props[list.abstract][ilvl]
	var level docPara
	applyPara(&level, props.papx)
	text := wordLevelText(list.levels, ilvl, w.lists.count(id, ilvl))
	hanging := -level.first
	if own.first != 0 {
		hanging = -own.first
	}
	var c docChar
	w.applyChar(&c, c, props.chpx)
	if symbols, ok := symbolfont.Named(c.font); ok {
		text, c.font = symbols.Unicode(text), ""
	}
	return markerBox(text, lv, float64(float64(max(hanging, 0))/twipsPerPixel), c.css(docChar{})), level.css()
}
