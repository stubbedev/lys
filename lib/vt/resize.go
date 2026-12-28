package vt

// Resize makes the terminal size across and down. A line of the main
// screen that went on past its end is broken anew for the width; the
// alternate screen, whose program draws it again, keeps what still fits.
func (t *Terminal) Resize(size Size) {
	size = size.clamped()
	was := t.size
	if size == was {
		return
	}
	t.size = size
	t.top, t.bottom = 0, size.Rows
	t.tabs = t.tabs[:min(len(t.tabs), size.Columns)]
	t.setTabs()
	if t.alternate {
		cursors := []*cursor{&t.otherCursor, &t.otherSaved}
		t.other = t.resizeMain(t.other, was, cursors)
		t.lines = fitLines(t.lines, size)
	} else {
		t.lines = t.resizeMain(t.lines, was, []*cursor{&t.cursor, &t.saved})
		if t.other != nil {
			t.other = fitLines(t.other, size)
		}
	}
	t.cursor.x, t.cursor.y = min(t.cursor.x, size.Columns-1), min(t.cursor.y, size.Rows-1)
	t.cursor.full = false
	t.scrolled = 0
	t.allChanged = true
	if size.Columns != was.Columns {
		t.epoch++
	}
}

// fitLines is lines cut or filled up to size.
func fitLines(lines []Line, size Size) []Line {
	out := make([]Line, size.Rows)
	for y := range out {
		out[y] = Line{Cells: make([]Cell, size.Columns)}
		if y < len(lines) {
			copy(out[y].Cells, lines[y].Cells)
			if last := &out[y].Cells[size.Columns-1]; last.Kind == Wide {
				*last = Cell{}
			}
		}
	}
	return out
}

// resizeMain is the main screen's lines at the terminal's size, the
// lines that stand above it left in the history and the cursors moved
// with the text they stand in. The first cursor stays on the screen.
func (t *Terminal) resizeMain(lines []Line, was Size, cursors []*cursor) []Line {
	held := len(t.history)
	for _, c := range cursors {
		c.y += held
	}
	last := len(lines)
	for last > 0 && held+last-1 > cursors[0].y && len(lines[last-1].trimmed().Cells) == 0 {
		last--
	}
	all := append(t.history, lines[:last]...)
	if t.size.Columns != was.Columns {
		all = t.reflow(all, was.Columns, cursors)
	}
	top := min(max(len(all)-t.size.Rows, 0), cursors[0].y)
	for _, c := range cursors {
		c.y = min(max(c.y-top, 0), t.size.Rows-1)
		c.x = min(c.x, t.size.Columns-1)
		c.full = false
	}
	screen := fitLines(nil, t.size)
	for y := range screen {
		if top+y < len(all) {
			copy(screen[y].Cells, all[top+y].Cells)
			screen[y].Wrapped = all[top+y].Wrapped
		}
	}
	t.history = make([]Line, top, top+t.size.Rows)
	for i := range t.history {
		t.history[i] = all[i].trimmed()
	}
	if t.config.History == 0 {
		t.history = nil
	}
	t.trimHistory()
	return screen
}

// reflow is lines, written was columns wide, broken anew for the
// terminal's width.
func (t *Terminal) reflow(lines []Line, was int, cursors []*cursor) []Line {
	out := make([]Line, 0, len(lines))
	moved := make([]bool, len(cursors))
	var text []Cell
	for from := 0; from < len(lines); {
		to := from
		text = text[:0]
		type mark struct{ cursor, at int }
		var marks []mark
		for {
			for i, c := range cursors {
				if !moved[i] && c.y == to {
					moved[i] = true
					at := len(text) + c.x
					if c.full {
						at++
					}
					marks = append(marks, mark{i, at})
				}
			}
			l := lines[to]
			text = append(text, l.Cells...)
			to++
			if !l.Wrapped || to == len(lines) {
				break
			}
			for range was - len(l.Cells) {
				text = append(text, Cell{})
			}
			if text[len(text)-1].Kind == Gap {
				text = text[:len(text)-1]
			}
		}
		n := len(Line{Cells: text}.trimmed().Cells)
		for _, m := range marks {
			if m.cursor == 0 {
				n = max(n, min(m.at, len(text)))
			}
		}
		first := len(out)
		starts := t.breakLine(&out, text[:n])
		for _, m := range marks {
			at := min(m.at, n)
			row := len(starts) - 1
			for row > 0 && starts[row] > at {
				row--
			}
			c := cursors[m.cursor]
			c.y, c.x = first+row, at-starts[row]
		}
		from = to
	}
	for i, c := range cursors {
		if !moved[i] {
			c.y = len(out)
		}
	}
	return out
}

// breakLine appends text to out as lines of the terminal's width and
// returns where in text each begins.
func (t *Terminal) breakLine(out *[]Line, text []Cell) (starts []int) {
	for from := 0; ; {
		starts = append(starts, from)
		to := min(from+t.size.Columns, len(text))
		if to < len(text) && text[to].Kind == Tail {
			to--
		}
		wraps := to < len(text)
		cells := make([]Cell, to-from, t.size.Columns)
		copy(cells, text[from:to])
		if wraps && len(cells) < t.size.Columns {
			cells = append(cells, Cell{Kind: Gap})
		}
		*out = append(*out, Line{Cells: cells, Wrapped: wraps})
		if from = to; from >= len(text) {
			return starts
		}
	}
}
