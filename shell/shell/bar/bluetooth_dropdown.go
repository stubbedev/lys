package bar

import (
	"context"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	btScanDuration  = 30 * time.Second
	btActionTimeout = 30 * time.Second
	// btDetailSeparator sits between the device type and the battery.
	btDetailSeparator = "•"
)

// btPending is a device action in flight.
type btPending uint8

const (
	pendingConnecting btPending = iota + 1
	pendingDisconnecting
	pendingForgetting
)

// btDropdown is the live dropdown: it follows the service until its
// popover closes.
type btDropdown struct {
	ctx  ModuleContext
	src  bluetooth.Source
	font render.Font
	px   float64

	root       *btDropdownRoot
	headerIcon *widget.Icon
	scanBtn    *widget.Button
	scanIcon   *widget.Icon
	toggle     *widget.Switch
	card       *btPairingCard
	failed     *widget.Alert

	mySection, availSection *widget.Box
	myCard, availCard       *widget.Box
	myList, availList       *widget.ItemGroup
	scanningHint            *widget.Label
	emptyNoDevices          widget.Widget
	emptyOff                widget.Widget
	emptyNoAdapter          widget.Widget

	// enabled and available are the dropdown's view, set optimistically
	// by the switch and overwritten when the service's value changes.
	enabled, available bool
	seen               bool
	svcEnabled         bool
	svcAvailable       bool

	scanning bool
	scanGen  int
	pending  map[dbus.ObjectPath]btPending
	// shownPairing is the request the card was last given.
	shownPairing      bluetooth.PairingRequest
	myRows, availRows *widgets.KeptRows[btRowKey, btRow]
	*openFollow
}

// btDropdownRoot is the popover content; it releases the subscription
// when the popover closes, and takes the popover handle so the passkey
// boxes can move the keyboard focus.
type btDropdownRoot struct {
	*widget.Box
	d *btDropdown
	popoverHook
}

// dropdownClosed implements dropdownCloser; the no-adapter shell has
// no dropdown behind it and holds nothing.
func (r *btDropdownRoot) dropdownClosed() {
	if r.d != nil {
		r.d.dropdownClosed()
	}
}

func (r *btDropdownRoot) dropdownOpened() {
	if r.d != nil {
		r.d.dropdownOpened()
	}
}

func (r *btDropdownRoot) dropdownHidden() {
	if r.d != nil {
		r.d.dropdownHidden()
	}
}

// btNoAdapterDropdown is the dropdown shell for a machine without an
// adapter: the header stays, the content shows the no-adapter empty
// state alone, and nothing follows a service.
func btNoAdapterDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	col := dropdownContent("bluetooth-content")
	empty := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.BluetoothOff,
		btText("dropdown-bluetooth-no-adapter-title"), btText("dropdown-bluetooth-no-adapter-description"))
	col.AppendAligned(empty, true, widget.AlignCenter)
	return btShell(font, symbolic.BluetoothOff, dropdownScroll(col, "bluetooth-scroll"))
}

// btShell is the frame the two entries share: the header over the
// scrolled content; the registry gives it the popover's
// size, as for every dropdown.
func btShell(font render.Font, icon string, scroll widget.Widget) widget.Widget {
	header, _, _ := dropdownHeaderParts(font, icon, btText("dropdown-bluetooth-title"))
	frame := widget.NewBox(widget.Column, 0, 0)
	frame.AddClass("dropdown", "bluetooth-dropdown")
	frame.Append(header, false)
	frame.Append(scroll, true)
	return &btDropdownRoot{Box: frame}
}

// bluetoothDropdown builds the dropdown content; the registry's
// "bluetooth" builder.
func bluetoothDropdown(ctx ModuleContext) widget.Widget {
	if ctx.Bluetooth == nil {
		// No adapter: the same shell — header above the
		// no-adapter empty state — without a service to follow.
		return btNoAdapterDropdown(ctx)
	}
	d := newBtDropdown(ctx, ctx.Bluetooth)
	d.openFollow = newOpenFollow(ctx, d.follow)
	d.stopped = func() { ctx.btShown.closed(d.src) }
	return d.root
}

func newBtDropdown(ctx ModuleContext, src bluetooth.Source) *btDropdown {
	font, px := dropdownFont(ctx)
	d := &btDropdown{
		ctx: ctx, src: src, font: font, px: px,
		pending: make(map[dbus.ObjectPath]btPending),
	}
	d.myRows, d.availRows = widgets.NewKeptRows(btRow.key, d.buildRow), widgets.NewKeptRows(btRow.key, d.buildRow)
	// The header: icon, title, scan button, switch. The
	// template's `.dropdown-title` box lets the stylesheet ink the icon
	// and title.
	d.scanIcon = widget.NewThemeIcon(symbolic.RefreshCw, int(px))
	// lys-ui's ghost icon square.
	d.scanBtn = iconButton(d.scanIcon, btText("dropdown-bluetooth-scan"), nil, css.Ghost, css.Icon)
	d.scanBtn.AddClass("bluetooth-scan-btn")
	d.scanBtn.OnClick = d.onScan
	d.toggle = namedSwitch(btText("dropdown-bluetooth-title"), false)
	d.toggle.OnChanged = d.onToggle
	header, glyph, _ := dropdownHeaderParts(font, symbolic.Bluetooth, btText("dropdown-bluetooth-title"), d.scanBtn, d.toggle)
	d.headerIcon = glyph

	// The content column, scrolled.
	col := dropdownContent("bluetooth-content")
	d.failed = writeAlert(font, "bluetooth-error")
	col.Append(d.failed, false)
	d.card = newBtPairingCard(ctx)
	d.card.onOutput = d.onPairingOutput
	col.Append(d.card.root, false)

	d.myCard, d.myList = itemCard()
	d.mySection = dropdownSection(sectionLabel(font, btText("dropdown-bluetooth-my-devices")), d.myCard)
	col.Append(d.mySection, false)
	d.availCard, d.availList = itemCard()
	d.scanningHint = widget.NewLabel(widget.TextFace{Font: font, Px: px}, btText("dropdown-bluetooth-no-new"), 0)
	d.scanningHint.AddClass(css.DimLabel)
	d.availSection = dropdownSection(sectionLabel(font, btText("dropdown-bluetooth-available-devices")), d.availCard, d.scanningHint)
	col.Append(d.availSection, false)
	d.emptyNoDevices = widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.BluetoothSearching,
		btText("dropdown-bluetooth-no-devices-title"), btText("dropdown-bluetooth-no-devices-description"))
	d.emptyOff = widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.BluetoothOff,
		btText("dropdown-bluetooth-off-title"), btText("dropdown-bluetooth-off-description"))
	d.emptyNoAdapter = widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.BluetoothOff,
		btText("dropdown-bluetooth-no-adapter-title"), btText("dropdown-bluetooth-no-adapter-description"))
	// The empty state expands and centers itself.
	col.AppendAligned(d.emptyNoDevices, true, widget.AlignCenter)
	col.AppendAligned(d.emptyOff, true, widget.AlignCenter)
	col.AppendAligned(d.emptyNoAdapter, true, widget.AlignCenter)

	scroll := dropdownScroll(col, "bluetooth-scroll")
	frame := widget.NewBox(widget.Column, 0, 0)
	frame.AddClass("dropdown", "bluetooth-dropdown")
	frame.Append(header, false)
	frame.Append(scroll, true)
	d.root = &btDropdownRoot{Box: frame, d: d}
	d.sync()
	return d
}

func (d *btDropdown) follow(life context.Context) {
	d.sync()
	ticks, stop := d.src.Subscribe()
	d.ctx.btShown.opened(d.src)
	d.ctx.Go(func() {
		defer stop()
		for {
			select {
			case <-life.Done():
				return
			case _, ok := <-ticks:
				if !ok {
					return
				}
				d.ctx.Invoke(d.sync)
			}
		}
	})
}

// async runs work off the loop and then back on it; headless (no
// application) it runs inline so tests are deterministic.
func (d *btDropdown) async(work func(), then func()) {
	if d.ctx.App == nil {
		work()
		if then != nil {
			then()
		}
		return
	}
	d.ctx.Go(func() {
		work()
		if then != nil {
			d.ctx.Invoke(then)
		}
	})
}

// sync folds the service state into the view.
func (d *btDropdown) sync() {
	st := d.src.State()
	if !d.seen || st.Enabled != d.svcEnabled {
		d.enabled = st.Enabled
	}
	if !d.seen || st.Available != d.svcAvailable {
		d.available = st.Available
	}
	d.svcEnabled, d.svcAvailable, d.seen = st.Enabled, st.Available, true

	if st.Pairing != d.shownPairing {
		d.showPairing(st)
	}
	mine, avail := splitDeviceLists(st.Devices)
	d.settlePending(mine, avail)
	d.myList.SetItems(d.myRows.Of(d.rowsOf(mine))...)
	d.availList.SetItems(d.availRows.Of(d.rowsOf(avail))...)
	d.render()
}

// showPairing shows the request in the card, for the device it names.
func (d *btDropdown) showPairing(st bluetooth.State) {
	d.shownPairing = st.Pairing
	if st.Pairing == nil {
		d.card.clear()
		return
	}
	display := unknownDisplay
	if dev, ok := st.Device(st.Pairing.DevicePath()); ok {
		display = resolveDeviceDisplay(dev)
	}
	d.card.set(st.Pairing, display)
}

// settlePending drops the pending marks the new state completed;
// a forget completes by the row vanishing.
func (d *btDropdown) settlePending(lists ...[]deviceSnapshot) {
	present := map[dbus.ObjectPath]deviceSnapshot{}
	for _, list := range lists {
		for _, s := range list {
			present[s.path] = s
		}
	}
	for path, action := range d.pending {
		s, ok := present[path]
		switch {
		case !ok:
			delete(d.pending, path)
		case action == pendingConnecting && s.connected, action == pendingDisconnecting && !s.connected:
			delete(d.pending, path)
		}
	}
}

// btRow is a device as its row shows it.
type btRow struct {
	deviceSnapshot
	pending btPending
}

// btRowKey is what makes a row its device's: its battery and an action
// in flight are set in place.
type btRowKey struct {
	path                dbus.ObjectPath
	name, icon, typeKey string
	connected, paired   bool
	category            deviceCategory
	// ringed rows carry their battery around the icon, slotted ones
	// their status and actions.
	ringed, slotted bool
}

func (r btRow) key() btRowKey {
	return btRowKey{
		path: r.path, name: r.name, icon: r.icon, typeKey: r.typeKey,
		connected: r.connected, paired: r.paired, category: r.category,
		ringed:  r.connected && r.battery != nil,
		slotted: r.category != categoryAvailable || r.pending != 0,
	}
}

// detail is the device's type and its battery, where it reports one.
func (r btRow) detail() string {
	detail := btText(r.typeKey)
	if r.battery != nil {
		detail += " " + btDetailSeparator + " " + batteryText(r.battery)
	}
	return detail
}

func (d *btDropdown) rowsOf(snaps []deviceSnapshot) []btRow {
	rows := make([]btRow, len(snaps))
	for i, s := range snaps {
		rows[i] = btRow{deviceSnapshot: s, pending: d.pending[s.path]}
	}
	return rows
}

func batteryText(battery *uint8) string {
	if battery == nil {
		return ""
	}
	return btText("dropdown-bluetooth-battery", "percent", *battery)
}

// buildRow is DeviceItem's view for one snapshot, on lys-ui's Item:
// the device icon as the media (ringed by its battery while connected,
// when it reports one), the name over the type and battery,
// and the status or actions slot as the row's action. The text
// ellipsizes so a long name never holds the row past the dropdown;
// activating the row is the device click.
func (d *btDropdown) buildRow(s btRow) widgets.KeptRow[btRow] {
	font, px := d.font, d.px
	row := &btDeviceRow{hoverSwaps: s.category != categoryAvailable}
	row.revealItem = newRevealItem(widget.NewItem(font, s.name, ""), row.syncSlot)
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("bluetooth-device")
	switch s.category {
	case categoryAvailable:
		row.AddClass("available")
	case categoryConnected:
		row.AddClass("connected")
	case categoryPaired:
		row.AddClass("paired")
	}
	toggleKey, toggleIcon := "dropdown-bluetooth-connect", symbolic.PlugZap
	if s.connected {
		toggleKey, toggleIcon = "dropdown-bluetooth-disconnect", symbolic.Unplug
	}
	toggle := widget.MenuItem{Label: btText(toggleKey), OnClick: func() { d.onDeviceClick(s.deviceSnapshot) }}
	forget := widget.MenuItem{Label: btText("dropdown-bluetooth-forget"), OnClick: func() { d.onForget(s.deviceSnapshot) }}
	row.menu = []widget.MenuItem{toggle}
	row.onClick = toggle.OnClick
	row.SetOnActivate(func() { row.onClick() })
	var ring *glyphRing
	if s.key().ringed {
		ring = newGlyphRing(s.icon, 0)
		ring.glyph.AddClass("bluetooth-icon")
		row.SetMedia(ring, widget.MediaBare)
	} else {
		icon := widget.NewThemeIcon(s.icon, itemIconPx)
		icon.AddClass("bluetooth-icon")
		row.SetMedia(icon, widget.MediaTile)
	}

	var buttons []*widget.Button
	if s.key().slotted {
		status := widget.NewLabel(widget.TextFace{Font: font, Px: px * styling.Caption.Ratio()}, "", 0)
		status.AddClass("bluetooth-device-status", css.Caption, css.DimLabel)
		row.status = status
		// The status sits at the slot's end and middle: the slot is as
		// wide as the actions, so the status hugs the row's edge.
		statusPage := atEnd(status)

		actions := widget.NewBox(widget.Row, widget.Current().Spacing/2, 0)
		actions.AddClass("bluetooth-device-actions")
		// Icon buttons named by their tooltips: the slot reserves the
		// actions' width beside the status, so text buttons would cost
		// the device's name and detail that width on every row.
		row.menu = append(row.menu, forget)
		for _, a := range []struct {
			item        widget.MenuItem
			icon, class string
		}{{toggle, toggleIcon, "bluetooth-action-toggle"}, {forget, symbolic.Delete, "bluetooth-forget"}} {
			b := ghostIconButton(widget.NewThemeIcon(a.icon, int(px)), a.item.Label, a.item.OnClick, a.class)
			buttons = append(buttons, b)
			actions.Append(b, false)
		}
		row.actions = actions
		// The hover stack crossfades between them,
		// as wide as the wider page so hovering never shifts the row.
		row.slot = widget.NewStack()
		crossfade(row.slot, d.ctx.Config)
		row.slot.Add(btSlotStatus, statusPage)
		row.slot.Add(btSlotActions, actions)
		row.AddAction(row.slot)
	}
	return widgets.KeptRow[btRow]{
		Root: widget.NewContextMenuFunc(font, row, func() []widget.MenuItem { return row.menu }),
		Show: func(s btRow) {
			row.SetDescription(s.detail())
			if ring != nil {
				ring.setPercent(*s.battery)
			}
			row.pending = s.pending != 0
			row.SetClass("pending", row.pending)
			for i := range row.menu {
				row.menu[i].Disabled = row.pending
			}
			for _, b := range buttons {
				b.SetEnabled(!row.pending)
			}
			if row.status != nil {
				row.status.SetText(statusLabel(s.deviceSnapshot, s.pending))
				row.statusShown = s.connected || s.paired || row.pending
			}
			row.syncSlot()
		},
	}
}

// statusLabel is the pending action, else connected or
// paired.
func statusLabel(s deviceSnapshot, pending btPending) string {
	switch pending {
	case pendingConnecting:
		return btText("dropdown-bluetooth-status-connecting")
	case pendingDisconnecting:
		return btText("dropdown-bluetooth-status-disconnecting")
	case pendingForgetting:
		return btText("dropdown-bluetooth-status-forgetting")
	}
	switch {
	case s.connected:
		return btText("dropdown-bluetooth-connected")
	case s.paired:
		return btText("dropdown-bluetooth-paired")
	}
	return ""
}

// render applies the view's visibility rules.
func (d *btDropdown) render() {
	icon := symbolic.BluetoothOff
	if d.enabled {
		icon = symbolic.Bluetooth
	}
	d.headerIcon.SetThemeName(icon)
	d.scanBtn.SetVisible(d.available && d.enabled)
	d.scanBtn.SetEnabled(!d.scanning)
	d.scanBtn.SetClass("scanning", d.scanning)
	// A state sync is not a user toggle.
	onChanged := d.toggle.OnChanged
	d.toggle.OnChanged = nil
	d.toggle.SetOn(d.enabled)
	d.toggle.OnChanged = onChanged
	d.toggle.SetVisible(d.available)

	haveMine, haveAvail := d.myRows.Len() > 0, d.availRows.Len() > 0
	d.mySection.SetVisible(d.enabled && haveMine)
	d.availSection.SetVisible(d.enabled && (haveAvail || d.scanning))
	d.availCard.SetVisible(d.enabled && haveAvail)
	none := !haveMine && !haveAvail
	d.scanningHint.SetVisible(d.enabled && d.scanning && none)
	setVisible(d.emptyNoDevices, d.enabled && !d.scanning && none)
	setVisible(d.emptyOff, !d.enabled && d.available)
	setVisible(d.emptyNoAdapter, !d.available)
}

func setVisible(w widget.Widget, on bool) {
	if v, ok := w.(interface{ SetVisible(bool) }); ok {
		v.SetVisible(on)
	}
}

func (d *btDropdown) onToggle(active bool) {
	d.enabled = active
	d.clearError()
	if !active {
		d.scanGen++
		d.scanning = false
	}
	d.render()
	var err error
	d.async(func() {
		if active {
			err = d.src.Enable(context.Background())
		} else {
			err = d.src.Disable(context.Background())
		}
	}, func() { d.toggleDone(active, err) })
}

func (d *btDropdown) toggleDone(active bool, err error) {
	if err == nil {
		return
	}
	key := "dropdown-bluetooth-error-power-off"
	if active {
		key = "dropdown-bluetooth-error-power-on"
	}
	d.enabled = d.src.State().Enabled
	reportWrite(d.failed, "bluetooth", btText(key), err)
	d.render()
}

func (d *btDropdown) clearError() { d.failed.SetVisible(false) }

// onScan is a timed discovery, with the button held in its scanning
// state for the scan's length, or until the discovery is refused.
func (d *btDropdown) onScan() {
	if d.scanning {
		return
	}
	d.scanning = true
	d.scanGen++
	gen := d.scanGen
	d.clearError()
	d.render()
	var err error
	d.async(func() {
		err = d.src.StartTimedDiscovery(context.Background(), btScanDuration)
	}, func() { d.scanStarted(gen, err) })
	if d.ctx.App != nil {
		time.AfterFunc(btScanDuration, func() { d.ctx.Invoke(func() { d.finishScan(gen) }) })
	}
}

func (d *btDropdown) scanStarted(gen int, err error) {
	if err == nil || gen != d.scanGen {
		return
	}
	reportWrite(d.failed, "bluetooth", btText("dropdown-bluetooth-error-scan"), err)
	d.finishScan(gen)
}

// finishScan is ScanComplete for the scan gen started; a toggle-off in
// between already ended it.
func (d *btDropdown) finishScan(gen int) {
	if gen != d.scanGen {
		return
	}
	d.scanning = false
	d.render()
}

// onDeviceClick disconnects a connected device and connects (and so
// pairs) any other.
func (d *btDropdown) onDeviceClick(s deviceSnapshot) {
	if d.pending[s.path] != 0 {
		return
	}
	if s.connected {
		d.startAction(s.path, pendingDisconnecting, func(ctx context.Context) error {
			return d.src.Disconnect(ctx, s.path)
		})
		return
	}
	d.startAction(s.path, pendingConnecting, func(ctx context.Context) error {
		return connectDevice(ctx, d.src, s.path)
	})
}

// connectDevice connects the device at path, and so pairs it. BlueZ
// re-asks the agent to authorize every service on each reconnect of an
// untrusted device; connecting is consent, so it is kept as trust.
func connectDevice(ctx context.Context, src bluetooth.Source, path dbus.ObjectPath) error {
	if err := src.Connect(ctx, path); err != nil {
		return err
	}
	trustPaired(ctx, src, path)
	return nil
}

func (d *btDropdown) onForget(s deviceSnapshot) {
	if d.pending[s.path] != 0 {
		return
	}
	d.ctx.showAlert(alertSpec{
		message: btText("dropdown-bluetooth-forget-confirm", "name", s.name),
		detail:  btText("dropdown-bluetooth-forget-confirm-detail"),
		cancel:  btText("dropdown-bluetooth-cancel"),
		accept:  btText("dropdown-bluetooth-forget"),
	}, func(accepted bool) {
		if !accepted || d.pending[s.path] != 0 {
			return
		}
		d.startAction(s.path, pendingForgetting, func(ctx context.Context) error {
			return d.src.Forget(ctx, s.path)
		})
	})
}

// startAction: mark the row pending, run the
// action under btActionTimeout, and clear the mark on failure.
func (d *btDropdown) startAction(path dbus.ObjectPath, action btPending, run func(context.Context) error) {
	d.pending[path] = action
	d.sync()
	var err error
	d.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), btActionTimeout)
		defer cancel()
		err = run(ctx)
	}, func() {
		if err != nil {
			log.Printf("bluetooth device action failed: %v", err)
			delete(d.pending, path)
			d.sync()
		}
	})
}

func trustPaired(ctx context.Context, src bluetooth.Source, path dbus.ObjectPath) {
	if err := src.TrustPaired(ctx, path); err != nil {
		log.Printf("bluetooth device trust failed: %v", err)
	}
}

// onPairingOutput sends the card's answer. The answers go to the
// service on the loop (they only hand the value to the waiting agent
// call), so the next sync sees the request gone; a refused answer
// leaves the request pending and the card shows it again.
func (d *btDropdown) onPairingOutput(out pairingOutput) {
	d.card.clear()
	d.shownPairing = nil
	if out.answer == nil {
		d.src.CancelPendingRequest()
		d.sync()
		return
	}
	// Captured before answering: the answer clears the request.
	var trustPath dbus.ObjectPath
	if out.trusts {
		if req := d.src.State().Pairing; req != nil {
			trustPath = req.DevicePath()
		}
	}
	if err := out.answer(d.src); err != nil {
		log.Printf("pairing response failed: %v", err)
		d.sync()
		return
	}
	d.sync()
	// Allowing a service is consent for the device: persist it as trust
	// so BlueZ stops re-prompting on every reconnect.
	if trustPath != "" {
		d.async(func() { trustPaired(context.Background(), d.src, trustPath) }, nil)
	}
}
