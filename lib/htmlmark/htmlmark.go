// Package htmlmark names the attributes a message made safe to show carries
// for the view that shows it. A sender's own of these names are taken out.
package htmlmark

const (
	// Prefix begins every one of them.
	Prefix = "data-lys-"
	// Quote is on the open details element around the messages quoted at the
	// end of one, for a view that can fold it.
	Quote = Prefix + "quote"
	// Plain is on the element that holds a part of plain text.
	Plain = Prefix + "plain"
)
