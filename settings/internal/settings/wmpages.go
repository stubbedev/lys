package settings

import (
	"log"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/wmipc"
)

func wmPage(id, icon string, sections ...sectionSpec) pageSpec {
	return pageSpec{id: id, navKey: "settings-nav-" + id, icon: icon, header: "settings-page-" + id, wm: true, sections: sections}
}

func withWindowPreview(p pageSpec) pageSpec {
	p.lead = newWindowPreview
	return p
}

func wmWindowsPage() pageSpec {
	return withWindowPreview(wmPage("wm-windows", symbolic.AppWindow,
		sectionSpec{title: "wm-section-gaps", rows: []rowSpec{wmField("gaps.inner", softPixels(0, 48)), outerGaps()}},
		sectionSpec{title: "wm-section-borders", rows: []rowSpec{wmField("borders.width", softPixels(0, 12)), wmBorder("borders.active"), wmBorder("borders.inactive")}},
		sectionSpec{title: "wm-section-shape", rows: []rowSpec{
			wmField("decoration.rounding", softPixels(0, 24)),
			wmField("decoration.active_opacity", fraction), wmField("decoration.inactive_opacity", fraction), wmField("decoration.fullscreen_opacity", fraction),
			wmField("decoration.dim_inactive"), wmField("decoration.dim_strength", fraction, enabledBy("decoration.dim_inactive")),
		}},
		sectionSpec{title: "wm-section-focus", rows: wmFields("focus.follows_mouse", "focus.raise_on_hover", "focus.warp_pointer", "focus.on_close", "focus.on_activate")},
		sectionSpec{title: "wm-section-window-behavior", rows: wmFields("fullscreen.new_window", "hold_opening", "floating.step", "floating.popup_windows")},
		sectionSpec{title: "wm-section-swallow", rows: wmSwallowRows()},
		sectionSpec{title: "wm-section-titlebars", rows: switchedBy("titlebars.floating", append([]rowSpec{wmField("titlebars.height", softPixels(16, 48)), wmField("titlebars.side", pictureChoice(titlebarSidePictures)), wmField("titlebars.double_click"), wmListRow("titlebars.buttons")},
			wmFields("titlebars.active.background", "titlebars.active.text", "titlebars.inactive.background", "titlebars.inactive.text",
				"titlebars.urgent.background", "titlebars.urgent.text", "titlebars.lights.close", "titlebars.lights.minimize", "titlebars.lights.maximize")...)...)},
	))
}

func wmEffectsPage() pageSpec {
	return withWindowPreview(wmPage("wm-effects", symbolic.Droplets,
		sectionSpec{title: "wm-section-shadow", rows: switchedBy("decoration.shadow.enabled",
			wmField("decoration.shadow.range", softPixels(0, 64)), wmField("decoration.shadow.render_power"), wmField("decoration.shadow.sharp"), wmField("decoration.shadow.scale"), wmOffset("decoration.shadow.offset", -32, 32),
			wmField("decoration.shadow.color"), wmField("decoration.shadow.color_inactive"))},
		sectionSpec{title: "wm-section-blur", rows: switchedBy("decoration.blur.enabled",
			wmField("decoration.blur.size"), wmField("decoration.blur.passes"), wmField("decoration.blur.xray"), wmField("decoration.blur.tint"), wmField("decoration.blur.saturation"),
			wmField("decoration.blur.brightness"), wmField("decoration.blur.contrast"), wmField("decoration.blur.grain", fraction), wmField("decoration.blur.live_tiled"))},
		sectionSpec{title: "wm-section-refraction", rows: wmGroup("decoration.blur.refraction",
			wmField("decoration.blur.refraction.bezel", softPixels(0, 48)), wmField("decoration.blur.refraction.amount", softPixels(0, 32)))},
		sectionSpec{title: "wm-section-specular", rows: wmGroup("decoration.blur.specular",
			wmField("decoration.blur.specular.strength", fraction), wmField("decoration.blur.specular.width", softPixels(1, 8)))},
		sectionSpec{title: "wm-section-mica", rows: switchedBy("decoration.blur.mica.enabled",
			wmField("decoration.blur.mica.size"), wmField("decoration.blur.mica.passes"), wmField("decoration.blur.mica.tint"))},
	))
}

func wmTilingPage() pageSpec {
	return wmPage("wm-tiling", symbolic.LayoutGrid,
		sectionSpec{title: "wm-section-layout", rows: wmFields("layout", "scroll.center", columnPresetsPath)},
		sectionSpec{title: "wm-section-autotile", rows: switchedBy("autotile.enabled",
			wmField("autotile.ephemeral"), wmField("autotile.min_trigger", softPixels(0, 1200)), wmField("autotile.divisor"))},
		sectionSpec{title: "wm-section-tabs", preview: newTabPreview, rows: append([]rowSpec{
			wmField("tabs.height", softPixels(16, 48)), wmField("tabs.padding", softPixels(0, 16)), wmField("tabs.text_height", softPixels(8, 24)), wmField("tabs.text_padding", softPixels(0, 24)),
		}, wmFields("tabs.font", "tabs.icon_theme",
			"tabs.active.background", "tabs.active.text", "tabs.inactive.background", "tabs.inactive.text", "tabs.urgent.background", "tabs.urgent.text")...)},
		sectionSpec{title: "wm-section-workspaces", rows: []rowSpec{wmWorkspacesRow()}},
		sectionSpec{title: "wm-section-scratchpads", rows: []rowSpec{wmScratchpadsRow()}},
	)
}

func wmKeyboardPage() pageSpec {
	return wmPage("wm-keyboard", symbolic.Keyboard,
		sectionSpec{title: "wm-section-keyboard", rows: wmKeyboardLayoutRows()},
		sectionSpec{title: "wm-section-typing", rows: []rowSpec{
			wmField("input.keyboard.repeat_rate", softPerSecond(10, 80)), wmField("input.keyboard.repeat_delay", softMilliseconds(150, 1000)), wmField("input.keyboard.numlock"),
		}},
		sectionSpec{title: "wm-section-keyboard-accessibility", rows: wmFields("input.keyboard.sticky_keys", "input.keyboard.slow_keys")},
		sectionSpec{title: "wm-section-cursor", rows: wmFields("cursor.hide_while_typing", "cursor.hide_after", "cursor.shake_to_find")},
		sectionSpec{title: "wm-section-keyboard-model", advanced: true, rows: wmKeyboardModelRows()},
		sectionSpec{title: "wm-section-devices", rows: []rowSpec{wmDevicesRow(keyboardDevices)}},
	)
}

func wmKeyboardLayoutRows() []rowSpec {
	return []rowSpec{wmField(wmLayoutPath, inputSourcesRow), wmField("input.keyboard.options")}
}

func wmKeyboardModelRows() []rowSpec { return wmFields("input.keyboard.model", "input.keyboard.rules") }

func wmPointerPage() pageSpec {
	return wmPage("wm-pointer", symbolic.Mouse,
		sectionSpec{title: "wm-section-pointer", hardware: wmipc.ClassPointer, rows: wmPointerRows(wmipc.ClassPointer)},
		sectionSpec{title: "wm-section-touchpad", hardware: wmipc.ClassTouchpad, rows: wmPointerRows(wmipc.ClassTouchpad)},
		sectionSpec{title: "wm-section-gestures", hardware: wmipc.ClassTouchpad, rows: []rowSpec{
			wmObjects("gestures.swipe", "fingers", "direction", "modifiers"), wmObjects("gestures.pinch", "fingers", "direction", "modifiers"),
			wmObjects("gestures.hold", "fingers", "modifiers"), wmField("gestures.distance"),
		}},
		sectionSpec{title: "wm-section-touch-gestures", rows: []rowSpec{touchGesturesRow(), wmField("gestures.edge_width", softPixels(4, 64))}},
		sectionSpec{title: "wm-section-trackpoint", advanced: true, hardware: wmipc.ClassTrackpoint, rows: wmPointerRows(wmipc.ClassTrackpoint)},
		sectionSpec{title: "wm-section-devices", rows: []rowSpec{wmDevicesRow(pointerDevices)}},
	)
}

// wmPointerRows are the rows of the input section of class, in the order
// its section shows them.
func wmPointerRows(class wmipc.DeviceClass) []rowSpec {
	switch class {
	case wmipc.ClassPointer:
		return append(append(wmFields("input.pointer.natural_scroll", "input.pointer.middle_emulation"), wmAccelRows("input.pointer")...), wmFields("input.pointer.scroll_factor",
			"input.pointer.left_handed", "input.pointer.tap", "input.pointer.tap_button_map", "input.pointer.drag_lock", "input.pointer.click_method", "input.pointer.scroll_method",
			"input.pointer.scroll_button", "input.pointer.scroll_button_lock", "input.pointer.disable_while_typing", "input.pointer.disabled_on_external_mouse")...)
	case wmipc.ClassTouchpad:
		return append(append(wmFields("input.touchpad.tap", "input.touchpad.drag_lock", "input.touchpad.natural_scroll", "input.touchpad.disable_while_typing", "input.touchpad.middle_emulation", "input.touchpad.click_method", "input.touchpad.scroll_method"),
			wmAccelRows("input.touchpad")...), wmFields("input.touchpad.scroll_factor",
			"input.touchpad.left_handed", "input.touchpad.tap_button_map", "input.touchpad.scroll_button", "input.touchpad.scroll_button_lock", "input.touchpad.disabled_on_external_mouse")...)
	case wmipc.ClassTrackpoint:
		return append(append(wmFields("input.trackpoint.natural_scroll", "input.trackpoint.middle_emulation", "input.trackpoint.scroll_method"), wmAccelRows("input.trackpoint")...), wmFields("input.trackpoint.scroll_factor",
			"input.trackpoint.left_handed", "input.trackpoint.tap", "input.trackpoint.tap_button_map", "input.trackpoint.drag_lock", "input.trackpoint.click_method",
			"input.trackpoint.scroll_button", "input.trackpoint.scroll_button_lock", "input.trackpoint.disable_while_typing", "input.trackpoint.disabled_on_external_mouse")...)
	}
	log.Panicf("settings: lys-wm has no input section for %q", class)
	return nil
}

const wmBindsID = "wm-binds"

func wmBindsPage() pageSpec {
	return wmPage(wmBindsID, symbolic.KeyRound,
		sectionSpec{title: "wm-section-binds", rows: []rowSpec{wmShortcutsRow()}},
		sectionSpec{title: "wm-section-app-shortcuts", rows: []rowSpec{appShortcutsRow(), wmField("client_hotkeys")}},
	)
}

func wmSessionPage() pageSpec {
	return wmPage("wm-session", symbolic.Power,
		sectionSpec{title: "wm-section-rules", rows: []rowSpec{wmRules(windowRules)}},
		sectionSpec{title: "wm-section-layer-rules", rows: []rowSpec{wmRules(layerRules)}},
		sectionSpec{title: "wm-section-start", rows: []rowSpec{wmField("env", wmEnvRow)}},
		sectionSpec{title: "wm-section-xwayland", rows: wmFields("xwayland.enabled", "xwayland.zero_scaling")},
		sectionSpec{title: "wm-section-palette", rows: []rowSpec{wmPaletteRow()}},
	)
}
