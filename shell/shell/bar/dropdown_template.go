package bar

import (
	"context"
	"log"
	"math"
	"reflect"
	"sync"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// popoverCard is the popover root: lys-ui's popover surface (its fill,
// border and radius), the shell's stylesheet painting only the
// dropdown's surface color and, when shadow is set (the bar's
// dropdown-shadow), its shadow.
func popoverCard(content widget.Widget, shadow bool) *widget.Box {
	card := widget.NewBox(widget.Column, 0, 0)
	card.SetElement("popover")
	card.AddClass("dropdown")
	if shadow {
		card.AddClass("shadow")
	}
	card.Append(content, true)
	return card
}

// dropdownHeader is the dropdown's title strip: the icon, the title,
// and any trailing actions.
func dropdownHeader(font render.Font, icon, title string, actions ...widget.Widget) *widget.Box {
	row, _, _ := dropdownHeaderParts(font, icon, title, actions...)
	return row
}

// dropdownHeaderIcon is dropdownHeader that also hands back its icon,
// for headers whose icon follows state.
func dropdownHeaderIcon(font render.Font, icon, title string, actions ...widget.Widget) (*widget.Box, *widget.Icon) {
	row, glyph, _ := dropdownHeaderParts(font, icon, title, actions...)
	return row, glyph
}

// dropdownHeaderParts is dropdownHeader with its icon and title item,
// for headers whose icon or title follows state. The strip is lys-ui's
// small Item, the icon its bare media and the actions its own, over a
// separator: the shell sets no spacing of its own, and its stylesheet
// only inks the icon (.dropdown-icon).
func dropdownHeaderParts(font render.Font, icon, title string, actions ...widget.Widget) (*widget.Box, *widget.Icon, *widget.Item) {
	item := widget.NewItem(font, title, "")
	item.SetSmall(true)
	item.SetEllipsize(true)
	glyph := widget.NewThemeIcon(icon, dropdownHeaderIconPx)
	glyph.AddClass("dropdown-icon")
	item.SetMedia(glyph, widget.MediaBare)
	for _, a := range actions {
		item.AddAction(a)
	}
	header := widget.NewBox(widget.Column, 0, 0)
	header.AddClass("dropdown-header")
	header.Append(item, false)
	header.Append(widget.NewSeparator(widget.Horizontal), false)
	return header, glyph, item
}

// dropdownHeaderIconPx is the header icon's size, lys-ui's icon size
// beside an item's 14px title.
const dropdownHeaderIconPx = 18

// dropdownContent is a dropdown's content column under lys-ui's layout
// metrics: its sections twice the theme's spacing apart, inset by
// twice the theme's padding, which lines the content up with the
// header's icon. It carries .dropdown-content and the given classes.
func dropdownContent(classes ...string) *widget.Box {
	content := widget.NewBox(widget.Column, 2*widget.Current().Spacing, dropdownInset())
	content.AddClass(append([]string{"dropdown-content"}, classes...)...)
	return content
}

// dropdownGroup is a group of a dropdown's content: its parts the
// theme's spacing apart, closer together than the groups are.
func dropdownGroup(parts ...widget.Widget) *widget.Box {
	group := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	for _, w := range parts {
		group.Append(w, false)
	}
	return group
}

// dropdownSection is a titled group: the label over the body.
func dropdownSection(label *widget.Label, body ...widget.Widget) *widget.Box {
	return dropdownGroup(append([]widget.Widget{label}, body...)...)
}

// atTop is a column holding w at its natural height at the top, for a
// page that fills more height than w needs: the card hugs its rows.
func atTop(w widget.Widget) *widget.Box {
	col := widget.NewBox(widget.Column, 0, 0)
	col.Append(w, false)
	return col
}

// atEnd holds w at its natural size at the end and middle of the slot
// it is given: a row's trailing status that a wider page sizes.
func atEnd(w widget.Widget) *widget.Box {
	box := widget.NewBox(widget.Row, 0, 0)
	box.SetHAlign(widget.AlignEnd)
	box.SetVAlign(widget.AlignCenter)
	box.Append(w, false)
	return box
}

// scrolledCard is a scroll over card that keeps the card at its
// content's height: the scroll fills the page, the card hugs its rows.
func scrolledCard(card widget.Widget, class string) *widget.Scroll {
	return dropdownScroll(atTop(card), class)
}

// growingScroll is a dropdownScroll for a dropdown that grows to fit
// its content (no configured height): it asks for its content's
// height, and scrolls only once the monitor's clamp holds it shorter.
// A sized dropdown's scroll asks for none and fills the card instead.
func growingScroll(s *widget.Scroll) *widget.Scroll {
	s.PropagateNaturalHeight = true
	return s
}

// itemCard is a list card: lys-ui's card around an ItemGroup, which
// sets its rows apart with separators.
func itemCard() (*widget.Box, *widget.ItemGroup) {
	group := widget.NewItemGroup()
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass(css.Card)
	card.Append(group, false)
	return card, group
}

// formCard is a prompt card: lys-ui's card holding a small Item (the
// subject, its icon on the media tile, a close action) over a body the
// theme spaces and insets in line with the item.
type formCard struct {
	*widget.Box
	head *widget.Item
	icon *widget.Icon
	body *widget.Box
}

// cardAction is a card's button: its label and what it does.
type cardAction struct {
	label string
	run   func()
}

func newFormCard(font render.Font, px float64, icon config.IconChoice, closing cardAction, classes ...string) *formCard {
	f := &formCard{Box: widget.NewBox(widget.Column, 0, 0)}
	f.AddClass(append([]string{css.Card}, classes...)...)
	f.head = widget.NewItem(font, "", "")
	f.head.SetSmall(true)
	f.head.SetEllipsize(true)
	f.icon = barview.ChoiceIcon(icon, itemIconPx)
	f.head.SetMedia(f.icon, widget.MediaTile)
	closeBtn := iconButton(widget.NewThemeIcon(symbolic.Close, int(px)), closing.label, closing.run, css.Ghost, css.Icon, css.Small, "form-close")
	f.head.AddAction(closeBtn)
	f.Append(f.head, false)
	f.body = itemBody()
	f.Append(f.body, false)
	return f
}

// itemBody is the column under an Item inside a card: the theme's
// spacing between its parts, inset on the sides and below by twice the
// theme's padding, in line with the item's own.
func itemBody() *widget.Box {
	in := dropdownInset()
	body := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	body.SetPadding(render.Insets{Left: in, Right: in, Bottom: in})
	return body
}

// dropdownInset is how far a dropdown's content sits inside its card
// on every side: twice the theme's padding.
func dropdownInset() int { return 2 * widget.Current().Padding }

// formActions is a form's button row: the buttons at the end, the
// theme's spacing apart, as lys-ui's dialogs place theirs.
func formActions(buttons ...*widget.Button) *widget.Box {
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.Append(widget.NewSpacer(0, 0), true)
	for _, b := range buttons {
		row.Append(b, false)
	}
	return row
}

// statusDot is a status circle: the stylesheet's .status-dot rounds
// and fills it (its variant class picks the color), sized here.
func statusDot(classes ...string) *widget.Box {
	d := widget.NewBox(widget.Row, 0, 0)
	d.AddClass(append([]string{"status-dot"}, classes...)...)
	d.SetSizeRequest(statusDotPx, statusDotPx)
	return d
}

// statusDotPx is a status dot's diameter.
const statusDotPx = 8

// itemIconPx is an item's media icon size, lys-ui's icon size on the
// item's 32px media tile.
const itemIconPx = 16

// sectionLabel is a heading over a dropdown section, lys-ui's muted
// caption heading.
func sectionLabel(font render.Font, text string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: font, Px: sectionLabelPx()}, text, 0)
	l.AddClass("section-label", css.CaptionHeading, css.DimLabel)
	return l
}

// iconSectionLabel is a section label led by its icon, in the label's
// muted ink.
func iconSectionLabel(font render.Font, icon, title string) *widget.Box {
	row := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
	glyph := widget.NewThemeIcon(icon, int(math.Round(sectionLabelPx())))
	glyph.AddClass(css.DimLabel)
	row.AppendAligned(glyph, false, widget.AlignCenter)
	row.AppendAligned(sectionLabel(font, title), true, widget.AlignCenter)
	return row
}

// sectionLabelPx is the caption size, which .caption-heading also sets.
func sectionLabelPx() float64 { return widgets.TextPx(styling.Caption, 1) }

// refresher is a view's reader: every refresh of the view goes through
// it, reads run off the loop one at a time, and requests made while a
// read runs coalesce into one more read after it. Results apply on the
// loop in the order their reads started, so a read that started before
// a newer one can never land last and undo the newer state, and the
// state applied last is never older than the last request. A tick's read
// that equals the one shown is not applied (shownRead). Once its life is
// done it reads nothing more: a closed dropdown's requests cost nothing.
type refresher[T any] struct {
	mc    ModuleContext
	life  context.Context
	read  func(context.Context) T
	shown shownRead[T]

	mu      sync.Mutex
	running bool
	again   bool
	// asked is set while the next read to start has a request to answer.
	asked bool
	// thens run on the loop after the apply of the next read to start.
	thens []func()
}

func newRefresher[T any](mc ModuleContext, life context.Context, read func(context.Context) T, apply func(T)) *refresher[T] {
	return &refresher[T]{mc: mc, life: life, read: read, shown: shownRead[T]{apply: apply}}
}

// request asks for a fresh read, applied whatever it holds; safe from
// any goroutine.
func (r *refresher[T]) request() { r.requestThen(nil) }

// requestThen asks for a fresh read and runs then on the loop once it
// has been applied (nil: nothing).
func (r *refresher[T]) requestThen(then func()) {
	r.mu.Lock()
	r.asked = true
	if then != nil {
		r.thens = append(r.thens, then)
	}
	r.start()
}

// tick reads again for a source that may have changed; safe from any
// goroutine.
func (r *refresher[T]) tick() {
	r.mu.Lock()
	r.start()
}

// start has the read asked for run, now or after the one running; it
// takes r.mu held and releases it.
func (r *refresher[T]) start() {
	if r.running {
		r.again = true
		r.mu.Unlock()
		return
	}
	r.running = true
	r.mu.Unlock()
	r.mc.Go(r.loop)
}

func (r *refresher[T]) first() {
	if r.mc.App == nil {
		r.shown.show(r.read(r.life))
		return
	}
	r.request()
}

func (r *refresher[T]) loop() {
	for {
		if r.life.Err() != nil {
			r.stop()
			return
		}
		r.mu.Lock()
		thens, asked := r.thens, r.asked
		r.thens, r.asked = nil, false
		r.mu.Unlock()
		value := r.read(r.life)
		if r.life.Err() != nil {
			r.stop()
			return
		}
		r.mc.Invoke(func() {
			if asked {
				r.shown.show(value)
			} else {
				r.shown.follow(value)
			}
			for _, fn := range thens {
				fn()
			}
		})
		r.mu.Lock()
		if !r.again {
			r.running = false
			r.mu.Unlock()
			return
		}
		r.again = false
		r.mu.Unlock()
	}
}

// stop ends the loop's turn with its life done: it reads nothing more and
// applies nothing more, and a then waiting on a read that will not apply is
// dropped with it.
func (r *refresher[T]) stop() {
	r.mu.Lock()
	r.running, r.again, r.asked, r.thens = false, false, false, nil
	r.mu.Unlock()
}

// shownRead is the read a view shows. A source's tick says only that
// something may have changed: a read after it that equals the one shown,
// field for field however deep, is not applied. It lives on the loop.
type shownRead[T any] struct {
	apply func(T)
	value T
	held  bool
	// moved reports that the view left the read it was given by itself,
	// as a control does under the user's hand, so an equal one still
	// applies; nil for a view that never does.
	moved func() bool
}

// show applies v, which someone asked for.
func (s *shownRead[T]) show(v T) {
	s.value, s.held = v, true
	s.apply(v)
}

// follow applies v, read for a tick, unless the view shows it.
func (s *shownRead[T]) follow(v T) {
	if s.held && reflect.DeepEqual(v, s.value) && (s.moved == nil || !s.moved()) {
		return
	}
	s.show(v)
}

// keyedRows are the rows of a list by what makes each one that row: a
// value whose key the list holds keeps its row, a new key gets build's,
// and the row of a key that is gone goes. A key carries everything build
// reads and the row cannot change in place.
type keyedRows[K comparable, V, R any] struct {
	key   func(V) K
	build func(V) R
	held  map[nthKey[K]]R
}

// nthKey is a key and how many values before it in the list have the
// same: two things alike in every way are still two rows.
type nthKey[K comparable] struct {
	key K
	nth int
}

// hold makes the held rows those of values, returned in their order.
func (k *keyedRows[K, V, R]) hold(values []V) []R {
	rows, held, seen := make([]R, len(values)), make(map[nthKey[K]]R, len(values)), make(map[K]int, len(values))
	for i, v := range values {
		id := k.key(v)
		key := nthKey[K]{key: id, nth: seen[id]}
		seen[id]++
		row, ok := k.held[key]
		if !ok {
			row = k.build(v)
		}
		rows[i], held[key] = row, row
	}
	k.held = held
	return rows
}

// at is the first row held for id, the zero R for none.
func (k *keyedRows[K, V, R]) at(id K) R { return k.held[nthKey[K]{key: id}] }

// listRow is a row of a dropdown's list: its widget, and what puts a
// value's changing parts on it, nil for a row its key says whole.
type listRow[V any] struct {
	root widget.Widget
	set  func(V)
}

// listRows are the rows of a dropdown's list, by key.
type listRows[K comparable, V any] struct{ keyedRows[K, V, listRow[V]] }

func newListRows[K comparable, V any](key func(V) K, build func(V) listRow[V]) *listRows[K, V] {
	return &listRows[K, V]{keyedRows[K, V, listRow[V]]{key: key, build: build}}
}

// wholeRows are rows that show nothing but their value, so a changed
// value is another row.
func wholeRows[V comparable](build func(V) widget.Widget) *listRows[V, V] {
	return newListRows(func(v V) V { return v }, func(v V) listRow[V] { return listRow[V]{root: build(v)} })
}

// widgets are the rows of values, in order, each showing its value.
func (l *listRows[K, V]) widgets(values []V) []widget.Widget {
	out := make([]widget.Widget, len(values))
	for i, row := range l.hold(values) {
		if row.set != nil {
			row.set(values[i])
		}
		out[i] = row.root
	}
	return out
}

func followInto[T any](life context.Context, what string, subscribe sourceSubscription, r *refresher[T]) {
	follow := func() {
		ticks, stop, err := subscribe(life)
		r.first()
		if err != nil {
			log.Printf("%s: subscribe: %v", what, err)
			return
		}
		r.mc.Go(func() {
			defer stopFollowing(what, stop)
			for {
				select {
				case <-life.Done():
					return
				case _, ok := <-ticks:
					if !ok {
						return
					}
				}
				r.tick()
			}
		})
	}
	if r.mc.App == nil {
		follow()
		return
	}
	r.mc.Go(follow)
}

type openFollow struct {
	follow  func(context.Context)
	life    context.Context
	end     context.CancelFunc
	hide    context.CancelFunc
	shown   int
	stopped func()
}

func newOpenFollow(ctx ModuleContext, follow func(context.Context)) *openFollow {
	life, end := context.WithCancel(ctx.Life())
	return &openFollow{follow: follow, life: life, end: end}
}

func (f *openFollow) stopFollowing() {
	if f.hide != nil {
		f.hide()
		f.hide = nil
		if f.stopped != nil {
			f.stopped()
		}
	}
}

func (f *openFollow) dropdownOpened() {
	f.shown++
	if f.hide != nil || f.life.Err() != nil {
		return
	}
	showing, hide := context.WithCancel(f.life)
	f.hide = hide
	f.follow(showing)
}

func (f *openFollow) dropdownHidden() {
	if f.shown > 0 {
		f.shown--
	}
	if f.shown == 0 {
		f.stopFollowing()
	}
}

func (f *openFollow) dropdownClosed() {
	f.stopFollowing()
	f.end()
}

// buttonFace is the content of a dropdown button that names it: a
// label, an icon beside a label, or a box holding a label. A bare icon
// names nothing, so it is not one; iconButton takes it with its label.
type buttonFace interface {
	*widget.Label | *widget.ButtonContent | *widget.Box
	widget.Widget
}

// dropdownButton is a flat dropdown button named by the label its face
// holds: the class's stylesheet rules paint it (the hover and active
// shades, the ink), so nothing is set here.
func dropdownButton[F buttonFace](face F, onClick func(), classes ...string) *widget.Button {
	return flatButton(face, onClick, classes)
}

// iconButton is a flat icon-only dropdown button whose tooltip, and so
// its accessible name, is label.
func iconButton(icon *widget.Icon, label string, onClick func(), classes ...string) *widget.Button {
	b := flatButton(icon, onClick, classes)
	b.SetTooltip(label)
	return b
}

// follow has b, key's button on a row that outlives its press, take one
// again once the stop it ran is over.
func (s *stopButtons[K]) follow(b *widget.Button, key K) {
	_, running := s.pending[key]
	b.SetEnabled(!running)
}

// buttonItems are the context menu entries of buttons, in order: each
// named as the button is and running its click, a hidden button left
// out and one that takes no press, itself or inside a disabled row,
// disabled.
func buttonItems(buttons ...*widget.Button) []widget.MenuItem {
	items := make([]widget.MenuItem, 0, len(buttons))
	for _, b := range buttons {
		if b.Visible() {
			items = append(items, widget.MenuItem{Label: widget.Describe(b).Name, OnClick: b.OnClick, Disabled: !widget.IsEnabled(b)})
		}
	}
	return items
}

// switchItem is sw as a context menu's check entry: named as sw is,
// checked while on, and flipping it as a click does while it takes one.
func switchItem(sw *widget.Switch) widget.MenuItem {
	return widget.MenuItem{Label: widget.Describe(sw).Name, Kind: widget.ItemCheck, Checked: sw.On(), OnClick: sw.Toggle, Disabled: !widget.IsEnabled(sw)}
}

// ghostIconButton is a row action: a small ghost button of icon, whose
// tooltip and accessible name are label.
func ghostIconButton(icon *widget.Icon, label string, onClick func(), classes ...string) *widget.Button {
	return iconButton(icon, label, onClick, append([]string{css.Ghost, css.Icon, css.Small}, classes...)...)
}

func flatButton(child widget.Widget, onClick func(), classes []string) *widget.Button {
	b := widget.NewButton(child, 0, 0)
	b.AddClass(classes...)
	b.OnClick = onClick
	return b
}

// namedSwitch is a switch whose accessible name is label: the row or
// header that shows the label beside it does not name it.
func namedSwitch(label string, on bool) *widget.Switch {
	s := widget.NewSwitch(on)
	s.SetAccessibleName(label)
	return s
}

// iconTile wraps icon in the styled tile box the stylesheets target:
// the box paints the tile (overlay background, radius, min size) and
// the image paints through its own class (size, ink, margin; "" for
// none). Each box class is one class name.
func iconTile(icon *widget.Icon, imgClass string, boxClasses ...string) *widget.Box {
	if imgClass != "" {
		icon.AddClass(imgClass)
	}
	tile := widget.NewBox(widget.Row, 0, 0)
	tile.AddClass(boxClasses...)
	tile.Append(icon, false)
	return tile
}

// dropdownScroll is a dropdown's scroll: vertical only, so its content is
// the dropdown's width and wrapping or ellipsized text fits it. class
// is the scroll's style class, "" for none.
func dropdownScroll(child widget.Widget, class string) *widget.Scroll {
	s := widget.NewScroll(child)
	s.VerticalOnly = true
	// A GTK viewport gives its child at least its own size: short
	// content packs at the top (and an expanding empty state centers
	// in the whole panel) instead of floating mid-view.
	s.FillX, s.FillY = true, true
	if class != "" {
		s.AddClass(class)
	}
	return s
}

// dropdownSearch is a dropdown's search field: lys-ui's SearchEntry,
// changed hearing the settled query; Esc clears a query before it
// closes the dropdown.
func dropdownSearch(font render.Font, px float64, placeholder string, changed func(query string)) *widget.SearchEntry {
	s := widget.NewSearchEntry(widget.TextFace{Font: font, Px: px}, placeholder)
	s.OnSearchChanged = changed
	return s
}

// pageStack is a stack of a dropdown's pages or states, as tall as its
// visible one (GTK's vhomogeneous off): a short page never takes a
// taller hidden page's height, which would leave the card's foot
// empty.
func pageStack() *widget.Stack {
	s := widget.NewStack()
	s.SetHomogeneous(false)
	return s
}

// pageSlide gives a dropdown's page stack its slide between pages at
// the configured interaction-duration-ms (zero, an instant switch, with
// animations off), a cross-fade under reduced motion.
func pageSlide(s *widget.Stack, cfg *config.Config) {
	if !cfg.Animations.PagesSlide() {
		crossfade(s, cfg)
		return
	}
	s.SetTransition(widget.StackSlideLeftRight, cfg.Animations.InteractionTime())
}

// crossfade gives a dropdown's stack its cross-fade between states, or
// between a row's rest and the actions it shows hovered, as long as
// pageSlide's slide.
func crossfade(s *widget.Stack, cfg *config.Config) {
	s.SetTransition(widget.StackCrossfade, cfg.Animations.InteractionTime())
}

// slideOpen gives the fold of a dropdown's rows its slide down, as long
// as pageSlide's slide.
func slideOpen(fold *widget.Revealer, cfg *config.Config) {
	fold.SetTransition(widget.RevealSlideDown)
	fold.SetCollapse(true)
	fold.SetDuration(cfg.Animations.InteractionTime())
}
