package widget

import (
	"slices"
	"strings"
)

// itemContent completes st, the state of an item of a list that selects by
// mode, with what its row says: a row that only lays out parts gives the item
// its name, one that is a control says it itself.
func itemContent(st A11yState, row Widget, mode SelectionMode) A11yState {
	st.Selectable = mode != SelectionNone
	said := Describe(row)
	if !laysOut(said.Role) {
		st.Name = ""
		return st
	}
	st.Name, st.Description, st.Expansion, st.Level = itemName(row, said), said.Description, said.Expansion, said.Level
	return st
}

// laysOut reports whether an item takes the place of its row, one of role: a
// layout or a bare text.
func laysOut(role Role) bool { return role == RoleNone || role == RoleLabel }

func itemName(row Widget, said A11yState) string {
	if said.Name != "" {
		return said.Name
	}
	return labelText(row)
}

// appendItemChildren appends what there is in an item beside its name: the
// parts of row out of the boxes that lay them out, without the texts that the
// name says.
func appendItemChildren(buf []Widget, row Widget) []Widget {
	if !ownVisible(row) {
		return buf
	}
	said := Describe(row)
	if !laysOut(said.Role) {
		return append(buf, row)
	}
	return appendItemParts(buf, row, itemName(row, said))
}

func appendItemParts(buf []Widget, of Widget, name string) []Widget {
	start := len(buf)
	buf = AppendAccessibleChildren(of, buf)
	end := len(buf)
	for i := start; i < end; i++ {
		part := buf[i]
		switch st := Describe(part); {
		case st.Focusable || st.Expansion != ExpansionNone || nodeOf(part).livePoliteness() != 0 || !strings.Contains(name, st.Name):
			buf = append(buf, part)
		case st.Role == RoleNone:
			buf = appendItemParts(buf, part, name)
		case st.Role != RoleLabel && st.Role != RoleImage:
			buf = append(buf, part)
		}
	}
	return slices.Delete(buf, start, end)
}
