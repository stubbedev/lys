package onerender

// Anonymous table boxes (CSS 2.2 section 17.2.1). The box builder gives each
// container its children; for table parts and for containers that hold table
// parts without the right parent, this file wraps and prunes them so a table
// box always holds captions, columns, row groups and rows, a row only cells,
// and a cell content of its own.

func isTableInternal(d Display) bool {
	switch d {
	case DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup, DisplayTableRow,
		DisplayTableCell, DisplayTableColumn, DisplayTableColumnGroup, DisplayTableCaption:
		return true
	}
	return false
}

func isTableRowGroup(d Display) bool {
	return d == DisplayTableRowGroup || d == DisplayTableHeaderGroup || d == DisplayTableFooterGroup
}

// isTableBox reports whether a box is a table wrapper (a table or inline
// table).
func isTableBox(b *Box) bool {
	return b.Kind == BoxBlock && (b.Style.Display == DisplayTable || b.Style.Display == DisplayInlineTable)
}

// tableClass groups displays by the role they play in the box tree: a
// change inside a group keeps the anonymous boxes valid; a change between
// groups rebuilds the parent's children.
func tableClass(d Display) Display {
	if d == DisplayTable || d == DisplayInlineTable || isTableInternal(d) {
		return d
	}
	return DisplayBlock
}

// tableParentKind says what role a container plays for its children.
func tableParentKind(d Display) Display {
	switch {
	case d == DisplayTable || d == DisplayInlineTable:
		return DisplayTable
	case isTableRowGroup(d):
		return DisplayTableRowGroup
	case d == DisplayTableRow, d == DisplayTableColumnGroup, d == DisplayTableColumn:
		return d
	}
	return DisplayBlock
}

// tableDisplay is the display that decides a child's role in a table: only
// block-level boxes carry one (a text box shares its element's style).
func tableDisplay(k *Box) Display {
	if k.Kind != BoxBlock || k.Atomic {
		return DisplayBlock
	}
	return k.Style.Display
}

// needsTableFix reports whether a container's children need the table
// rules.
func needsTableFix(a *Box, kids []*Box) bool {
	if tableParentKind(a.Style.Display) != DisplayBlock {
		return true
	}
	for _, k := range kids {
		if !k.OutOfFlow && isTableInternal(tableDisplay(k)) {
			return true
		}
	}
	return false
}

// fixTableChildren applies the anonymous-box rules to the children of a.
func (p *Page) fixTableChildren(a *Box, kids []*Box) []*Box {
	pk := tableParentKind(a.Style.Display)
	// proper reports whether a child belongs directly in a.
	var proper func(d Display) bool
	var wrap Display // display of the anonymous box that wraps improper children
	switch pk {
	case DisplayTable:
		proper = func(d Display) bool {
			return isTableRowGroup(d) || d == DisplayTableRow || d == DisplayTableCaption ||
				d == DisplayTableColumn || d == DisplayTableColumnGroup
		}
		wrap = DisplayTableRow
	case DisplayTableRowGroup:
		proper = func(d Display) bool { return d == DisplayTableRow }
		wrap = DisplayTableRow
	case DisplayTableRow:
		proper = func(d Display) bool { return d == DisplayTableCell }
		wrap = DisplayTableCell
	case DisplayTableColumnGroup:
		// Only columns take part; anything else makes no box.
		out := kids[:0:0]
		for _, k := range kids {
			if tableDisplay(k) == DisplayTableColumn {
				out = append(out, k)
			}
		}
		return out
	case DisplayTableColumn:
		return nil
	default:
		proper = func(d Display) bool { return !isTableInternal(d) }
		wrap = DisplayTable
	}
	var out []*Box
	var run []*Box
	flush := func() {
		if len(run) == 0 {
			return
		}
		anon := &Box{Kind: BoxBlock, Anonymous: true, Style: anonStyle(a.Style, wrap), Parent: a, built: true}
		for _, r := range run {
			r.Parent = anon
		}
		anon.Children = p.fixTableChildren(anon, run)
		out = append(out, anon)
		run = nil
	}
	for _, k := range kids {
		if k.OutOfFlow && k.Style.Float != FloatNone && pk != DisplayBlock {
			// A float among table parts has no table role: it ends up in an
			// anonymous cell (observed in browsers).
			run = append(run, k)
			continue
		}
		if k.OutOfFlow {
			if len(run) > 0 && pk == DisplayBlock {
				run = append(run, k)
			} else {
				out = append(out, k)
			}
			continue
		}
		if proper(tableDisplay(k)) {
			flush()
			k.Parent = a
			out = append(out, k)
			continue
		}
		run = append(run, k)
	}
	flush()
	return out
}
