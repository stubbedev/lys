// Package doubleclick decides when two presses make a double click, so
// that a window's titlebar answers as the widgets inside it do.
package doubleclick

import "time"

// Interval is how soon the second press must follow the first.
const Interval = 400 * time.Millisecond

// Pairs reports whether a press at second follows one at first closely
// enough, both on the same clock.
func Pairs(first, second time.Duration) bool {
	gap := second - first
	return gap >= 0 && gap < Interval
}
