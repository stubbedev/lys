package bar

import (
	"context"
	"log"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// brightnessDeviceIcon is DEVICE_ICON.
const brightnessDeviceIcon = symbolic.Sun

// friendlyDeviceName is friendly_device_name: a display name for a raw
// sysfs backlight identifier.
func friendlyDeviceName(raw string, kind brightness.Type) string {
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "kbd") || strings.Contains(lower, "keyboard"):
		return shelllocale.T("dropdown-brightness-device-keyboard")
	case strings.HasPrefix(lower, "ddcci") || strings.Contains(lower, "ddc") || strings.Contains(lower, "i2c"):
		return shelllocale.T("dropdown-brightness-device-external")
	case strings.Contains(lower, "backlight"),
		strings.HasPrefix(lower, "intel_"),
		strings.HasPrefix(lower, "amdgpu"),
		strings.HasPrefix(lower, "acpi_video"),
		strings.HasPrefix(lower, "nvidia"),
		kind == brightness.TypeFirmware || kind == brightness.TypePlatform:
		return shelllocale.T("dropdown-brightness-device-internal")
	}
	return prettifyIdentifier(raw)
}

// prettifyIdentifier is prettify: the words between '_', '-', and ' ',
// each with its first rune uppercased, joined by spaces.
func prettifyIdentifier(raw string) string {
	words := strings.FieldsFunc(raw, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(r)) + w[size:]
	}
	return strings.Join(words, " ")
}

// displaysName names the devices one slider drives: their friendly
// names, each once, in device order.
func displaysName(devices []brightness.Device) string {
	names := make([]string, 0, len(devices))
	for _, d := range devices {
		if name := friendlyDeviceName(d.Name, d.Type); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return i18n.Detail(names...)
}

// brightnessView is the brightness dropdown: a header, automatic
// brightness's card while it runs, then one slider setting every
// backlight and external monitor to the same level, or the empty
// state, and the night light's card. A level change moves the slider in
// place, which the slider ignores mid-drag.
type brightnessView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	auto    *brightnessAutoCard
	night   *nightlightCard
	body    *widget.Stack
	list    *widget.ItemGroup
	item    *widget.Item
	slider  *widgets.DebouncedSlider
	devices []brightness.Device

	*openFollow
	reads *refresher[[]brightness.Device]
}

func brightnessDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &brightnessView{ctx: ctx, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.reads = newRefresher(ctx, v.life, v.read, v.apply)
	v.reads.shown.moved = v.slid
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "brightness-dropdown")
	v.Append(dropdownHeader(font, brightnessDeviceIcon, shelllocale.T("dropdown-brightness-title")), false)
	card, list := itemCard()
	card.AddClass("brightness-devices")
	v.list = list
	v.list.Append(v.displays())
	empty := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, brightnessDeviceIcon,
		shelllocale.T("dropdown-brightness-empty-title"), shelllocale.T("dropdown-brightness-empty-description"))
	empty.AddClass("brightness-empty")
	// The content holds the device list and the empty state. No
	// scroll: the list shows bare and the panel grows.
	content := dropdownContent()
	if ctx.AutoBrightness != nil {
		v.auto = newBrightnessAutoCard(ctx, font, px, ctx.AutoBrightness)
		content.Append(v.auto.card, false)
	}
	v.body = pageStack()
	v.body.Add("devices", atTop(card))
	v.body.Add("empty", empty)
	content.Append(v.body, true)
	if ctx.Nightlight != nil {
		v.night = newNightlightCard(ctx, font, px, ctx.Nightlight)
		content.Append(v.night.card, false)
	}
	v.Append(content, true)
	v.apply(nil)
	return v
}

// read snapshots the devices; a failed enumeration is no devices.
func (v *brightnessView) read(ctx context.Context) []brightness.Device {
	if v.ctx.Brightness == nil {
		return nil
	}
	devices, err := v.ctx.Brightness.Devices(ctx)
	if err != nil {
		log.Printf("brightness: %v", err)
		return nil
	}
	return devices
}

// apply shows a device snapshot: the names of the displays the slider
// drives over it at their mean level, or the empty state without one.
func (v *brightnessView) apply(devices []brightness.Device) {
	v.devices = devices
	level, ok := brightness.AveragePercentage(devices)
	if !ok {
		v.body.Show("empty")
		return
	}
	v.item.SetTitle(displaysName(devices))
	v.slider.Set(level)
	v.body.Show("devices")
}

// slid reports the slider standing elsewhere than the level last read, as
// after a drag the displays refused.
func (v *brightnessView) slid() bool {
	level, ok := brightness.AveragePercentage(v.devices)
	return ok && v.slider.Value() != level
}

// displays is the one row: the displays' names over the labeled slider
// setting every one of them.
func (v *brightnessView) displays() widget.Widget {
	card := widget.NewBox(widget.Column, 0, 0)
	card.AddClass("brightness-device")
	v.item = widget.NewItem(v.font, "", "")
	v.item.SetSmall(true)
	v.item.SetEllipsize(true)
	v.item.SetMedia(widget.NewThemeIcon(brightnessDeviceIcon, itemIconPx), widget.MediaTile)
	card.Append(v.item, false)

	v.slider = widgets.NewDebouncedSlider(0, widget.TextFace{Font: v.font, Px: v.px}, v.ctx.sliderLoop())
	v.slider.ValueLabel().AddClass("brightness-slider-value", css.Numeric)
	v.slider.Write = func(pct float64) func() { return v.write(v.devices, pct) }
	body := itemBody()
	body.Append(v.slider, false)
	card.Append(body, false)
	return card
}

// write sets every one of devices to pct off the loop, one write at a
// time.
func (v *brightnessView) write(devices []brightness.Device, pct float64) func() {
	src := v.ctx.Brightness
	return func() {
		if err := boundedWrite(v.ctx, func(c context.Context) error { return setBacklights(c, src, devices, pct) }); err != nil {
			log.Printf("brightness: %v", err)
		}
	}
}

// follow re-reads the devices on every service tick, and follows who
// sets the backlight, until the dropdown closes.
func (v *brightnessView) follow(life context.Context) {
	if v.auto != nil {
		followControl(v.ctx, life, v.auto.src, v.auto.apply)
	}
	if v.night != nil {
		v.night.follow(life)
	}
	if v.ctx.Brightness == nil {
		return
	}
	followInto(life, "brightness", infallibleStop(v.ctx.Brightness.Subscribe), v.reads)
}

// brightnessAutoCard is automatic brightness in the dropdown: shown
// while it runs, saying whether it follows the room's light, and while
// a manual change pauses it, the button handing the backlight back.
type brightnessAutoCard struct {
	ctx    ModuleContext
	src    autoBrightnessSource
	card   *widget.Box
	item   *widget.Item
	resume *widget.Button
}

func newBrightnessAutoCard(ctx ModuleContext, font render.Font, px float64, src autoBrightnessSource) *brightnessAutoCard {
	c := &brightnessAutoCard{ctx: ctx, src: src}
	card, group := itemCard()
	card.AddClass("brightness-auto")
	c.card = card
	c.item = widget.NewItem(font, shelllocale.T("dropdown-brightness-auto-title"), "")
	c.item.SetSmall(true)
	c.item.SetMedia(widget.NewThemeIcon(brightnessAutoIcon, itemIconPx), widget.MediaTile)
	c.resume = dropdownButton(widget.NewLabel(widget.TextFace{Font: font, Px: px}, shelllocale.T("dropdown-brightness-auto-resume"), 0), c.resumeAuto,
		"brightness-auto-resume", css.SuggestedAction, css.Small)
	c.item.AddAction(c.resume)
	group.Append(c.item)
	c.apply(brightness.ControlManual)
	return c
}

// apply shows control: no card while the user alone sets the
// backlight, the resume button only while a manual change pauses
// automatic brightness.
func (c *brightnessAutoCard) apply(control brightness.Control) {
	c.card.SetVisible(control != brightness.ControlManual)
	c.resume.SetVisible(control == brightness.ControlPaused)
	if words, ok := brightnessControlWords(control); ok {
		c.item.SetDescription(shelllocale.T(words.card))
	}
}

// resumeAuto hands the backlight back off the loop; the card follows
// once automatic brightness announces it follows again.
func (c *brightnessAutoCard) resumeAuto() {
	c.ctx.Go(func() {
		if err := boundedWrite(c.ctx, c.src.Resume); err != nil {
			log.Printf("brightness: %v", err)
		}
	})
}
