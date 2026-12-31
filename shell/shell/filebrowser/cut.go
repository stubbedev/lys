package filebrowser

// cutClass marks a file cut and not yet pasted.
const cutClass = "cut"

// SetCut shows the files at paths as cut, and no others.
func (c *Browser) SetCut(paths []string) {
	if len(paths) == 0 && len(c.cut) == 0 {
		return
	}
	was := c.cut
	c.cut = make(map[string]struct{}, len(paths))
	for _, p := range paths {
		c.cut[p] = struct{}{}
	}
	if c.active {
		c.rowsChanged(func(e Entry) bool {
			_, before := was[e.Path]
			_, now := c.cut[e.Path]
			return before != now
		})
	}
}

func (c *Browser) markCut(row interface{ AddClass(...string) }, e Entry) {
	if _, cut := c.cut[e.Path]; cut {
		row.AddClass(cutClass)
	}
}
