package config

import (
	"github.com/stubbedev/lys/desktop/service/notifications/notifypolicy"
	"github.com/stubbedev/lys/desktop/service/sounds/soundpolicy"
)

// NotificationConfig configures the notification module.
//
// Notification center: icon in the bar, dropdown with history, DND toggle.
//
// Each bell icon is also put in the state it stands for: `idle`,
// `unread` or `dnd`. The default is one animated icon that declares
// them, so a change animates; an icon without states ignores them.
type NotificationConfig struct {
	// Enable the notifications service and module.
	Enabled bool `cfg:"enabled"`
	// Icon shown when no notifications and DND is off.
	IconName string `cfg:"icon-name"`
	// Icon shown when notifications exist.
	IconUnread string `cfg:"icon-unread"`
	// Icon shown when Do Not Disturb is active.
	IconDnd string `cfg:"icon-dnd"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// When the label beside the icon shows the unread notification count;
	// `hover` grows it out while the pointer is on the module.
	Label LabelMode `cfg:"label"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click.
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click. Default toggles Do Not Disturb.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
	// App-name or desktop-entry globs whose notifications are blocked entirely.
	//
	// Matched notifications are silently dropped.
	// Supports `*` (any characters) and `?` (single character).
	//
	// Examples: `["notify-send", "*chromium*", "Vivaldi*"]`
	Blocklist []string `cfg:"blocklist"`
	// Do-not-disturb rules: critical and allowed apps through, a schedule,
	// and turning it on while sharing the screen or in fullscreen.
	Dnd NotificationDndConfig `cfg:"dnd"`
	// Which notifications play a sound: `off`, `critical` (urgent ones
	// only), or `all`. Sounds stay silent in do-not-disturb, while the
	// screen is shared or recorded, and while the default output is muted.
	Sounds NotificationSounds `cfg:"sounds"`
	// Sound theme name a notification without its own sound plays, and
	// what a sound the theme lacks falls back to.
	SoundDefault string `cfg:"sound-default"`
	// Sound theme name a reminder of lys-calendar plays, also while only
	// critical notifications do. Empty has reminders sound as any other
	// notification does.
	SoundReminders string `cfg:"sound-reminders"`
	// App-name or desktop-entry globs whose notifications never play a
	// sound.
	SoundMuteApps []string `cfg:"sound-mute-apps"`
	// Volume of notification sounds, as a percentage of the sound as
	// recorded.
	SoundVolume Percentage `cfg:"sound-volume"`
	// How notification icons are resolved.
	//
	// | Mode | Per-notification image | No image provided |
	// |------|----------------------|-------------------|
	// | `automatic` | Shows the image | Mapped icon |
	// | `mapped` | Ignored | Mapped icon |
	// | `application` | Shows the image | App's generic icon, then mapped fallback |
	IconSource IconSource `cfg:"icon-source"`
	// How many of the newest notifications the history keeps in memory.
	// Older ones stay on disk and load as the dropdown scrolls to them.
	HistoryMemory NotificationHistoryMemory `cfg:"history-memory"`
	// How many notifications the history keeps on disk. The oldest are
	// deleted past it.
	HistoryStored NotificationHistoryStored `cfg:"history-stored"`
	// Screen position for popup notifications.
	PopupPosition ScreenPosition `cfg:"popup-position"`
	// Maximum number of popups visible at once.
	PopupMaxVisible uint32 `cfg:"popup-max-visible"`
	// Order in which popups stack on screen.
	PopupStackingOrder StackingOrder `cfg:"popup-stacking-order"`
	// Which popups collapse into one stack: the newest card in front, up
	// to two older ones peeking out behind it, and a count of the rest.
	// Hovering a stack fans it out into a list.
	PopupStack PopupStack `cfg:"popup-stack"`
	// Maximum popup display duration in milliseconds.
	//
	// Applications may request a shorter timeout, which takes precedence.
	PopupDuration uint32 `cfg:"popup-duration"`
	// Pause popup auto-dismiss timer on hover.
	PopupHoverPause bool `cfg:"popup-hover-pause"`
	// Horizontal margin from screen edges. Accepts a scale multiplier or
	// pixels (e.g. `"12px"`).
	PopupMarginX Size `cfg:"popup-margin-x"`
	// Vertical margin from screen edges. Accepts a scale multiplier or pixels
	// (e.g. `"12px"`).
	PopupMarginY Size `cfg:"popup-margin-y"`
	// Gap between stacked popups: a multiplier of the default 8px (`1.0` =
	// default) or absolute pixels.
	PopupGap Size `cfg:"popup-gap"`
	// Target monitor: "primary" (lys-wm's primary_output, else the first output) or a connector name like "DP-1".
	PopupMonitor PopupMonitor `cfg:"popup-monitor"`
	// Layer-shell layer popup notifications are placed on.
	//
	// When `general.tearing-mode` is enabled, `overlay` is demoted to `top`
	// to allow fullscreen tearing.
	PopupLayer Layer `cfg:"popup-layer"`
	// What happens when the close button on a popup is clicked.
	PopupCloseBehavior PopupCloseBehavior `cfg:"popup-close-behavior"`
	// Display drop shadow on popup cards.
	PopupShadow bool `cfg:"popup-shadow"`
	// Opacity of a popup card's frosted surface at rest (0-100). The card
	// under the pointer is opaque, and so is every card where the
	// compositor cannot blur what is behind the popups.
	PopupOpacity Percentage `cfg:"popup-opacity"`
	// Minimum urgency level that displays a colored urgency bar.
	PopupUrgencyBar UrgencyBarThreshold `cfg:"popup-urgency-bar"`
	// Dynamic color thresholds based on notification count.
	//
	// Entries are checked in order; the last matching entry wins for each
	// color slot. Use `above` for high-value warnings (e.g., many unread
	// notifications).
	//
	// ## Example
	//
	// ```yaml
	// modules:
	//   notifications:
	//     thresholds:
	//       - above: 5
	//         icon-color: status-warning
	//         label-color: status-warning
	//       - above: 20
	//         icon-color: status-error
	//         label-color: status-error
	// ```
	Thresholds []ThresholdEntry `cfg:"thresholds"`
}

// DefaultsNotification returns the schema defaults.
func DefaultsNotification() NotificationConfig {
	return NotificationConfig{
		Enabled:            true,
		IconName:           NotificationAnimatedIcon,
		IconUnread:         NotificationAnimatedIcon,
		IconDnd:            NotificationAnimatedIcon,
		BorderShow:         false,
		BorderColor:        TokenGreen.Color(),
		IconShow:           true,
		Tooltip:            true,
		IconColor:          ColorValue{Kind: ColorAuto},
		IconBgColor:        TokenGreen.Color(),
		Label:              LabelHover,
		LabelColor:         TokenFgDefault.Color(),
		LabelMaxLength:     0,
		ButtonBgColor:      TokenBgSurfaceElevated.Color(),
		LeftClick:          OpenDropdown(DropdownNotification),
		RightClick:         ParseClickAction(ShellBuiltinDndToggle.String()),
		MiddleClick:        ClickAction{},
		ScrollUp:           ClickAction{},
		ScrollDown:         ClickAction{},
		Blocklist:          []string{},
		Dnd:                DefaultsNotificationDnd(),
		Sounds:             NotificationSoundsCritical,
		SoundDefault:       "message-new-instant",
		SoundReminders:     "",
		SoundMuteApps:      []string{},
		SoundVolume:        100,
		IconSource:         IconSourceAutomatic,
		HistoryMemory:      NotificationHistoryMemory{limit: notifypolicy.DefaultMemoryLimit()},
		HistoryStored:      NotificationHistoryStored{limit: notifypolicy.DefaultStoredLimit()},
		PopupPosition:      ScreenTopRight,
		PopupMaxVisible:    5,
		PopupStackingOrder: StackingOrderNewestFirst,
		PopupStack:         PopupStackPerApp,
		PopupDuration:      5000,
		PopupHoverPause:    true,
		PopupMarginX:       Size{Value: 0, Unit: SizeMultiplier},
		PopupMarginY:       Size{Value: 0, Unit: SizeMultiplier},
		PopupGap:           Size{Value: 1, Unit: SizeMultiplier},
		PopupLayer:         LayerOverlay,
		PopupCloseBehavior: PopupCloseBehaviorDismiss,
		PopupShadow:        true,
		PopupOpacity:       75,
		PopupUrgencyBar:    UrgencyBarThresholdCritical,
		Thresholds:         []ThresholdEntry{},
	}
}

// Clicks returns the five input bindings.
func (c NotificationConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}

// StackingOrder is part of the notification module's configuration.
//
// Order in which popups are stacked on screen.
type StackingOrder string

// StackingOrder values.
const (
	// Newest notifications appear closest to the configured position.
	StackingOrderNewestFirst StackingOrder = "newest-first"
	// Oldest notifications appear closest to the configured position.
	StackingOrderOldestFirst StackingOrder = "oldest-first"
)

func (StackingOrder) variants() []string {
	return names(StackingOrderNewestFirst, StackingOrderOldestFirst)
}

// PopupStack is which notification popups share a stack.
type PopupStack string

// PopupStack values.
const (
	// Popups from the same app share a stack.
	PopupStackPerApp PopupStack = "per-app"
	// Every popup shares one stack.
	PopupStackAll PopupStack = "all"
	// Every popup is a card of its own.
	PopupStackOff PopupStack = "off"
)

func (PopupStack) variants() []string {
	return names(PopupStackPerApp, PopupStackAll, PopupStackOff)
}

// PopupCloseBehavior is part of the notification module's configuration.
//
// Behavior when the close button is clicked on a popup card.
type PopupCloseBehavior string

// PopupCloseBehavior values.
const (
	// Hide the popup; notification stays in history.
	PopupCloseBehaviorDismiss PopupCloseBehavior = "dismiss"
	// Remove the notification entirely.
	PopupCloseBehaviorRemove PopupCloseBehavior = "remove"
)

func (PopupCloseBehavior) variants() []string {
	return names(PopupCloseBehaviorDismiss, PopupCloseBehaviorRemove)
}

// UrgencyBarThreshold is part of the notification module's configuration.
//
// Minimum urgency level that shows a colored urgency bar on popup cards.
//
// All urgency levels at or above the threshold display the bar.
// For example, `Normal` shows bars on both normal and critical popups.
type UrgencyBarThreshold string

// UrgencyBarThreshold values.
const (
	// Show urgency bars on all popups.
	UrgencyBarThresholdLow UrgencyBarThreshold = "low"
	// Show urgency bars on normal and critical popups.
	UrgencyBarThresholdNormal UrgencyBarThreshold = "normal"
	// Show urgency bars on critical popups only.
	UrgencyBarThresholdCritical UrgencyBarThreshold = "critical"
	// Never show urgency bars.
	UrgencyBarThresholdNone UrgencyBarThreshold = "none"
)

func (UrgencyBarThreshold) variants() []string {
	return names(UrgencyBarThresholdLow, UrgencyBarThresholdNormal, UrgencyBarThresholdCritical, UrgencyBarThresholdNone)
}

// IconSource is part of the notification module's configuration.
//
// Source for resolving notification icons.
type IconSource string

// IconSource values.
const (
	// Use per-notification images when provided, otherwise lys-shell's mapped icon.
	IconSourceAutomatic IconSource = "automatic"
	// Always use lys-shell's mapped icons regardless of what the app provides.
	IconSourceMapped IconSource = "mapped"
	// Use the full application icon chain, falling back to mapped if unavailable.
	IconSourceApplication IconSource = "application"
)

func (IconSource) variants() []string {
	return names(IconSourceAutomatic, IconSourceMapped, IconSourceApplication)
}

// Popup spacing bases (in rem) the margin and gap multipliers scale.
const (
	PopupMarginBaseRem = 0.75
	PopupGapBaseRem    = 0.5
)

// NotificationHistoryMemory is how many of the newest notifications
// the history keeps in memory, refused at load outside its range.
//
// Notifications kept in memory.
type NotificationHistoryMemory struct{ limit notifypolicy.MemoryLimit }

// Limit is the validated bound.
func (m NotificationHistoryMemory) Limit() notifypolicy.MemoryLimit { return m.limit }

// UnmarshalConfig implements Unmarshaler.
func (m *NotificationHistoryMemory) UnmarshalConfig(v any) error {
	n, err := decodeInteger[int64](v)
	if err != nil {
		return err
	}
	limit, err := notifypolicy.NewMemoryLimit(n)
	if err != nil {
		return err
	}
	m.limit = limit
	return nil
}

// MarshalConfig implements Marshaler.
func (m NotificationHistoryMemory) MarshalConfig() any { return int64(m.limit.Count()) }

func (NotificationHistoryMemory) configSchema(*schemaGen) Schema {
	return uint32RangeSchema(typeOf[NotificationHistoryMemory](), notifypolicy.MinHistoryMemory, notifypolicy.MaxHistoryMemory)
}

// NotificationHistoryStored is how many notifications the history keeps
// on disk, refused at load outside its range.
//
// Notifications kept on disk.
type NotificationHistoryStored struct{ limit notifypolicy.StoredLimit }

// Limit is the validated bound.
func (m NotificationHistoryStored) Limit() notifypolicy.StoredLimit { return m.limit }

// UnmarshalConfig implements Unmarshaler.
func (m *NotificationHistoryStored) UnmarshalConfig(v any) error {
	n, err := decodeInteger[int64](v)
	if err != nil {
		return err
	}
	limit, err := notifypolicy.NewStoredLimit(n)
	if err != nil {
		return err
	}
	m.limit = limit
	return nil
}

// MarshalConfig implements Marshaler.
func (m NotificationHistoryStored) MarshalConfig() any { return int64(m.limit.Count()) }

func (NotificationHistoryStored) configSchema(*schemaGen) Schema {
	return uint32RangeSchema(typeOf[NotificationHistoryStored](), notifypolicy.MinHistoryStored, notifypolicy.MaxHistoryStored)
}

// NotificationSounds is which notifications play a sound.
//
// Notification sound mode.
type NotificationSounds string

// NotificationSounds values.
const (
	// No notification plays a sound.
	NotificationSoundsOff NotificationSounds = "off"
	// Critical notifications play a sound.
	NotificationSoundsCritical NotificationSounds = "critical"
	// Every notification plays a sound.
	NotificationSoundsAll NotificationSounds = "all"
)

func (NotificationSounds) variants() []string {
	return names(NotificationSoundsOff, NotificationSoundsCritical, NotificationSoundsAll)
}

// SoundPolicy is the sound keys as the announcer applies them.
func (c NotificationConfig) SoundPolicy() soundpolicy.Policy {
	modes := map[NotificationSounds]soundpolicy.Mode{
		NotificationSoundsOff:      soundpolicy.Off,
		NotificationSoundsCritical: soundpolicy.Critical,
		NotificationSoundsAll:      soundpolicy.All,
	}
	return soundpolicy.Policy{Mode: modes[c.Sounds], Default: c.SoundDefault, Reminder: c.SoundReminders, MuteApps: c.SoundMuteApps, Volume: float64(c.SoundVolume) / 100}
}
