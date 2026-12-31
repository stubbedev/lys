package settings

import (
	"log"
	"reflect"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/imagedecode/helped"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

var sourceColorRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newSourceSwatches(k, slotOf[int64](s)) }
}

func themingWallpaper(w config.WallpaperConfig, theming string, outputs []string) (path string, cycling bool) {
	if w.CyclingDirectory != "" {
		return "", true
	}
	monitor := theming
	if monitor == "" && len(outputs) > 0 {
		monitor = slices.Min(outputs)
	}
	if m, ok := w.Monitor(monitor); ok && m.Wallpaper != "" {
		return m.Wallpaper, false
	}
	return w.Wallpaper, false
}

func connectedOutputs(monitors lister) []string {
	var out []string
	for _, ch := range monitors() {
		if ch.value != "" && ch.value != everyMonitor {
			out = append(out, ch.value)
		}
	}
	return out
}

type sourceOffer struct {
	path    string
	cycling bool
	colors  []material.ARGB
	err     error
}

func readSourceOffer(monitors lister, w config.WallpaperConfig, theming string) sourceOffer {
	path, cycling := themingWallpaper(w, theming, connectedOutputs(monitors))
	offer := sourceOffer{path: path, cycling: cycling}
	if path == "" {
		return offer
	}
	img, err := helped.Open(path)
	if err != nil {
		offer.err = err
		return offer
	}
	offer.colors = extract.SourceColors(material.SampleImage(img, extract.SampleSide))
	return offer
}

type sourceInputs struct {
	wallpaper config.WallpaperConfig
	theming   string
}

type sourceSwatches struct {
	onBox
	k       *kit
	slot    slot[int64]
	cards   *widget.Box
	note    *widget.Label
	problem *inlineState
	shown   *choiceCards
	inputs  sourceInputs
	read    bool
	closed  bool
}

func newSourceSwatches(k *kit, s slot[int64]) *sourceSwatches {
	c := &sourceSwatches{k: k, slot: s}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("source-swatches")
	c.cards = gapBox(widget.Column)
	c.note = k.note("")
	c.problem = k.inlineState()
	c.root.Append(c.cards, false)
	c.root.Append(c.note, false)
	c.root.Append(c.problem.widget(), false)
	c.note.SetVisible(false)
	c.refresh()
	return c
}

func (c *sourceSwatches) close() { c.closed = true }

func (*sourceSwatches) quietHidden() {}

func (c *sourceSwatches) refresh() {
	if c.shown != nil {
		c.shown.refresh()
	}
	cfg := c.k.store.config("wallpaper", themingMonitorPath)
	inputs := sourceInputs{wallpaper: cfg.Wallpaper, theming: cfg.Styling.ColorExtractor.ThemingMonitor}
	if c.read && reflect.DeepEqual(inputs, c.inputs) {
		return
	}
	c.inputs, c.read = inputs, true
	async(c.k, func() sourceOffer { return readSourceOffer(c.k.lists[listMonitors], inputs.wallpaper, inputs.theming) }, func(o sourceOffer) {
		if c.closed || !reflect.DeepEqual(inputs, c.inputs) {
			return
		}
		if o.err != nil {
			log.Printf("settings: matugen source colours of %s: %v", o.path, o.err)
		}
		c.show(o)
	})
}

func (c *sourceSwatches) show(o sourceOffer) {
	t := locale.T()
	count := extract.SourceColorChoices
	if len(o.colors) > 0 {
		count = len(o.colors)
	}
	values := make([]string, count)
	labels := make([]string, count)
	pictures := make(map[string]picture, count)
	for i := range count {
		values[i] = strconv.Itoa(i)
		labels[i] = t.Get("settings-matugen-source-rank", i18n.Int("n", int64(i+1)))
		if i < len(o.colors) {
			fill := render.RGB(o.colors[i].Channels())
			labels[i] = o.colors[i].Hex()
			pictures[values[i]] = drawn(func(cv *render.Canvas, r render.Rect) { cv.RoundedRect(r, tileRadius/2, fill) })
		}
	}
	c.shown = newCards(c.k, c.indexSlot(count), cardChoices{values: values, labels: labels, pictures: pictures})
	c.cards.Clear()
	c.cards.Append(c.shown.widget(), false)
	c.note.SetVisible(o.err == nil && len(o.colors) == 0)
	switch {
	case o.cycling:
		c.note.SetText(t.Get("settings-matugen-source-cycling"))
	case o.path == "":
		c.note.SetText(t.Get("settings-matugen-source-none"))
	}
	c.problem.Result(t.Get("settings-matugen-source-failed", i18n.Str("file", o.path)), o.err)
}

func (c *sourceSwatches) indexSlot(count int) slot[string] {
	return mapped(c.slot, func(stored int64) (string, error) {
		source, err := intconv.Exact[uint8](stored)
		return strconv.Itoa(extract.SourceColorIndex(source, count)), err
	}, func(card string) (int64, error) { return strconv.ParseInt(card, 10, 64) })
}
