package bar

import (
	"context"
	"log"
	"math"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/rfkill"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/shell/service/brightness"
)

// panelRead is a service a live panel reads on each refresh, one bit
// each: a panel reads, and follows, only the services its sections
// show.
type panelRead uint8

const (
	readNetwork panelRead = 1 << iota
	readProfiles
	readBattery
	readRadios
	readSink
	readSource
	readBrightness
)

// livePanel is what the dashboard and the control center share: the
// services one refresh reads, the parts each read refreshes, the
// samplers polled while the panel is open, and the follow of every
// service it shows while it is open.
type livePanel struct {
	ctx ModuleContext
	// name is the panel's name in the log.
	name   string
	reads  panelRead
	radios radioSource
	font   render.Font
	px     float64

	refreshers []func(panelReadings)
	pollers    []func() func()
	closers    []func()
	// pollStart runs under pollMu as each open's polling starts; nil
	// for none.
	pollStart func()
	*openFollow

	refreshes atomic.Int64
	pollMu    sync.Mutex
}

// panelReadings is one read of the services a panel reads; a service
// it does not read stays zero, its ok false.
type panelReadings struct {
	network      network.Snapshot
	networkOK    bool
	profiles     powerprofiles.Snapshot
	battery      powersupply.Device
	batteryOK    bool
	radios       rfkill.Snapshot
	sink         pulse.Device
	sinkOK       bool
	outputs      []pulse.OutputDevice
	inputs       []pulse.InputDevice
	source       pulse.Device
	sourceOK     bool
	brightness   []brightness.Device
	brightnessOK bool
}

// radioSource is the kill switches the airplane toggle reads and flips.
type radioSource interface {
	Read(ctx context.Context) (rfkill.Snapshot, error)
	SetAirplane(ctx context.Context, on bool) error
	Subscribe(ctx context.Context) (<-chan struct{}, func() error, error)
}

func newLivePanel(ctx ModuleContext, name string, reads panelRead, radios radioSource) *livePanel {
	font, px := dropdownFont(ctx)
	p := &livePanel{ctx: ctx, name: name, reads: reads, radios: radios, font: font, px: px}
	p.openFollow = newOpenFollow(ctx, p.follow)
	return p
}

func (p *livePanel) read() panelReadings {
	ctx, cancel := context.WithTimeout(context.Background(), dashboardReadTimeout)
	defer cancel()
	var r panelReadings
	var err error
	if p.reads&readNetwork != 0 && p.ctx.Network != nil {
		if r.network, err = p.ctx.Network.Read(ctx); err != nil {
			log.Printf("%s: read network: %v", p.name, err)
		}
		r.networkOK = err == nil
	}
	if p.reads&readProfiles != 0 && p.ctx.PowerProfiles != nil {
		if r.profiles, err = p.ctx.PowerProfiles.Read(ctx); err != nil {
			log.Printf("%s: read power profile: %v", p.name, err)
			r.profiles.Available = false
		}
	}
	if p.reads&readBattery != 0 && p.ctx.Battery != nil {
		if r.battery, err = p.ctx.Battery.Read(ctx); err != nil {
			log.Printf("%s: read battery: %v", p.name, err)
		}
		r.batteryOK = err == nil
	}
	if p.reads&readRadios != 0 {
		if r.radios, err = p.radios.Read(ctx); err != nil {
			log.Printf("%s: read radios: %v", p.name, err)
		}
	}
	if p.reads&readSink != 0 && p.ctx.Pulse != nil {
		out, err := p.ctx.Pulse.DefaultSink(ctx)
		r.sink, r.sinkOK = out.Device, err == nil
		r.outputs = pickableOutputs(p.ctx.Pulse.OutputDevices(), r.sink.Key, r.sinkOK)
	}
	if p.reads&readSource != 0 && p.ctx.Pulse != nil {
		in, err := p.ctx.Pulse.DefaultSource(ctx)
		r.source, r.sourceOK = in.Device, err == nil && !in.IsMonitor()
		r.inputs = pickableInputs(p.ctx.Pulse.InputDevices(), r.source.Key, r.sourceOK)
	}
	if p.reads&readBrightness != 0 && p.ctx.Brightness != nil {
		if r.brightness, err = p.ctx.Brightness.Devices(ctx); err != nil {
			log.Printf("%s: read brightness: %v", p.name, err)
		}
		r.brightnessOK = err == nil
	}
	return r
}

// label builds the panel's labels at the dropdown's text size; their
// classes ink and size them, so no color is set here.
func (p *livePanel) label(text string) *widget.Label {
	return widget.NewLabel(widget.TextFace{Font: p.font, Px: p.px}, text, 0)
}

// dashboardCard is a panel section's card: lys-ui's card, padded and
// spaced by the theme.
func dashboardCard() *widget.Box {
	th := widget.Current()
	card := widget.NewBox(widget.Column, th.Spacing, 2*th.Padding)
	card.AddClass(css.Card, "dashboard-card")
	return card
}

// card is a titled dashboardCard: every card's header is the same
// icon-led section label, and a card's actions sit in its body.
func (p *livePanel) card(iconName, heading string) *widget.Box {
	card := dashboardCard()
	header := iconSectionLabel(p.font, iconName, heading)
	header.AddClass("card-header")
	card.Append(header, false)
	return card
}

func (p *livePanel) cappedLabel(classes ...string) *widget.Label {
	l := p.label("")
	l.AddClass(classes...)
	l.SetEllipsize(widget.EllipsizeEnd)
	l.SetAlignment(render.AlignStart)
	l.SetMaxWidthChars(1)
	return l
}

func nextAfter[T any](items []T, current func(T) bool) (T, bool) {
	var zero T
	if len(items) < 2 {
		return zero, false
	}
	for i, item := range items {
		if current(item) {
			return items[(i+1)%len(items)], true
		}
	}
	return items[0], true
}

func dashboardGlyph(on bool, onIcon, offIcon string) string {
	if on {
		return onIcon
	}
	return offIcon
}

// volumeControl is a default device's mute button, wearing the level's
// glyph, beside its debounced level slider: the dashboard's volume card
// and the control center's sound and microphone sections.
type volumeControl struct {
	kind   audioKind
	row    *widget.Box
	mute   *widget.Button
	icon   *widget.Icon
	slider *widgets.DebouncedSlider
	device pulse.Device
}

// volumeFailed is a volume control's failure alert and what hears its
// writes: a refused write shows there and re-reads the panel, so the
// control shows what the device holds.
func (p *livePanel) volumeFailed() (*widget.Alert, func(error)) {
	failed := writeAlert(p.font, "volume-failed")
	return failed, func(err error) {
		reportWrite(failed, p.name, i18n.T("dropdown-dashboard-volume-failed"), err)
		if err != nil {
			p.refreshAll()
		}
	}
}

// volumeControl builds kind's control; written hears every write's
// outcome on the loop.
func (p *livePanel) volumeControl(kind audioKind, written func(error)) *volumeControl {
	c := &volumeControl{kind: kind}
	c.row = widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	c.row.AddClass("dashboard-slider-row")
	c.icon = widget.NewThemeIcon(kind.glyph(0, true), itemIconPx)
	c.mute = iconButton(c.icon, audioMuteLabel(false), func() {
		target := !c.device.Muted
		src := p.ctx.Pulse
		serviceWrite(p.ctx, func(ctx context.Context) error { return kind.setMuted(ctx, src, target) }, written)
	}, css.Ghost, css.Icon, css.Small)
	c.mute.AddClass("dashboard-volume-icon")
	c.row.AppendAligned(c.mute, false, widget.AlignCenter)
	c.slider = widgets.NewDebouncedSlider(0, widgets.LabelFace{Font: p.font, Px: p.px}, p.ctx.sliderLoop())
	c.slider.ValueLabel().AddClass("dashboard-slider-value", css.Numeric)
	c.slider.Knob.AddClass("dashboard-slider")
	c.slider.Write = func(pct float64) func() {
		src, dev := p.ctx.Pulse, c.device
		return func() {
			err := boundedWrite(p.ctx, func(ctx context.Context) error { return kind.setVolume(ctx, src, dev, pct) })
			p.ctx.Invoke(func() { written(err) })
		}
	}
	c.row.Append(c.slider, true)
	return c
}

// show is the default device, or no device when ok is false: the row
// then goes insensitive under the muted glyph.
func (c *volumeControl) show(dev pulse.Device, ok bool) {
	c.row.SetEnabled(ok)
	if !ok {
		setClass(c.row, "muted", false)
		c.icon.SetThemeName(c.kind.glyph(0, true))
		return
	}
	c.device = dev
	level := dev.Volume.AveragePercentage()
	setClass(c.row, "muted", dev.Muted)
	c.slider.Set(level)
	c.icon.SetThemeName(c.kind.glyph(level, dev.Muted))
	c.mute.SetTooltip(audioMuteLabel(dev.Muted))
}

// media is the active player's art, track, transport, and progress;
// the card shows only while a player is active, so an idle panel
// spends no room on it.
func (p *livePanel) media() *widget.Box {
	var current mpris.Player
	failed := writeAlert(p.font, "media-failed")
	written := func(err error) {
		reportWrite(failed, p.name, i18n.T("dropdown-dashboard-media-failed"), err)
	}
	control := func(write func(context.Context) error) { serviceWrite(p.ctx, write, written) }
	switchBtn := iconButton(widget.NewThemeIcon("ld-arrow-left-right-symbolic", itemIconPx), i18n.T("dropdown-dashboard-switch-player"), func() {
		src := p.ctx.Media
		if src == nil {
			return
		}
		if next, ok := nextAfter(src.Players(), func(pl mpris.Player) bool { return pl.BusName == current.BusName }); ok {
			written(src.SetActive(next.BusName))
		}
	}, css.Ghost, css.Icon, css.Small)
	switchBtn.AddClass("media-switch-btn")
	card := p.card("ld-disc-3-symbolic", i18n.T("dropdown-dashboard-now-playing"))
	card.SetVisible(false)
	artPx := int(math.Round(p.px * 3.5))
	art := widget.NewBox(widget.Row, 0, 0)
	widgets.Pin(art, artPx, artPx)
	art.AddClass("dashboard-media-art")
	artURL := "\x00"
	title := p.cappedLabel("media-track", css.Heading)
	artist := p.cappedLabel("media-artist", css.DimLabel)
	th := widget.Current()
	info := widget.NewBox(widget.Column, 0, 0)
	info.AddClass("media-info")
	info.Append(title, false)
	info.Append(artist, false)
	fire := func(cmd func(mpris.Source, context.Context, string) error) {
		src := p.ctx.Media
		if src == nil || current.RefusesControl {
			return
		}
		bus := current.BusName
		control(func(c context.Context) error { return cmd(src, c, bus) })
	}
	prev := iconButton(widget.NewThemeIcon("ld-skip-back-symbolic", itemIconPx), i18n.T("dropdown-media-previous"), func() { fire(mpris.Source.Previous) }, css.Ghost, css.Icon, css.Small)
	prev.AddClass("media-btn")
	playIcon := widget.NewThemeIcon("ld-play-symbolic", itemIconPx)
	play := iconButton(playIcon, mediaPlayPauseLabel(mpris.StateStopped), func() { fire(mpris.Source.PlayPause) }, css.SuggestedAction, css.Icon, css.Small)
	play.AddClass("media-btn", "play")
	next := iconButton(widget.NewThemeIcon("ld-skip-forward-symbolic", itemIconPx), i18n.T("dropdown-media-next"), func() { fire(mpris.Source.Next) }, css.Ghost, css.Icon, css.Small)
	next.AddClass("media-btn")
	controls := widget.NewBox(widget.Row, th.Spacing/2, 0)
	controls.AddClass("media-controls")
	controls.AppendAligned(prev, false, widget.AlignCenter)
	controls.AppendAligned(play, false, widget.AlignCenter)
	controls.AppendAligned(next, false, widget.AlignCenter)
	controls.AppendAligned(switchBtn, false, widget.AlignCenter)
	compact := widget.NewBox(widget.Row, th.Spacing, 0)
	compact.AddClass("media-compact")
	compact.AppendAligned(art, false, widget.AlignCenter)
	compact.AppendAligned(info, true, widget.AlignCenter)
	compact.AppendAligned(controls, false, widget.AlignCenter)

	seek := widgets.NewUnlabeledSlider(0, p.ctx.sliderLoop())
	seek.Knob.AddClass("media-seek-slider", "dashboard-slider")
	elapsed := p.label("0:00")
	elapsed.AddClass("media-time", css.Caption, css.DimLabel, css.Numeric)
	length := p.label("0:00")
	length.AddClass("media-time", css.Caption, css.DimLabel, css.Numeric)
	seek.OnCommit = func(pct float64) {
		if current.Length <= 0 {
			return
		}
		target := time.Duration(pct / 100 * float64(current.Length))
		fire(func(src mpris.Source, c context.Context, bus string) error { return src.SetPosition(c, bus, target) })
	}
	times := widget.NewBox(widget.Row, 0, 0)
	times.AddClass("media-progress-times")
	times.Append(elapsed, true)
	times.Append(length, false)
	progress := widget.NewBox(widget.Column, 0, 0)
	progress.AddClass("media-progress")
	progress.Append(seek, false)
	progress.Append(times, false)
	card.Append(compact, false)
	card.Append(progress, false)
	card.Append(failed, false)

	var polledBus atomic.Value
	setPosition := func(pos time.Duration) {
		elapsed.SetText(formatMediaDuration(pos))
		seek.Set(mediaProgress(pos, current.Length))
	}
	p.refreshers = append(p.refreshers, func(panelReadings) {
		src := p.ctx.Media
		has := false
		if src != nil {
			current, has = src.Active()
		}
		card.SetVisible(has)
		if !has {
			current = mpris.Player{}
			polledBus.Store("")
			seek.Set(0)
			return
		}
		switchBtn.SetVisible(len(src.Players()) > 1)
		polledBus.Store(current.BusName)
		title.SetText(current.Title)
		artist.SetText(current.Artist)
		if current.ArtURL != artURL {
			artURL = current.ArtURL
			art.Clear()
			art.Append(widgets.Center(mediaArt(artURL, artPlaceholder{glyph: "ld-music-symbolic", boxClass: "dashboard-media-art-placeholder", px: int(p.px * 1.4)})), true)
		}
		playIcon.SetThemeName(mediaPlayPauseIcon(current.State))
		play.SetTooltip(mediaPlayPauseLabel(current.State))
		controls := mediaControlsOf(current)
		prev.SetEnabled(controls.previous)
		play.SetEnabled(controls.playPause)
		next.SetEnabled(controls.next)
		seek.SetEnabled(controls.seek)
		progress.SetVisible(current.Length > 0)
		length.SetText(formatMediaDuration(current.Length))
	})
	var shownPos time.Duration
	p.pollers = append(p.pollers, func() func() {
		src := p.ctx.Media
		bus, _ := polledBus.Load().(string)
		if src == nil || bus == "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(p.ctx.Life(), time.Second)
		defer cancel()
		pos, err := src.Position(ctx, bus)
		if err != nil || pos == shownPos {
			return nil
		}
		shownPos = pos
		return func() { setPosition(pos) }
	})
	return card
}

func (p *livePanel) refreshAll() {
	if p.ctx.App == nil {
		p.apply(p.read())
		return
	}
	if p.refreshes.Add(1) > 1 {
		return
	}
	p.ctx.Go(func() {
		for {
			asked := p.refreshes.Load()
			readings := p.read()
			p.ctx.Invoke(func() { p.apply(readings) })
			if p.refreshes.CompareAndSwap(asked, 0) {
				return
			}
		}
	})
}

func (p *livePanel) apply(readings panelReadings) {
	for _, refresh := range p.refreshers {
		refresh(readings)
	}
}

func (p *livePanel) sample() []func() {
	p.pollMu.Lock()
	defer p.pollMu.Unlock()
	var applies []func()
	for _, poll := range p.pollers {
		if apply := poll(); apply != nil {
			applies = append(applies, apply)
		}
	}
	return applies
}

func (p *livePanel) poll() {
	applies := p.sample()
	if len(applies) == 0 {
		return
	}
	p.ctx.Invoke(func() {
		for _, apply := range applies {
			apply()
		}
	})
}

func (p *livePanel) startPolling(life context.Context) {
	p.ctx.Go(func() {
		if p.pollStart != nil {
			p.pollMu.Lock()
			p.pollStart()
			p.pollMu.Unlock()
		}
		timer := time.NewTimer(p.ctx.Polls.pace(pauseIdleOrLocked, dashboardPoll))
		defer timer.Stop()
		for life.Err() == nil {
			p.poll()
			select {
			case <-life.Done():
			case <-timer.C:
				timer.Reset(p.ctx.Polls.pace(pauseIdleOrLocked, dashboardPoll))
			}
		}
	})
}

// subscriptions are the change feeds of the services the panel reads.
func (p *livePanel) subscriptions() []sourceSubscription {
	var subs []sourceSubscription
	if p.reads&readNetwork != 0 {
		subs = append(subs, subscribeOf(p.ctx.Network))
	}
	if p.reads&readProfiles != 0 {
		subs = append(subs, subscribeOf(p.ctx.PowerProfiles))
	}
	if p.reads&readBattery != 0 {
		subs = append(subs, subscribeOf(p.ctx.Battery))
	}
	if p.reads&readRadios != 0 {
		subs = append(subs, subscribeOf(p.radios))
	}
	if p.reads&(readSink|readSource) != 0 && p.ctx.Pulse != nil {
		subs = append(subs, infallibleStop(p.ctx.Pulse.Subscribe))
	}
	if p.reads&readBrightness != 0 && p.ctx.Brightness != nil {
		subs = append(subs, infallibleStop(p.ctx.Brightness.Subscribe))
	}
	return subs
}

func (p *livePanel) follow(life context.Context) {
	p.refreshAll()
	if p.ctx.App == nil {
		for _, apply := range p.sample() {
			apply()
		}
		return
	}
	p.startPolling(life)
	merged := make(chan struct{}, 1)
	add := func(ch <-chan struct{}, stop func()) {
		p.ctx.Go(func() {
			defer stop()
			for {
				select {
				case <-life.Done():
					return
				case _, ok := <-ch:
					if !ok {
						return
					}
					select {
					case merged <- struct{}{}:
					default:
					}
				}
			}
		})
	}
	if p.ctx.Media != nil {
		add(p.ctx.Media.Subscribe())
	}
	if p.ctx.Bluetooth != nil {
		add(p.ctx.Bluetooth.Subscribe())
	}
	if p.ctx.IdleInhibit != nil {
		add(p.ctx.IdleInhibit.Changes())
	}
	if p.ctx.Notifications != nil {
		events, stop := p.ctx.Notifications.Subscribe()
		ticks := make(chan struct{}, 1)
		p.ctx.Go(func() {
			for range events {
				select {
				case ticks <- struct{}{}:
				default:
				}
			}
		})
		add(ticks, stop)
	}
	for _, sub := range p.subscriptions() {
		if sub == nil {
			continue
		}
		p.ctx.Go(func() {
			ch, stop, err := sub(life)
			if err != nil {
				log.Printf("%s: subscribe: %v", p.name, err)
				return
			}
			add(ch, func() { stopFollowing(p.name, stop) })
		})
	}
	p.ctx.Go(func() {
		for {
			select {
			case <-life.Done():
				return
			case <-merged:
				p.refreshAll()
			}
		}
	})
}

// subscriber is the Subscribe seam the network, power-profiles and
// battery sources share.
type subscriber interface {
	Subscribe(ctx context.Context) (<-chan struct{}, func() error, error)
}

func subscribeOf[T subscriber](s T) sourceSubscription {
	var zero T
	if any(s) == any(zero) {
		return nil
	}
	return s.Subscribe
}

// dropdownClosed implements dropdownCloser: stop following, and let go of
// the stat readers once a poll underway is done with them.
func (p *livePanel) dropdownClosed() {
	p.openFollow.dropdownClosed()
	closers := p.closers
	p.closers = nil
	p.ctx.Go(func() {
		p.pollMu.Lock()
		defer p.pollMu.Unlock()
		for _, closeReader := range closers {
			closeReader()
		}
	})
}

func focusablesUnder(w widget.Widget, out []widget.Widget) []widget.Widget {
	if v, ok := w.(interface{ Visible() bool }); ok && !v.Visible() {
		return out
	}
	if widget.Describe(w).Focusable {
		out = append(out, w)
	}
	if c, ok := w.(interface{ Children() []widget.Widget }); ok {
		for _, kid := range c.Children() {
			out = focusablesUnder(kid, out)
		}
	}
	return out
}

// navigateArrows is a panel's arrow-key focus: the arrows move to the
// nearest control under root that way, Home and End to the first and
// the last, scrolling scroll to it; a slider keeps Left and Right for
// its value. nil lets the key through.
func navigateArrows(root widget.Widget, scroll *widget.Scroll, target widget.Widget, k widget.KeyAction) widget.Widget {
	arrow, ok := arrowKeys[k]
	if !ok || (arrow.sliderKeeps && widget.RoleOf(target) == widget.RoleSlider) {
		return nil
	}
	order := focusablesUnder(root, nil)
	if len(order) == 0 {
		return nil
	}
	next := arrow.pick(target, order)
	if next == nil {
		if slices.Contains(order, target) {
			return target
		}
		return nil
	}
	scrollToControl(scroll, next)
	return next
}

// arrowKey is how a navigation key moves: the control it picks from
// target among order (nil for none), and whether a slider keeps the key
// for its value.
type arrowKey struct {
	pick        func(target widget.Widget, order []widget.Widget) widget.Widget
	sliderKeeps bool
}

// arrowKeys is every key navigateArrows moves on.
var arrowKeys = map[widget.KeyAction]arrowKey{
	widget.KeyHome: {pick: func(_ widget.Widget, order []widget.Widget) widget.Widget { return order[0] }, sliderKeeps: true},
	widget.KeyEnd:  {pick: func(_ widget.Widget, order []widget.Widget) widget.Widget { return order[len(order)-1] }, sliderKeeps: true},
	widget.KeyDown: {pick: arrowDirection{gap: func(from, b render.Rect) (int, int) {
		return b.Y - (from.Y + from.H), spanGap(from.X, from.W, b.X, b.W)
	}}.nearest},
	widget.KeyUp: {pick: arrowDirection{gap: func(from, b render.Rect) (int, int) {
		return from.Y - (b.Y + b.H), spanGap(from.X, from.W, b.X, b.W)
	}}.nearest},
	widget.KeyRight: {pick: arrowDirection{sideways: true, gap: func(from, b render.Rect) (int, int) {
		return b.X - (from.X + from.W), spanGap(from.Y, from.H, b.Y, b.H)
	}}.nearest, sliderKeeps: true},
	widget.KeyLeft: {pick: arrowDirection{sideways: true, gap: func(from, b render.Rect) (int, int) {
		return from.X - (b.X + b.W), spanGap(from.Y, from.H, b.Y, b.H)
	}}.nearest, sliderKeeps: true},
}

// arrowDirection is one way an arrow moves: how far b lies ahead of from
// along it and how far off to the side, and whether it runs sideways,
// where only a control in line counts.
type arrowDirection struct {
	gap      func(from, b render.Rect) (along, across int)
	sideways bool
}

// nearest is the laid-out control of order closest ahead of target, the
// distance to the side weighing three times the distance ahead.
func (d arrowDirection) nearest(target widget.Widget, order []widget.Widget) widget.Widget {
	at, ok := target.(widget.Boundser)
	if !ok {
		return nil
	}
	from := at.Bounds()
	var best widget.Widget
	bestScore := 0
	for _, w := range order {
		if w == target {
			continue
		}
		other, ok := w.(widget.Boundser)
		if !ok {
			continue
		}
		b := other.Bounds()
		if b.Empty() {
			continue
		}
		along, across := d.gap(from, b)
		if along < 0 || (d.sideways && across > 0) {
			continue
		}
		if score := along + 3*across; best == nil || score < bestScore {
			best, bestScore = w, score
		}
	}
	return best
}

func spanGap(a, aLen, b, bLen int) int {
	return max(0, max(b-(a+aLen), a-(b+bLen)))
}

// scrollToControl scrolls w into scroll's view, or scroll to its top
// for a control outside it.
func scrollToControl(scroll *widget.Scroll, w widget.Widget) {
	if !slices.Contains(focusablesUnder(scroll, nil), w) {
		scroll.SetOffset(0, 0)
		return
	}
	control, ok := w.(widget.Boundser)
	if !ok {
		return
	}
	view, b := scroll.Bounds(), control.Bounds()
	_, y := scroll.Offset()
	switch {
	case b.Y < view.Y:
		scroll.SetOffset(0, y-(view.Y-b.Y))
	case b.Y+b.H > view.Y+view.H:
		scroll.SetOffset(0, y+(b.Y+b.H)-(view.Y+view.H))
	}
}
