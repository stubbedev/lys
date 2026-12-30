package widget

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/internal/uifont"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The theme layer (#95): a StylePriorityTheme stylesheet generated
// from the current Theme that defines libadwaita's named colors (as
// @define-color, so @accent_bg_color and friends resolve in any
// stylesheet) and styles the css package's classes in terms of them.
// SetTheme regenerates it, so a palette switch re-derives every named
// color; an application stylesheet outranks every rule here.

// themeSheet is the installed theme layer, built on the first style
// resolution or SetTheme; themeSheetMu serializes its builds and keeps
// it in step with the environment's theme.
var (
	themeSheetMu sync.Mutex
	themeSheet   atomic.Pointer[Stylesheet]
)

func ensureThemeSheet() {
	if themeSheet.Load() != nil {
		return
	}
	themeSheetMu.Lock()
	defer themeSheetMu.Unlock()
	if themeSheet.Load() == nil {
		syncThemeSheetLocked(ParseStylesheet(themeCSS(Current(), environ().reducedMotion)))
	}
}

func installTheme(p *PreparedTheme) {
	themeSheetMu.Lock()
	defer themeSheetMu.Unlock()
	prev := *environ()
	changeEnviron(func(e *environment) bool {
		*e = themedEnvironment(*e, p.theme)
		return true
	})
	themeChangedLocked(p.layer)
	switch next := environ(); {
	case prev.dark != next.dark:
		bumpStyleGen("theme polarity")
	case prev.theme.ScaleFactor() != next.theme.ScaleFactor():
		scaleGen.Add(1)
		bumpStyleGen("interface scale")
	case prev.system != next.system:
		oweVars(style.SystemColorsVar)
	}
}

func refreshTheme() {
	themeSheetMu.Lock()
	defer themeSheetMu.Unlock()
	themeChangedLocked(ParseStylesheet(themeCSS(Current(), environ().reducedMotion)))
}

func themeChangedLocked(layer *ParsedStylesheet) {
	themeGen.Add(1)
	markDamage()
	syncThemeSheetLocked(layer)
}

func syncThemeSheetLocked(layer *ParsedStylesheet) {
	if ts := themeSheet.Load(); ts != nil {
		ts.LoadParsed(layer)
		return
	}
	ts := newInstalledSheet(layer.rules(), StylePriorityTheme)
	cascadeMu.Lock()
	sheets = slices.Insert(sheets, 0, ts)
	cascadeMu.Unlock()
	themeSheet.Store(ts)
	relayer()
}

// systemColorsOf maps the CSS system color keywords onto t, the same
// re-derivation a palette swap gives the named colors.
func systemColorsOf(t *Theme) style.SystemColors {
	gray := Color(0)
	if a := t.Text.Straight(); a[3] > 0 {
		gray = render.RGBA(a[0], a[1], a[2], a[3]/2)
	}
	return style.SystemColors{
		Canvas: t.Bg, CanvasText: t.Text,
		LinkText: t.Accent, VisitedText: t.Accent, GrayText: gray,
		Highlight: t.Accent, HighlightText: t.OnAccent,
		Mark: t.Accent, MarkText: t.OnAccent,
		ButtonFace: t.Surface, ButtonText: t.Text, ButtonBorder: t.Border,
		Field: t.Surface, FieldText: t.Text,
	}
}

// namedColors maps each Adwaita named color to its value under t.
func namedColors(t *Theme) [][2]string {
	white := render.RGB(0xff, 0xff, 0xff)
	shade := t.ShadowColor
	if shade == 0 {
		shade = render.RGBA(0, 0, 0, 0x12)
	}
	pairs := []struct {
		name string
		c    Color
	}{
		{css.AccentBgColor, t.Accent},
		{css.AccentFgColor, t.OnAccent},
		{css.AccentColor, t.Accent},
		{css.DestructiveBgColor, t.DestructiveColor()},
		{css.DestructiveFgColor, white},
		{css.DestructiveColor, t.DestructiveColor()},
		{css.SuccessBgColor, t.SuccessColor()},
		{css.SuccessFgColor, white},
		{css.SuccessColor, t.SuccessColor()},
		{css.WarningBgColor, t.WarningColor()},
		{css.WarningFgColor, render.RGBA(0, 0, 0, 0xcc)},
		{css.WarningColor, t.WarningColor()},
		{css.ErrorBgColor, t.ErrorColor()},
		{css.ErrorFgColor, white},
		{css.ErrorColor, t.ErrorColor()},
		{css.WindowBgColor, t.Bg},
		{css.WindowFgColor, t.Text},
		{css.ViewBgColor, t.Surface},
		{css.ViewFgColor, t.Text},
		{css.HeaderbarBgColor, t.Surface},
		{css.HeaderbarFgColor, t.Text},
		{css.HeaderbarBorderColor, t.Border},
		{css.CardBgColor, t.CardColor()},
		{css.CardFgColor, t.Text},
		{css.DialogBgColor, t.Bg},
		{css.DialogFgColor, t.Text},
		{css.PopoverBgColor, t.PopoverColor()},
		{css.PopoverFgColor, t.Text},
		{css.SidebarBgColor, t.SidebarColor()},
		{css.SidebarFgColor, t.Text},
		{css.Chart1Color, t.ChartColor(0)},
		{css.Chart2Color, t.ChartColor(1)},
		{css.Chart3Color, t.ChartColor(2)},
		{css.Chart4Color, t.ChartColor(3)},
		{css.Chart5Color, t.ChartColor(4)},
		{css.ShadeColor, shade},
		{css.BordersColor, t.Border},
		{css.MutedBgColor, t.MutedColor()},
		{css.SecondaryBgColor, t.SecondaryColor()},
		{css.MutedFgColor, t.DisabledText()},
		{css.InputBorderColor, t.InputColor()},
		{css.MarkBorderColor, t.markOver(t.InputColor())},
		{css.MarkAccentColor, t.markOver(t.Accent)},
		{css.RingColor, t.RingColor()},
	}
	out := make([][2]string, len(pairs))
	for i, p := range pairs {
		out[i] = [2]string{p.name, render.FormatHex(p.c)}
	}
	return out
}

// cardSurface is the card's box, on the .card class and the Card
// widget's card element alike.
const cardSurface = "background-color: @card_bg_color; color: @card_fg_color; border: 1px solid @borders; border-radius: {r+6}; box-shadow: 0px 1px 2px alpha(black, 0.05);"

// glassSurface is the glass's box without its backdrop, on Glass and
// on BlurBehind, whose blur the compositor draws.
const glassSurface = "background-color: alpha(@card_bg_color, 0.55); border: 1px solid alpha(@window_fg_color, 0.12); border-radius: {r+4}; box-shadow: 0px 8px 24px alpha(black, 0.18);"

const smallText = "font-size: 12px; line-height: 1.333333;"

// anyAsClass matches every element with a class's specificity: :is()
// takes that of its most specific argument.
const anyAsClass = "*:is(*, .any)"

// classRules styles the css package's classes in terms of the named
// colors; Activatable and Numeric are behavior and face hints with no
// paint of their own.
var classRules = [][2]string{
	{css.Accent, "color: @accent_color;"},
	{css.Success, "color: @success_color;"},
	{css.Warning, "color: @warning_color;"},
	{css.Error, "color: @error_color;"},
	{css.DimLabel, "color: @muted_fg_color;"},
	{css.Heading, "font-weight: 700;"},
	{css.Caption, smallText},
	{css.CaptionHeading, smallText + " font-weight: 700;"},
	{css.Title1, "font-size: 28px; font-weight: 800;"},
	{css.Title2, "font-size: 22px; font-weight: 800;"},
	{css.Title3, "font-size: 20px; font-weight: 700;"},
	{css.Title4, "font-size: 17px; font-weight: 700;"},
	{css.Monospace, "font-family: \"" + uifont.MonoFamily + "\";"},
	{css.Flat, "background-color: transparent;"},
	{css.SuggestedAction, "background-color: @accent_bg_color; color: @accent_fg_color;"},
	{css.DestructiveAction, "background-color: @destructive_bg_color; color: @destructive_fg_color;"},
	{css.Pill, "border-radius: 9999px; padding: 10px 32px;"},
	{css.Circular, "border-radius: 9999px;"},
	{css.Glass, glassSurface + " backdrop-filter: blur(16px) saturate(1.5);"},
	{css.BlurBehind, glassSurface},
	{css.LiquidGlass, "background-color: alpha(@card_bg_color, 0.18); backdrop-filter: -lys-refract(18px 10px) blur(2px) saturate(1.8); border: 1px solid alpha(white, 0.3); border-radius: {r+16}; box-shadow: inset 0px 1px 0px alpha(white, 0.5), inset 0px -1px 0px alpha(black, 0.12), 0px 10px 30px alpha(black, 0.22);"},
	{css.Frosted, "background-color: alpha(mix(@card_bg_color, white, 0.08), 0.62); background-image: -lys-grain(0.05); backdrop-filter: blur(24px) saturate(1.4); border: 1px solid alpha(@window_fg_color, 0.12); border-radius: {r+4}; box-shadow: 0px 8px 24px alpha(black, 0.18);"},
	{css.Glass + "." + css.BlurUnavailable + ", ." + css.Frosted + "." + css.BlurUnavailable + ", ." + css.BlurBehind + "." + css.BlurUnavailable + ", ." + css.BlurUnavailable + " ." + css.Glass + ", ." + css.BlurUnavailable + " ." + css.Frosted + ", ." + css.BlurUnavailable + " ." + css.BlurBehind, "background-color: @card_bg_color;"},
	{css.Card, cardSurface},
	{"card-title", "font-weight: 600;"},
	{"card-description", "color: @muted_fg_color;"},
	{css.BoxedList, "background-color: @card_bg_color; border-radius: {r+4};"},
	{css.OSD, "background-color: #000000b3; color: #ffffff;"},
	{css.View, "background-color: @view_bg_color; color: @view_fg_color;"},
	{css.Toolbar, "padding: 6px;"},
	{css.Keycap, smallText + " font-weight: 500; padding: 0px 4px; min-height: 20px; min-width: 20px; border-radius: {r-2}; background-color: @muted_bg_color; color: @muted_fg_color;"},
	{css.H1, "font-size: 36px; line-height: 40px; font-weight: 800;"},
	{css.H2, "font-size: 30px; line-height: 36px; font-weight: 600; padding-bottom: 8px; border-bottom: 1px solid @borders;"},
	{css.H3, "font-size: 24px; line-height: 32px; font-weight: 600;"},
	{css.H4, "font-size: 20px; line-height: 28px; font-weight: 600;"},
	{css.Lead, "font-size: 20px; line-height: 28px; color: @muted_fg_color;"},
	{css.LargeText, "font-size: 18px; line-height: 28px; font-weight: 600;"},
	{css.SmallText, "font-size: 14px; font-weight: 500;"},
	{css.Muted, "font-size: 14px; color: @muted_fg_color;"},
	{css.Blockquote, "font-style: italic; padding-left: 24px; border-left: 2px solid @borders;"},
	{css.InlineCode, "font-family: \"" + uifont.MonoFamily + "\"; font-size: 14px; font-weight: 600; padding: 2px 5px; border-radius: {r-4}; background-color: @muted_bg_color;"},
}

// tabLists and tabTriggers are the three tab strips' lists and tabs -
// StackSwitcher and ViewSwitcher (a togglegroup), TabBar, Notebook -
// styled as tabs: a muted list of muted tabs, the active one marked as
// a checked choice chip is, ringed and tinted in the accent.
const (
	tabLists    = "togglegroup, viewswitcher, tabbar, notebook > header > tabs"
	tabTriggers = "togglegroup button, viewswitcher button, tabbar tab, notebook tab"
	activeTabs  = "togglegroup button:checked, viewswitcher button:checked, tabbar tab:selected, notebook tab:checked"
)

// variants are the button classes that take the full button shape; a
// plain button keeps the padding and radius its constructor was given,
// so internal buttons (calendar navigation, column headers, window
// controls) keep theirs.
var variants = []string{css.SuggestedAction, css.DestructiveAction, css.Secondary, css.Outline, css.Ghost, css.Link}

// controlRules give the controls the toolkit's look: hairline input
// borders, the button variants and sizes, and the floating surfaces.
// Every color is a named color, so a palette switch restyles them.
func controlRules() [][2]string {
	var all strings.Builder
	for i, v := range variants {
		if i > 0 {
			all.WriteString(", ")
		}
		all.WriteString("button." + v)
	}
	return [][2]string{
		{":root", "line-height: 1.428571;"},
		{":root." + css.Background, "background-color: @window_bg_color; color: @window_fg_color;"},
		{"button", "font-weight: 500;"},
		{all.String(), "min-height: 36px; padding: 0px 16px; border-radius: {r}; box-sizing: border-box;"},
		{"button." + css.Small, "min-height: 32px; padding: 0px 12px; border-radius: {r}; box-sizing: border-box;"},
		{"button." + css.Large, "min-height: 40px; padding: 0px 24px; border-radius: {r}; box-sizing: border-box;"},
		{"button." + css.Icon, "min-width: 36px; min-height: 36px; padding: 0px; box-sizing: border-box;"},
		{"button." + css.Icon + "." + css.Small, "min-width: 32px; min-height: 32px; padding: 0px; box-sizing: border-box;"},
		{"button." + css.Icon + "." + css.Large, "min-width: 40px; min-height: 40px; padding: 0px; box-sizing: border-box;"},
		{"button.toggle", "min-width: 36px; padding: 0px 8px;"},
		{"button." + css.SuggestedAction + ":hover", "background-color: mix(@accent_bg_color, @window_bg_color, 0.1);"},
		{"button." + css.SuggestedAction + ":active", "background-color: mix(@accent_bg_color, @window_bg_color, 0.2);"},
		{"button." + css.SuggestedAction + ":disabled", "background-color: alpha(@accent_bg_color, 0.5);"},
		{"button." + css.DestructiveAction + ":hover", "background-color: mix(@destructive_bg_color, @window_bg_color, 0.1);"},
		{"button." + css.DestructiveAction + ":active", "background-color: mix(@destructive_bg_color, @window_bg_color, 0.2);"},
		{"button." + css.DestructiveAction + ":disabled", "background-color: alpha(@destructive_bg_color, 0.5);"},
		{"button." + css.Secondary, "background-color: @secondary_bg_color; color: @window_fg_color;"},
		{"button." + css.Secondary + ":hover", "background-color: alpha(@secondary_bg_color, 0.8);"},
		{"button." + css.Outline, "background-color: @window_bg_color; border: 1px solid @borders; box-shadow: 0px 1px 2px alpha(black, 0.05);"},
		{"button." + css.Outline + ":hover, button." + css.Ghost + ":hover", "background-color: @muted_bg_color;"},
		{"button." + css.Ghost + ", button." + css.Link, "background-color: transparent;"},
		{"button." + css.Ghost + ":checked, button." + css.Outline + ":checked", "background-color: @muted_bg_color;"},
		{"button." + css.Ghost + ":disabled, button." + css.Link + ":disabled, button." + css.Outline + ":disabled", "background-color: transparent;"},
		{"button." + css.Link, "color: @accent_color;"},
		{"button." + css.Link + ":hover label", "text-decoration-line: underline;"},
		{"button." + css.Ghost + "." + css.DestructiveAction, "background-color: transparent; color: @destructive_color;"},
		{"button." + css.Ghost + "." + css.DestructiveAction + ":hover, button." + css.Ghost + "." + css.DestructiveAction + ":active", "background-color: alpha(@destructive_color, 0.1);"},
		{"dropdown > button", "background-color: transparent; box-shadow: inset 0px 0px 0px 1px @input_border_color; border-radius: {r}; padding: 0px 12px;"},
		{"dropdown > button:hover", "background-color: @muted_bg_color;"},
		{"checkbutton check, checkbutton radio", "border: 1px solid @mark_border_color; background-color: transparent;"},
		{"progressbar trough", "border-radius: 9999px;"},
		{"checkbutton:checked check, checkbutton:indeterminate check", "border-color: @mark_accent_color; background-color: @accent_bg_color; color: @accent_fg_color;"},
		{"checkbutton:checked radio", "color: @accent_bg_color;"},
		{"checkbutton > :not(check)", "margin-left: 8px;"},
		{"scale slider", "min-width: 18px; min-height: 18px; background-color: white; box-shadow: 0px 0px 0px 1px alpha(black, 0.35), 0px 1px 4px alpha(black, 0.5);"},
		{"entry, spinbutton, textview", "box-shadow: inset 0px 0px 0px 1px @input_border_color; border-radius: {r}; background-color: transparent;"},
		{"textview", "min-height: 64px;"},
		{"textview." + blockEditorClass, "padding: 8px 12px;"},
		{blockElement + " ." + blockCodeClass, "font-family: " + monospaceFamily + "; padding: 8px 12px; border-radius: {r}; background-color: alpha(@muted_bg_color, 0.6);"},
		{blockElement + " ." + blockSourceClass, "color: @muted_fg_color;"},
		{blockElement + " ." + blockMarkerClass, "color: @muted_fg_color;"},
		{blockElement + " ." + blockTableClass, "margin: 2px 0px;"},
		{blockElement + " ." + blockCellClass, "padding: 6px 12px; border-bottom: 1px solid @borders;"},
		{blockElement + " ." + blockCellClass + "." + blockHeaderClass, "border-bottom: 1px solid @input_border_color;"},
		{blockElement + " ." + blockCellClass + "." + blockLastClass, "border-bottom: none;"},
		{"." + blockBarClass, "padding: 4px;"},
		{"." + blockHandlesClass + " button", "min-width: 0px; min-height: 0px; padding: 0px; color: @muted_fg_color;"},
		{"." + blockHandlesClass + " button:hover", "color: inherit;"},
		{blockElement + " ." + blockContentsClass, "color: @muted_fg_color;"},
		{blockElement + " ." + blockContentsClass + " ." + blockUnderPointer, "color: @window_fg_color;"},
		{blockElement + " ." + blockCardClass, "padding: 8px 12px; border: 1px solid @borders; border-radius: {r};"},
		{blockElement + " ." + blockPictureClass, "border-radius: {r};"},
		{"button." + blockFoldClass, "min-width: 20px; min-height: 20px; padding: 0px;"},
		{"button." + blockFoldClass + ":checked", "background-color: transparent;"},
		{"." + blockPlateClass, "border: 1px solid @borders; border-radius: {r-4}; background-color: @popover_bg_color;"},
		{"." + blockBarClass + " button", "min-width: 20px; min-height: 28px; padding: 0px 6px; border-radius: {r-4};"},
		{"." + blockBarClass + " button:checked", "background-color: @muted_bg_color;"},
		{"." + blockBarClass + " ." + blockBarRuleClass, "padding: 6px 4px;"},
		{"terminal", "padding: 8px;"},
		{"patch", "border: 1px solid @borders; border-radius: {r}; padding-bottom: 4px;"},
		{"patch ." + patchHeadClass, "padding: 6px 12px;"},
		{"patch ." + DiffAdded, "color: @success_color;"},
		{"patch ." + DiffRemoved, "color: @error_color;"},
		{"patch ." + patchGapClass, "padding: 4px 12px;"},
		{"diff ." + diffHunkClass, "padding: 4px 8px; background-color: alpha(@muted_bg_color, 0.6);"},
		{"diff ." + diffHunkClass + " button", "padding: 2px 8px; border-radius: {r};"},
		{"diff ." + diffHunkClass + " button:hover, diff button." + diffFoldClass + ":hover", "background-color: @muted_bg_color;"},
		{"diff button." + diffFoldClass, "padding: 4px 8px; border-radius: 0px; font-weight: 400; color: @muted_fg_color;"},
		{"entry:focus, spinbutton:focus, textview:focus", "box-shadow: inset 0px 0px 0px 1px @ring_color;"},
		{"badge", "padding: 2px 8px; border: 1px solid transparent; border-radius: 9999px; " + smallText + " font-weight: 500; background-color: @accent_bg_color; color: @accent_fg_color;"},
		{"badge." + css.Secondary, "background-color: @secondary_bg_color; color: @window_fg_color;"},
		{"badge." + css.Destructive, "background-color: @destructive_bg_color; color: @destructive_fg_color;"},
		{"badge." + css.Outline, "background-color: transparent; color: @window_fg_color; border-color: @borders;"},
		{"alert", "padding: 12px 16px; border: 1px solid @borders; border-radius: {r+2}; background-color: @card_bg_color; color: @card_fg_color;"},
		{"alert." + css.Destructive, "color: @destructive_color;"},
		{"alert .title", "font-weight: 500;"},
		{"alert .description", "color: @muted_fg_color;"},
		{"alert." + css.Destructive + " .description", "color: alpha(@destructive_color, 0.9);"},
		{"statuspage .icon", "border-radius: {r}; background-color: @muted_bg_color; color: @window_fg_color;"},
		{"statuspage .title", "font-size: 1.125rem; font-weight: 500;"},
		{"statuspage .description", "font-size: 0.875rem; color: @muted_fg_color;"},
		{"accordion .item", "border-bottom: 1px solid @borders;"},
		{"accordion .item:last-child", "border-bottom: none;"},
		{"accordion button.trigger", "background-color: transparent; padding: 16px 0px; border-radius: {r-2}; color: @window_fg_color;"},
		{"accordion button.trigger:hover label.title", "text-decoration-line: underline;"},
		{"accordion .chevron", "color: @muted_fg_color; transition: transform 200ms;"},
		{"accordion .item:checked .chevron", "transform: rotate(180deg);"},
		{"accordion .content", "padding-bottom: 16px;"},
		{"breadcrumb", "color: @muted_fg_color;"},
		{"breadcrumb button.crumb", "background-color: transparent; padding: 0px; min-height: 0px; border-radius: {r-4}; color: @muted_fg_color; font-weight: 400; transition: color 150ms;"},
		{"breadcrumb button.crumb:hover", "color: @window_fg_color;"},
		{"breadcrumb .page", "color: @window_fg_color;"},
		{"breadcrumb button.ellipsis", "background-color: transparent; padding: 0px; min-width: 36px; min-height: 36px; border-radius: {r-2}; color: @window_fg_color;"},
		{"pagination button", "background-color: transparent; min-height: 36px; border-radius: {r}; color: @window_fg_color;"},
		{"pagination button.page-link", "min-width: 36px; padding: 0px;"},
		{"pagination button.previous", "padding: 0px 10px 0px 8px;"},
		{"pagination button.next", "padding: 0px 8px 0px 10px;"},
		{"pagination button:hover", "background-color: @muted_bg_color;"},
		{"pagination button.page-link:checked", "background-color: @window_bg_color; box-shadow: inset 0px 0px 0px 1px @input_border_color, 0px 1px 2px alpha(black, 0.05);"},
		{"pagination button:disabled", "background-color: transparent; color: @muted_fg_color;"},
		{"field .title, fieldset .legend", "font-weight: 500;"},
		{"field .description, fieldset .description", "color: @muted_fg_color;"},
		{"field.invalid .title, field ." + css.Error, "color: @destructive_color;"},
		{"entry." + css.Error + ", spinbutton." + css.Error + ", textview." + css.Error, "color: @window_fg_color; box-shadow: inset 0px 0px 0px 1px @destructive_color;"},
		{"inputgroup", "box-shadow: inset 0px 0px 0px 1px @input_border_color; border-radius: {r}; color: @muted_fg_color; min-height: 36px;"},
		{"inputgroup:focus-within", "box-shadow: inset 0px 0px 0px 1px @ring_color;"},
		{"inputgroup." + css.Error, "color: @muted_fg_color; box-shadow: inset 0px 0px 0px 1px @destructive_color;"},
		{"inputgroup entry, inputgroup entry:focus, inputgroup spinbutton, inputgroup spinbutton:focus", "box-shadow: none; padding-left: 0px; padding-right: 0px; color: @window_fg_color;"},
		{"inputotp .slot", "border-top: 1px solid @input_border_color; border-bottom: 1px solid @input_border_color; border-right: 1px solid @input_border_color;"},
		{"inputotp .slot:first-child", "border-left: 1px solid @input_border_color; border-radius: {r} 0px 0px {r};"},
		{"inputotp .slot:last-child", "border-radius: 0px {r} {r} 0px;"},
		{"inputotp .slot:only-child", "border-radius: {r};"},
		{"inputotp:focus .slot:checked", "box-shadow: inset 0px 0px 0px 1px @ring_color;"},
		{"command", "background-color: @popover_bg_color; color: @popover_fg_color; border-radius: {r};"},
		{"command .input", "min-height: 36px; border-bottom: 1px solid @borders; color: @muted_fg_color;"},
		{"command .input entry, command .input entry:focus", "box-shadow: none; padding-left: 0px; padding-right: 0px; background-color: transparent; color: @popover_fg_color;"},
		{"command .heading", "font-weight: 500; line-height: 16px; color: @muted_fg_color; padding: 6px 8px;"},
		{"command .item", "border-radius: {r-4};"},
		{"command .item:selected", "background-color: alpha(@accent_bg_color, 0.15); box-shadow: inset 0px 0px 0px 1px @mark_accent_color;"},
		{"command .item:disabled", "color: @muted_fg_color;"},
		{"command .shortcut", "color: @muted_fg_color; letter-spacing: 1px;"},
		{"command .detail", "color: @muted_fg_color;"},
		{"command .separator", "margin: 4px 0px;"},
		{"command .empty", "padding: 24px 0px; color: @muted_fg_color;"},
		{"combobox > button." + css.Outline + ", datepicker > button." + css.Outline, "padding: 0px 12px;"},
		{"datepicker > button." + css.Outline, "font-weight: 400;"},
		{"datepicker .placeholder", "color: @muted_fg_color;"},
		{"calendar button.nav", "background-color: transparent; border-radius: {r}; color: @window_fg_color;"},
		{"calendar button.nav:hover", "background-color: @muted_bg_color; color: @window_fg_color;"},
		{"event", "border-radius: {r-3}; font-weight: 500;"},
		{"event.lifted", "opacity: 0.4;"},
		{"event.dragging", "box-shadow: 0px 4px 12px alpha(black, 0.25);"},
		{"timegrid .heading, timegrid .hours, monthgrid .heading, agendalist .heading", "color: @muted_fg_color;"},
		{"timegrid .weekend, monthgrid .weekend", "background-color: alpha(@muted_bg_color, 0.35);"},
		{"timegrid .off-hours", "background-color: @muted_bg_color;"},
		{"timegrid .today, monthgrid .today", "background-color: @accent_bg_color; color: @accent_fg_color;"},
		{"monthgrid .title, agendalist .title", "font-weight: 600;"},
		{"timegrid .now", "color: @destructive_color;"},
		{"monthgrid listview, agendalist listview", "background-color: transparent; border: none; padding: 0; border-radius: 0;"},
		{"monthgrid row, agendalist row", "background-color: transparent; border-radius: 0; padding: 0; margin: 0;"},
		{"timegrid button.fold", "background-color: transparent; border-radius: {r-4}; color: @muted_fg_color;"},
		{"timegrid button.fold:hover", "background-color: @muted_bg_color; color: @window_fg_color;"},
		{"sheet .title", "font-weight: 600;"},
		{"sheet .description", "color: @muted_fg_color;"},
		{"sheet button.close", "background-color: transparent; border-radius: {r-4}; color: @muted_fg_color;"},
		{"sheet button.close:hover", "color: @window_fg_color;"},
		{"sidebar .panel", "background-color: @sidebar_bg_color; color: @sidebar_fg_color; border-right: 1px solid @borders; overflow: hidden;"},
		{"sidebar .sheet-panel", "padding: 0px;"},
		{"sidebar .group-label", "font-size: 0.75rem; font-weight: 500; color: @muted_fg_color; padding: 8px 8px 4px 8px;"},
		{"sidebar button.item label", "font-size: 0.875rem;"},
		{"sidebar button.group-label", "background-color: transparent; min-height: 0px; border-radius: {r-2}; font-size: 0.75rem;"},
		{"sidebar button.group-label:hover", "background-color: @muted_bg_color;"},
		{"sidebar button.item", "background-color: transparent; min-height: 32px; padding: 0px 8px; border-radius: {r-2}; font-weight: 400; color: @sidebar_fg_color;"},
		{"sidebar button.item:hover", "background-color: @muted_bg_color;"},
		{"sidebar button.item:checked", "background-color: @muted_bg_color; font-weight: 500;"},
		{"sidebar button.item .badge", "font-size: 0.75rem; font-weight: 500;"},
		{"sidebar .sub", "border-left: 1px solid @borders; margin-left: 14px; padding-left: 8px;"},
		{"sidebar button.trigger", "background-color: transparent; border-radius: {r-2};"},
		{"sidebar button.trigger:hover", "background-color: @muted_bg_color;"},
		{"navigationmenu button.trigger", "background-color: transparent; min-height: 36px; padding: 0px 16px; border-radius: {r-2}; font-weight: 500;"},
		{"navigationmenu button.trigger:hover, navigationmenu button.trigger:checked", "background-color: @muted_bg_color;"},
		{"navigationmenu button.trigger:checked .chevron", "transform: rotate(180deg);"},
		{"navigationmenu .viewport", "padding: 8px;"},
		{"navigationmenu button.link", "background-color: transparent; padding: 12px; border-radius: {r-2}; font-weight: 400;"},
		{"navigationmenu button.link:hover", "background-color: @muted_bg_color;"},
		{"datatable .table", "border: 1px solid @borders; border-radius: {r};"},
		{"columnview listview", "background-color: transparent;"},
		{"columnview .header", "min-height: 40px; border-bottom: 1px solid @borders;"},
		{"columnview .header button", "background-color: transparent; font-weight: 500;"},
		{"columnview .header button:hover", "background-color: @muted_bg_color;"},
		{"columnview row", "border-bottom: 1px solid @borders;"},
		{"columnview row." + listRowLast, "border-bottom: none;"},
		{"columnview row:hover", "background-color: alpha(@muted_bg_color, 0.5);"},
		{"columnview row:selected", "background-color: @muted_bg_color;"},
		{"listview." + css.Card, "padding: " + strconv.Itoa(cardListPad) + "px;"},
		{"shortcutrecorder button." + css.Outline + ".recording", "border-color: @ring_color; box-shadow: inset 0px 0px 0px 1px @ring_color;"},
		{"listview." + css.Card + " row", "border-radius: {r};"},
		{"item", "padding: 16px; border: 1px solid transparent; border-radius: {r};"},
		{"item." + css.Small, "padding: 12px 16px;"},
		{"item." + css.Outline, "border-color: @borders;"},
		{"item." + css.Muted, "background-color: alpha(@muted_bg_color, 0.5); font-size: inherit; color: inherit;"},
		{"item .title", "font-size: 0.875rem; font-weight: 500;"},
		{"item .description", "font-size: 0.875rem; color: @muted_fg_color;"},
		{"item .media", "background-color: @muted_bg_color; border-radius: {r-4};"},
		{"button." + css.Activatable, "padding: 0px; border-radius: {r}; background-color: transparent;"},
		{"item." + css.Activatable + ":hover, button." + css.Activatable + ":hover", "background-color: alpha(@muted_bg_color, 0.5);"},
		{"buttongroup > box > " + anyAsClass, "border-radius: 0px;"},
		{"buttongroup > box > *:first-child", "border-top-left-radius: {r}; border-bottom-left-radius: {r};"},
		{"buttongroup > box > *:last-child", "border-top-right-radius: {r}; border-bottom-right-radius: {r};"},
		{"buttongroup > box > *:not(:first-child)", "border-left-width: 0px;"},
		{"buttongroup.vertical > box > *:first-child", "border-radius: {r} {r} 0px 0px;"},
		{"buttongroup.vertical > box > *:last-child", "border-radius: 0px 0px {r} {r};"},
		{"buttongroup.vertical > box > *:not(:first-child)", "border-left-width: 1px; border-top-width: 0px;"},
		{"buttongroup > box > *:only-child", "border-radius: {r};"},
		{tabLists, "background-color: @muted_bg_color; border-radius: {r+2}; padding: 3px;"},
		{tabTriggers, "background-color: transparent; border-radius: {r}; min-height: 28px; padding: 0px 12px; font-weight: 500; color: @muted_fg_color;"},
		{activeTabs, "background-color: alpha(@accent_bg_color, 0.15); color: @accent_color; box-shadow: inset 0px 0px 0px 1px @accent_bg_color;"},
		{"carousel button.nav", "min-width: 32px; min-height: 32px; padding: 0px; border-radius: 9999px;"},
		{"notebook", "background-color: transparent;"},
		{"notebook > header", "margin-bottom: 8px;"},
		{"tabbar .tab-close-button", "background-color: transparent; border-radius: {r-4};"},
		{"tabbar .tab-close-button:hover", "background-color: @muted_bg_color;"},
		{"skeleton", "background-color: @muted_bg_color; border-radius: {r};"},
		{"bullets", "margin-left: 8px;"},
		{"rows", "border: 1px solid @borders;"},
		{"dialog", "border: 1px solid @borders; border-radius: {r+2};"},
		{"dialog .header .title", "font-size: 1.125rem; font-weight: 600;"},
		{"dialog .description, dialog .footer label", "font-size: 0.875rem;"},
		{"toast", "background-color: @popover_bg_color; color: @popover_fg_color; border: 1px solid @borders; border-radius: {r};"},
		{"menubar", "background-color: @window_bg_color; border: 1px solid @borders; border-radius: {r}; padding: 4px; box-shadow: 0px 1px 2px alpha(black, 0.05);"},
		{"menubar > box > button", "background-color: transparent; border-radius: {r-4}; padding: 4px 8px; min-height: 0px; font-weight: 500;"},
		{"menubar > box > button:hover, menubar > box > button:checked", "background-color: @muted_bg_color;"},
		{"tooltip", "background-color: @window_fg_color; color: @window_bg_color; border-radius: {r}; padding: 6px 12px; " + smallText},
		{"popover, menu", "background-color: @popover_bg_color; color: @popover_fg_color; border: 1px solid @borders; border-radius: {r};"},
	}
}

// darkRules are the dark variants, added on a dark palette: the inputs
// and outline controls take a translucent input fill, and the
// destructive fills soften to 60%.
var darkRules = [][2]string{
	{"entry, spinbutton, textview, inputgroup, inputotp .slot, dropdown > button, combobox > button, datepicker > button, checkbutton check, checkbutton radio", "background-color: alpha(@input_border_color, 0.3);"},
	{"inputgroup entry, inputgroup spinbutton", "background-color: transparent;"},
	{"button." + css.Outline, "background-color: alpha(@input_border_color, 0.3); border-color: @input_border_color;"},
	{"button." + css.Outline + ":hover, dropdown > button:hover", "background-color: alpha(@input_border_color, 0.5);"},
	{"button." + css.DestructiveAction + ", badge." + css.Destructive, "background-color: alpha(@destructive_bg_color, 0.6);"},
	{"button." + css.DestructiveAction + ":hover, button." + css.DestructiveAction + ":active", "background-color: alpha(@destructive_bg_color, 0.5);"},
}

// partRules style widget parts: the level bar's trough, a slider's
// unfilled trough so it shows on any surface, and its offset classes,
// the Card's surface, the progress ring's status fills, and the media
// controls' volume slider length.
var partRules = [][2]string{
	{"levelbar trough", "background-color: alpha(@window_fg_color, " + strconv.FormatFloat(troughAlpha, 'g', -1, 64) + ");"},
	{"levelbar block." + LevelBarOffsetLow, "background-color: @warning_bg_color;"},
	{"levelbar block." + LevelBarOffsetHigh, "background-color: @accent_bg_color;"},
	{"levelbar block." + LevelBarOffsetFull, "background-color: @success_bg_color;"},
	{"card", cardSurface},
	{"bar", "padding: 4px 8px; background-color: @window_bg_color; color: @window_fg_color;"},
	{"bar.vertical", "padding: 8px 4px;"},
	{"button.bar-button", "padding: 4px 8px; min-height: 0px; border-radius: {r-2}; background-color: transparent; font-weight: 500;"},
	{"button.bar-button.vertical", "padding: 6px;"},
	{"button.bar-button > box", "border-spacing: 6px;"},
	{"separator.bar-separator", "color: @borders;"},
	{"button.bar-button:hover, button.bar-button:checked", "background-color: @muted_bg_color;"},
	{"segments button.segment", "min-width: 8px; min-height: 8px; padding: 0px; border-radius: 9999px; background-color: alpha(@window_fg_color, 0.2);"},
	{"segments button.segment:hover", "background-color: alpha(@window_fg_color, 0.4);"},
	{"segments button.segment.occupied", "background-color: alpha(@window_fg_color, 0.5);"},
	{"segments button.segment.urgent", "background-color: @destructive_bg_color;"},
	{"segments button.segment.active", "min-width: 20px; background-color: @accent_bg_color;"},
	{"bar.vertical segments button.segment.active", "min-width: 8px; min-height: 20px;"},
	{"floatingpanel > panel", cardSurface + " box-shadow: 0px 10px 30px alpha(black, 0.25);"},
	{"chip", "padding: 2px 10px; border: 1px solid @borders; border-radius: 9999px; " + smallText + " font-weight: 500; background-color: @secondary_bg_color; color: @window_fg_color;"},
	{"chip.dismissible", "padding-right: 4px;"},
	{"chip colorswatch", "min-width: 12px; min-height: 12px; border-radius: 9999px;"},
	{"chip.dragging", "opacity: 0.5;"},
	{"chip chip", "background-color: @window_bg_color;"},
	{"chip button.dismiss", "min-width: 16px; min-height: 16px; padding: 0px; border-radius: 9999px; background-color: transparent; color: @muted_fg_color;"},
	{"chip button.dismiss:hover", "background-color: @muted_bg_color; color: @window_fg_color;"},
	{"choicechip", "min-height: 32px; padding: 0px 12px; border: 1px solid @borders; border-radius: 9999px; box-sizing: border-box; font-weight: 500; background-color: transparent; color: @window_fg_color;"},
	{"choicechip:hover", "background-color: @muted_bg_color;"},
	{"choicechip:checked", "border-color: @accent_bg_color; background-color: alpha(@accent_bg_color, 0.15); color: @accent_color;"},
	{"colorswatch", "border: 1px solid alpha(@window_fg_color, 0.5); border-radius: {r-4};"},
	{"colorswatch:selected", "box-shadow: 0px 0px 0px 2px @window_bg_color, 0px 0px 0px 4px @ring_color;"},
	{"button.swatch", "background-color: transparent; padding: 4px; min-height: 0px; border-radius: {r-2};"},
	{"button.colorbutton colorswatch", "min-width: 20px; min-height: 20px;"},
	{"progressring." + css.Success + " progress", "background-color: @success_bg_color;"},
	{"progressring." + css.Warning + " progress", "background-color: @warning_bg_color;"},
	{"progressring." + css.Error + " progress", "background-color: @error_bg_color;"},
	{"controls .volume trough", "min-width: 80px;"},
}

// motionTokens are the motion values the theme layer defines
// (@-lys-define), which stylesheets read as var(--lys-duration-short)
// and friends to share one motion language: the durations, the
// standard and emphasized curves, and the springs the surfaces use as
// duration-filling -lys-spring() easings.
func motionTokens(t *Theme, moves bool) [][2]string {
	var short, medium, long time.Duration
	if moves {
		short, medium, long = t.MotionDurations()
	}
	ms := func(d time.Duration) string { return strconv.FormatInt(d.Milliseconds(), 10) + "ms" }
	bez := func(b anim.Bezier) string {
		f := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
		return "cubic-bezier(" + f(b[0]) + ", " + f(b[1]) + ", " + f(b[2]) + ", " + f(b[3]) + ")"
	}
	spring := func(p anim.SpringParams) string {
		return "-lys-spring(" + strconv.FormatFloat(math.Max(0, 1-p.Damping), 'g', 3, 64) + ")"
	}
	return [][2]string{
		{"lys-duration-short", ms(short)},
		{"lys-duration-medium", ms(medium)},
		{"lys-duration-long", ms(long)},
		{"lys-ease-standard", bez(anim.BezierStandard)},
		{"lys-ease-emphasized-decelerate", bez(anim.BezierEmphasizedDecelerate)},
		{"lys-ease-emphasized-accelerate", bez(anim.BezierEmphasizedAccelerate)},
		{"lys-spring-smooth", spring(anim.SpringSmooth)},
		{"lys-spring-snappy", spring(anim.SpringSnappy)},
		{"lys-spring-bouncy", spring(anim.SpringBouncy)},
	}
}

// radii resolves css's radius tokens against radius: a rule's corner
// radius as an offset from the theme's Radius, {r} itself or {r-2} and
// {r+6}, the steps below and above it at scale, so a palette with
// another Radius rounds every rule in proportion; a step never below
// zero.
func radii(css string, radius int, scale float64) string {
	var b strings.Builder
	var digits [20]byte
	for {
		i := strings.Index(css, "{r")
		if i < 0 {
			if b.Len() == 0 {
				return css
			}
			b.WriteString(css)
			return b.String()
		}
		d, n, ok := radiusStep(css[i+2:])
		if !ok {
			b.WriteString(css[:i+1])
			css = css[i+1:]
			continue
		}
		b.WriteString(css[:i])
		if b.Len() == 0 {
			b.Grow(len(css))
		}
		b.Write(strconv.AppendInt(digits[:0], int64(max(0, radius+int(math.Round(float64(d)*scale)))), 10))
		b.WriteString("px")
		css = css[i+2+n:]
	}
}

func radiusStep(s string) (d, n int, ok bool) {
	if s != "" && (s[0] == '+' || s[0] == '-') {
		n = 1
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		if n == 1 {
			return 0, 0, false
		}
		var err error
		if d, err = strconv.Atoi(s[:n]); err != nil {
			return 0, 0, false
		}
	}
	if n >= len(s) || s[n] != '}' {
		return 0, 0, false
	}
	return d, n + 1, true
}

// themeCSS renders the theme layer for t.
func themeCSS(t *Theme, reducedMotion bool) string {
	moves := t.Animations && !reducedMotion
	var b strings.Builder
	pair := func(head, a, mid, z, tail string) {
		b.WriteString(head)
		b.WriteString(a)
		b.WriteString(mid)
		b.WriteString(z)
		b.WriteString(tail)
	}
	rule := func(r [2]string) { pair("", r[0], " { ", r[1], " }\n") }
	for _, tok := range motionTokens(t, moves) {
		pair("@-lys-define ", tok[0], " ", tok[1], ";\n")
	}
	for _, nc := range namedColors(t) {
		pair("@define-color ", nc[0], " ", nc[1], ";\n")
	}
	for _, r := range classRules {
		pair(".", r[0], " { ", r[1], " }\n")
	}
	for _, r := range controlRules() {
		rule(r)
	}
	if t.IsDark() {
		for _, r := range darkRules {
			rule(r)
		}
	}
	if moves {
		// The skeleton's pulse; reduced motion regenerates the layer
		// without it.
		b.WriteString("@keyframes lys-pulse { 50% { opacity: 0.5; } }\nskeleton { animation: lys-pulse 2s cubic-bezier(0.4, 0, 0.6, 1) infinite; }\n")
	}
	for _, r := range partRules {
		rule(r)
	}
	return radii(scaledLengths(b.String(), t.ScaleFactor()), t.Radius, t.ScaleFactor())
}

// scaledLengths writes every pixel length of css at scale: the theme
// layer's sizes are written at scale 1.
func scaledLengths(css string, scale float64) string {
	if scale == 1 {
		return css
	}
	var b strings.Builder
	b.Grow(len(css) + len(css)/8)
	var digits [32]byte
	for {
		i := strings.Index(css, "px")
		if i < 0 {
			b.WriteString(css)
			return b.String()
		}
		start := i
		for start > 0 && (css[start-1] >= '0' && css[start-1] <= '9' || css[start-1] == '.') {
			start--
		}
		n, err := strconv.ParseFloat(css[start:i], 64)
		if start == i || err != nil || start > 0 && isIdentByte(css[start-1]) {
			b.WriteString(css[:i+2])
			css = css[i+2:]
			continue
		}
		b.WriteString(css[:start])
		b.Write(strconv.AppendFloat(digits[:0], math.Round(n*scale*100)/100, 'f', -1, 64))
		b.WriteString("px")
		css = css[i+2:]
	}
}

// isIdentByte reports whether c continues a CSS identifier, so digits
// after it are part of a name rather than a length.
func isIdentByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}
