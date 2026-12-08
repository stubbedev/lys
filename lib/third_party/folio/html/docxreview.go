package html

import (
	"strconv"
	"strings"
)

// reviewColors are the colours Word marks each reviewer's changes and
// comments with, by the order the reviewers first appear.
var reviewColors = []string{"#b5082e", "#2e97d3", "#84a35b", "#e25d1d", "#7a57ab", "#c27ba0", "#3b7a57", "#8a6d3b"}

// reviewMoveColor is the colour of moved text, whoever moved it.
const reviewMoveColor = "#2e7d32"

// commentPane is how much wider a page is laid out when its document has
// comments, the pane on its right their balloons lie in, in CSS pixels.
const commentPane = 240

// commentPrefix starts the id of the element a comment's balloon lies
// beside.
const commentPrefix = "lys-comment-"

// review is what a document's review marks need: its comments by id,
// each reviewer's colour by name, the comments whose ranges are open
// where the writing is, those whose balloon has no anchor yet and those
// whose balloon is pinned, and how deep in deleted text the writing is.
type review struct {
	comments map[string]*xnode
	authors  map[string]int
	open     []string
	unplaced []string
	pinned   map[string]bool
	deleting int
}

// readComments reads the document's comments (word/comments.xml).
func (c *docx) readComments() {
	c.review.comments, c.review.authors, c.review.pinned = map[string]*xnode{}, map[string]int{}, map[string]bool{}
	root, err := c.o.part("word/comments.xml")
	if err != nil {
		return
	}
	for _, n := range root.all("comment") {
		if id := n.at("id"); id != "" {
			c.review.comments[id] = n
		}
	}
}

// authorColor is the colour of a reviewer's marks.
func (c *docx) authorColor(author string) string { return reviewerColor(c.review.authors, author) }

// reviewerColor is the colour of a reviewer's marks, each reviewer
// taking the next colour as they first appear in authors.
func reviewerColor(authors map[string]int, author string) string {
	i, ok := authors[author]
	if !ok {
		i = len(authors)
		authors[author] = i
	}
	return reviewColors[i%len(reviewColors)]
}

// balloonPin is the pin of a comment's balloon beside the element of id
// anchor, in the comment pane right of page o, 8 pixels in from either
// side with its padding and border: author's name and the comment's
// text, in a box of col; head opens the part it is written as.
func balloonPin(head, author, col, text, anchor string, o LayoutOptions) pin {
	_, _, w, _ := o.box()
	x := float64(w) + float64(o.Margins[1]) - commentPane + 8
	markup := head + `<div class="balloon" style="position:absolute;left:` + px(round2(x)) + `px;top:0;width:` + px(commentPane-30) +
		`px;border:1px solid ` + col + `;background-color:` + tint(col) + `"><p class="balloon-author" style="color:` + col + `">` +
		esc(author) + `</p>` + text + `</div></body></html>`
	return pin{fragment: anchor, markup: markup, follow: true, stack: true}
}

// revision writes tracked changes' runs as Word shows them with all
// markup: inserted text underlined, deleted text struck through, in
// their author's colour; moved text so, in green.
func (c *docx) revision(k *xnode, depth int) {
	col := c.authorColor(k.at("author"))
	decoration := "underline"
	switch k.name {
	case "del", "moveFrom":
		decoration = "line-through"
		c.review.deleting++
		defer func() { c.review.deleting-- }()
	}
	if k.name == "moveFrom" || k.name == "moveTo" {
		col = reviewMoveColor
	}
	c.body.WriteString(`<span class="rev-` + k.name + `" style="color:` + col + ";text-decoration:" + decoration + `">`)
	c.runs(k, depth+1)
	c.body.WriteString("</span>")
}

// changed reports tracked changes in a paragraph's runs, which a change
// bar marks in its margin.
func changed(p *xnode, depth int) bool {
	if depth > ooxmlMaxDepth {
		return false
	}
	for _, k := range p.kids {
		switch k.name {
		case "pPr", "txbxContent":
		case "ins", "del", "moveFrom", "moveTo":
			return true
		default:
			if changed(k, depth+1) {
				return true
			}
		}
	}
	return false
}

// changeBar is the box that draws a change bar in the left margin beside
// a changed paragraph, and its end.
var changeBar = [2]string{`<div class="change-bar">`, `</div>`}

// commentStart opens a comment's range: its runs are highlighted, and
// its balloon lies beside the first of them.
func (c *docx) commentStart(id string) {
	if _, ok := c.review.comments[id]; !ok || c.running {
		return
	}
	c.review.open = append(c.review.open, id)
	c.review.unplaced = append(c.review.unplaced, id)
}

// commentEnd closes a comment's range.
func (c *docx) commentEnd(id string) {
	for i, v := range c.review.open {
		if v == id {
			c.review.open = append(c.review.open[:i], c.review.open[i+1:]...)
			return
		}
	}
}

// commentMark is the highlight of a run in open comment ranges, in the
// colour of the latest one's author, and the ids its balloons lie
// beside; "" for a run in none.
func (c *docx) commentMark() (string, string) {
	if len(c.review.open) == 0 {
		return "", ""
	}
	last := c.review.comments[c.review.open[len(c.review.open)-1]]
	rules := "background-color:" + tint(c.authorColor(last.at("author")))
	anchor := ""
	if len(c.review.unplaced) > 0 {
		ids := c.review.unplaced
		c.review.unplaced = nil
		anchor = commentPrefix + ids[0]
		for _, id := range ids {
			c.balloon(id, anchor)
		}
	}
	return rules, anchor
}

// commentReference anchors a comment's balloon where it is referenced,
// when no run of its range has.
func (c *docx) commentReference(id string) string {
	if _, ok := c.review.comments[id]; !ok || c.running {
		return ""
	}
	for i, v := range c.review.unplaced {
		if v == id {
			c.review.unplaced = append(c.review.unplaced[:i], c.review.unplaced[i+1:]...)
			break
		}
	}
	if c.review.pinned[id] {
		return ""
	}
	anchor := commentPrefix + id
	c.balloon(id, anchor)
	return `<a id="` + anchor + `"></a>`
}

// balloon pins a comment's balloon beside the element of id anchor: in
// the comment pane right of the page, 8 pixels in from either side with
// its padding and border, its author's name and its
// paragraphs in a box of its author's colour, below the balloon before
// it where they would overlap.
func (c *docx) balloon(id, anchor string) {
	c.review.pinned[id] = true
	n := c.review.comments[id]
	col := c.authorColor(n.at("author"))
	open := c.review.open
	c.review.open = nil
	text := c.capture(func() { c.block(n, 1) })
	c.review.open = open
	c.pins = append(c.pins, balloonPin(c.head(), n.at("author"), col, text, anchor, c.page))
}

// tint is a colour mixed four parts in five with white, the background a
// reviewer's highlights and balloons are drawn on.
func tint(col string) string {
	n, err := strconv.ParseUint(strings.TrimPrefix(col, "#"), 16, 32)
	if err != nil {
		return col
	}
	mix := func(v uint64) uint64 { return v + (255-v)*4/5 }
	r, g, b := mix(n>>16&0xff), mix(n>>8&0xff), mix(n&0xff)
	return "#" + strconv.FormatUint(1<<24|r<<16|g<<8|b, 16)[1:]
}

// reviewSheet styles review marks: change bars in the left margin, and
// balloons.
const reviewSheet = ".change-bar{border-left:1px solid #000000;margin-left:-13px;padding-left:12px}\n" +
	".balloon{padding:4px 6px;font-size:10px}\n.balloon p{margin:0}\n.balloon-author{font-weight:bold}\n"
