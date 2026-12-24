package htmlview

// What a layout holds for each element and piece of text of a document, and
// for each byte of that text, where it holds the most: an element in a table
// of its own, a text of short lines. Text of three bytes to a character holds
// an eighth of that.
const (
	nodeHolds = 3000
	textHolds = 170
)

// LayoutSize is about how many bytes of memory the document's layout holds
// once dropped, rather more than fewer: what a host goes by that keeps several
// documents. The source, the pictures and the tiles are not in it.
func (d *Document) LayoutSize() int {
	tree := d.page.Tree()
	return tree.Live()*nodeHolds + tree.TextBytes()*textHolds
}
