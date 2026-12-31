package launcherview

import (
	"strings"

	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Icon is what a row shows beside its text: an IconName or an IconFile,
// each its own widget at px pixels, a file's shown through icons.
type Icon interface {
	widget(px int, icons *widgets.FileIcons) *widget.Icon
}

// IconName is an icon theme name.
type IconName string

// IconFile is an image file's path.
type IconFile string

func (n IconName) widget(px int, _ *widgets.FileIcons) *widget.Icon {
	return widget.NewThemeIconFallback(string(n), px)
}

func (f IconFile) widget(px int, icons *widgets.FileIcons) *widget.Icon {
	return icons.Icon(widgets.FileIcon{Path: string(f), Size: px}, nil)
}

// Row is what one list row shows.
type Row struct {
	Text string
	// Markup reads Text as Pango markup.
	Markup bool
	// Secondary is plain text after Text, smaller and dimmed: what a
	// row says about itself besides its name (a file's folder).
	Secondary string
	// Icon is nil for none.
	Icon Icon
	// Thumbnail is the file whose thumbnail Icon stands for until it is
	// made, "" for none.
	Thumbnail                    string
	Urgent, Active, Unselectable bool
	// Ballot marks a row of a session that takes several, nil otherwise.
	Ballot *string
}

// Ellipsize is where a long row truncates.
type Ellipsize int

// Ellipsize values.
const (
	EllipsizeEnd Ellipsize = iota
	EllipsizeStart
	EllipsizeMiddle
)

// RowDisplay is which columns of a row show, split on what, and where a
// long row truncates.
type RowDisplay struct {
	// Columns are 1-based; nil shows the whole text.
	Columns   []uint32
	Separator string
	Ellipsize Ellipsize
}

// shown keeps the configured columns, joined by a space.
func (d RowDisplay) shown(text string) string {
	if d.Columns == nil {
		return text
	}
	parts := strings.Split(text, d.Separator)
	var kept []string
	for _, c := range d.Columns {
		if i := int(c) - 1; c > 0 && i < len(parts) {
			kept = append(kept, parts[i])
		}
	}
	return strings.Join(kept, " ")
}

func (d RowDisplay) mode() widget.EllipsizeMode {
	switch d.Ellipsize {
	case EllipsizeStart:
		return widget.EllipsizeStart
	case EllipsizeMiddle:
		return widget.EllipsizeMiddle
	case EllipsizeEnd:
	}
	return widget.EllipsizeEnd
}

// RowStyle is what every row in a session is built with.
type RowStyle struct {
	Font      render.Font
	Variants  widget.VariantFunc
	IconPx    int
	ShowIcons bool
	Display   RowDisplay
	// Icons shows an icon file.
	Icons *widgets.FileIcons
}

// RowView is one list row: GTK's listview `row` element (selected rows
// carry :selected) around the .launcher-search-row box. It is the hit
// leaf, so its pointer hook sees every press on it.
type RowView struct {
	*widget.Box
	Content  *widget.Box
	iconSlot *widget.Box
	ballot   *widget.Label
	row      Row
	style    RowStyle
}

// showsRow reports a row like the one the view shows.
func (r *RowView) showsRow(row Row) bool {
	if (row.Ballot == nil) != (r.row.Ballot == nil) || row.Ballot != nil && *row.Ballot != *r.row.Ballot {
		return false
	}
	return r.differsInBallot(row)
}

// differsInBallot reports a row that is the one the view shows but for
// what its ballot says.
func (r *RowView) differsInBallot(row Row) bool {
	was := r.row
	was.Ballot, row.Ballot = nil, nil
	return was == row
}

// become has the view show row where only its ballot differs, and reports
// whether it does.
func (r *RowView) become(row Row) bool {
	if (row.Ballot == nil) != (r.ballot == nil) || !r.differsInBallot(row) {
		return false
	}
	r.row = row
	if r.ballot != nil {
		r.ballot.SetText(*row.Ballot)
	}
	return true
}

func (r *RowView) setSelected(on bool) {
	r.SetState(widget.StateSelected, on)
	r.Content.SetState(widget.StateSelected, on)
}

// HitTest makes the row the leaf the pointer lands on.
func (r *RowView) HitTest(p widget.Point) widget.Widget { return r.HitLeaf(r, p) }

// The ballots a row taken among several shows, marked or not, unless
// the session names its own.
const (
	BallotMarked   = "☑ "
	BallotUnmarked = "☐ "
)

// NewBallot is the label showing ballot on a row, in font.
func NewBallot(font render.Font, ballot string) *widget.Label {
	b := widget.NewLabel(widget.TextFace{Font: font, Px: FontPx()}, ballot, 0)
	b.AddClass("launcher-row-ballot")
	return b
}

// NewRow builds row as the list shows it, selected or not.
func NewRow(row Row, selected bool, st RowStyle) *RowView {
	content := NewRowBox()
	for _, flag := range []struct {
		on    bool
		class string
	}{{row.Urgent, "urgent"}, {row.Active, "active"}, {row.Unselectable, "nonselectable"}} {
		if flag.on {
			content.AddClass(flag.class)
		}
	}
	r := &RowView{Box: widget.NewBox(widget.Row, 0, 0), Content: content, iconSlot: widget.NewBox(widget.Row, 0, 0), row: row, style: st}
	if row.Ballot != nil {
		r.ballot = NewBallot(st.Font, *row.Ballot)
		content.Append(r.ballot, false)
	}
	if st.ShowIcons {
		if row.Icon != nil {
			r.iconSlot.Append(iconWidget(row.Icon, st.IconPx, st.Icons), false)
		}
		content.Append(r.iconSlot, false)
	}
	if row.Secondary == "" {
		content.Append(rowLabel(row, st), true)
	} else {
		content.AppendAligned(rowLabel(row, st), false, widget.AlignCenter)
		content.AppendAligned(secondaryLabel(row.Secondary, st), true, widget.AlignCenter)
	}
	r.SetElement("row")
	r.setSelected(selected)
	r.Append(content, true)
	return r
}

// ShowIcon replaces the row's icon, as when a thumbnail lands.
func (r *RowView) ShowIcon(icon Icon) {
	r.iconSlot.Clear()
	r.iconSlot.Append(iconWidget(icon, r.style.IconPx, r.style.Icons), false)
}

func rowLabel(row Row, st RowStyle) widget.Widget {
	shown := st.Display.shown(row.Text)
	if !row.Markup {
		l := widget.NewLabel(widget.TextFace{Font: st.Font, Px: FontPx()}, shown, 0)
		l.SetEllipsize(st.Display.mode())
		l.AddClass("launcher-row-label")
		return l
	}
	markup, ok := pango.Translate(shown)
	if !ok {
		markup = pango.Escape(shown)
	}
	rl := widget.NewRichLabel(widget.TextFace{Font: st.Font, Px: FontPx()}, markup, 0)
	rl.SetVariants(st.Variants)
	rl.SetEllipsize(st.Display.mode())
	rl.AddClass("launcher-row-label")
	return rl
}

func secondaryLabel(text string, st RowStyle) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: st.Font, Px: SmallPx()}, text, 0)
	l.SetEllipsize(st.Display.mode())
	l.AddClass("launcher-row-secondary", css.DimLabel)
	return l
}

// iconWidget is the icon a row shows: a theme name, or a file decoded off
// the loop.
func iconWidget(icon Icon, px int, icons *widgets.FileIcons) *widget.Icon {
	w := icon.widget(px, icons)
	w.AddClass("launcher-row-icon")
	return w
}
