package bar

import (
	"context"
	"fmt"
	"log"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/shell/service/batteryalert"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// batteryCharging reports whether power flows into the battery: a
// battery plugged in but held (pending charge, as at a charge limit)
// is not charging.
func batteryCharging(state powersupply.DeviceState) bool {
	return state == powersupply.StateCharging
}

// batteryStateLabel reads critical first, then
// charging, plugged in but not charging, full, or on battery.
func batteryStateLabel(dev powersupply.Device) string {
	switch {
	case dev.WarningLevel.Low():
		return shelllocale.T("dropdown-battery-critical")
	case batteryCharging(dev.State):
		return shelllocale.T("dropdown-battery-charging")
	case dev.State == powersupply.StatePendingCharge:
		return shelllocale.T("dropdown-battery-not-charging")
	case dev.State == powersupply.StateFullyCharged:
		return shelllocale.T("dropdown-battery-plugged-in")
	default:
		return shelllocale.T("dropdown-battery-on-battery")
	}
}

// batteryTimeDisplay is the time until full
// while charging, else the time remaining; empty when unknown.
func batteryTimeDisplay(dev powersupply.Device) string {
	remaining, id := dev.TimeToEmpty, "dropdown-battery-time-remaining"
	if batteryCharging(dev.State) {
		remaining, id = dev.TimeToFull, "dropdown-battery-time-until-full"
	}
	seconds := int64(remaining.Seconds())
	if seconds <= 0 {
		return ""
	}
	hours, minutes := seconds/3600, (seconds%3600)/60
	duration := shelllocale.T("dropdown-battery-duration-m", i18n.Str("minutes", strconv.FormatInt(minutes, 10)))
	if hours > 0 {
		duration = shelllocale.T("dropdown-battery-duration-hm",
			i18n.Str("hours", strconv.FormatInt(hours, 10)),
			i18n.Str("minutes", fmt.Sprintf("%02d", minutes)))
	}
	return shelllocale.T(id, i18n.Str("duration", duration))
}

// formatWatts renders one decimal under 10W.
func formatWatts(watts float64) string {
	if watts < 10 {
		return strconv.FormatFloat(watts, 'f', 1, 64) + "W"
	}
	return strconv.FormatFloat(watts, 'f', 0, 64) + "W"
}

func formatWattHours(wh float64) string {
	if wh < 10 {
		return strconv.FormatFloat(wh, 'f', 1, 64) + " Wh"
	}
	return strconv.FormatFloat(wh, 'f', 0, 64) + " Wh"
}

// batteryLevelClass is the gauge and hero percentage class, in UPower's own
// bands: "warn" at the low level `upower.conf` sets, "crit" at critical or
// action, else fallback ("good" for the gauge, "" for the hero percentage).
func batteryLevelClass(dev powersupply.Device, fallback string) string {
	switch dev.WarningLevel {
	case powersupply.WarningCritical, powersupply.WarningAction:
		return "crit"
	case powersupply.WarningLow:
		return "warn"
	}
	return fallback
}

func heroStateClass(dev powersupply.Device) string {
	switch {
	case dev.WarningLevel.Low():
		return "crit"
	case batteryCharging(dev.State):
		return "good"
	}
	return ""
}

func healthClass(capacity float64) string {
	switch {
	case capacity <= 0:
		return "unknown"
	case capacity >= 80:
		return "good"
	case capacity >= 50:
		return "fair"
	}
	return "poor"
}

func healthValue(capacity float64) string {
	if capacity <= 0 {
		return "--"
	}
	return strconv.FormatFloat(capacity, 'f', 0, 64) + "%"
}

// batteryVariants is every variant class a battery label may carry.
var batteryVariants = []string{"crit", "warn", "good", "fair", "poor", "unknown"}

// batteryProfile is one segment of the power-profile control.
type batteryProfile struct {
	name, label string
}

var batteryProfiles = []batteryProfile{
	{powerprofiles.ProfilePowerSaver, "dropdown-battery-profile-saver"},
	{powerprofiles.ProfileBalanced, "dropdown-battery-profile-balanced"},
	{powerprofiles.ProfilePerformance, "dropdown-battery-profile-performance"},
}

// batteryView is the battery dropdown: the battery section (hero,
// gauge, details, charge limit, or the empty state) over the power
// profile section, each following its service while open.
type batteryView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	body *widget.Stack

	heroPct, heroState, heroTime, heroInput *widget.Label
	gauge                                   *widget.LevelBar
	drawValue, drawLabel                    *widget.Label
	capacityValue, capacityLabel            *widget.Label
	healthDot                               *widget.Box
	healthText, healthLabel                 *widget.Label
	health                                  *widget.Box
	chargeCard                              *widget.Box
	charge                                  *widget.Item
	chargeUnsupported                       *widget.Alert
	// chargeFull asks lys-power for a full charge.
	chargeFull *widget.Button
	// chargeFailed says why the last full charge request failed.
	chargeFailed *widget.Alert

	profileButtons map[string]*widget.ToggleButton
	// marking blocks the toggles' handler while the view sets them: only a user's toggle selects a profile.
	marking             bool
	profilesUnavailable *widget.Alert
	// profileFailed says why the last profile write failed.
	profileFailed *widget.Alert
	activeProfile string
	// profileSnap is the daemon's last read (nil: none), and
	// profileBusy holds every segment insensitive while a write runs.
	profileSnap *powerprofiles.Snapshot
	profileBusy bool

	devicesSection *widget.Box
	devices        *widget.Box
	deviceRows     *widgets.KeptRows[peripheralKey, powersupply.Peripheral]

	energy *energySection
	paused *pausedSection

	// device and profiles read the two services; a write's re-read goes
	// through them too, so it can never land after a newer change.
	device      *refresher[*powersupply.Device]
	profiles    *refresher[*powerprofiles.Snapshot]
	peripherals *refresher[[]powersupply.Peripheral]

	*openFollow
}

func batteryDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &batteryView{ctx: ctx, font: font, px: px}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "battery-dropdown")
	v.Append(dropdownHeader(font, symbolic.BatteryFull, shelllocale.T("dropdown-battery-title")), false)
	content := dropdownContent()
	v.body = pageStack()
	empty := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.Unplug,
		shelllocale.T("dropdown-battery-no-battery-title"), shelllocale.T("dropdown-battery-no-battery-description"))
	v.body.Add("empty", empty)
	v.body.Add("battery", v.batterySection())
	content.Append(v.body, false)
	content.Append(v.deviceSection(), false)
	content.Append(v.energySection(), false)
	content.Append(v.pausedSection(), false)
	content.Append(v.profileSection(), false)
	v.Append(content, true)
	v.applyDevice(nil)
	v.applyPeripherals(nil)
	v.applyProfiles(nil)
	if ctx.Battery != nil {
		v.device = newRefresher(ctx, v.life, v.readDevice, v.applyDevice)
		v.peripherals = newRefresher(ctx, v.life, v.readPeripherals, v.applyPeripherals)
	}
	if ctx.PowerProfiles != nil {
		v.profiles = newRefresher(ctx, v.life, v.readProfiles, v.applyProfiles)
	}
	return v
}

// label is an empty label at the dropdown's size; its classes (the
// lys-ui typography among them) set the rest.
func (v *batteryView) label(classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	l.AddClass(classes...)
	return l
}

// classed is a widget carrying classes: setVariant swaps variants on
// labels and the health-dot box alike.
type classed interface {
	widget.Widget
	SetOneClass(set []string, name string)
}

// setVariant swaps w's variant class to class ("" for none); the
// variant's ink is the stylesheet's state rule.
func (v *batteryView) setVariant(w classed, class string) {
	w.SetOneClass(batteryVariants, class)
}

// batterySection builds the battery content on lys-ui's parts: the hero's
// h1 percentage beside its state, the level bar, the details under it,
// and the charge limit as an Item in a card, or an alert where the
// battery has none.
func (v *batteryView) batterySection() widget.Widget {
	th := widget.Current()
	col := widget.NewBox(widget.Column, 2*th.Spacing, 0)

	hero := widget.NewBox(widget.Row, 2*th.Spacing, 0)
	hero.AddClass("battery-hero")
	v.heroPct = v.label("battery-hero-pct", css.H1, css.Numeric)
	hero.Append(v.heroPct, false)
	meta := widget.NewBox(widget.Column, th.Spacing/2, 0)
	meta.AddClass("battery-hero-meta")
	v.heroState = v.label("battery-hero-state", css.Heading)
	v.heroTime = v.label("battery-hero-time", css.DimLabel)
	v.heroInput = v.label("battery-hero-time", css.DimLabel)
	meta.Append(v.heroState, false)
	meta.Append(v.heroTime, false)
	meta.Append(v.heroInput, false)
	hero.AppendAligned(meta, true, widget.AlignCenter)

	v.gauge = widget.NewLevelBar(0)
	v.gauge.AddClass("battery-gauge")

	// details is a CenterBox: the capacity column sits geometrically
	// centered, not stretched between two expanding boxes.
	v.drawValue, v.drawLabel = v.detailLabels()
	v.capacityValue, v.capacityLabel = v.detailLabels()
	details := widget.NewCenterBox(
		v.detail(v.drawValue, v.drawLabel, render.AlignStart),
		v.detail(v.capacityValue, v.capacityLabel, render.AlignStart),
		v.healthDetail())
	details.AddClass("battery-details")
	col.Append(dropdownGroup(hero, v.gauge, details), false)

	v.charge = widget.NewItem(v.font, "", "")
	v.charge.SetSmall(true)
	v.charge.AddClass("charge-limit")
	fullLabel := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-battery-charge-full"), 0)
	v.chargeFull = dropdownButton(fullLabel, v.requestFull, "battery-charge-full", css.Small)
	v.charge.AddAction(v.chargeFull)
	v.chargeCard = widget.NewBox(widget.Column, 0, 0)
	v.chargeCard.AddClass(css.Card)
	v.chargeCard.Append(v.charge, false)
	v.chargeUnsupported = v.infoNote("charge-limit-not-supported", shelllocale.T("dropdown-battery-charge-limit-not-supported"))
	v.chargeFailed = writeAlert(v.font, "charge-limit-failed")
	col.Append(dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-battery-charge-limit")), v.chargeCard, v.chargeUnsupported, v.chargeFailed), false)
	return col
}

// detailLabels is one detail's value, in the heading weight, and its
// caption.
func (v *batteryView) detailLabels() (value, label *widget.Label) {
	value = v.label("battery-detail-value", css.Heading)
	label = v.label("battery-detail-label", css.Caption, css.DimLabel)
	return value, label
}

// detail is one battery-detail column: the value over the label, with
// the given text alignment. The capacity column keeps the default — the CenterBox centers the slot, not the text.
func (v *batteryView) detail(value, label *widget.Label, align render.Alignment) *widget.Box {
	box := widget.NewBox(widget.Column, 0, 0)
	box.AddClass("battery-detail")
	value.SetAlignment(align)
	label.SetAlignment(align)
	box.Append(value, false)
	box.Append(label, false)
	return box
}

// healthDetail is the end slot: the health dot, which the stylesheet
// colors by its variant, beside the value, the label under,
// both end-aligned.
func (v *batteryView) healthDetail() *widget.Box {
	th := widget.Current()
	health := widget.NewBox(widget.Row, th.Spacing/2, 0)
	v.healthDot = statusDot("health-dot")
	v.healthText, v.healthLabel = v.detailLabels()
	health.AppendAligned(v.healthDot, false, widget.AlignCenter)
	health.Append(v.healthText, false)
	v.health = widget.NewBox(widget.Column, 0, 0)
	v.health.AddClass("battery-detail")
	v.health.AppendAligned(health, false, widget.AlignEnd)
	v.healthLabel.SetAlignment(render.AlignEnd)
	v.health.Append(v.healthLabel, false)
	return v.health
}

// infoNote is the note a section shows when a feature is missing: lys-ui's alert with the info icon.
func (v *batteryView) infoNote(class, text string) *widget.Alert {
	a := widget.NewAlert(v.font, text, "")
	a.SetIcon(widget.NewThemeIcon(symbolic.Info, itemIconPx))
	a.AddClass(class)
	return a
}

// profileSection builds PowerProfileSection: the label, the three
// segments, and the daemon-missing note. The segments are toggle
// buttons in a box carrying lys-ui's togglegroup element, so they take
// its segmented-control look while each stays its own toggle: the
// daemon can withhold one, and an unknown profile checks none.
func (v *batteryView) profileSection() widget.Widget {
	seg := widget.NewBox(widget.Row, 0, 0)
	seg.SetElement("togglegroup")
	seg.AddClass("profile-seg")
	// The segments equalize to the widest.
	seg.SetHomogeneous(true)
	v.profileButtons = make(map[string]*widget.ToggleButton, len(batteryProfiles))
	var first *widget.ToggleButton
	for _, p := range batteryProfiles {
		content := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T(p.label), 0)
		content.SetAlignment(render.AlignCenter)
		name := p.name
		// Grouped toggle buttons: activating one releases the
		// others, and the toggled handler selects on activation only.
		b := widget.NewToggleButton(content, 0, 0)
		b.AddClass("profile-seg-btn")
		b.OnToggled = func(active bool) {
			if active && !v.marking {
				v.selectProfile(name)
			}
		}
		if first == nil {
			first = b
		} else {
			b.SetGroup(first)
		}
		v.profileButtons[name] = b
		seg.Append(b, true)
	}
	v.profilesUnavailable = v.infoNote("power-profile-not-available", shelllocale.T("dropdown-battery-power-profile-not-available"))
	v.profileFailed = writeAlert(v.font, "power-profile-failed")
	return dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-battery-power-profile")), seg, v.profilesUnavailable, v.profileFailed)
}

// readDevice is the battery as read now, nil without a source or when
// the read failed.
func (v *batteryView) readDevice(ctx context.Context) *powersupply.Device {
	if v.ctx.Battery == nil {
		return nil
	}
	dev, err := v.ctx.Battery.Read(ctx)
	if err != nil {
		log.Printf("battery: %v", err)
		return nil
	}
	return &dev
}

func (v *batteryView) applyDevice(device *powersupply.Device) {
	if device == nil || !device.IsPresent {
		v.body.Show("empty")
		return
	}
	v.body.Show("battery")
	dev := *device
	charging := batteryCharging(dev.State)

	v.heroPct.SetText(strconv.Itoa(int(dev.Percentage)) + "%")
	v.setVariant(v.heroPct, batteryLevelClass(dev, ""))
	v.heroState.SetText(batteryStateLabel(dev))
	v.setVariant(v.heroState, heroStateClass(dev))
	remaining := batteryTimeDisplay(dev)
	v.heroTime.SetText(remaining)
	v.heroTime.SetVisible(remaining != "")
	v.heroInput.SetText(shelllocale.T("dropdown-battery-input-watts", i18n.Str("watts", formatWatts(dev.EnergyRate))))
	v.heroInput.SetVisible(charging && dev.EnergyRate > 0)

	v.gauge.SetValue(min(max(dev.Percentage, 0), 100) / 100)
	v.setVariant(v.gauge, batteryLevelClass(dev, "good"))

	v.drawValue.SetText(formatWatts(dev.EnergyRate))
	v.capacityValue.SetText(formatWattHours(dev.EnergyFull))
	if charging {
		v.drawLabel.SetText(shelllocale.T("dropdown-battery-input"))
		v.capacityLabel.SetText(shelllocale.T("dropdown-battery-charged"))
	} else {
		v.drawLabel.SetText(shelllocale.T("dropdown-battery-draw"))
		v.capacityLabel.SetText(shelllocale.T("dropdown-battery-capacity"))
	}
	v.health.SetVisible(dev.Capacity > 0)
	v.setVariant(v.healthDot, healthClass(dev.Capacity))
	v.healthText.SetText(healthValue(dev.Capacity))
	v.healthLabel.SetText(healthCaption(dev.ChargeCycles))

	v.applyChargeLimit()
}

// healthCaption names the health detail, with the cycle count when the
// battery reports one.
func healthCaption(cycles uint32) string {
	if cycles == 0 {
		return shelllocale.T("dropdown-battery-health")
	}
	return shelllocale.T("dropdown-battery-health-cycles", i18n.Int("cycles", int64(cycles)))
}

// applyChargeLimit shows lys-power's charge policy and its charge to
// full while it manages the battery, else that no limit is held.
func (v *batteryView) applyChargeLimit() {
	st, ok := v.chargePolicy()
	v.chargeCard.SetVisible(ok)
	v.chargeUnsupported.SetVisible(!ok)
	v.chargeFull.SetVisible(ok && !st.Reason.Full())
	if ok {
		v.charge.SetTitle(chargeExplanation(st, v.timeOfDay))
	}
}

// chargePolicy is lys-power's charge policy, false while lys-power is
// not running or manages no battery.
func (v *batteryView) chargePolicy() (charge.State, bool) {
	if v.ctx.Charge == nil {
		return charge.State{}, false
	}
	return managedCharge(v.ctx.Charge)
}

// timeOfDay renders t in the shell's clock format and zone.
func (v *batteryView) timeOfDay(t time.Time) string {
	t = t.In(v.ctx.Clock.Now().Location())
	return clockText(t, shellClock(v.ctx.Config), shelllocale.ClockNames())
}

// requestFull asks lys-power for a full charge off the loop, the button
// insensitive meanwhile; a failure says why under the card.
func (v *batteryView) requestFull() {
	src := v.ctx.Charge
	if src == nil {
		return
	}
	v.chargeFull.SetEnabled(false)
	serviceWrite(v.ctx, src.ChargeFull, func(err error) {
		v.chargeFull.SetEnabled(true)
		reportWrite(v.chargeFailed, "battery", shelllocale.T("dropdown-battery-charge-full-failed"), err)
	})
}

// readProfiles reads the daemon; nil when it is absent, so every
// segment disables (ServiceUnavailable).
func (v *batteryView) readProfiles(ctx context.Context) *powerprofiles.Snapshot {
	if v.ctx.PowerProfiles == nil {
		return nil
	}
	snap, err := v.ctx.PowerProfiles.Read(ctx)
	if err != nil || !snap.Available {
		return nil
	}
	return &snap
}

// applyProfiles marks the active segment and disables the ones the
// daemon does not offer; none offered shows the note.
func (v *batteryView) applyProfiles(snap *powerprofiles.Snapshot) {
	v.profileSnap = snap
	v.activeProfile = powerprofiles.ProfileBalanced
	if snap != nil {
		v.activeProfile = snap.Active
	}
	available := v.availableProfiles()
	for _, p := range batteryProfiles {
		v.markProfile(p.name, slices.Contains(available, p.name) && p.name == v.activeProfile)
	}
	v.senseProfiles()
	v.profilesUnavailable.SetVisible(len(available) == 0)
}

// availableProfiles are the profiles the daemon offers.
func (v *batteryView) availableProfiles() []string {
	if v.profileSnap == nil {
		return nil
	}
	return v.profileSnap.Profiles
}

// senseProfiles makes the segments the daemon offers sensitive, unless
// a write runs.
func (v *batteryView) senseProfiles() {
	available := v.availableProfiles()
	for _, p := range batteryProfiles {
		v.profileButtons[p.name].SetEnabled(!v.profileBusy && slices.Contains(available, p.name))
	}
}

// markProfile sets a segment's toggle without selecting anything;
// :checked selects the sheet's accent
// rule.
func (v *batteryView) markProfile(name string, active bool) {
	v.marking = true
	v.profileButtons[name].SetActive(active)
	v.marking = false
}

// selectProfile toggles the segment at once and the write runs off the
// loop, every segment insensitive meanwhile. A failure marks the
// profile that was active again and says why under the segments in the
// same turn of the loop, and the re-read after the write then marks the
// profile the daemon holds.
func (v *batteryView) selectProfile(name string) {
	src := v.ctx.PowerProfiles
	if src == nil || name == v.activeProfile || v.profileBusy {
		return
	}
	previous := v.activeProfile
	v.markActiveProfile(name)
	v.profileBusy = true
	v.senseProfiles()
	serviceWrite(v.ctx, func(ctx context.Context) error {
		return src.SetActive(ctx, name)
	}, func(err error) {
		v.profileBusy = false
		if err != nil {
			v.markActiveProfile(previous)
		}
		v.senseProfiles()
		reportWrite(v.profileFailed, "battery", shelllocale.T("power-profiles-switch-failed"), err)
		if v.profiles != nil {
			v.profiles.request()
		}
	})
}

// markActiveProfile marks name as the active segment alone.
func (v *batteryView) markActiveProfile(name string) {
	for _, p := range batteryProfiles {
		v.markProfile(p.name, p.name == name)
	}
	v.activeProfile = name
}

// follow tracks both services until the dropdown closes.
func (v *batteryView) follow(life context.Context) {
	if src := v.ctx.Battery; src != nil {
		followInto(life, "battery", src.Subscribe, v.device)
		followInto(life, "battery peripherals", src.SubscribePeripherals, v.peripherals)
	}
	if src := v.ctx.PowerProfiles; src != nil {
		followInto(life, "power profiles", src.Subscribe, v.profiles)
	}
	if src := v.ctx.Charge; src != nil {
		followTicks(life, src.Subscribe, func() { v.ctx.Invoke(v.applyChargeLimit) })
	}
	v.energy.follow(life)
	v.paused.follow(life)
}

// deviceSection lists the peripherals the kernel reports, hidden while
// there are none.
func (v *batteryView) deviceSection() widget.Widget {
	v.devices = widget.NewBox(widget.Column, 0, 0)
	v.deviceRows = widgets.NewKeptRows(peripheralKeyOf, v.deviceRow)
	v.devices.AddClass(css.Card)
	v.devicesSection = dropdownSection(sectionLabel(v.font, shelllocale.T("dropdown-battery-devices")), v.devices)
	return v.devicesSection
}

func (v *batteryView) readPeripherals(ctx context.Context) []powersupply.Peripheral {
	list, err := v.ctx.Battery.Peripherals(ctx)
	if err != nil {
		log.Printf("battery: %v", err)
		return nil
	}
	return list
}

// peripheralKey is what makes a row its peripheral's: its charge is set
// in place.
type peripheralKey struct{ id, title, icon string }

func peripheralKeyOf(p powersupply.Peripheral) peripheralKey {
	return peripheralKey{id: p.Name, title: batteryalert.PeripheralName(p), icon: batteryalert.PeripheralIcon(p)}
}

// applyPeripherals lists the devices.
func (v *batteryView) applyPeripherals(list []powersupply.Peripheral) {
	v.devices.SetChildren(v.deviceRows.Of(list)...)
	v.devicesSection.SetVisible(len(list) > 0)
}

// deviceRow is a peripheral's icon ringed by its charge, its name and
// its percentage.
func (v *batteryView) deviceRow(p powersupply.Peripheral) widgets.KeptRow[powersupply.Peripheral] {
	row := widget.NewItem(v.font, batteryalert.PeripheralName(p), "")
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("battery-device")
	ring := newGlyphRing(batteryalert.PeripheralIcon(p), 0)
	row.SetMedia(ring, widget.MediaBare)
	return widgets.KeptRow[powersupply.Peripheral]{Root: row, Show: func(p powersupply.Peripheral) {
		percent := uint8(min(max(math.Round(p.Percentage), 0), 100))
		ring.setPercent(percent)
		row.SetDescription(strconv.Itoa(int(percent)) + "%")
	}}
}
