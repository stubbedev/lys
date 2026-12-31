// Package iconpicker has somebody choose an icon for a thing of theirs, an emoji
// or one of the symbolic icons, and shows it.
package iconpicker

import (
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/asking"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// symbols are the symbolic icons to choose from.
var symbols = []string{
	symbolic.FileText, symbolic.Folder, symbolic.Bookmark, symbolic.BookOpen, symbolic.Newspaper, symbolic.Pencil, symbolic.Highlighter, symbolic.Flag,
	symbolic.Star, symbolic.Heart, symbolic.Tag, symbolic.Pin, symbolic.House, symbolic.MapPin, symbolic.Calendar, symbolic.Clock,
	symbolic.Timer, symbolic.Bell, symbolic.ListChecks, symbolic.Target, symbolic.Trophy, symbolic.Lightbulb, symbolic.Briefcase, symbolic.Presentation,
	symbolic.Users, symbolic.User, symbolic.Baby, symbolic.Mail, symbolic.MessageCircle, symbolic.Megaphone, symbolic.Phone, symbolic.Smile,
	symbolic.Brain, symbolic.GraduationCap, symbolic.FlaskConical, symbolic.Stethoscope, symbolic.Dumbbell, symbolic.Bike, symbolic.Mountain, symbolic.Trees,
	symbolic.Sprout, symbolic.Leaf, symbolic.Dog, symbolic.Cat, symbolic.Sun, symbolic.Moon, symbolic.Cloud, symbolic.Snowflake,
	symbolic.Umbrella, symbolic.Droplet, symbolic.Coffee, symbolic.Utensils, symbolic.Wine, symbolic.Cake, symbolic.Gift, symbolic.PartyPopper,
	symbolic.ShoppingCart, symbolic.CreditCard, symbolic.Banknote, symbolic.Calculator, symbolic.PieChart, symbolic.Car, symbolic.TrainFront, symbolic.Plane,
	symbolic.Rocket, symbolic.Bed, symbolic.Camera, symbolic.Image, symbolic.Film, symbolic.Music, symbolic.Headphones, symbolic.Palette,
	symbolic.Gamepad2, symbolic.Dices, symbolic.Puzzle, symbolic.Gem, symbolic.Code, symbolic.Terminal, symbolic.Laptop, symbolic.Smartphone,
	symbolic.Globe, symbolic.Zap, symbolic.Wrench, symbolic.Hammer, symbolic.KeyRound, symbolic.Lock, symbolic.Archive,
}

// named are the symbolic icons by the names they are kept by, which are plain.
var named = func() map[string]string {
	out := make(map[string]string, len(symbols))
	for _, icon := range symbols {
		out[nameOf(icon)] = icon
	}
	return out
}()

// nameOf is what a symbolic icon is kept as, without the set it is from.
func nameOf(icon string) string {
	plain, _ := iconname.CutSymbolic(icon)
	_, name, _ := strings.Cut(plain, "-")
	return name
}

// isEmoji reports a text that is one emoji and nothing else.
func isEmoji(icon string) bool {
	rs := []rune(icon)
	if len(rs) == 0 || text.NextCluster(rs, 0) != len(rs) {
		return false
	}
	shown := text.PresentationOf(rs)
	return shown == text.EmojiPresentation || shown == text.DefaultTextPresentation
}

// Show is icon at px, an emoji or the name of one of the symbolic icons to
// choose from, and nil for anything else.
func Show(m widgets.Metrics, icon string, px int) widget.Widget {
	if name, ok := named[icon]; ok {
		return widget.NewThemeIcon(name, px)
	}
	if !isEmoji(icon) {
		return nil
	}
	l := widget.NewLabel(widget.TextFace{Font: m.Font, Px: float64(px) * emojiScale}, icon, 0)
	l.SetAlignment(render.AlignCenter)
	return l
}

// emojiScale has an emoji as large as a symbolic icon beside it.
const emojiScale = 0.85

// The picker at scale 1: its cells, how many stand in a row and how many rows
// show at once.
const (
	cellSide = 36
	iconSide = 22
	columns  = 9
	rows     = 7
)

// Words are what the picker says.
type Words struct {
	// Name is what the whole of it is for.
	Name string
	// Search is in the empty search, and Nothing is said where it finds none.
	Search, Nothing string
	Emoji, Symbols  string
	Remove          string
}

// Picker chooses icons in a window.
type Picker struct {
	widgets.Metrics
	Host  asking.Host
	Log   *log.Logger
	Emoji func() []emoji.Emoji
	Words Words
}

// choice is an icon and what finds it.
type choice struct {
	icon, name string
	hay        []rune
}

// Open has an icon chosen at anchor: chosen gets it, or "" where the one there
// is, now, is taken away.
func (p Picker) Open(anchor widget.Boundser, now string, chosen func(icon string)) {
	o := &open{p: p, query: launchermatch.NewFuzzyQuery("")}
	var dismiss func()
	o.pick = func(icon string) {
		dismiss()
		if icon != now {
			chosen(icon)
		}
	}
	card := o.build(now != "")
	var err error
	if dismiss, err = p.Host.Popover(app.PopoverConfig{Anchor: anchor, Content: card, Focus: o.search, Align: app.PopoverStart, Gap: widget.PopoverGap()}); err != nil {
		p.Log.Printf("%s: %v", p.Words.Name, err)
	}
}

// open is the picker while it shows.
type open struct {
	p       Picker
	pick    func(icon string)
	search  *widget.Entry
	kinds   *widget.ToggleGroup
	grid    *widget.GridView
	nothing *widget.Label
	query   *launchermatch.FuzzyQuery
	all     [2][]choice
	shown   *widget.KeyedRows[choice, string]
}

func (o *open) build(removable bool) widget.Widget {
	p := o.p
	for _, e := range p.Emoji() {
		o.all[0] = append(o.all[0], choice{icon: e.Glyph, name: e.Name, hay: launchermatch.Haystack(e.Name + " " + strings.Join(e.Keywords, " "))})
	}
	for _, icon := range symbols {
		name := nameOf(icon)
		o.all[1] = append(o.all[1], choice{icon: name, name: name, hay: launchermatch.Haystack(name)})
	}
	o.search = widget.NewEntry(p.Face(styling.Body), 0)
	o.search.SetPlaceholder(p.Words.Search)
	o.search.SetAccessibleName(p.Words.Search)
	o.search.OnChanged = func(string) { o.find() }
	face := p.Face(styling.Body)
	o.kinds = widget.NewToggleGroup(widget.NewLabel(face, p.Words.Emoji, 0), widget.NewLabel(face, p.Words.Symbols, 0))
	o.kinds.OnChanged = func(int) { o.find() }
	side := p.Px(cellSide)
	o.shown, o.grid = widget.NewKeyedGrid(widget.KeyedBy(func(c choice) string { return c.icon }), o.cell, side, side)
	o.grid.SetMinColumns(columns)
	o.grid.SetMaxColumns(columns)
	o.grid.SetSingleClickActivate(true)
	o.grid.SetAccessibleName(p.Words.Name)
	o.grid.OnActivate = func(i int) {
		if c, ok := o.shown.At(i); ok {
			o.pick(c.icon)
		}
	}
	o.nothing = widget.NewLabel(face, p.Words.Nothing, 0)
	o.nothing.AddClass(css.DimLabel)
	o.nothing.SetAlignment(render.AlignCenter)

	bar := widget.NewBox(widget.Row, p.Space(tokens.SpaceSM), 0)
	bar.AppendAligned(o.kinds, false, widget.AlignCenter)
	bar.Append(widget.NewSpacer(0, 0), true)
	if removable {
		remove := widget.NewButton(widget.NewButtonContent(face, symbolic.Delete, p.Words.Remove), 0, 0)
		remove.AddClass(css.Flat)
		remove.OnClick = func() { o.pick("") }
		bar.AppendAligned(remove, false, widget.AlignCenter)
	}
	list := widget.NewScroll(o.grid)
	list.VerticalOnly, list.FillX, list.ShowBars, list.Overlay = true, true, true, true
	room := widget.NewBox(widget.Column, 0, 0).Append(list, true).AppendAligned(o.nothing, true, widget.AlignCenter)
	room.SetSizeRequest(columns*side, rows*side)
	card := &pickerCard{Box: widget.NewBox(widget.Column, p.Space(tokens.SpaceSM), p.Space(tokens.SpaceMD)), o: o}
	card.SetAccessibleName(p.Words.Name)
	card.Append(o.search, false).Append(bar, false).Append(room, false)
	o.find()
	return card
}

// find shows what the search finds of the kind that is chosen.
func (o *open) find() {
	o.query.Set(o.search.Text())
	var found []choice
	for _, c := range o.all[o.kinds.Active()] {
		if _, ok := o.query.Score(c.hay); ok || o.query.Empty() {
			found = append(found, c)
		}
	}
	o.nothing.SetVisible(len(found) == 0)
	same := slices.EqualFunc(found, o.shown.All(), func(a, b choice) bool { return a.icon == b.icon })
	if same {
		return
	}
	o.shown.Become(found)
	o.grid.Select(0)
	o.grid.Reveal(0)
}

// cell is c's cell in the grid.
func (o *open) cell(c choice) widget.Widget {
	icon := Show(o.p.Metrics, c.icon, o.p.Px(iconSide))
	if icon == nil {
		icon = widget.NewLabel(o.p.Face(styling.Body), c.icon, 0)
	}
	cell := widget.NewBox(widget.Row, 0, 0).AppendAligned(icon, true, widget.AlignCenter)
	cell.SetTooltip(c.name)
	cell.SetAccessibleName(c.name)
	return cell
}

// pickerCard has the arrows and Enter go to the icons while one types.
type pickerCard struct {
	*widget.Box
	o *open
}

// InterceptKey implements widget.KeyInterceptor.
func (c *pickerCard) InterceptKey(target widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	if target != widget.Widget(c.o.search) {
		return false
	}
	switch a {
	case widget.KeyUp, widget.KeyDown, widget.KeyLeft, widget.KeyRight, widget.KeyEnter, widget.KeyPriorPage, widget.KeyNextPage:
		c.o.grid.KeyAction(a, mods)
		return true
	}
	return false
}
