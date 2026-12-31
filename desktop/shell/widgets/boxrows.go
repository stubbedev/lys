package widgets

import (
	"reflect"

	"github.com/stubbedev/lys/ui/widget"
)

// BoxRows are the rows of a box that are given anew whenever they may have
// changed, as widget.KeyedRows are those of a list: a row is a value and keeps
// its widget for as long as its key has an equal one.
type BoxRows[R any, K comparable] struct {
	box  *widget.Box
	key  func(R) K
	row  func(R) widget.Widget
	held map[K]boxRow[R]
}

type boxRow[R any] struct {
	of     R
	widget widget.Widget
}

// NewBoxRows are the rows of box, which has no others: no two have the same key,
// and row shows one, which follows from the row alone.
func NewBoxRows[R any, K comparable](box *widget.Box, key func(R) K, row func(R) widget.Widget) *BoxRows[R, K] {
	return &BoxRows[R, K]{box: box, key: key, row: row}
}

// Become has the box hold rows, in order; those equal to the last cost nothing.
func (b *BoxRows[R, K]) Become(rows []R) {
	held, children := make(map[K]boxRow[R], len(rows)), make([]widget.Widget, len(rows))
	for i, r := range rows {
		k := b.key(r)
		is, there := b.held[k]
		if !there || !reflect.DeepEqual(&is.of, &rows[i]) {
			is = boxRow[R]{of: r, widget: b.row(r)}
		}
		held[k], children[i] = is, is.widget
	}
	b.held = held
	b.box.SetChildren(children...)
}
