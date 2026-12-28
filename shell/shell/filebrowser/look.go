package filebrowser

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/shell/internal/statefile"
)

// The bounds of what a look keeps in pixels, and the sides of the grid's
// icons, from the smallest to the largest.
const (
	defaultSidebarW = 200
	minSidebarW     = 120
	defaultPreviewW = 240
	minPreviewW     = 160
	maxPaneW        = 1200
)

var gridIcons = [...]int{32, 48, 64, 96, 128}

const defaultGridIcon = 48

// Look is how the browsers sharing it show files: the sort and layout the
// next browse opens with, hidden files, the size of the grid's icons, the
// preview pane, and the widths of the panes and the columns. It outlives
// the browses and, with a file, restarts. It is used on the loop.
type Look struct {
	file            statefile.File
	view            view
	hidden, preview bool
	icon            int
	sidebarW        int
	previewW        int
	// columns are the size, modified and kind widths.
	columns [3]int
}

// LoadLook is the look kept in the file at path, the default one while
// there is none; "" keeps it in memory.
func LoadLook(path string) *Look {
	l := parseLook("")
	if path != "" {
		if b, err := os.ReadFile(path); err == nil { //nolint:gosec // the state file the host names
			l = parseLook(string(b))
		}
	}
	l.file.Path = path
	return l
}

// Path is the file the look is kept in, "" for none.
func (l *Look) Path() string { return l.file.Path }

// Wait waits for the writes of the look under way.
func (l *Look) Wait() { l.file.Wait() }

func (l *Look) save() { l.file.Write([]byte(l.String())) }

// The names of what follows the view in a look's file.
const (
	lookHidden  = "hidden"
	lookPreview = "preview"
	lookIcon    = "icon-size"
	lookSidebar = "sidebar"
	lookPane    = "preview-width"
	lookColumns = "columns"
)

// parseLook reads "<sort> <asc|desc> <list|grid>" and what follows in any
// order: "hidden", "preview", and "icon-size", "sidebar", "preview-width" and
// "columns" with their pixels. What is missing or unreadable is the default.
func parseLook(text string) *Look {
	l := &Look{view: parseView(text), icon: defaultGridIcon, sidebarW: defaultSidebarW, previewW: defaultPreviewW, columns: defaultColumns}
	for token := range strings.FieldsSeq(text) {
		name, value, _ := strings.Cut(token, "=")
		switch name {
		case lookHidden:
			l.hidden = true
		case lookPreview:
			l.preview = true
		case lookIcon:
			if px, err := strconv.Atoi(value); err == nil && slices.Contains(gridIcons[:], px) {
				l.icon = px
			}
		case lookSidebar:
			l.sidebarW = pixels(value, l.sidebarW, minSidebarW, maxPaneW)
		case lookPane:
			l.previewW = pixels(value, l.previewW, minPreviewW, maxPaneW)
		case lookColumns:
			for i, w := range strings.SplitN(value, ",", len(l.columns)) {
				l.columns[i] = pixels(w, l.columns[i], minColumnW, maxColumnW)
			}
		}
	}
	return l
}

// pixels reads a width between lo and hi, else it is what was.
func pixels(text string, was, lo, hi int) int {
	n, err := strconv.Atoi(text)
	if err != nil || n < lo || n > hi {
		return was
	}
	return n
}

// String is the form parseLook reads.
func (l *Look) String() string {
	out := []string{l.view.String()}
	if l.hidden {
		out = append(out, lookHidden)
	}
	if l.preview {
		out = append(out, lookPreview)
	}
	for _, kept := range []struct {
		name       string
		px, before int
	}{{lookIcon, l.icon, defaultGridIcon}, {lookSidebar, l.sidebarW, defaultSidebarW}, {lookPane, l.previewW, defaultPreviewW}} {
		if kept.px != kept.before {
			out = append(out, fmt.Sprintf("%s=%d", kept.name, kept.px))
		}
	}
	if l.columns != defaultColumns {
		out = append(out, fmt.Sprintf("%s=%d,%d,%d", lookColumns, l.columns[0], l.columns[1], l.columns[2]))
	}
	return strings.Join(out, " ") + "\n"
}

// SyncLook shows the browse as its look stands now, which another browser
// sharing it may have changed since: the host calls it as the browser comes
// into sight.
func (c *Browser) SyncLook() {
	if !c.active {
		return
	}
	u, l := c.ui, c.look
	u.body.SetPosition(l.sidebarW)
	u.panes.SetEndSize(l.previewW)
	if u.colHeader.widths != l.columns {
		u.colHeader.setWidths(l.columns)
		u.list.Refresh()
	}
	if u.previewToggle.Active() != l.preview {
		u.previewToggle.SetActive(l.preview)
	}
	if c.s.hidden != l.hidden {
		c.applyHidden()
	}
	if u.iconPx != l.icon {
		c.sizeIcons()
	}
}

// Zoom steps the grid's icons through their sizes, up for a positive by and
// down for a negative one, stopping at the ends.
func (c *Browser) Zoom(by int) {
	at := slices.Index(gridIcons[:], c.look.icon)
	c.setIcon(gridIcons[min(max(at+by, 0), len(gridIcons)-1)])
}

// ResetZoom gives the grid's icons their usual size.
func (c *Browser) ResetZoom() { c.setIcon(defaultGridIcon) }

func (c *Browser) setIcon(px int) {
	if px == c.look.icon {
		return
	}
	c.look.icon = px
	c.look.save()
	c.sizeIcons()
}

// sizeIcons lays the grid out for the look's icons, what it shows and
// selects staying.
func (c *Browser) sizeIcons() {
	c.ui.iconPx = c.look.icon
	c.ui.grid.SetCellSize(gridCell(c.look.icon))
	c.ui.grid.Refresh()
}

// gridCell is the size of a grid cell around an icon px pixels a side: room
// beside it for a name, and under it for two lines of one.
func gridCell(px int) (w, h int) { return px + 64, px + 56 }
