package bar

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// dashboardPoll paces what has no change signal while the dashboard is
// open: system stats, network rates, and the media position, stretched
// under Low Power.
const dashboardPoll = time.Second

const dashboardDiskPolls = 30

const dashboardReadTimeout = 2 * time.Second

// dashboardView is the dashboard dropdown (dropdowns/dashboard): quick
// actions, the volume control, now playing, battery and network, the
// system rings, and the user session, following their services while
// open.
type dashboardView struct {
	widget.Base
	*livePanel

	root   *widget.Box
	scroll *widget.Scroll
	quick  *widget.Grid
	diskIn int
}

// dashboardReads are the services the dashboard reads.
const dashboardReads = readNetwork | readProfiles | readBattery | readRadios | readSink

func dashboardDropdown(ctx ModuleContext) widget.Widget {
	return newDashboardDropdown(ctx, rfkill.New(rfkill.DevicePath))
}

// newDashboardDropdown is the dashboard with its airplane toggle on
// radios.
func newDashboardDropdown(ctx ModuleContext, radios radioSource) widget.Widget {
	v := &dashboardView{livePanel: newLivePanel(ctx, "dashboard", dashboardReads, radios)}
	v.pollStart = func() { v.diskIn = 0 }
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.AddClass("dropdown", "dashboard-dropdown")
	v.root.Append(v.header(), false)
	// The content's inset sits outside the scroll: .dropdown-content >
	// .dashboard-scroll > .dashboard-content-box.
	content := dropdownContent()
	sections := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
	sections.AddClass("dashboard-content-box")
	sections.Append(v.quickActions(), false)
	// The volume and media cards are always present; their no-device
	// and empty states live inside.
	sections.Append(v.controls(), false)
	sections.Append(v.media(), false)
	sections.Append(v.infoRow(), false)
	sections.Append(v.systemStats(), false)
	if ctx.PowerMenu != nil {
		sections.Append(userSessionSection(ctx), false)
	}
	v.scroll = growingScroll(dropdownScroll(sections, "dashboard-scroll"))
	content.Append(v.scroll, true)
	v.root.Append(content, true)
	v.apply(panelReadings{})
	return v
}

func (v *dashboardView) Measure(axis widget.Axis, forSize int) widget.Sizes {
	widget.SetParents(v, v.root)
	return v.root.Measure(axis, forSize)
}

func (v *dashboardView) Arrange(r render.Rect) {
	v.ArrangeSelf(r)
	widget.SetParents(v, v.root)
	widget.ArrangeOwn(v.root, r)
}

func (v *dashboardView) Paint(cv *render.Canvas) { widget.PaintChild(cv, v.root) }

func (v *dashboardView) Children() []widget.Widget { return v.AppendChildren(nil) }

// AppendChildren appends the children onto buf, the buffered tree walks' form.
func (v *dashboardView) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, v.root)
}

func (v *dashboardView) HitTest(pt widget.Point) widget.Widget { return v.root.HitTest(pt) }

// quickActionTilePx is a quick action's square icon tile.
const quickActionTilePx = 40

// quickActionTile is a quick action's column: the icon on its square
// tile over the label, the theme's half spacing apart. The column
// centers in the button, and the tile and label center in the column,
// so the tile stays its square instead of stretching across the cell.
func quickActionTile(icon *widget.Icon, label widget.Widget) *widget.Box {
	col := widget.NewBox(widget.Column, widget.Current().Spacing/2, 0)
	col.SetHAlign(widget.AlignCenter)
	col.SetVAlign(widget.AlignCenter)
	tile := widget.NewBox(widget.Row, 0, 0)
	tile.AddClass("quick-action-icon")
	tile.SetSizeRequest(quickActionTilePx, quickActionTilePx)
	tile.AppendAligned(icon, true, widget.AlignCenter)
	col.AppendAligned(tile, false, widget.AlignCenter)
	col.AppendAligned(label, false, widget.AlignCenter)
	return col
}

// header is the dropdown header with the open-settings action.
func (v *dashboardView) header() widget.Widget {
	settings := iconButton(widget.NewThemeIcon(symbolic.Settings, itemIconPx), shelllocale.T("dropdown-dashboard-open-settings"), func() {
		v.ctx.RunShell(settingspage.Program)
	}, css.Ghost, css.Icon)
	settings.AddClass("dashboard-settings-btn")
	return dropdownHeader(v.font, symbolic.LayoutDashboard, shelllocale.T("dropdown-dashboard-title"), settings)
}

// quickActions: wifi, bluetooth, airplane, do not
// disturb, idle inhibit, and power saver toggles.
func (v *dashboardView) quickActions() widget.Widget {
	card := dashboardCard()
	th := widget.Current()
	grid := widget.NewGrid(th.Spacing, th.Spacing).SetColumnHomogeneous(true).SetRowHomogeneous(true)
	grid.AddClass("quick-actions")
	card.Append(grid, false)
	v.quick = grid
	failed := writeAlert(v.font, "quick-action-failed")
	card.Append(failed, false)
	dnd := v.dndSwitch()
	switches := []*panelSwitch{v.wifiSwitch(), v.bluetoothSwitch(), v.airplaneSwitch(), dnd, v.idleSwitch(), v.saverSwitch()}
	icons := make([]*widget.Icon, len(switches))
	for i, s := range switches {
		icons[i] = widget.NewThemeIcon(s.glyph(), itemIconPx)
		lbl := v.label(shelllocale.T(s.labelID))
		lbl.AddClass("quick-action-label", css.Caption)
		lbl.SetEllipsize(widget.EllipsizeEnd)
		s.btn = dropdownButton(quickActionTile(icons[i], lbl), func() { v.press(s, failed) }, "quick-action")
		grid.Attach(s.btn, i%3, i/3, 1, 1)
	}
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		for i, s := range switches {
			s.refresh(r)
			setClass(s.btn, "active", s.on)
			icons[i].SetThemeName(s.glyph())
		}
		if n := v.ctx.Notifications; n != nil {
			dnd.btn.SetTooltip(focusText(n.Focus()))
		}
	})
	return card
}

// controls is the volume card: mute with the level's icon, the
// debounced slider, and the output device's name with the switch to
// the next output, inside the .dashboard-controls box.
func (v *dashboardView) controls() widget.Widget {
	card := v.card(symbolic.AudioLines, shelllocale.T("dropdown-dashboard-volume"))
	th := widget.Current()
	controls := widget.NewBox(widget.Column, th.Spacing/2, 0)
	controls.AddClass("dashboard-controls")
	var outputs []pulse.OutputDevice
	failed, written := v.volumeFailed()
	volume := v.volumeControl(audioOutput, written)
	controls.Append(volume.row, false)
	deviceRow := widget.NewBox(widget.Row, th.Spacing/2, 0)
	deviceRow.AddClass("controls-device-row")
	device := v.cappedLabel("controls-device", css.Caption, css.DimLabel)
	device.SetText(shelllocale.T("dropdown-dashboard-no-device"))
	deviceRow.AppendAligned(device, true, widget.AlignCenter)
	switchOutput := iconButton(widget.NewThemeIcon(symbolic.ArrowLeftRight, itemIconPx), shelllocale.T("dropdown-dashboard-switch-output"), func() {
		src := v.ctx.Pulse
		next, ok := nextAfter(outputs, func(d pulse.OutputDevice) bool { return d.Key == volume.device.Key })
		if !ok {
			return
		}
		serviceWrite(v.ctx, func(c context.Context) error { return src.SetDefault(c, next.Key) }, written)
	}, css.Ghost, css.Icon, css.Small)
	switchOutput.AddClass("output-switch-btn")
	switchOutput.SetVisible(false)
	deviceRow.AppendAligned(switchOutput, false, widget.AlignCenter)
	controls.Append(deviceRow, false)
	card.Append(controls, false)
	card.Append(failed, false)
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		outputs = r.outputs
		switchOutput.SetVisible(len(outputs) > 1)
		volume.show(r.sink, r.sinkOK)
		if !r.sinkOK {
			device.SetText(shelllocale.T("dropdown-dashboard-no-device"))
			return
		}
		device.SetText(r.sink.Description)
	})
	return card
}

// infoRow is the battery and network cards side by side at equal
// widths; without a battery the network card has the row. The network
// card puts upload and download on one line while it has the row, and
// stacks them while it shares it with the battery card.
func (v *dashboardView) infoRow() widget.Widget {
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.AddClass("dashboard-info-row")
	row.SetHomogeneous(true)
	network, speeds := v.network()
	if v.ctx.Battery == nil {
		row.Append(network, true)
		return row
	}
	battery := v.battery()
	row.Append(battery, true)
	row.Append(network, true)
	v.refreshers = append(v.refreshers, func(panelReadings) {
		speeds.SetAxis(networkSpeedsAxis(battery.Visible()))
	})
	return row
}

// networkSpeedsAxis lays the speeds out in a column beside the battery
// card, else in a row.
func networkSpeedsAxis(sharesRow bool) widget.Axis {
	if sharesRow {
		return widget.Column
	}
	return widget.Row
}

func dashboardBatteryIcon(percent float64, charging bool) string {
	switch {
	case charging:
		return symbolic.BatteryCharging
	case percent > 75:
		return symbolic.BatteryFull
	case percent > 50:
		return symbolic.BatteryMedium
	case percent > 25:
		return symbolic.BatteryLow
	}
	return symbolic.BatteryWarning
}

// dashboardChargeLimit names the limit lys-power holds the battery at,
// "" while it holds none.
func dashboardChargeLimit(st charge.State, running bool) string {
	if !running || st.Reason != charge.ReasonHolding {
		return ""
	}
	return shelllocale.T("dropdown-battery-limit-to", i18n.Str("threshold", strconv.Itoa(st.Limit.Percent())))
}

// battery is the battery card: icon and percent, the gauge, then what
// the power-saver toggle cannot say: whether it charges, the time left
// or until full, and the charge limit in force, tinted by the battery's
// thresholds. The card shows only while a battery is present: a
// desktop without one leaves the network
// card the row.
func (v *dashboardView) battery() *widget.Box {
	card := v.card(symbolic.BatteryFull, shelllocale.T("dropdown-dashboard-battery"))
	card.SetVisible(false)
	thresholds := v.ctx.Config.Thresholds.Battery
	th := widget.Current()
	status := widget.NewBox(widget.Row, th.Spacing/2, 0)
	status.AddClass("battery-status")
	icon := widget.NewThemeIcon(symbolic.BatteryFull, itemIconPx)
	icon.AddClass("battery-icon")
	percent := v.label("")
	percent.AddClass("battery-percent", css.LargeText, css.Numeric)
	status.AppendAligned(icon, false, widget.AlignCenter)
	status.AppendAligned(percent, false, widget.AlignCenter)
	card.Append(status, false)
	gauge := widget.NewProgressBar(0)
	gauge.AddClass("progress-bar")
	card.Append(gauge, false)
	state := v.cappedLabel("battery-state", css.Caption)
	card.Append(state, false)
	remaining := v.cappedLabel("battery-detail", css.Caption, css.DimLabel)
	card.Append(remaining, false)
	limit := v.cappedLabel("battery-limit", css.Caption, css.DimLabel)
	card.Append(limit, false)
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		dev := r.battery
		card.SetVisible(r.batteryOK && dev.IsPresent)
		if !card.Visible() {
			return
		}
		pct := dev.Percentage
		colors := config.EvaluateThresholds(pct, thresholds)
		icon.SetThemeName(dashboardBatteryIcon(pct, batteryCharging(dev.State)))
		icon.SetInlineStyle(colorDecl("color", colors.IconColor))
		percent.SetText(strconv.FormatFloat(pct, 'f', 0, 64) + "%")
		percent.SetInlineStyle(colorDecl("color", colors.LabelColor))
		gauge.SetValue(pct / 100)
		tintGauge(gauge, colors.Color())
		state.SetText(batteryStateLabel(dev))
		left := batteryTimeDisplay(dev)
		remaining.SetText(left)
		remaining.SetVisible(left != "")
		remaining.SetInlineStyle(colorDecl("color", colors.LabelColor))
		held := ""
		if v.ctx.Charge != nil {
			held = dashboardChargeLimit(v.ctx.Charge.Value())
		}
		limit.SetText(held)
		limit.SetVisible(held != "")
	})
	return card
}

// dashboardSpeed: KB/s with one decimal under 1024,
// else MB/s.
func dashboardSpeed(bytesPerSec uint64) (value string, mega bool) {
	kbps := float64(bytesPerSec) / 1024
	if kbps < 1024 {
		return strconv.FormatFloat(kbps, 'f', 1, 64), false
	}
	return strconv.FormatFloat(kbps/1024, 'f', 1, 64), true
}

// network: upload and download across every interface, each its arrow,
// value and unit on one line, "--" while disconnected, and the box
// holding the two, a row until infoRow says otherwise.
func (v *dashboardView) network() (widget.Widget, *widget.Box) {
	card := v.card(symbolic.Wifi, shelllocale.T("dropdown-dashboard-network"))
	th := widget.Current()
	speeds := widget.NewBox(networkSpeedsAxis(false), th.Spacing/2, 0)
	speeds.SetHomogeneous(true)
	speeds.AddClass("network-speeds")
	type stat struct {
		box          *widget.Box
		value, units *widget.Label
	}
	mk := func(glyph, dir string) stat {
		s := stat{box: widget.NewBox(widget.Row, th.Spacing/2, 0)}
		s.box.AddClass("speed-stat", dir)
		icon := widget.NewThemeIcon(glyph, itemIconPx)
		icon.AddClass("speed-arrow")
		s.box.AppendAligned(icon, false, widget.AlignCenter)
		s.value = v.label("--")
		s.value.AddClass("speed-value", css.LargeText, css.Numeric)
		s.units = v.label(shelllocale.T("dropdown-dashboard-network-speed-kbs"))
		s.units.AddClass("speed-unit", css.Caption, css.DimLabel)
		s.box.AppendAligned(s.value, false, widget.AlignBaseline)
		s.box.AppendAligned(s.units, false, widget.AlignBaseline)
		speeds.Append(s.box, true)
		return s
	}
	up, down := mk(symbolic.ArrowUp, "up"), mk(symbolic.ArrowDown, "down")
	card.Append(speeds, false)
	var prev map[string]sysinfo.NetTotals
	var prevAt time.Time
	var connected bool
	var lastRx, lastTx uint64
	unit := func(mega bool) string {
		if mega {
			return shelllocale.T("dropdown-dashboard-network-speed-mbs")
		}
		return shelllocale.T("dropdown-dashboard-network-speed-kbs")
	}
	show := func(rx, tx uint64) {
		for _, s := range []struct {
			stat
			rate uint64
		}{{up, tx}, {down, rx}} {
			value, mega := dashboardSpeed(s.rate)
			if !connected {
				value = "--"
			}
			s.value.SetText(value)
			s.units.SetText(unit(mega))
			// .speed-value.muted and .speed-stat.muted image.speed-arrow
			// dim while disconnected.
			setClass(s.value, "muted", !connected)
			setClass(s.box, "muted", !connected)
		}
	}
	v.refreshers = append(v.refreshers, func(r panelReadings) {
		connected = r.networkOK && dashboardConnected(r.network)
		show(lastRx, lastTx)
	})
	reader := v.ctx.Kernel.NetReader()
	v.closers = append(v.closers, reader.Close)
	var postedRx, postedTx uint64
	v.pollers = append(v.pollers, func() func() {
		totals, err := reader.Read()
		if err != nil {
			log.Printf("dashboard: read network totals: %v", err)
			return nil
		}
		now := v.ctx.Clock.Now()
		var rx, tx uint64
		if prev != nil {
			for name, cur := range totals {
				if old, ok := prev[name]; ok {
					if r, err := sysinfo.NetRate(name, old, cur, now.Sub(prevAt).Seconds()); err == nil {
						rx += r.RxPerSec
						tx += r.TxPerSec
					}
				}
			}
		}
		prev, prevAt = totals, now
		if rx == postedRx && tx == postedTx {
			return nil
		}
		postedRx, postedTx = rx, tx
		return func() {
			lastRx, lastTx = rx, tx
			show(rx, tx)
		}
	})
	return card, speeds
}

func dashboardTempColor(celsius float32, cfg config.DashboardConfig) *config.ColorValue {
	status := func(token config.CssToken) *config.ColorValue {
		return new(token.Color())
	}
	switch {
	case celsius >= cfg.TempError:
		return status(config.TokenStatusError)
	case celsius >= cfg.TempWarning:
		return status(config.TokenStatusWarning)
	}
	return nil
}

func colorDecl(property string, color *config.ColorValue) string {
	if color == nil {
		return ""
	}
	return property + ": " + color.ToCSS() + ";"
}

// systemStats: CPU, RAM, root disk, and CPU temperature
// rings.
func (v *dashboardView) systemStats() widget.Widget {
	card := v.card(symbolic.Activity, shelllocale.T("dropdown-dashboard-system"))
	cfg := v.ctx.Config.Dashboard
	row := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	row.AddClass("system-stats-inline")
	ring := func(labelID, unit string) *statRing {
		r := newStatRing(v.label, unit)
		col := widget.NewBox(widget.Column, widget.Current().Spacing/2, 0)
		col.AddClass("stat-inline")
		col.AppendAligned(r.ring, false, widget.AlignCenter)
		lbl := v.label(shelllocale.T(labelID))
		lbl.AddClass("stat-label", css.Caption, css.DimLabel)
		lbl.SetAlignment(render.AlignCenter)
		col.Append(lbl, false)
		row.Append(col, true)
		return r
	}
	cpuRing, memRing, diskRing, tempRing := ring("dropdown-dashboard-cpu", "%"), ring("dropdown-dashboard-ram", "%"), ring("dropdown-dashboard-disk", "%"), ring("dropdown-dashboard-temp", "°")
	card.Append(row, false)
	thresholds := v.ctx.Config.Thresholds
	usage := func(r *statRing, pct float32, entries []config.ThresholdEntry) {
		r.set(float64(pct/100), strconv.FormatFloat(float64(pct), 'f', 0, 32), config.EvaluateThresholds(float64(pct), entries).Color())
	}
	cpuReader := v.ctx.Kernel.CPUReader(sysinfo.CPUConfig{Sensor: v.ctx.Config.CPU.TempSensor, OmitFrequency: true})
	memReader := v.ctx.Kernel.MemoryReader()
	v.closers = append(v.closers, cpuReader.Close, memReader.Close)
	var posted, sampled dashboardStats
	v.pollers = append(v.pollers, func() func() {
		cpu, err := cpuReader.Read()
		if err != nil {
			log.Printf("dashboard: read cpu: %v", err)
		} else {
			sampled.cpu = roundedPercent(cpu.UsagePercent)
			if cpu.HasTemperature {
				sampled.temp = roundedPercent(cpu.TemperatureC)
			}
		}
		mem, err := memReader.Read()
		if err != nil {
			log.Printf("dashboard: read memory: %v", err)
		} else {
			pct, _ := memoryPercents(mem)
			sampled.mem = roundedPercent(pct)
		}
		if v.diskIn > 0 {
			v.diskIn--
		} else {
			v.diskIn = dashboardDiskPolls - 1
			for _, d := range v.ctx.Kernel.DisksAt(dashboardRootMount) {
				sampled.disk = roundedPercent(float32(d.UsedBytes) / float32(d.TotalBytes) * 100)
			}
		}
		if sampled == posted {
			return nil
		}
		was, now := posted, sampled
		posted = sampled
		return func() {
			if now.cpu != was.cpu {
				usage(cpuRing, now.cpu.value, thresholds.CPU)
			}
			if now.mem != was.mem {
				usage(memRing, now.mem.value, thresholds.RAM)
			}
			if now.disk != was.disk {
				usage(diskRing, now.disk.value, thresholds.Storage)
			}
			if now.temp != was.temp {
				c := now.temp.value
				tempRing.set(float64(min(max(c/100, 0), 1)), strconv.FormatFloat(float64(c), 'f', 0, 32), dashboardTempColor(c, cfg))
			}
		}
	})
	return card
}

var dashboardRootMount = []string{"/"}

func toggleDashboardOnLoop(application *app.Application, rt *barRuntime, monitor string, focused func() (string, bool)) error {
	preferred := ""
	if monitor == "" {
		preferred, _ = focused()
	}
	return answerOnLoop(application, fmt.Sprintf("toggle the dashboard on %q", monitor), func() error {
		return rt.ctx.Dropdowns.toggleDashboard(monitor, preferred)
	})
}

func (v *dashboardView) dropdownFocus() widget.Widget { return v.firstControl() }

func (v *dashboardView) firstControl() widget.Widget {
	if quick := focusablesUnder(v.quick, nil); len(quick) > 0 {
		return quick[0]
	}
	if all := focusablesUnder(v.root, nil); len(all) > 0 {
		return all[0]
	}
	return nil
}

func (v *dashboardView) NavigateFocus(target widget.Widget, k widget.KeyAction) widget.Widget {
	return navigateArrows(v.root, v.scroll, target, k)
}

type dashboardStat struct {
	value float32
	known bool
}

func roundedPercent(v float32) dashboardStat {
	return dashboardStat{value: float32(int(float32(v) + 0.5)), known: true}
}

type dashboardStats struct{ cpu, mem, disk, temp dashboardStat }

// dashboardConnected is the network section's connected device: the
// primary connection's device, nothing without one, and either device
// for other primary types. Wifi counts as connected while enabled with
// an SSID.
func dashboardConnected(snap network.Snapshot) bool {
	wired := snap.Wired == network.StatusConnected
	wifi := snap.HasWifi && snap.WifiEnabled && snap.WifiSSID != ""
	switch snap.Primary {
	case network.ConnectionWired:
		return wired
	case network.ConnectionWifi:
		return wifi
	case network.ConnectionNone:
		return false
	}
	return wired || wifi
}
