// Accessibility semantics for the widget tree: semantic roles plus a
// state snapshot that assistive technology can consume. This is the
// plain-Go layer only - how it reaches a screen reader is recorded in
// docs/ui/a11y.md.
package widget

import (
	"slices"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
)

// Role classifies a widget for assistive technology. The names follow
// the AT-SPI roles an out-of-process bridge would translate to, so
// callers can switch on them without lys-ui gaining a dbus dependency.
type Role uint8

// Semantic roles. RoleNone is zero: layout containers, spacers, and
// unclassified leaves; the rest name the interactive and text widgets,
// translated to their AT-SPI names by String.
const (
	RoleNone Role = iota
	RoleButton
	RoleLabel
	RoleEntry
	RoleTextArea
	RoleSlider
	RoleSwitch
	RoleCheckBox
	RoleProgressBar
	RoleLevelBar
	RoleScrollArea
	RoleList
	RoleMenu
	RoleTabList
	RoleComboBox
	RoleSplitter
	RoleCalendar
	RoleColorChooser
	RoleScrollBar
	// RoleToggleButton is a button that stays pressed (GTK's
	// toggle-button role); A11yState.Pressed carries its state.
	RoleToggleButton
	// RoleAlert is an inline callout assistive technology announces
	// (an Alert).
	RoleAlert
	// RoleChart is a chart, named by a summary of its data.
	RoleChart
	// RoleRadio is one choice of a group that checks at most one (a
	// radio button); A11yState.Checked carries its state.
	RoleRadio
	// RoleImage is a picture that shows content, named by what it shows.
	RoleImage
	// RoleDocument is a document read in place, its headings,
	// paragraphs and lists its accessible children.
	RoleDocument
	// RoleHeading is a heading of a document; A11yState.Level carries
	// its level.
	RoleHeading
	// RoleParagraph is a paragraph of a document.
	RoleParagraph
	// RoleListItem is an item of a RoleList.
	RoleListItem
	// RoleOption is a choice of a pick list (a Dropdown's, a Combobox's);
	// A11yState.Selected is whether the list's keys act on it.
	RoleOption
	// RoleMenuItem, RoleCheckMenuItem and RoleRadioMenuItem are the
	// entries of a RoleMenu.
	RoleMenuItem
	RoleCheckMenuItem
	RoleRadioMenuItem
	// RoleSeparator is a rule between groups of entries or content.
	RoleSeparator
	// RolePasswordText is a masked Entry as assistive technology reads
	// it: a password field whose text is the mask. The entry's own Role
	// stays RoleEntry; only its accessible state carries this one.
	RolePasswordText
	// RoleTerminal is a terminal: the text on its screen, and the
	// cursor in it.
	RoleTerminal
	// RoleFrame is a window, named by its title.
	RoleFrame
)

// String returns the lowercase role name.
func (r Role) String() string {
	switch r {
	case RoleButton:
		return "button"
	case RoleLabel:
		return "label"
	case RoleEntry:
		return "entry"
	case RoleTextArea:
		return "text-area"
	case RoleSlider:
		return "slider"
	case RoleSwitch:
		return "switch"
	case RoleCheckBox:
		return "check-box"
	case RoleProgressBar:
		return "progress-bar"
	case RoleLevelBar:
		return "level-bar"
	case RoleScrollArea:
		return "scroll-area"
	case RoleList:
		return "list"
	case RoleMenu:
		return "menu"
	case RoleTabList:
		return "tab-list"
	case RoleComboBox:
		return "combo-box"
	case RoleSplitter:
		return "splitter"
	case RoleCalendar:
		return "calendar"
	case RoleColorChooser:
		return "color-chooser"
	case RoleScrollBar:
		return "scroll-bar"
	case RoleToggleButton:
		return "toggle-button"
	case RoleAlert:
		return "alert"
	case RoleChart:
		return "chart"
	case RoleRadio:
		return "radio-button"
	case RoleImage:
		return "image"
	case RoleDocument:
		return "document"
	case RoleHeading:
		return "heading"
	case RoleParagraph:
		return "paragraph"
	case RoleListItem:
		return "list-item"
	case RoleOption:
		return "option"
	case RoleMenuItem:
		return "menu-item"
	case RoleCheckMenuItem:
		return "check-menu-item"
	case RoleRadioMenuItem:
		return "radio-menu-item"
	case RoleSeparator:
		return "separator"
	case RoleTerminal:
		return "terminal"
	case RolePasswordText:
		return "password-text"
	case RoleFrame:
		return "frame"
	default:
		return "none"
	}
}

// SetAccessibleName names the widget for assistive technology, over
// its tooltip and the name its content gives it: an icon button's
// "Close", a page link's "Go to page 3". Empty restores those.
func (n *node) SetAccessibleName(name string) {
	if n.accName == name {
		return
	}
	n.accName = name
	MarkA11yChanged()
}

// a11yWatches holds the channels WatchA11y handed out, nil while there
// is none: a mark in an application no assistive technology reads costs
// the load of it.
var (
	a11yWatches   atomic.Pointer[[]chan struct{}]
	a11yWatchesMu sync.Mutex
)

// WatchA11y returns a channel that holds one value once what an
// assistive technology reads may have changed since the channel was last
// received from: on any damage but an animation's frame, on a widget
// placed anew, on the focus moving, and on the changes that paint
// nothing. A burst of marks is one value. stop ends the watch. Safe from
// any goroutine.
func WatchA11y() (changed <-chan struct{}, stop func()) {
	c := make(chan struct{}, 1)
	setA11yWatches(func(ws []chan struct{}) []chan struct{} { return append(ws, c) })
	return c, sync.OnceFunc(func() {
		setA11yWatches(func(ws []chan struct{}) []chan struct{} {
			return slices.DeleteFunc(ws, func(o chan struct{}) bool { return o == c })
		})
	})
}

func setA11yWatches(change func([]chan struct{}) []chan struct{}) {
	a11yWatchesMu.Lock()
	defer a11yWatchesMu.Unlock()
	var ws []chan struct{}
	if held := a11yWatches.Load(); held != nil {
		ws = slices.Clone(*held)
	}
	if ws = change(ws); len(ws) == 0 {
		a11yWatches.Store(nil)
		return
	}
	a11yWatches.Store(&ws)
}

// MarkA11yChanged tells the watches of WatchA11y that what an assistive
// technology reads may have changed, without owing a frame: an
// accessible name, or a window coming or going. Damage that may change
// it marks it by itself. Safe from any goroutine.
func MarkA11yChanged() {
	if ws := a11yWatches.Load(); ws != nil {
		wakeA11yWatches(*ws)
	}
}

func wakeA11yWatches(ws []chan struct{}) {
	for _, c := range ws {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// SetAccessibleExpansion makes the widget a disclosure trigger for
// assistive technology, reporting whether the content it shows and
// hides shows; ExpansionNone makes it an ordinary widget again.
func (n *node) SetAccessibleExpansion(x Expansion) {
	if n.expansion() == x {
		return
	}
	n.setExpansion(x)
	MarkA11yChanged()
}

// AccessibleName returns the name SetAccessibleName set.
func (n *node) AccessibleName() string { return n.accName }

// Roleer is implemented by widgets carrying a semantic role.
type Roleer interface {
	// Role returns the widget's semantic role.
	Role() Role
}

// RoleOf returns w's role, or RoleNone when w is nil or carries none
// (plain containers and third-party Widget implementations).
func RoleOf(w Widget) Role {
	if r, ok := w.(Roleer); ok {
		return r.Role()
	}
	return RoleNone
}

// AccessibleLeveler is a widget with a level assistive technology
// reads: a heading's, 1 to 6.
type AccessibleLeveler interface {
	AccessibleLevel() int
}

// AccessibleItem is an item of a list that knows its place in it: which one it
// is, from 1 on, and how many there are.
type AccessibleItem interface {
	AccessibleItem() (position, of int)
}

// AccessibleParent is a widget whose children, as assistive technology
// reads them, are not the children of its tree: a view that paints its
// content itself and stands up the structure it shows (a document's
// lists and items) for assistive technology alone, a menu its rows.
type AccessibleParent interface {
	// AppendAccessibleChildren appends those children to buf.
	AppendAccessibleChildren(buf []Widget) []Widget
}

// AppendAccessibleChildren appends w's children as assistive technology
// reads them to buf: those it stands up for it, else its children in the
// tree that are not hidden, without copying them first where the container
// can append them itself.
func AppendAccessibleChildren(w Widget, buf []Widget) []Widget {
	if p, ok := w.(AccessibleParent); ok {
		return p.AppendAccessibleChildren(buf)
	}
	had := len(buf)
	buf = appendKids(w, buf)
	shown := slices.DeleteFunc(buf[had:], func(kid Widget) bool { return !ownVisible(kid) })
	return buf[:had+len(shown)]
}

// AccessibleActivator is a widget that assistive technology activates,
// although a click on the widget itself does nothing: a combobox around an
// entry, which opens from the chevron inside it.
type AccessibleActivator interface {
	AccessibleActivate()
}

// AccessibleFocuser is a widget that keeps the keyboard for its entries
// and shows which of them its keys act on: a menu's highlighted row, a
// pick list's.
type AccessibleFocuser interface {
	// AccessibleFocus is that entry, or the widget itself or nil while its
	// keys act on none.
	AccessibleFocus() Widget
}

// AccessibleFocusOf is what assistive technology reads as focused while
// w holds the keyboard: the entry w shows its keys act on, else w.
func AccessibleFocusOf(w Widget) Widget {
	if f, ok := w.(AccessibleFocuser); ok {
		if entry := f.AccessibleFocus(); entry != nil {
			return entry
		}
	}
	return w
}

// Expansion is what a disclosure trigger reports of the content it
// shows and hides: ExpansionNone for a widget that discloses nothing.
type Expansion uint8

// The expansions.
const (
	ExpansionNone Expansion = iota
	ExpansionCollapsed
	ExpansionExpanded
)

// ExpansionOf is a disclosure trigger's expansion while its content
// shows (open) or not.
func ExpansionOf(open bool) Expansion {
	if open {
		return ExpansionExpanded
	}
	return ExpansionCollapsed
}

// A11yState is a point-in-time snapshot of what assistive technology
// needs about one widget: role, name, current value, text contents
// with caret and selection, and state flags.
type A11yState struct {
	Role Role
	// Name is the accessible name: SetAccessibleName's when set, else
	// the tooltip text, else the visible label text for labeled
	// controls.
	Name string
	// Description is what assistive technology reads after the name:
	// a control's current value or state in words.
	Description string
	// Text is the current contents for text-bearing roles.
	Text string
	// Caret is the text cursor as a rune offset into Text.
	Caret int
	// SelStart and SelEnd bound the selected rune range; HasSelection
	// reports whether one is active.
	SelStart, SelEnd int
	HasSelection     bool
	// Checked is the Switch, CheckButton and radio state, and whether an
	// option is one its dropdown or combobox holds.
	Checked bool
	// Pressed is a ToggleButton's active state.
	Pressed bool
	// Selected is whether the widget is of the selection it can be in, as
	// a list's rows, and whether a pick list's keys act on the option;
	// Selectable is whether it is an item that can be.
	Selected, Selectable bool
	// Position is which of a list's items one is, from 1 on, and SetSize
	// how many the list has, those off screen too; 0 for anything else.
	Position, SetSize int
	// Expansion is a disclosure trigger's state.
	Expansion Expansion
	// Level is a heading's level, 1 to 6; 0 for anything else.
	Level int
	// Min, Max, and Value carry the ranged roles (slider, progress
	// bar); Step is the keyboard increment (slider only, 0 when the
	// slider divides the range itself).
	Min, Max, Value, Step float64
	// Editable reports whether the text can be changed by the user:
	// false for a read-only field, and for a disabled one — the same
	// contract the widget input paths enforce.
	Editable bool
	// Enabled reports whether the widget accepts input at all, folding
	// its ancestors in (widget.IsEnabled): a widget inside a disabled
	// container reports false, exactly as input treats it.
	Enabled bool
	// Multiline distinguishes text areas from single-line entries.
	Multiline bool
	// Focusable reports whether focus can land on the widget, by Tab,
	// a click, SetFocus or an assistive technology: an enabled, rendered
	// KeyActionHandler.
	Focusable bool
	// TabStop reports whether Tab traversal lands on it: focusable, and
	// not a row of a list, whose rows are one stop with the list.
	TabStop bool
	// Bounds is the arranged rect, so a bridge can report extents.
	Bounds render.Rect
}

// Describe snapshots w's accessibility state. Focus is deliberately
// absent: it lives on the Router, and callers compare against
// Router.Focused directly.
func Describe(w Widget) A11yState {
	if w == nil {
		return A11yState{}
	}
	st := A11yState{Role: RoleOf(w), Enabled: IsEnabled(w), Focusable: isFocusable(w), TabStop: tabStop(w)}
	n := nodeOf(w)
	if n != nil {
		st.Expansion = n.expansion()
		st.Selected = n.HasState(StateSelected)
	}
	if n != nil && n.accName != "" {
		st.Name = n.accName
	} else if t, ok := w.(TooltipTexter); ok {
		st.Name = t.TooltipText()
	}
	if b, ok := w.(Boundser); ok {
		st.Bounds = b.Bounds()
	}
	// The derived name and content go through interfaces, so a consumer
	// type embedding a Button (a toggle that adds behavior) keeps the
	// name GTK would give it.
	if n, ok := w.(a11yNamer); ok && st.Name == "" {
		st.Name = n.a11yName()
	}
	if p, ok := w.(a11yPresser); ok {
		st.Pressed = p.a11yPressed()
	}
	if d, ok := w.(a11yDescriber); ok {
		st.Description = d.a11yDescription()
	}
	if l, ok := w.(AccessibleLeveler); ok {
		st.Level = l.AccessibleLevel()
	}
	if i, ok := w.(AccessibleItem); ok {
		st.Position, st.SetSize = i.AccessibleItem()
	}
	if c, ok := w.(a11yContenter); ok {
		st = c.a11yContent(st)
	}
	return st
}

// a11yContenter is a widget whose content assistive technology reads:
// its text, value or checked state, promoted like a11yNamer to the
// types that embed one, so a spin button or a search entry reads as
// the entry it is.
type a11yContenter interface{ a11yContent(st A11yState) A11yState }

func (l *Label) a11yContent(st A11yState) A11yState {
	st.Text = l.Text()
	return st
}

func (l *RichLabel) a11yContent(st A11yState) A11yState {
	st.Text = l.Text()
	return st
}

func (e *Entry) a11yContent(st A11yState) A11yState {
	st.Editable = e.editable()
	st.Text = e.Text()
	st.Caret = e.Cursor()
	st.SelStart, st.SelEnd, st.HasSelection = e.Selection()
	if e.masked() {
		st.Role = RolePasswordText
		st.Text = e.mask(len(e.runes))
		n := utf8.RuneCountInString(st.Text)
		st.Caret, st.SelStart, st.SelEnd = min(st.Caret, n), min(st.SelStart, n), min(st.SelEnd, n)
		st.HasSelection = st.SelStart != st.SelEnd
	}
	return st
}

func (t *TextArea) a11yContent(st A11yState) A11yState {
	st.Editable = t.editable()
	st.Multiline = true
	st.Text = t.Text()
	st.Caret, st.SelStart, st.SelEnd, st.HasSelection = textAreaOffsets(t)
	return st
}

func (c *CodeLines) a11yContent(st A11yState) A11yState {
	st.Multiline = true
	st.Text = c.Text().Text()
	return st
}

func (o *InputOTP) a11yContent(st A11yState) A11yState {
	st.Editable = IsEnabled(o)
	st.Text = o.Code()
	st.Caret = o.caret
	return st
}

func (s *Slider) a11yContent(st A11yState) A11yState {
	st.Min, st.Max, st.Value, st.Step = s.min, s.max, s.value, s.step
	return st
}

func (s *Switch) a11yContent(st A11yState) A11yState {
	st.Checked = s.On()
	return st
}

func (c *CheckButton) a11yContent(st A11yState) A11yState {
	st.Checked = c.Checked()
	return st
}

// A chip reads as a checked radio button in a choose-one group.
func (c *ChoiceChip) a11yContent(st A11yState) A11yState {
	st.Checked = c.checked && c.group.mode == ChooseOne
	return st
}

func (p *ProgressBar) a11yContent(st A11yState) A11yState {
	st.Min, st.Max, st.Value = 0, 1, p.Value()
	return st
}

func (l *LevelBar) a11yContent(st A11yState) A11yState {
	st.Min, st.Max, st.Value = 0, 1, l.Value()
	return st
}

func (p *ProgressRing) a11yContent(st A11yState) A11yState {
	st.Min, st.Max, st.Value = 0, 1, p.Value()
	return st
}

// a11yNamer is a widget whose accessible name derives from its own
// content when no tooltip names it. The method is unexported, so only
// lys-ui's widgets implement it - and every type embedding one.
type a11yNamer interface{ a11yName() string }

// A bare label's text is its accessible name.
func (l *Label) a11yName() string { return l.Text() }

func (l *RichLabel) a11yName() string { return l.Text() }

// A button is named by the label it wraps.
func (b *Button) a11yName() string { return labelText(b.child) }

// a11yPresser is a toggle reporting its pressed state, promoted like
// a11yNamer to the types that embed one.
type a11yPresser interface{ a11yPressed() bool }

// a11yDescriber is a widget that describes itself beyond its name.
type a11yDescriber interface{ a11yDescription() string }

func (t *ToggleButton) a11yPressed() bool { return t.active }

// A combo box's accessible name is its current selection.
func (d *Dropdown) a11yName() string { return d.Selection() }

// focusOptOut is a key handler that takes the focus only some of the
// time: an Item while it activates.
type focusOptOut interface{ focusable() bool }

// tabSkipper is a widget focus can land on that Tab passes by at
// times: a radio chip other than its row's one stop, which the arrows
// reach instead. tabStandIn is the widget it stands for in the Tab
// order, nil while it is a stop itself.
type tabSkipper interface{ tabStandIn() Widget }

// tabStandIn is the widget w stands for in the Tab order although
// focus can land on w, nil when w stands for itself.
func tabStandIn(w Widget) Widget {
	if s, ok := w.(tabSkipper); ok {
		return s.tabStandIn()
	}
	return nil
}

// TabStopOf is the Tab stop w is reached through: the stop it stands
// for (a radio chip's or a segment's group stop), else w itself.
func TabStopOf(w Widget) Widget {
	if stop := tabStandIn(w); stop != nil {
		return stop
	}
	return w
}

// skipsTab reports whether Tab passes w by although focus can land on it.
func skipsTab(w Widget) bool { return tabStandIn(w) != nil }

// isFocusable reports whether focus can land on w, by Tab traversal or
// SetFocus: it handles key actions (and has not opted out), is
// enabled, and is rendered — a widget hidden by SetVisible, display:
// none or visibility: hidden takes no focus, the same as a disabled
// one.
func isFocusable(w Widget) bool {
	return takesFocus(w) && IsEnabled(w) && rendered(w)
}

func takesFocus(w Widget) bool {
	if _, ok := w.(KeyActionHandler); !ok {
		return false
	}
	o, ok := w.(focusOptOut)
	return !ok || o.focusable()
}

// FirstFocusable is the first widget of w's tree, w included, in
// focus order that focus can land on and that stands for itself, nil
// when none can: what a form focuses to bring a row's control under
// the keys. A widget standing in for another stop (a radio chip or a
// segment that is not its group's stop) is passed by, so a group is
// entered at its stop, its chosen member.
func FirstFocusable(w Widget) Widget {
	var first Widget
	focusWalker(w, func(x Widget) {
		if first == nil && isFocusable(x) && !skipsTab(x) {
			first = x
		}
	})
	return first
}

// rendered reports whether w is on screen for the user: laid out
// (IsVisible) and shown by its computed visibility.
func rendered(w Widget) bool { return IsVisible(w) && shown(w) }

// DescribeTree snapshots root and every rendered descendant in paint
// order, the same pre-order focus traversal uses: a widget hidden from
// the screen is hidden from assistive technology too.
func DescribeTree(root Widget) []A11yState {
	var out []A11yState
	focusWalker(root, func(w Widget) {
		if rendered(w) {
			out = append(out, Describe(w))
		}
	})
	return out
}

// labelText returns the first label text found under w, for controls
// that wrap a label as their visible name.
func labelText(w Widget) string {
	if l, ok := w.(*Label); ok {
		return l.Text()
	}
	type childser interface{ Children() []Widget }
	if c, ok := w.(childser); ok {
		for _, k := range c.Children() {
			if s := labelText(k); s != "" {
				return s
			}
		}
	}
	return ""
}

// textAreaOffsets flattens a TextArea's cursor and selection into rune
// offsets into Text: every line contributes its runes plus a newline.
func textAreaOffsets(t *TextArea) (caret, selStart, selEnd int, active bool) {
	start, end := t.ordered()
	return t.offsetOf(t.cursor), t.offsetOf(start), t.offsetOf(end), start != end
}
