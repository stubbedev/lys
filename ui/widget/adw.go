package widget

import (
	"hash/fnv"
	"image"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The libadwaita miscellany of #95, each composed from the shared
// shapes: ToggleGroup (the segmented control ViewSwitcher is built
// on), ButtonContent, StatusPage, Banner, Avatar, and SplitButton.
// BottomSheet lives in sheet.go, WrapBox is FlowBox's justify
// option.

// ToggleGroup is the segmented control (adw 1.7): a pill of
// ToggleButtons in one radio group, exactly one active. Clicks and
// Left/Right/Home/End activate (NavigateFocus); SetActive drives it
// from code. The group is one Tab stop (tabSegment) and takes no focus
// itself. ViewSwitcher is a ToggleGroup bound to a Stack.
type ToggleGroup struct {
	composite
	row     *Box
	group   radioGroup
	buttons []*ToggleButton
	active  int

	// OnChanged fires after every change of the active toggle, from a
	// click, a key, or SetActive.
	OnChanged func(i int)
}

// NewToggleGroup returns a group over items (labels, ButtonContents,
// icons), the first active.
func NewToggleGroup(items ...Widget) *ToggleGroup {
	g := &ToggleGroup{}
	g.SetElement("togglegroup")
	g.row = NewBox(Row, 0, 0)
	g.initComposite(g, g.row)
	g.boxed = true
	for _, it := range items {
		g.Append(it)
	}
	return g
}

// Append adds a toggle; the first one appended is active. Appending
// never announces: OnChanged reports user and SetActive changes only. One
// of an icon alone is called what the icon is.
func (g *ToggleGroup) Append(content Widget) {
	i := len(g.buttons)
	if n := nodeOf(content); n != nil {
		n.SetHAlign(AlignCenter)
		n.SetVAlign(AlignCenter)
	}
	t := NewToggleButton(content, atScale(6), 999)
	if n := nodeOf(content); n != nil {
		t.SetAccessibleName(n.accName)
	}
	t.joinGroup(&g.group)
	t.segmentOf = g
	t.OnToggled = func(on bool) {
		if on && g.active != i {
			g.active = i
			if g.OnChanged != nil {
				g.OnChanged(i)
			}
		}
	}
	g.buttons = append(g.buttons, t)
	g.row.Append(t, false)
	if i == 0 {
		g.active = 0
		t.setActive(true)
	}
	g.InvalidateLayout()
}

// Clear removes every toggle.
func (g *ToggleGroup) Clear() {
	g.row.Clear()
	g.buttons, g.active = nil, 0
	g.group = radioGroup{}
	g.InvalidateLayout()
}

// Len reports the toggle count.
func (g *ToggleGroup) Len() int { return len(g.buttons) }

// Active reports the active toggle (-1 when empty).
func (g *ToggleGroup) Active() int {
	if len(g.buttons) == 0 {
		return -1
	}
	return g.active
}

// SetActive activates toggle i (clamped); OnChanged fires when it
// moved.
func (g *ToggleGroup) SetActive(i int) {
	if len(g.buttons) == 0 {
		return
	}
	g.buttons[min(max(i, 0), len(g.buttons)-1)].SetActive(true)
}

// NavigateFocus implements FocusNavigator: from any of its segments,
// Left and Right activate the previous and next segment, wrapping, Home
// and End the first and last, passing over the segments focus cannot
// land on, and the focus follows. Up and Down pass through.
func (g *ToggleGroup) NavigateFocus(target Widget, a KeyAction) Widget {
	var move FocusMove
	switch a {
	case KeyLeft:
		move = FocusMovePrev
	case KeyRight:
		move = FocusMoveNext
	case KeyHome:
		move = FocusMoveFirst
	case KeyEnd:
		move = FocusMoveLast
	default:
		return nil
	}
	next := MoveFocusAmong(g.buttons, target, move)
	if t, ok := next.(*ToggleButton); ok {
		t.SetActive(true)
	}
	return next
}

// tabSegment is the group's one Tab stop: the active segment while
// focus can land on it, else the first one focus can land on, nil when
// there is none.
func (g *ToggleGroup) tabSegment() *ToggleButton {
	if len(g.buttons) > 0 && isFocusable(g.buttons[g.active]) {
		return g.buttons[g.active]
	}
	for _, b := range g.buttons {
		if isFocusable(b) {
			return b
		}
	}
	return nil
}

// ButtonContent is the icon-and-label pair buttons wear (adw
// ButtonContent): either half may be empty.
type ButtonContent struct {
	composite
	row   *Box
	face  render.Font
	size  float64
	icon  *Icon
	label *Label
}

// NewButtonContent returns the pair; an empty icon name or label drops
// that half.
func NewButtonContent(tf TextFace, iconName, label string) *ButtonContent {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewButtonContent", face)
	c := &ButtonContent{face: face, size: sizePx}
	c.row = NewBox(Row, atScale(6), 0)
	c.initComposite(c, c.row)
	c.label = NewLabel(TextFace{Font: face, Px: sizePx}, label, 0)
	c.nameIcon(iconName)
	return c
}

// SetLabel replaces the label text.
func (c *ButtonContent) SetLabel(s string) {
	if s == c.label.Text() {
		return
	}
	c.label.SetText(s)
	c.rebuild()
}

// SetIconName replaces the icon; empty drops it.
func (c *ButtonContent) SetIconName(name string) {
	if c.icon == nil && name == "" || c.icon != nil && c.icon.name == name {
		return
	}
	c.nameIcon(name)
}

func (c *ButtonContent) nameIcon(name string) {
	c.icon = nil
	if name != "" {
		c.icon = NewThemeIcon(name, int(c.size))
	}
	c.rebuild()
}

// rebuild lays out whichever halves exist, an icon alone in the middle.
func (c *ButtonContent) rebuild() {
	c.row.Clear()
	worded := c.label.Text() != ""
	if c.icon != nil {
		c.row.AppendAligned(c.icon, !worded, AlignCenter)
	}
	if worded {
		c.row.AppendAligned(c.label, false, AlignCenter)
	}
	c.InvalidateLayout()
}

// StatusPage is the empty/error state page (adw StatusPage): an icon on
// a muted tile, a title, a wrapped description, and an optional content
// area (a call-to-action button), centered in whatever space it gets.
// It styles as the `statuspage` element with .icon, .title and
// .description parts.
type StatusPage struct {
	composite
	column  *Box
	media   *Box
	icon    Widget
	title   *Label
	desc    *Label
	content *Box
}

// statusPageWidth is the column's widest, statusPageMedia the icon's
// slot, statusPageIcon the icon and statusPageTitlePx and
// statusPageTextPx the title's and description's sizes, at scale 1.
const (
	statusPageWidth   = 384
	statusPageMedia   = 40
	statusPageIcon    = 24
	statusPageTitlePx = 18
	statusPageTextPx  = 14
)

// NewStatusPage returns the page; empty icon or description drops it.
func NewStatusPage(face render.Font, iconName, title, description string) *StatusPage {
	face = requireFace("widget.NewStatusPage", face)
	th := lengths()
	p := &StatusPage{}
	p.column = NewBox(Column, th.Px(8), th.Px(24))
	p.column.Append(NewSpacer(0, 0), true)
	p.media = NewBox(Column, 0, 0)
	p.media.AddClass("icon")
	p.media.SetSizeRequest(th.Px(statusPageMedia), th.Px(statusPageMedia))
	p.title = NewLabel(TextFace{Font: face, Px: th.PxF(statusPageTitlePx)}, title, 0)
	p.title.AddClass("title")
	p.title.SetAlignment(render.AlignCenter)
	p.column.AppendAligned(p.title, false, AlignCenter)
	p.desc = NewLabel(TextFace{Font: face, Px: th.PxF(statusPageTextPx)}, description, 0)
	p.desc.AddClass("description")
	p.desc.SetWrap(true)
	p.desc.SetAlignment(render.AlignCenter)
	if description != "" {
		p.column.AppendAligned(p.desc, false, AlignFill)
	}
	p.content = NewBox(Column, th.Px(16), 0)
	p.content.SetPadding(render.Insets{Top: th.Px(16)})
	p.column.Append(NewSpacer(0, 0), true)
	if iconName != "" {
		p.SetIcon(NewThemeIcon(iconName, th.Px(statusPageIcon)))
	}
	p.initComposite(p, NewClamp(th.Px(statusPageWidth), p.column))
	p.boxed = true
	return p
}

func (p *StatusPage) elementName() (Widget, string) { return p, "statuspage" }

// Measure is the page's content request, wanting the column's full
// width: a page fills the space it gets up to statusPageWidth, its
// content centered in it, aligned or not.
func (p *StatusPage) Measure(axis Axis, forSize int) Sizes {
	req := p.composite.Measure(axis, forSize)
	if axis == Row {
		req.Nat = max(req.Nat, statusPageWidth+insetsAlong(p.insets().outer(), Row))
	}
	return req
}

// SetIcon shows w (an icon, typically 24px) centered on the muted
// tile above the title; nil drops the tile.
func (p *StatusPage) SetIcon(w Widget) {
	if w == p.icon {
		return
	}
	p.media.Clear()
	switch {
	case w != nil && p.icon == nil:
		p.column.InsertAligned(1, p.media, false, AlignCenter)
	case w == nil && p.icon != nil:
		p.column.Remove(p.media)
	}
	p.icon = w
	if w != nil {
		p.media.Append(NewSpacer(0, 0), true)
		p.media.AppendAligned(w, false, AlignCenter)
		p.media.Append(NewSpacer(0, 0), true)
	}
	p.InvalidateLayout()
}

// SetChild adds w (a call-to-action button, typically) to the content
// area under the description; successive children stack.
func (p *StatusPage) SetChild(w Widget) {
	if slices.Contains(p.content.Children(), w) {
		return
	}
	if len(p.content.Children()) == 0 {
		n := len(p.column.Children())
		p.column.InsertAligned(n-1, p.content, false, AlignCenter)
	}
	p.content.AppendAligned(w, false, AlignCenter)
	p.InvalidateLayout()
}

// Banner is the strip that slides down to announce a state (adw
// Banner): a title, an optional action button, revealed and hidden
// through SetRevealed on a slide.
type Banner struct {
	composite
	reveal *Revealer
	title  *Label
	button *Button

	// OnButton fires when the action button is clicked.
	OnButton func()
}

// NewBanner returns a hidden banner; an empty button label shows no
// button.
func NewBanner(tf TextFace, title, buttonLabel string) *Banner {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewBanner", face)
	b := &Banner{}
	b.title = NewLabel(TextFace{Font: face, Px: sizePx}, title, 0)
	row := NewBox(Row, atScale(12), atScale(6))
	row.Append(NewSpacer(0, 0), true)
	row.AppendAligned(b.title, false, AlignCenter)
	if buttonLabel != "" {
		b.button = NewButton(NewLabel(TextFace{Font: face, Px: sizePx}, buttonLabel, 0), atScale(6), atScale(4))
		b.button.OnClick = func() {
			if b.OnButton != nil {
				b.OnButton()
			}
		}
		row.AppendAligned(b.button, false, AlignCenter)
	}
	row.Append(NewSpacer(0, 0), true)
	b.reveal = NewRevealer(row)
	b.reveal.SetTransition(RevealSlideDown)
	b.reveal.SetCollapse(true)
	b.reveal.SetDuration(200 * time.Millisecond)
	b.reveal.SetRevealed(false)
	b.initComposite(b, b.reveal)
	b.SetHExpand(true)
	b.surface = func(th *Theme) Color { return th.HoverSurface() }
	return b
}

func (b *Banner) elementName() (Widget, string) { return b, "banner" }

// SetTitle replaces the message.
func (b *Banner) SetTitle(s string) { b.title.SetText(s) }

// SetRevealed slides the banner in or out.
func (b *Banner) SetRevealed(on bool) { b.reveal.SetRevealed(on) }

// Revealed reports whether the banner is showing.
func (b *Banner) Revealed() bool { return b.reveal.Revealed() }

// Avatar is the round portrait: an image cropped
// to a circle, or the fallback of the name's initials on the muted
// fill, a person's outline for a name without any. It styles as the `avatar` element: background-color is the
// fallback's fill and color its initials.
type Avatar struct {
	node
	face render.Font
	size int
	name string
	// given is the image as it was handed over, img as it is drawn.
	given, img image.Image
	// hue is the colour of whom it is of, 0 for that of the stylesheet.
	hue render.Color
}

// ownerHues are the colours people are told apart by.
var ownerHues = [...]render.Color{
	render.RGB(0xE5, 0x48, 0x4D), render.RGB(0xE2, 0x72, 0x2B), render.RGB(0xC9, 0x8A, 0x00), render.RGB(0x7A, 0x9A, 0x01),
	render.RGB(0x2F, 0x9E, 0x5A), render.RGB(0x12, 0xA5, 0x94), render.RGB(0x08, 0x94, 0xB3), render.RGB(0x3B, 0x82, 0xF6),
	render.RGB(0x63, 0x66, 0xF1), render.RGB(0x8B, 0x5C, 0xF6), render.RGB(0xC0, 0x4B, 0xD0), render.RGB(0xE0, 0x45, 0x7B),
}

// NewAvatar returns a size-pixel avatar for name.
func NewAvatar(face render.Font, size int, name string) *Avatar {
	return &Avatar{face: requireFace("widget.NewAvatar", face), size: size, name: name}
}

func (a *Avatar) elementName() (Widget, string) { return a, "avatar" }

// SetImage shows img instead of the initials; nil returns to them. The
// image is handed over read-only, as to NewImage.
func (a *Avatar) SetImage(img image.Image) {
	if sameImage(a.given, img) {
		return
	}
	a.given, a.img = img, heldImage(img)
	a.Invalidate()
}

// SetName changes the name and so the initials.
func (a *Avatar) SetName(name string) {
	if name == a.name {
		return
	}
	a.name = name
	a.Invalidate()
}

// SetOwner has the initials in a colour that is the same wherever owner, a name
// for good of whom the avatar is of, is shown.
func (a *Avatar) SetOwner(owner string) {
	sum := fnv.New32a()
	_, _ = sum.Write([]byte(owner))
	hue := ownerHues[sum.Sum32()%uint32(len(ownerHues))]
	if hue == a.hue {
		return
	}
	a.hue = hue
	a.Invalidate()
}

// colors are the disc's fill and the ink on it.
func (a *Avatar) colors() (fill, ink render.Color) {
	v, th := a.style(a), Current()
	if a.hue != 0 {
		own := eventInkOf(th, flattened(th.Surface, th.Bg), a.hue, eventLook{})
		return own.fill, own.title
	}
	return pickc(0, v, style.PropBackgroundColor, th.MutedColor()), pickc(0, v, style.PropColor, th.Text)
}

// Initials are the name's first letters, at most two: the first and
// the last word's, uppercased.
func (a *Avatar) Initials() string {
	words := strings.FieldsFunc(a.name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) == 0 {
		return ""
	}
	first, _ := utf8.DecodeRuneInString(words[0])
	out := string(unicode.ToUpper(first))
	if len(words) > 1 {
		last, _ := utf8.DecodeRuneInString(words[len(words)-1])
		out += string(unicode.ToUpper(last))
	}
	return out
}

// Measure wants the avatar's square.
func (a *Avatar) Measure(axis Axis, forSize int) Sizes {
	return FixedSizes(a.size)
}

// Arrange records the rect.
func (a *Avatar) Arrange(r render.Rect) { a.node.Arrange(r) }

// Paint draws the cropped image or the fallback disc with initials.
func (a *Avatar) Paint(cv *render.Canvas) {
	d := min(a.bounds.W, a.bounds.H)
	r := render.Rect{X: a.bounds.X + (a.bounds.W-d)/2, Y: a.bounds.Y + (a.bounds.H-d)/2, W: d, H: d}
	if a.img != nil {
		cv.DrawImageCover(a.img, r, render.UniformCorners(d/2))
		return
	}
	fill, fg := a.colors()
	cv.RoundedRect(r, d/2, fill)
	if initials := a.Initials(); initials != "" {
		a.face.DrawAligned(cv, initials, r, float64(d)*0.4, fg, render.AlignCenter)
		return
	}
	paintSymbol(cv, SymbolUser, r, d/2, fg)
}

// HitTest resolves inside the bounds.
func (a *Avatar) HitTest(p Point) Widget { return a.HitLeaf(a, p) }

// SplitButton is a button with a menu side (adw SplitButton): the main
// half fires OnClick, the arrow half reports its anchor through OnMenu
// - the app opens the menu popover there (app.AttachSplitButton), the
// same reporting shape a MenuBar's roots use.
type SplitButton struct {
	composite
	main  *Button
	arrow *Button

	// OnClick fires for the main half; OnMenu for the arrow, with the
	// arrow as the popover anchor.
	OnClick func()
	OnMenu  func(anchor Boundser)
}

// NewSplitButton returns the pair over content (a label or
// ButtonContent).
func NewSplitButton(content Widget, sizePx float64) *SplitButton {
	s := &SplitButton{}
	s.main = NewButton(content, atScale(6), atScale(4))
	s.main.OnClick = func() {
		if s.OnClick != nil {
			s.OnClick()
		}
	}
	s.arrow = NewButton(NewSymbol(SymbolChevronDown, int(sizePx)), atScale(4), atScale(4))
	s.arrow.OnClick = func() {
		if s.OnMenu != nil {
			s.OnMenu(s.arrow)
		}
	}
	row := NewBox(Row, atScale(1), 0)
	row.AppendAligned(s.main, false, AlignFill)
	row.AppendAligned(s.arrow, false, AlignFill)
	s.initComposite(s, row)
	return s
}

func (s *SplitButton) elementName() (Widget, string) { return s, "splitbutton" }

// Arrow returns the menu half, the popover anchor.
func (s *SplitButton) Arrow() Boundser { return s.arrow }
