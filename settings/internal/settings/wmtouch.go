package settings

import (
	"errors"
	"log"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	touchGesturesPath = "gestures.touch"
	touchFingers      = "fingers"
	touchPictureW     = 72
	touchPictureH     = 48
	touchRun          = 0
	touchFollow       = 1
)

type vector struct{ x, y float64 }

var directionArrows = map[string][]vector{
	"left": {{-1, 0}}, "right": {{1, 0}}, "up": {{0, -1}}, "down": {{0, 1}},
	"horizontal": {{-1, 0}, {1, 0}}, "vertical": {{0, -1}, {0, 1}},
	"any": {{-1, 0}, {1, 0}, {0, -1}, {0, 1}},
}

var edgeInward = map[string]vector{"top": {0, 1}, "bottom": {0, -1}, "left": {1, 0}, "right": {-1, 0}}

func touchSchema(key string) []string { return []string{"gestures", "touch", wmconfig.Each, key} }

func touchField(w *wmBackend, key string) wmconfig.Field {
	f, ok := w.schema.Field(touchSchema(key))
	if !ok {
		log.Panicf("settings: lys-wm's touch swipes take no %s", key)
	}
	return f
}

func touchChoices(w *wmBackend, key string) []string {
	choices, ok := wmChoices(touchField(w, key))
	if !ok {
		log.Panicf("settings: lys-wm's touch swipe %s offers no choices", key)
	}
	return wmChoiceNames(choices)
}

func touchLabels(key string, values []string) []string {
	return enumLabels(config.FieldMeta{Variants: values, Type: wmChoiceType(key)})
}

func (v vector) plus(o vector) vector             { return vector{v.x + o.x, v.y + o.y} }
func (v vector) scaled(t float64) vector          { return vector{float64(v.x * t), float64(v.y * t)} }
func (v vector) along(d vector, t float64) vector { return v.plus(d.scaled(t)) }

// arrow is an arrow from from to to on the screen s, its stroke as wide
// as s calls for, in the text color.
func arrow(cv *render.Canvas, s render.Rect, from, to vector) {
	width := strokeWidth(s)
	length := math.Hypot(to.x-from.x, to.y-from.y)
	if length == 0 {
		return
	}
	u := vector{(to.x - from.x) / length, (to.y - from.y) / length}
	n := vector{-u.y, u.x}
	head := min(length/2, float64(width*2.5))
	neck := to.along(u, -head)
	half, barb := width/2, float64(head*0.8)
	p := &render.Path{}
	for i, pt := range []vector{from.along(n, half), neck.along(n, half), neck.along(n, barb), to, neck.along(n, -barb), neck.along(n, -half), from.along(n, -half)} {
		if i == 0 {
			p.MoveTo(pt.x, pt.y)
			continue
		}
		p.LineTo(pt.x, pt.y)
	}
	p.Close()
	cv.FillPath(p, widget.Current().Text)
}

func fingerDot(cv *render.Canvas, c vector, d int) {
	th := widget.Current()
	cv.RoundedRect(render.Rect{X: int(c.x) - d/2, Y: int(c.y) - d/2, W: d, H: d}, d/2, th.Accent)
}

func centre(r render.Rect) vector {
	return vector{float64(r.X) + float64(float64(r.W)/2), float64(r.Y) + float64(float64(r.H)/2)}
}

func strokeWidth(s render.Rect) float64 { return max(2, float64(s.H)/14) }

func drawArrows(cv *render.Canvas, s render.Rect, arrows []vector) {
	c := centre(s)
	side := float64(min(s.W, s.H))
	reach, inner := float64(side*0.42), float64(side*0.12)
	for _, a := range arrows {
		arrow(cv, s, c.along(a, inner), c.along(a, reach))
	}
}

func drawFingers(cv *render.Canvas, s render.Rect, n int, direction string) {
	drawArrows(cv, s, directionArrows[direction])
	d := max(4, s.H/7)
	gap := d / 2
	shown := min(n, 5)
	w := shown*d + (shown-1)*gap
	c := centre(s)
	for i := range shown {
		fingerDot(cv, vector{c.x + float64(i*(d+gap)+d/2-w/2), c.y}, d)
	}
}

func drawEdgeSwipe(cv *render.Canvas, s render.Rect, edge string) {
	in, ok := edgeInward[edge]
	if !ok {
		return
	}
	half := vector{float64(s.W) / 2, float64(s.H) / 2}
	at := centre(s).plus(vector{float64(-in.x * half.x), float64(-in.y * half.y)})
	d := max(4, s.H/7)
	from := at.along(in, float64(d))
	arrow(cv, s, from, at.along(in, float64(float64(min(s.W, s.H))*0.6)))
	fingerDot(cv, from, d)
}

func onScreen(draw func(cv *render.Canvas, s render.Rect)) picture {
	return onBackdrop(func(cv *render.Canvas, r render.Rect, bd screenBackdrop) { backdropScreen(cv, r, bd, draw) })
}

func touchPictures(values []string, draw func(cv *render.Canvas, s render.Rect, value string), known func(string) bool) map[string]picture {
	out := make(map[string]picture, len(values))
	for _, v := range values {
		if !known(v) {
			log.Panicf("settings: lys-wm's touch swipe choice %q has no picture", v)
		}
		out[v] = onScreen(func(cv *render.Canvas, s render.Rect) { draw(cv, s, v) })
	}
	return out
}

func movedWindow(cv *render.Canvas, s render.Rect, arrows []vector) {
	th := widget.Current()
	win := render.Rect{X: s.X + s.W/4, Y: s.Y + s.H/4, W: s.W / 2, H: s.H / 2}
	miniWindow(cv, win, th.CardColor(), th.Border)
	drawArrows(cv, s, arrows)
}

var drivePictures = map[string]picture{
	"workspaces": onBackdrop(twoScreens),
	"overview":   drawn(windowGrid),
	"view":       onBackdrop(func(cv *render.Canvas, r render.Rect, bd screenBackdrop) { drawColumn(cv, r, shareWidth(0.5), bd) }),
	"move":       onScreen(func(cv *render.Canvas, s render.Rect) { movedWindow(cv, s, directionArrows["any"]) }),
	"resize":     onScreen(func(cv *render.Canvas, s render.Rect) { movedWindow(cv, s, []vector{{1, 1}}) }),
}

func touchGesturesRow() rowSpec {
	return wmField(touchGesturesPath, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newTouchGestures(k, slotOf[[]map[string]any](s), k.wm.checkItems(touchGesturesPath))
		}
	})
}

func newTouchGestures(k *kit, s slot[[]map[string]any], check func(items []map[string]any) func() error) *cardList {
	w := k.wm
	edges, directions, drives := touchChoices(w, "edge"), touchChoices(w, "direction"), touchChoices(w, "drive")
	edgeCards := touchPictures(edges, drawEdgeSwipe, func(v string) bool { _, ok := edgeInward[v]; return ok })
	edgeCards[touchFingers] = onScreen(func(cv *render.Canvas, s render.Rect) { drawFingers(cv, s, 3, "") })
	directionCards := touchPictures(directions, func(cv *render.Canvas, s render.Rect, v string) { drawArrows(cv, s, directionArrows[v]) },
		func(v string) bool { _, ok := directionArrows[v]; return ok })
	driveCards := make(map[string]picture, len(drives))
	for _, d := range drives {
		pic, ok := drivePictures[d]
		if !ok {
			log.Panicf("settings: lys-wm's touch swipe drive %q has no picture", d)
		}
		driveCards[d] = pic
	}
	fingers := touchField(w, "fingers")
	actions := touchField(w, "action").Actions
	target := touchTargetSpec{actions: actions, drives: cardChoices{values: drives, labels: touchLabels("drive", drives), pictures: driveCards}}
	start := touchStartSpec{
		starts: cardChoices{
			values:   append(slices.Clone(edges), touchFingers),
			labels:   append(touchLabels("edge", edges), locale.T().Get("wm-gestures-touch-fingers-anywhere")),
			pictures: edgeCards,
		},
		directions: cardChoices{values: directions, labels: touchLabels("direction", directions), pictures: directionCards},
		fewest:     fingers.Min, most: fingers.Max,
	}
	return newCardList(k, s, cardSpec{
		check: check,
		title: touchTitle,
		aside: func(k *kit) cardAside { return newTouchPicture(k) },
		fields: []cardField{
			{label: "wm-gestures-touch-start", keys: []string{"edge", "fingers", "direction"}, fill: true, item: func(k *kit, field func(key string) valuePlace) control {
				return newTouchStart(k, field, start)
			}},
			{label: "wm-gestures-touch-does", keys: []string{"action", "drive"}, fill: true, item: func(k *kit, field func(key string) valuePlace) control {
				return newTouchTarget(k, field, target)
			}},
		},
		blank:  func() map[string]any { return map[string]any{} },
		addKey: "wm-gestures-touch-add",
	})
}

func touchTitle(item map[string]any, number int) string {
	t := locale.T()
	if edge, ok := item["edge"].(string); ok {
		return t.Get("wm-gestures-touch-edge-title", i18n.Str("edge", edge))
	}
	if n, ok := numeric(item["fingers"]); ok {
		return t.Get("wm-gestures-touch-fingers-title", i18n.Int("fingers", int64(n)), i18n.Str("direction", valueText(item["direction"])))
	}
	return t.Get("wm-card-number", i18n.Int("number", int64(number)))
}

type touchPicture struct {
	onDrawing
	item map[string]any
}

func newTouchPicture(k *kit) *touchPicture {
	p := &touchPicture{}
	p.root = rootDrawing{widget.NewDrawingArea(touchPictureW, touchPictureH), owned{p}}
	bd := k.backdropFor(&p.root)
	p.root.OnDraw = func(cv *render.Canvas, r render.Rect) {
		backdropScreen(cv, r, bd, func(cv *render.Canvas, s render.Rect) {
			if edge, ok := p.item["edge"].(string); ok {
				drawEdgeSwipe(cv, s, edge)
				return
			}
			if n, ok := numeric(p.item["fingers"]); ok {
				drawFingers(cv, s, int(n), valueText(p.item["direction"]))
			}
		})
	}
	return p
}

func (p *touchPicture) show(item map[string]any) {
	if reflect.DeepEqual(item, p.item) {
		return
	}
	p.item = item
	p.root.SetAccessibleName(touchTitle(item, 0))
	p.root.Invalidate()
}

type touchStartSpec struct {
	starts, directions cardChoices
	fewest, most       float64
}

type touchStart struct {
	onBox
	edge, direction slot[string]
	fingers         slot[float64]
	starts          *choiceCards
	swipe           *widget.Box
	count           *slider
	directions      *choiceCards
	fewest          float64
}

func newTouchStart(k *kit, field func(key string) valuePlace, spec touchStartSpec) *touchStart {
	t := locale.T()
	c := &touchStart{edge: slotOf[string](field("edge")), fingers: numberSlot(field("fingers"), config.FieldInt), direction: slotOf[string](field("direction")), fewest: spec.fewest}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.starts = newCards(k, slot[string]{read: c.start, write: c.setStart, drop: c.edge.unset, say: c.edge.unread}, spec.starts)
	c.count = newSlider(k, c.fingers, sliderSpec{lo: spec.fewest, hi: spec.most, precision: wholeNumbers, format: bareCount.format(0)})
	c.directions = newCards(k, c.direction, spec.directions)
	grid := k.formGrid()
	c.swipe = gapBox(widget.Column)
	c.swipe.Append(grid.row(grid.label(t.Get("wm-gestures-touch-fingers")), c.count.widget(), true), false)
	c.swipe.Append(k.label(t.Get("wm-gestures-touch-direction"), css.CaptionHeading, css.DimLabel), false)
	c.swipe.Append(c.directions.widget(), false)
	c.root.Append(c.starts.widget(), false)
	c.root.Append(c.swipe, false)
	c.refresh()
	return c
}

func (c *touchStart) stacked() {}

// start is where the gesture starts: its edge, or touchFingers.
func (c *touchStart) start() (string, bool, error) {
	edge, set, err := c.edge.lookup()
	if set || err != nil {
		return edge, set, err
	}
	if _, set, err = c.fingers.lookup(); !set || err != nil {
		return "", false, err
	}
	return touchFingers, true, nil
}

func (c *touchStart) setStart(start string) error {
	defer c.refresh()
	if start != touchFingers {
		return errors.Join(c.fingers.unset(), c.direction.unset(), c.edge.set(start))
	}
	_, set, err := c.fingers.lookup()
	if err != nil {
		return err
	}
	if !set {
		err = c.fingers.set(c.fewest)
	}
	return errors.Join(c.edge.unset(), err)
}

func (c *touchStart) refresh() {
	c.starts.refresh()
	c.count.refresh()
	c.directions.refresh()
	c.swipe.SetVisible(c.starts.current == touchFingers)
}

type touchTarget struct {
	onBox
	action, drive slot[string]
	mode          *choicePick
	follow        bool
	run           *wmActionEditor
	drives        *choiceCards
}

// touchTargetSpec is what a touch gesture can do: run one of actions, or
// follow the finger driving one of drives, named and pictured.
type touchTargetSpec struct {
	actions []wmconfig.Action
	drives  cardChoices
}

func newTouchTarget(k *kit, field func(key string) valuePlace, spec touchTargetSpec) *touchTarget {
	t := locale.T()
	c := &touchTarget{action: slotOf[string](field("action")), drive: slotOf[string](field("drive"))}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.mode = newChoicePick(k, []string{t.Get("wm-gestures-touch-run"), t.Get("wm-gestures-touch-follow")}, touchRun)
	c.mode.OnSelect = c.choose
	c.run = newWMActionEditor(k, c.action, spec.actions)
	c.drives = newCards(k, c.drive, spec.drives)
	c.root.AppendAligned(c.mode, false, widget.AlignStart)
	c.root.Append(c.run.widget(), false)
	c.root.Append(c.drives.widget(), false)
	c.refresh()
	return c
}

func (c *touchTarget) stacked() {}

func (c *touchTarget) choose(i int) {
	c.follow = i == touchFollow
	if c.follow {
		c.action.clear(c)
	} else {
		c.drive.clear(c)
	}
	c.refresh()
}

func (c *touchTarget) refresh() {
	if _, driven := c.drive.held(); driven {
		c.follow = true
	} else if strings.TrimSpace(c.action.shown()) != "" {
		c.follow = false
	}
	mode := touchRun
	if c.follow {
		mode = touchFollow
	}
	c.mode.show(mode)
	c.run.refresh()
	c.drives.refresh()
	c.run.root.SetVisible(!c.follow)
	c.drives.root.SetVisible(c.follow)
}
