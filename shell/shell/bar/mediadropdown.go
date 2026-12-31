package bar

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/icons/iconname"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/appicons"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Media dropdown sizing the code owns; the strings come from locales
// dropdowns/_media.ftl (dropdown-media-*).
const (
	mediaPositionPollEvery = time.Second
)

// formatMediaDuration renders m:ss, or h:mm:ss
// from an hour up.
func formatMediaDuration(d time.Duration) string {
	total := int(d / time.Second)
	h, m, s := total/3600, total%3600/60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

// mediaProgress is the played fraction as a 0..100 percent.
func mediaProgress(pos, length time.Duration) float64 {
	if length <= 0 {
		return 0
	}
	return min(max(float64(pos)/float64(length), 0), 1) * 100
}

// mediaSourceIcon is the player's icon: the app table on
// the identity, then the bus name, then the desktop entry; else the
// entry's -symbolic name, or the music glyph without one.
func mediaSourceIcon(p mpris.Player) string {
	for _, name := range []string{p.Identity, p.BusName, p.DesktopEntry} {
		if name == "" {
			continue
		}
		if icon, ok := appicons.Lookup(name); ok {
			return icon
		}
	}
	if p.DesktopEntry != "" {
		return iconname.Symbolic(p.DesktopEntry)
	}
	return symbolic.Music
}

// mediaPlayPauseIcon and mediaLoopIcon are the transport glyph picks.
func mediaPlayPauseIcon(state mpris.PlaybackState) string {
	if state == mpris.StatePlaying {
		return symbolic.Pause
	}
	return symbolic.Play
}

func mediaLoopIcon(mode mpris.LoopMode) string {
	if mode == mpris.LoopTrack {
		return symbolic.Repeat1
	}
	return symbolic.Repeat
}

// mediaPlayPauseLabel, mediaLoopLabel and mediaShuffleLabel name the
// transport buttons by what they show.
func mediaPlayPauseLabel(state mpris.PlaybackState) string {
	if state == mpris.StatePlaying {
		return shelllocale.T("dropdown-media-pause")
	}
	return shelllocale.T("dropdown-media-play")
}

func mediaLoopLabel(mode mpris.LoopMode) string {
	switch mode {
	case mpris.LoopTrack:
		return shelllocale.T("dropdown-media-repeat-track")
	case mpris.LoopPlaylist:
		return shelllocale.T("dropdown-media-repeat-playlist")
	default:
		return shelllocale.T("dropdown-media-repeat-off")
	}
}

func mediaShuffleLabel(mode mpris.ShuffleMode) string {
	if mode == mpris.ShuffleOn {
		return shelllocale.T("dropdown-media-shuffle-on")
	}
	return shelllocale.T("dropdown-media-shuffle-off")
}

// mediaControls is what a player accepts from the transport: nothing
// from one that refuses control, else what it reports it can do.
type mediaControls struct {
	playPause, previous, next, seek, loop, shuffle bool
}

func mediaControlsOf(p mpris.Player) mediaControls {
	c := !p.RefusesControl
	return mediaControls{
		playPause: p.CanPlayPause(),
		previous:  c && p.CanGoPrevious,
		next:      c && p.CanGoNext,
		seek:      c && p.CanSeek,
		loop:      c && p.Loop != mpris.LoopUnsupported,
		shuffle:   c && p.Shuffle != mpris.ShuffleUnsupported,
	}
}

// orUnknown substitutes the placeholder for an empty field.
func orUnknown(value, placeholder string) string {
	if value == "" {
		return placeholder
	}
	return value
}

// mediaView is the media dropdown (dropdowns/media): the player view
// with transport controls, or the source picker, or the no-player
// empty state. It follows the service while open and stops on Close.
type mediaView struct {
	ctx ModuleContext
	src mpris.Source

	*widget.Box
	// pages slides between the main page (the player or the empty
	// state, in main) and the source picker (sources).
	pages *widget.Stack
	// main holds the player and the empty state as pages of one
	// homogeneous stack, so the card
	// keeps the player's height with no player.
	main    *widget.Stack
	sources *widget.Box
	player  *widget.Box
	empty   *widget.StatusPage
	mode    string

	identity   *widget.Label
	sourceIcon *widget.Icon
	panel      *widget.Stack
	art        *widget.Box
	artURL     string
	title      *widget.Label
	artist     *widget.Label
	album      *widget.Label
	progress   *widget.Box
	seek       *widgets.DebouncedSlider
	position   *widget.Label
	length     *widget.Label
	shuffle    *widget.Button
	previous   *widget.Button
	playPause  *widget.Button
	playIcon   *widget.Icon
	next       *widget.Button
	loop       *widget.Button
	loopIcon   *widget.Icon
	// check is the active row's check glyph in the source picker
	// (buttons hide their subtrees from the tree walks, so the view
	// carries it, like every other stateful widget here).
	check *widget.Icon

	pickerList *widget.ItemGroup
	pickerRows *widgets.KeptRows[mediaPickerRow, mediaPickerRow]

	lyrics       *lyricsPanel
	lyricsButton *widget.Button
	failed       *widget.Alert
	showLyrics   bool

	current mpris.Player
	has     bool
	// seekBus is the player the seek knob last followed: a switch or a
	// clear resets it, re-setting the slider from the (new) player's
	// progress.
	seekBus string

	*openFollow
}

// mediaDropdown builds the live media card.
func mediaDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	if ctx.Media == nil {
		return mediaEmptyState(ctx)
	}
	v := &mediaView{ctx: ctx, src: ctx.Media}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.lyrics = newLyricsPanel(ctx, font, px)
	v.stopped = v.lyrics.stopTimer
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "media-dropdown")
	v.main = widget.NewStack()
	v.sources = widget.NewBox(widget.Column, 0, 0)
	v.sources.Append(v.pickerPage(font, px), true)
	v.pages = pageStack()
	pageSlide(v.pages, ctx.Config)
	v.pages.Add("main", v.main)
	v.pages.Add("sources", v.sources)
	v.Append(v.pages, true)
	v.empty = mediaEmptyState(ctx)
	v.buildPlayer(font, px)
	v.main.Add("player", v.player)
	v.main.Add("empty", v.empty)
	return v
}

// mediaEmptyState is the EmptyState template with the media strings.
func mediaEmptyState(ctx ModuleContext) *widget.StatusPage {
	font, px := dropdownFont(ctx)
	return widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.Play,
		shelllocale.T("dropdown-media-no-player-title"), shelllocale.T("dropdown-media-no-player-description"))
}

// mediaControlPx and mediaPlayPx are the transport glyphs' sizes:
// the minor and skip buttons', and play/pause's on its accent button.
const (
	mediaControlPx = 16
	mediaPlayPx    = 20
)

// controlButton builds one transport button on lys-ui's icon buttons:
// a ghost one, or with classes beyond media-control (the accent
// play/pause) those.
func (v *mediaView) controlButton(icon *widget.Icon, label string, onClick func(), classes ...string) *widget.Button {
	if len(classes) == 0 {
		classes = []string{css.Ghost}
	}
	return iconButton(icon, label, onClick, append([]string{"media-control", css.Icon}, classes...)...)
}

// buildPlayer assembles the player view once; refresh fills it in: the
// dropdown header with the source button as its action, over the
// artwork, the track, the seek bar and the transport, the theme
// spacing them.
func (v *mediaView) buildPlayer(font render.Font, px float64) {
	th := widget.Current()
	v.player = widget.NewBox(widget.Column, 0, 0)

	v.sourceIcon = widget.NewThemeIcon(symbolic.Music, itemIconPx)
	v.sourceIcon.AddClass("media-source-icon")
	v.identity = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.identity.AddClass("media-source-name")
	v.identity.SetEllipsize(widget.EllipsizeEnd)
	source := widget.NewBox(widget.Row, th.Spacing/2, 0)
	source.AppendAligned(v.sourceIcon, false, widget.AlignCenter)
	source.AppendAligned(v.identity, false, widget.AlignCenter)
	source.AppendAligned(widget.NewThemeIcon(symbolic.ChevronRight, itemIconPx), false, widget.AlignCenter)
	sourceButton := dropdownButton(source, v.showPicker, "media-source-button", css.Ghost, css.Small)
	v.lyricsButton = iconButton(widget.NewThemeIcon(symbolic.MicVocal, itemIconPx), shelllocale.T("dropdown-media-lyrics"), v.toggleLyrics, "media-lyrics-button", css.Ghost, css.Icon, css.Small)
	v.player.Append(dropdownHeader(font, symbolic.Disc3, shelllocale.T("dropdown-media-title"), v.lyricsButton, sourceButton), false)

	body := dropdownContent("media-player")
	// The artwork takes the panel's leftover height.
	v.art = widget.NewBox(widget.Row, 0, 0)
	v.art.AddClass("media-artwork")
	v.panel = widget.NewStack()
	v.panel.Add("art", v.art)
	v.panel.Add("lyrics", v.lyrics)
	body.Append(v.panel, true)

	info := widget.NewBox(widget.Column, th.Spacing/2, 0)
	info.AddClass("media-info")
	v.title = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.title.AddClass("media-title", css.LargeText)
	v.artist = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.artist.AddClass("media-artist")
	v.album = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	v.album.AddClass("media-album", css.DimLabel)
	// The info rows fill the panel and ellipsize at its edge, centered
	// text (xalign 0.5).
	for _, l := range []*widget.Label{v.title, v.artist, v.album} {
		l.SetEllipsize(widget.EllipsizeEnd)
		l.SetAlignment(render.AlignCenter)
		info.Append(l, false)
	}
	body.Append(info, false)

	v.seek = widgets.NewUnlabeledSlider(0, v.ctx.sliderLoop())
	v.seek.Knob.AddClass("media-seek-slider")
	v.seek.OnCommit = v.seekTo
	times := widget.NewBox(widget.Row, 0, 0)
	times.AddClass("media-progress-times")
	v.position = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "0:00", 0)
	v.length = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "0:00", 0)
	for _, l := range []*widget.Label{v.position, v.length} {
		l.AddClass("media-time", css.Caption, css.DimLabel, css.Numeric)
	}
	times.Append(v.position, true)
	times.Append(v.length, false)
	v.progress = widget.NewBox(widget.Column, th.Spacing/2, 0)
	v.progress.AddClass("media-progress")
	v.progress.Append(v.seek, false)
	v.progress.Append(times, false)
	body.Append(v.progress, false)

	controls := widget.NewBox(widget.Row, th.Spacing, 0)
	controls.AddClass("media-controls")
	v.shuffle = v.controlButton(widget.NewThemeIcon(symbolic.Shuffle, mediaControlPx), mediaShuffleLabel(mpris.ShuffleOff), func() { v.fire("toggle shuffle", v.src.ToggleShuffle) })
	v.shuffle.AddClass("minor")
	v.previous = v.controlButton(widget.NewThemeIcon(symbolic.SkipBack, mediaControlPx), shelllocale.T("dropdown-media-previous"), func() { v.fire("previous track", v.src.Previous) })
	v.playIcon = widget.NewThemeIcon(symbolic.Play, mediaPlayPx)
	v.playPause = v.controlButton(v.playIcon, mediaPlayPauseLabel(mpris.StateStopped), func() { v.fire("play/pause", v.src.PlayPause) }, css.SuggestedAction, css.Large, "main")
	v.next = v.controlButton(widget.NewThemeIcon(symbolic.SkipForward, mediaControlPx), shelllocale.T("dropdown-media-next"), func() { v.fire("next track", v.src.Next) })
	v.loopIcon = widget.NewThemeIcon(symbolic.Repeat, mediaControlPx)
	v.loop = v.controlButton(v.loopIcon, mediaLoopLabel(mpris.LoopNone), func() { v.fire("toggle loop", v.src.ToggleLoop) })
	v.loop.AddClass("minor")
	for _, b := range []*widget.Button{v.shuffle, v.previous, v.playPause, v.next, v.loop} {
		controls.AppendAligned(b, false, widget.AlignCenter)
	}
	body.AppendAligned(controls, false, widget.AlignCenter)
	v.failed = writeAlert(font, "media-failed")
	body.Append(v.failed, false)
	sources := widget.MenuItem{Label: shelllocale.T("dropdown-media-sources"), OnClick: v.showPicker}
	v.player.Append(widget.NewContextMenuFunc(font, body, func() []widget.MenuItem {
		return append(buttonItems(v.playPause, v.previous, v.next, v.shuffle, v.loop, v.lyricsButton), widget.MenuSeparator(), sources)
	}), true)
}

// fire runs one transport command off the loop under the module's
// write bound; a failure shows under the controls until a command goes
// through. A player that refuses control is never called.
func (v *mediaView) fire(what string, cmd func(context.Context, string) error) {
	if !v.has || v.current.RefusesControl {
		return
	}
	bus := v.current.BusName
	serviceWrite(v.ctx, func(ctx context.Context) error {
		if err := cmd(ctx, bus); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		return nil
	}, v.controlled)
}

func (v *mediaView) controlled(err error) {
	reportWrite(v.failed, "media", shelllocale.T("dropdown-media-control-failed"), err)
}

// seekTo seeks to the percent of the track length; nothing
// without a known length.
func (v *mediaView) seekTo(percent float64) {
	if !v.has || v.current.Length <= 0 {
		return
	}
	target := time.Duration(float64(v.current.Length) * percent / 100)
	v.fire("seek", func(ctx context.Context, bus string) error {
		return v.src.SetPosition(ctx, bus, target)
	})
}

// show swaps the visible main page, "player" or "empty".
func (v *mediaView) show(mode string) {
	if v.mode == mode {
		return
	}
	v.mode = mode
	v.main.Show(mode)
	v.pages.Show("main")
}

// refresh repaints from the active player (PlayerChanged plus the
// metadata, capability, state, loop, and shuffle watchers at once).
func (v *mediaView) refresh() {
	p, ok := v.src.Active()
	v.current, v.has = p, ok
	// A player switch (or clearing) retires the old knob position: the
	// slider follows the new player's progress from zero until the next
	// position read.
	bus := ""
	if ok {
		bus = p.BusName
	}
	if bus != v.seekBus {
		v.seekBus = bus
		v.seek.Set(0)
	}
	if v.mode == "picker" {
		v.buildPicker()
		return
	}
	if !ok {
		v.show("empty")
		return
	}
	v.show("player")
	v.identity.SetText(p.Identity)
	v.sourceIcon.SetThemeName(mediaSourceIcon(p))
	v.title.SetText(orUnknown(p.Title, shelllocale.T("dropdown-media-unknown-title")))
	setClass(v.title, "placeholder", p.Title == "")
	v.artist.SetText(orUnknown(p.Artist, shelllocale.T("dropdown-media-unknown-artist")))
	setClass(v.artist, "placeholder", p.Artist == "")
	v.album.SetText(orUnknown(p.Album, shelllocale.T("dropdown-media-unknown-album")))
	setClass(v.album, "placeholder", p.Album == "")
	v.setArt(p.ArtURL)
	v.progress.SetVisible(p.Length > 0)
	v.length.SetText(formatMediaDuration(p.Length))
	controls := mediaControlsOf(p)
	v.seek.SetEnabled(controls.seek)
	v.shuffle.SetEnabled(controls.shuffle)
	setClass(v.shuffle, "active", p.Shuffle == mpris.ShuffleOn)
	v.shuffle.SetTooltip(mediaShuffleLabel(p.Shuffle))
	v.previous.SetEnabled(controls.previous)
	v.playPause.SetEnabled(controls.playPause)
	v.next.SetEnabled(controls.next)
	v.loop.SetEnabled(controls.loop)
	setClass(v.loop, "active", p.Loop != mpris.LoopNone && p.Loop != mpris.LoopUnsupported)
	v.loopIcon.SetThemeName(mediaLoopIcon(p.Loop))
	v.loop.SetTooltip(mediaLoopLabel(p.Loop))
	v.playIcon.SetThemeName(mediaPlayPauseIcon(p.State))
	v.playPause.SetTooltip(mediaPlayPauseLabel(p.State))
	v.syncLyrics()
}

// setArt swaps the cover when the art URL changes: a file:// path or
// an http(s) URL fills the panel, anything else is the disc
// placeholder centered in it (the art resolver's
// Ready/NeedsDownload/Unresolvable).
func (v *mediaView) setArt(url string) {
	if url == v.artURL && len(v.art.Children()) > 0 {
		return
	}
	v.artURL = url
	v.art.Clear()
	if img, ok := widgets.MediaArt(url); ok {
		v.art.Append(img, true)
		return
	}
	art := artPlaceholder{glyph: symbolic.Disc3, boxClass: "media-artwork-placeholder", imgClass: "media-artwork-placeholder-icon", px: mediaArtGlyphPx}.tile()
	// The placeholder tile centers in the panel.
	row := widget.NewBox(widget.Row, 0, 0)
	row.Append(widget.NewSpacer(0, 0), true)
	row.Append(art, false)
	row.Append(widget.NewSpacer(0, 0), true)
	v.art.AppendAligned(row, true, widget.AlignCenter)
}

// mediaArtGlyphPx is the placeholder disc's size on its tile.
const mediaArtGlyphPx = 48

// artPlaceholder is what a player without art shows: its glyph at px in
// a tile box (boxClass, whose rules paint the tile, with imgClass on the
// glyph).
type artPlaceholder struct {
	glyph, boxClass, imgClass string
	px                        int
}

func (p artPlaceholder) tile() widget.Widget {
	return iconTile(widget.NewThemeIcon(p.glyph, p.px), p.imgClass, p.boxClass)
}

// mediaArt is a player's cover: the art at a file or http(s) URL scaled
// to cover, else the placeholder's tile.
func mediaArt(url string, placeholder artPlaceholder) widget.Widget {
	if img, ok := widgets.MediaArt(url); ok {
		return img
	}
	return placeholder.tile()
}

// setPosition applies a position read.
func (v *mediaView) setPosition(pos time.Duration) {
	if !v.has {
		return
	}
	v.position.SetText(formatMediaDuration(pos))
	v.seek.Set(mediaProgress(pos, v.current.Length))
	if v.showLyrics {
		v.lyrics.position(pos, v.current.State == mpris.StatePlaying)
	}
}

// showPicker shows the list of players.
func (v *mediaView) showPicker() {
	v.mode = "picker"
	v.buildPicker()
}

type mediaPickerRow struct {
	bus, identity, icon string
	selected            bool
}

func (v *mediaView) pickerRowsNow() []mediaPickerRow {
	active, _ := v.src.Active()
	players := v.src.Players()
	rows := make([]mediaPickerRow, len(players))
	for i, p := range players {
		rows[i] = mediaPickerRow{bus: p.BusName, identity: p.Identity, icon: mediaSourceIcon(p), selected: p.BusName == active.BusName}
	}
	return rows
}

// pickerPage is the back and title row over the players' card.
func (v *mediaView) pickerPage(font render.Font, px float64) widget.Widget {
	col := dropdownContent("media-source-picker")
	header := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	header.AddClass("picker-header")
	back := iconButton(widget.NewThemeIcon(symbolic.ArrowLeft, itemIconPx), shelllocale.T("dropdown-media-back"), func() { v.mode = ""; v.refresh() }, "picker-back", css.Ghost, css.Icon, css.Small)
	header.AppendAligned(back, false, widget.AlignCenter)
	headerLabel := widget.NewLabel(widget.TextFace{Font: font, Px: px}, shelllocale.T("dropdown-media-sources"), 0)
	headerLabel.AddClass("picker-title", css.Heading)
	header.AppendAligned(headerLabel, true, widget.AlignCenter)
	col.Append(header, false)
	card, list := itemCard()
	card.AddClass("media-source-list")
	v.pickerList = list
	v.pickerRows = widgets.WholeRows(func(p mediaPickerRow) widget.Widget { return v.pickerRow(font, p) })
	col.Append(scrolledCard(card, "picker-body"), true)
	return col
}

// buildPicker shows every player as an Item in the picker's card;
// picking one makes it active and returns to the player view.
func (v *mediaView) buildPicker() {
	rows := v.pickerRowsNow()
	if !slices.ContainsFunc(rows, func(p mediaPickerRow) bool { return p.selected }) {
		v.check = nil
	}
	v.pickerList.SetItems(v.pickerRows.Of(rows)...)
	v.pages.Show("sources")
}

func (v *mediaView) pickerRow(font render.Font, p mediaPickerRow) widget.Widget {
	// The row shows the identity as-is.
	row := widget.NewItem(font, p.identity, "")
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("media-source-option")
	row.SetMedia(widget.NewThemeIcon(p.icon, itemIconPx), widget.MediaTile)
	setClass(row, "selected", p.selected)
	if p.selected {
		v.check = widget.NewThemeIcon(symbolic.Check, itemIconPx)
		v.check.AddClass("media-source-option-check")
		row.AddAction(v.check)
	}
	choose := func() {
		err := v.src.SetActive(p.bus)
		if err != nil {
			err = fmt.Errorf("select %s: %w", p.bus, err)
		}
		v.controlled(err)
		v.mode = ""
		v.refresh()
	}
	row.SetOnActivate(choose)
	chosen := widget.MenuItem{Label: shelllocale.T("dropdown-media-control-source"), Kind: widget.ItemRadio, Checked: p.selected, OnClick: choose}
	return widget.NewContextMenu(font, row, chosen)
}

// follow keeps the view current while open: service ticks refresh,
// and the position polls once a second, stretched under Low Power (MPRIS
// signals no position changes).
func (v *mediaView) follow(life context.Context) {
	v.refresh()
	ticks, unsubscribe := v.src.Subscribe()
	v.pollPosition()
	v.ctx.Go(func() {
		defer unsubscribe()
		timer := time.NewTimer(v.ctx.Polls.pace(pauseIdleOrLocked, mediaPositionPollEvery))
		defer timer.Stop()
		for {
			select {
			case <-life.Done():
				return
			case <-ticks:
				v.ctx.Invoke(v.refresh)
			case <-timer.C:
				v.pollPosition()
				timer.Reset(v.ctx.Polls.pace(pauseIdleOrLocked, mediaPositionPollEvery))
			}
		}
	})
}

// pollPosition reads the position off the loop and applies it on it.
func (v *mediaView) pollPosition() {
	if v.ctx.App == nil || !v.has {
		return
	}
	bus := v.current.BusName
	v.ctx.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		pos, err := v.src.Position(ctx, bus)
		if err != nil {
			return
		}
		v.ctx.Invoke(func() { v.setPosition(pos) })
	})
}

func (v *mediaView) lyricsEnabled() bool { return v.ctx.Config.Media.Lyrics }

func (v *mediaView) toggleLyrics() {
	v.showLyrics = !v.showLyrics
	v.syncLyrics()
}

func (v *mediaView) syncLyrics() {
	enabled := v.lyricsEnabled()
	v.lyricsButton.SetVisible(enabled)
	v.showLyrics = v.showLyrics && enabled
	setClass(v.lyricsButton, "active", v.showLyrics)
	if !v.showLyrics {
		v.lyrics.reset()
		v.panel.Show("art")
		return
	}
	v.panel.Show("lyrics")
	v.lyrics.follow(v.current)
}
