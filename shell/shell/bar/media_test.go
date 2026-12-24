package bar

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// fakeMediaSource is a scripted mpris.Source recording the controls.
type fakeMediaSource struct {
	mu      sync.Mutex
	players []mpris.Player
	active  int // index into players; -1 for none
	calls   []string
	feed    chan struct{}
	err     error
}

func newFakeMedia(players ...mpris.Player) *fakeMediaSource {
	active := -1
	if len(players) > 0 {
		active = 0
	}
	return &fakeMediaSource{players: players, active: active, feed: make(chan struct{}, 4)}
}

func (f *fakeMediaSource) Players() []mpris.Player { return f.players }

func (f *fakeMediaSource) Active() (mpris.Player, bool) {
	if f.active < 0 {
		return mpris.Player{}, false
	}
	return f.players[f.active], true
}

func (f *fakeMediaSource) SetActive(bus string) error {
	for i, p := range f.players {
		if p.BusName == bus {
			f.active = i
			return nil
		}
	}
	return mpris.ErrNoPlayer
}

func (f *fakeMediaSource) Subscribe() (<-chan struct{}, func()) { return f.feed, func() {} }

func (f *fakeMediaSource) record(call string) error {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	err := f.err
	f.mu.Unlock()
	return err
}

func (f *fakeMediaSource) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeMediaSource) PlayPause(_ context.Context, bus string) error {
	return f.record("play-pause " + bus)
}

func (f *fakeMediaSource) Stop(_ context.Context, bus string) error { return f.record("stop " + bus) }

func (f *fakeMediaSource) Next(_ context.Context, bus string) error { return f.record("next " + bus) }

func (f *fakeMediaSource) Previous(_ context.Context, bus string) error {
	return f.record("previous " + bus)
}

func (f *fakeMediaSource) SetPosition(_ context.Context, bus string, pos time.Duration) error {
	return f.record("seek " + bus + " " + pos.String())
}

func (f *fakeMediaSource) ToggleLoop(_ context.Context, bus string) error {
	return f.record("loop " + bus)
}

func (f *fakeMediaSource) ToggleShuffle(_ context.Context, bus string) error {
	return f.record("shuffle " + bus)
}

func (f *fakeMediaSource) Position(context.Context, string) (time.Duration, error) {
	return 30 * time.Second, nil
}

// waitCalls polls until the fake saw n calls.
func waitCalls(t *testing.T, calls func() []string, n int) []string {
	t.Helper()
	waittest.Until(t, func() bool { return len(calls()) >= n }, fmt.Sprintf("%d calls", n))
	return calls()
}

func TestMediaLabelPlaceholders(t *testing.T) {
	playing := mpris.Player{Title: "Song Name", Artist: "Artist Name", Album: "Album Name", State: mpris.StatePlaying}
	if got := mediaLabel("{{ title }} - {{ artist }}", playing); got != "Song Name - Artist Name" {
		t.Errorf("= %q, want the title-artist join", got)
	}
	if got := mediaLabel("{{ status_icon }} {{ title }} by {{ artist }} from {{ album }} ({{ status }})", playing); got != mediaPlayGlyph+" Song Name by Artist Name from Album Name (Playing)" {
		t.Errorf("= %q", got)
	}
	if got := mediaLabel("{{status_icon}} {{status}}", mpris.Player{State: mpris.StatePaused}); got != mediaPauseGlyph+" Paused" {
		t.Errorf("= %q, want the pause glyph and status", got)
	}
	if got := mediaLabel("{{ status_icon }} {{ status }}", mpris.Player{}); got != mediaStopGlyph+" Stopped" {
		t.Errorf("stopped = %q", got)
	}
}

func TestMediaIconResolution(t *testing.T) {
	spotify := mpris.Player{BusName: "org.mpris.MediaPlayer2.spotify", DesktopEntry: "spotify"}
	obscure := mpris.Player{BusName: "org.mpris.MediaPlayer2.obscure", DesktopEntry: "obscure"}
	bare := mpris.Player{BusName: "org.mpris.MediaPlayer2.bare"}
	env := func(have ...string) mediaIconEnv {
		return mediaIconEnv{
			exists: func(n string) bool { return slices.Contains(have, n) },
			desktopIcon: func(entry string) (string, bool) {
				if entry == "obscure" {
					return "obscure-app", true
				}
				return "", false
			},
		}
	}
	cfg := config.DefaultsMedia()
	for _, tc := range []struct {
		name string
		mode config.MediaIconType
		user map[string]string
		p    mpris.Player
		env  mediaIconEnv
		want string
	}{
		{"default mode", config.MediaIconTypeDefault, nil, spotify, env(symbolic.Music), symbolic.Music},
		{"disc mode", config.MediaIconTypeSpinningDisc, nil, spotify, env(symbolic.Disc3), symbolic.Disc3},
		{"mapped built-in", config.MediaIconTypeApplicationMapped, nil, spotify, env(symbolic.LogoSpotify), symbolic.LogoSpotify},
		{"user mapping wins", config.MediaIconTypeApplicationMapped, map[string]string{"*spotify*": "my-spotify"}, spotify, env("my-spotify", symbolic.LogoSpotify), "my-spotify"},
		{"mapped falls to the entry's -symbolic", config.MediaIconTypeApplicationMapped, nil, obscure, env("obscure-symbolic"), "obscure-symbolic"},
		{"mapped missing tries the desktop icon", config.MediaIconTypeApplicationMapped, nil, obscure, env(), "obscure-app"},
		{"mapped with nothing is icon-name", config.MediaIconTypeApplicationMapped, nil, bare, env(), symbolic.Music},
		{"application reads the desktop entry", config.MediaIconTypeApplication, nil, obscure, env(), "obscure-app"},
		{"application without one is icon-name", config.MediaIconTypeApplication, nil, spotify, env("spotify-symbolic"), symbolic.Music},
		{"a missing resolved icon is icon-name", config.MediaIconTypeSpinningDisc, nil, spotify, env(), symbolic.Music},
	} {
		c := cfg
		c.IconType, c.PlayerIcons = tc.mode, tc.user
		if got := mediaIconName(c, tc.p, tc.env); got != tc.want {
			t.Errorf("%s: icon = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestMediaModuleRenders(t *testing.T) {
	cfg := config.Defaults()
	cfg.Media.IconType = config.MediaIconTypeSpinningDisc
	source := newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.x", Title: strings.Repeat("t", 50), Artist: "Band", State: mpris.StatePlaying})
	ctx := newTestContext(t, cfg)
	ctx.Media = source
	module, err := createOnHeadlessLoop(config.ModuleMedia, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	m := module.(*mediaModule)
	// appendModule hands the module its wrapper; the disc classes are
	// ancestor selectors on it.
	doOnLoopOf(ctx, func() { m.setChrome(widget.NewBox(widget.Row, 0, 0)) })
	// The text is whole; label-max-length caps the button's label width
	// (max-width-chars) once appendModule configures it.
	if got := m.btn.Label().Text(); got != strings.Repeat("t", 50)+" - Band" {
		t.Errorf("label = %q, want the whole default format", got)
	}
	root := m.btn
	doOnLoopOf(ctx, func() {
		root.configure(barview.ModuleTitle(config.ModuleMedia, cfg), barview.ModuleButton(config.ModuleMedia, cfg), config.ClickConfig{}, nil)
	})
	if root.Label().MaxWidthChars() != int(cfg.Media.LabelMaxLength) || root.Label().Ellipsize() != widget.EllipsizeEnd {
		t.Errorf("label cap = %d chars, ellipsize %v; want %d, end", root.Label().MaxWidthChars(), root.Label().Ellipsize(), cfg.Media.LabelMaxLength)
	}
	if m.chrome == nil || !widget.HasClass(m.chrome.(widget.Widget), "media-disc") || !widget.HasClass(m.chrome.(widget.Widget), "media-spinning") {
		t.Error("a playing player in disc mode misses media-disc/media-spinning on the module wrapper")
	}

	// No player: the "--" label, icon-name, and no disc classes.
	source.active = -1
	doOnLoopOf(ctx, m.refresh)
	if m.btn.Label().Text() != mediaNoPlayerLabel {
		t.Errorf("no-player label = %q, want --", m.btn.Label().Text())
	}
	if m.icon.Name() != cfg.Media.IconName {
		t.Errorf("no-player icon = %q, want icon-name", m.icon.Name())
	}
	if widget.HasClass(m.chrome.(widget.Widget), "media-disc") || widget.HasClass(m.chrome.(widget.Widget), "media-spinning") {
		t.Error("disc classes stayed without a player")
	}
	if widget.IsVisible(m.chrome.(widget.Widget)) {
		t.Error("the module shows with no player")
	}
	source.active = 0
	doOnLoopOf(ctx, m.refresh)
	if !widget.IsVisible(m.chrome.(widget.Widget)) {
		t.Error("the module stays hidden with a player")
	}
}

func TestNewMediaRequiresSource(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	ctx.Media = nil
	if _, err := createOnHeadlessLoop(config.ModuleMedia, ctx); err == nil {
		t.Fatal("nil mpris source: want an error, got a module")
	}
}

func TestLoadFileAppliesMedia(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "modules:\n  media:\n    format: \"{{ artist }}: {{ title }}\"\n    label-max-length: 20\n    label-show: false\n" +
		"    icon-type: spinning-disc\n    players-ignored: [chromium]\n    player-priority: [\"*spotify*\"]\n" +
		"    player-icons:\n      \"*zzz*\": z\n      \"*aaa*\": a\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	m := c.Media
	if m.Format != "{{ artist }}: {{ title }}" || m.LabelMaxLength != 20 || m.LabelShow || m.IconType != config.MediaIconTypeSpinningDisc {
		t.Errorf("config = %+v", m)
	}
	if len(m.PlayersIgnored) != 1 || len(m.PlayerPriority) != 1 {
		t.Errorf("ignored/priority = %v %v", m.PlayersIgnored, m.PlayerPriority)
	}
	// player-icons walk in pattern order (the BTreeMap).
	if mappings := m.PlayerIconMappings(); len(mappings) != 2 || mappings[0].Pattern != "*aaa*" {
		t.Errorf("player-icons = %v, want sorted", mappings)
	}
	if d := config.DefaultsMedia(); d.IconType != config.MediaIconTypeApplicationMapped || d.SpinningDiscIcon != symbolic.Disc3 || d.IconName != symbolic.Music {
		t.Errorf("defaults = %+v", d)
	}
}

func TestLoadFileRejectsBadMedia(t *testing.T) {
	for _, content := range []string{
		"modules:\n  media:\n    label-max-length: -1\n",
		"modules:\n  media:\n    icon-type: spinning\n",
		"modules:\n  media:\n    players-ignored: chromium\n",
	} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.LoadFile(path); err == nil {
			t.Errorf("%q: want a load error, got nil", content)
		}
	}
}

func TestMediaDurationAndProgress(t *testing.T) {
	for d, want := range map[time.Duration]string{0: "0:00", 65 * time.Second: "1:05", 354 * time.Second: "5:54", 3723 * time.Second: "1:02:03"} {
		if got := formatMediaDuration(d); got != want {
			t.Errorf("format(%v) = %q, want %q", d, got, want)
		}
	}
	if got := mediaProgress(30*time.Second, time.Minute); got != 50 {
		t.Errorf("progress = %v, want 50", got)
	}
	if got := mediaProgress(2*time.Minute, time.Minute); got != 100 {
		t.Errorf("past the end = %v, want clamped 100", got)
	}
	if got := mediaProgress(time.Second, 0); got != 0 {
		t.Errorf("unknown length = %v, want 0", got)
	}
}

func TestMediaDropdownTransport(t *testing.T) {
	cfg := config.Defaults()
	bus := "org.mpris.MediaPlayer2.vlc"
	player := mpris.Player{
		BusName: bus, Identity: "VLC", Title: "Song", State: mpris.StatePlaying, Length: time.Minute,
		CanGoNext: true, CanGoPrevious: false, CanSeek: true, Loop: mpris.LoopTrack,
	}
	source := newFakeMedia(player, mpris.Player{BusName: "org.mpris.MediaPlayer2.mpv", Identity: "mpv"})
	ctx := newTestContext(t, cfg)
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)

	if v.mode != "player" || v.title.Text() != "Song" || v.artist.Text() != shelllocale.T("dropdown-media-unknown-artist") {
		t.Fatalf("player view = mode %q, title %q, artist %q", v.mode, v.title.Text(), v.artist.Text())
	}
	if v.playIcon.Name() != symbolic.Pause || v.loopIcon.Name() != symbolic.Repeat1 {
		t.Errorf("icons = %q/%q, want pause and repeat-1", v.playIcon.Name(), v.loopIcon.Name())
	}
	if !v.loop.HasClass("active") || v.shuffle.HasClass("active") {
		t.Error("loop active / shuffle inactive classes wrong")
	}
	if !widget.IsEnabled(v.next) || widget.IsEnabled(v.previous) || widget.IsEnabled(v.shuffle) {
		t.Error("capabilities did not gate the buttons")
	}
	if v.length.Text() != "1:00" {
		t.Errorf("length = %q", v.length.Text())
	}

	// The buttons drive the active player.
	doOnLoopOf(ctx, func() {
		v.playPause.OnClick()
		v.next.OnClick()
		v.loop.OnClick()
		v.seek.Knob.SetPressed(true)
		v.seek.Knob.SetValue(25)
		v.seek.Knob.SetPressed(false)
	})
	calls := waitCalls(t, source.Calls, 5)
	want := map[string]bool{"play-pause " + bus: true, "next " + bus: true, "loop " + bus: true, "seek " + bus + " 15s": true}
	seeks := 0
	for _, c := range calls {
		if c == "seek "+bus+" 15s" {
			seeks++
		}
		if !want[c] && c != "seek "+bus+" 15s" {
			t.Errorf("unexpected call %q", c)
		}
		delete(want, c)
	}
	if seeks != 2 {
		t.Errorf("seeks = %d, want the move and the release", seeks)
	}
	if len(want) != 0 {
		t.Errorf("missing calls %v (got %v)", want, calls)
	}

	// A position read moves the knob unless it is held (or just let go).
	doOnLoopOf(ctx, func() {
		v.seek.SetClock(aheadClock{Clock: ctx.Clock, by: time.Second})
		v.setPosition(45 * time.Second)
		if v.seek.Value() != 75 || v.position.Text() != "0:45" {
			t.Errorf("position = %v / %q, want 75 / 0:45", v.seek.Value(), v.position.Text())
		}
		v.seek.Knob.SetPressed(true)
		v.setPosition(0)
		if v.seek.Value() != 75 {
			t.Error("a position read moved the held knob")
		}
		v.seek.Knob.SetPressed(false)
	})

	// The picker switches the active player and returns to the view.
	doOnLoopOf(ctx, v.showPicker)
	if v.mode != "picker" || v.pages.Visible() != "sources" || !v.pages.Switching() {
		t.Fatalf("the picker: mode %q, page %q, sliding %v; want the sources page sliding in", v.mode, v.pages.Visible(), v.pages.Switching())
	}
	source.SetActive("org.mpris.MediaPlayer2.mpv")
	doOnLoopOf(ctx, func() {
		v.mode = ""
		v.refresh()
	})
	if v.title.Text() != shelllocale.T("dropdown-media-unknown-title") {
		t.Errorf("after switching = %q, want mpv's placeholder title", v.title.Text())
	}
	if v.pages.Visible() != "main" {
		t.Errorf("after picking, page %q, want back on main", v.pages.Visible())
	}

	// No player: the empty state.
	source.active = -1
	doOnLoopOf(ctx, v.refresh)
	if v.mode != "empty" {
		t.Errorf("mode without a player = %q, want empty", v.mode)
	}
}

// The media panel paints from the stylesheet: the transport buttons
// carry no Go hover fills (button.media-control paints them), the
// labels take the cascade's ink through their classes, unknown
// metadata is the .placeholder state, and the seek class sits on the
// scale the slider rules target.
func TestMediaDropdownPaintsFromTheStylesheet(t *testing.T) {
	cfg := config.Defaults()
	ctx := styledContext(t, cfg)
	ctx.Media = newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC", Title: "Song", State: mpris.StatePlaying})
	v := openView(t, ctx, mediaDropdown).(*mediaView)

	for _, b := range []*widget.Button{v.shuffle, v.previous, v.playPause, v.next, v.loop} {
		if b.BgHover != 0 || b.BgPressed != 0 {
			t.Error("a transport button carries Go hover fills")
		}
	}
	if got := v.title.Color(); got != 0 {
		t.Errorf("the title carries a programmatic color %#08x", uint32(got))
	}
	if got := v.position.Color(); got != 0 {
		t.Errorf("the position label carries a programmatic color %#08x", uint32(got))
	}
	if !v.seek.Knob.HasClass("media-seek-slider") {
		t.Error("the seek class is not on the scale")
	}
	// Unknown metadata is the placeholder state; known metadata is not.
	if v.title.HasClass("placeholder") || !v.artist.HasClass("placeholder") || !v.album.HasClass("placeholder") {
		t.Error("the placeholder state does not follow the raw fields")
	}

	// The picker is an item card of options; the active player's
	// option is the selected state.
	doOnLoopOf(ctx, v.showPicker)
	options := treetest.WithClass(v.sources, "media-source-option")
	if len(options) != 1 || len(treetest.WithClass(v.sources, "media-source-list")) != 1 {
		t.Fatalf("the picker = %d options; want the one player in a media-source-list", len(options))
	}
	if _, isItem := options[0].(*widget.Item); !isItem || !widget.HasClass(options[0], "selected") {
		t.Errorf("the active player's option is %T, selected %v; want a selected Item", options[0], widget.HasClass(options[0], "selected"))
	}
}

// The picker's chrome: the header is the ghost-icon picker-back chain
// over the title, the rows scroll in a .picker-body, and the active row
// checks with ld-check-symbolic while the others carry none.
func TestMediaPickerChrome(t *testing.T) {
	source := newFakeMedia(
		mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC"},
		mpris.Player{BusName: "org.mpris.MediaPlayer2.mpv", Identity: "mpv"},
	)
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	doOnLoopOf(ctx, v.showPicker)

	var back *widget.Button
	var body *widget.Scroll
	walkTree(v.sources, func(w widget.Widget) bool {
		switch w := w.(type) {
		case *widget.Button:
			if w.HasClass("picker-back") {
				back = w
			}
		case *widget.Scroll:
			if w.HasClass("picker-body") {
				body = w
			}
		}
		return true
	})
	if back == nil {
		t.Fatal("the picker has no back button")
	}
	if !back.HasClass(css.Icon) || !back.HasClass("picker-back") {
		t.Errorf("back button classes = %v, want icon + picker-back", back.Classes())
	}
	if body == nil {
		t.Error("the rows do not scroll in a .picker-body")
	}
	// The active row checks with ld-check-symbolic;
	// buttons hide their subtrees from the walks, so the view carries
	// the icon.
	if v.check == nil || v.check.Name() != symbolic.Check || !v.check.HasClass("media-source-option-check") {
		t.Errorf("check icon = %v, want the ld-check-symbolic media-source-option-check", v.check)
	}

	// Negative: only the back button wears the ghost chrome — the
	// option rows are Items.
	var ghost *widget.Button
	walkTree(v.sources, func(w widget.Widget) bool {
		if b, ok := w.(*widget.Button); ok && b != back && b.HasClass(css.Icon) {
			ghost = b
		}
		return true
	})
	if ghost != nil {
		t.Error("another picker button wears the ghost icon chrome")
	}

	// Back returns to the player (or empty) page.
	doOnLoopOf(ctx, back.OnClick)
	if v.mode == "picker" || v.pages.Visible() != "main" {
		t.Errorf("after back = mode %q page %q, want the main page", v.mode, v.pages.Visible())
	}
}

// The transport buttons carry no programmatic padding (button.media-control
// paints the box): each measures as a button of
// its classes built with none. They get the pointer cursor every button
// gets.
func TestMediaTransportButtonsAreUnpaddedPointers(t *testing.T) {
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC", State: mpris.StatePlaying})
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	_, px := dropdownFont(ctx)
	for _, tc := range []struct {
		b     *widget.Button
		glyph string
		px    float64
	}{
		{v.shuffle, symbolic.Shuffle, mediaControlPx},
		{v.previous, symbolic.SkipBack, mediaControlPx},
		{v.playPause, symbolic.Play, mediaPlayPx},
		{v.next, symbolic.SkipForward, mediaControlPx},
		{v.loop, symbolic.Repeat, mediaControlPx},
	} {
		bare := widget.NewButton(widget.NewThemeIcon(tc.glyph, int(tc.px)), 0, 0)
		bare.AddClass(tc.b.Classes()...)
		want := widget.SizeWithin(bare, availSize(200, 200))
		if got := onLoopOf(ctx, func() widget.Size { return widget.SizeWithin(tc.b, availSize(200, 200)) }); got != want {
			t.Errorf("%s measures %v, want an unpadded button's %v (programmatic padding)", tc.glyph, got, want)
		}
		if got := widget.HoverCursor(tc.b); got != xcursor.ShapePointer {
			t.Errorf("%s cursor = %q, want pointer", tc.glyph, got)
		}
	}
	// Negative: constructor padding would show up as a padded measure.
	padded := widget.NewButton(widget.NewThemeIcon(symbolic.Play, int(px)), 6, 6)
	if widget.SizeWithin(padded, availSize(200, 200)) == widget.SizeWithin(widget.NewThemeIcon(symbolic.Play, int(px)), availSize(200, 200)) {
		t.Error("a padded button measures like its icon; the test cannot see padding")
	}
}

// A player switch retires the old knob position:
// the slider restarts from zero for the new player, a clear zeroes it,
// and a same-player refresh keeps the polled position.
func TestMediaSeekResetsOnPlayerSwitch(t *testing.T) {
	source := newFakeMedia(
		mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC", Length: time.Minute, CanSeek: true},
		mpris.Player{BusName: "org.mpris.MediaPlayer2.mpv", Identity: "mpv", Length: time.Minute, CanSeek: true},
	)
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	doOnLoopOf(ctx, func() { v.setPosition(45 * time.Second) })
	if v.seek.Value() != 75 {
		t.Fatalf("knob = %v, want 75 before the switch", v.seek.Value())
	}
	doOnLoopOf(ctx, v.refresh)
	if v.seek.Value() != 75 {
		t.Errorf("a same-player refresh reset the knob to %v", v.seek.Value())
	}
	source.SetActive("org.mpris.MediaPlayer2.mpv")
	doOnLoopOf(ctx, v.refresh)
	if v.seek.Value() != 0 {
		t.Errorf("after the switch the knob = %v, want the new player's 0", v.seek.Value())
	}
	doOnLoopOf(ctx, func() { v.setPosition(45 * time.Second) })
	if v.seek.Value() != 75 {
		t.Fatalf("the new player's knob = %v, want 75", v.seek.Value())
	}
	source.active = -1
	doOnLoopOf(ctx, v.refresh)
	if v.seek.Value() != 0 {
		t.Errorf("without a player the knob = %v, want 0", v.seek.Value())
	}
}

// The card keeps one height whichever page shows: the player and the
// empty state are pages of one homogeneous stack, so a player appearing or leaving never resizes the
// dropdown.
func TestMediaEmptyStateKeepsThePlayersHeight(t *testing.T) {
	source := newFakeMedia()
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	if v.mode != "empty" || v.main.Visible() != "empty" {
		t.Fatalf("mode %q page %q, want the empty state", v.mode, v.main.Visible())
	}
	con := availSize(380, 900)
	var page, player, bare int
	doOnLoopOf(ctx, func() {
		page = widget.SizeWithin(v.main, con).H
		player = widget.SizeWithin(v.player, con).H
		bare = widget.SizeWithin(v.empty, con).H
	})
	if bare == player {
		t.Fatalf("the empty state and the player are both %dpx: the test proves nothing", bare)
	}
	if page != max(bare, player) {
		t.Errorf("the empty main page is %dpx, want the taller page's %dpx", page, max(bare, player))
	}
}

func TestDesktopIconLookupRunsOffTheLoopAndOncePerEntry(t *testing.T) {
	release := make(chan struct{})
	var finds atomic.Int32
	memo := newDesktopIconMemo(func(entry string) (string, bool) {
		finds.Add(1)
		<-release
		return entry + "-icon", true
	})
	resolved := make(chan struct{}, 8)
	for range 5 {
		if icon, ok := memo.lookup("spotify", func() { resolved <- struct{}{} }); ok {
			t.Fatalf("an unresolved entry answered %q", icon)
		}
	}
	close(release)
	apptest.Answer(t, "the lookup finished", resolved)
	for range 100 {
		icon, ok := memo.lookup("spotify", func() { t.Error("a known entry resolved again") })
		if !ok || icon != "spotify-icon" {
			t.Fatalf("known entry = %q, %v", icon, ok)
		}
	}
	if got := finds.Load(); got != 1 {
		t.Errorf("%d walks for one entry, want 1", got)
	}
}

// A refused transport command or player pick says why under the
// controls; the next command that goes through hides it.
func TestMediaRefusedControlShowsWhy(t *testing.T) {
	source := newFakeMedia(mpris.Player{BusName: "org.mpris.MediaPlayer2.vlc", Identity: "VLC", CanGoNext: true})
	source.err = errors.New("not supported")
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)
	doOnLoopOf(ctx, v.refresh)
	onHeadlessLoop(v.ctx.loop, func() bool { v.fire("next track", v.src.Next); return true })
	waitHeadless(t, v.ctx.loop, "the refusal", v.failed.Visible)
	if got := onHeadlessLoop(v.ctx.loop, v.failed.Title); got != shelllocale.T("dropdown-media-control-failed") {
		t.Errorf("the alert reads %q", got)
	}
	if got := onHeadlessLoop(v.ctx.loop, v.failed.Description); !strings.Contains(got, "next track") || !strings.Contains(got, "not supported") {
		t.Errorf("the alert describes %q, want the command and its refusal", got)
	}
	source.mu.Lock()
	source.err = nil
	source.mu.Unlock()
	onHeadlessLoop(v.ctx.loop, func() bool { v.fire("next track", v.src.Next); return true })
	waitHeadless(t, v.ctx.loop, "the command that goes through", func() bool { return !v.failed.Visible() })
	doOnLoopOf(ctx, v.showPicker)
	rows := treetest.WithClass(v.sources, "media-source-option")
	source.players = nil
	source.active = -1
	doOnLoopOf(ctx, func() { rows[0].(*widget.Item).ClickAt(widget.Point{}) })
	if !v.failed.Visible() || !strings.Contains(v.failed.Description(), "select org.mpris.MediaPlayer2.vlc") {
		t.Errorf("a refused pick: alert %v %q", v.failed.Visible(), v.failed.Description())
	}
}

type aheadClock struct {
	widgets.Clock
	by time.Duration
}

func (c aheadClock) Now() time.Time { return c.Clock.Now().Add(c.by) }

// refusingAndControllablePlayers: refusing reports every capability but refuses control, as a
// player whose transport the service turns away does; controllable is
// the same report from a player that accepts it.
func refusingAndControllablePlayers() (refusing, controllable mpris.Player) {
	refusing = mpris.Player{
		BusName: "org.mpris.MediaPlayer2.locked", Identity: "Locked", Title: "Song", State: mpris.StatePlaying, Length: time.Minute,
		CanGoNext: true, CanGoPrevious: true, CanSeek: true, Loop: mpris.LoopNone, Shuffle: mpris.ShuffleOff, RefusesControl: true,
	}
	controllable = refusing
	controllable.BusName, controllable.Identity, controllable.RefusesControl = "org.mpris.MediaPlayer2.vlc", "VLC", false
	return refusing, controllable
}

// assertCallsOnlyTo waits for want's calls and fails on any other,
// the refusing player's above all.
func assertCallsOnlyTo(t *testing.T, source *fakeMediaSource, want []string) {
	t.Helper()
	calls := waitCalls(t, source.Calls, len(want))
	for _, c := range calls {
		if !slices.Contains(want, c) {
			t.Errorf("unexpected call %q (want only %v)", c, want)
		}
	}
	for _, w := range want {
		if !slices.Contains(calls, w) {
			t.Errorf("missing call %q (got %v)", w, calls)
		}
	}
}

// A player that refuses control shows the dropdown's transport and
// seek bar disabled and is never called, whatever else it reports; a
// controllable one with the same report keeps them live.
func TestMediaDropdownGatesTheTransportOnControl(t *testing.T) {
	refusing, controllable := refusingAndControllablePlayers()
	source := newFakeMedia(refusing, controllable)
	ctx := newTestContext(t, config.Defaults())
	ctx.Media = source
	v := openView(t, ctx, mediaDropdown).(*mediaView)

	transport := map[string]widget.Widget{
		"shuffle": v.shuffle, "previous": v.previous, "play/pause": v.playPause,
		"next": v.next, "loop": v.loop, "seek": v.seek,
	}
	press := func() {
		doOnLoopOf(ctx, func() {
			for _, b := range []*widget.Button{v.shuffle, v.previous, v.playPause, v.next, v.loop} {
				b.OnClick()
			}
			v.seek.Knob.SetPressed(true)
			v.seek.Knob.SetValue(50)
			v.seek.Knob.SetPressed(false)
		})
	}

	for name, w := range transport {
		if widget.IsEnabled(w) {
			t.Errorf("a player refusing control: %s is enabled", name)
		}
	}
	press()

	if err := source.SetActive(controllable.BusName); err != nil {
		t.Fatal(err)
	}
	doOnLoopOf(ctx, v.refresh)
	for name, w := range transport {
		if !widget.IsEnabled(w) {
			t.Errorf("a controllable player: %s is disabled", name)
		}
	}
	press()
	bus := controllable.BusName
	assertCallsOnlyTo(t, source, []string{
		"shuffle " + bus, "previous " + bus, "play-pause " + bus, "next " + bus, "loop " + bus, "seek " + bus + " 30s",
	})
}

// A player that reports its track's length shows the progress row in
// the media dropdown and the control center; one that reports none, as
// a browser tab can, shows no row rather than a knob parked at 0:00 of
// 0:00.
func TestMediaProgressShowsOnlyWithAKnownLength(t *testing.T) {
	for _, tc := range []struct {
		length time.Duration
		shown  bool
	}{{time.Minute, true}, {0, false}} {
		player := mpris.Player{BusName: "org.mpris.MediaPlayer2.firefox", Title: "Video", State: mpris.StatePlaying, Length: tc.length, CanSeek: true}
		ctx := newTestContext(t, config.Defaults())
		ctx.Media = newFakeMedia(player)
		v := openView(t, ctx, mediaDropdown).(*mediaView)
		if got := onLoopOf(ctx, func() bool { return findByClass(v, "media-progress").(*widget.Box).Visible() }); got != tc.shown {
			t.Errorf("the media dropdown with a %v track shows its progress: %v, want %v", tc.length, got, tc.shown)
		}

		ctx = controlCenterContext(t, config.Defaults())
		ctx.Media = newFakeMedia(player)
		cc := openControlCenter(t, ctx, laptopRadios())
		if got := onLoopOf(ctx, func() bool { return findByClass(cc.main, "media-progress").(*widget.Box).Visible() }); got != tc.shown {
			t.Errorf("the control center with a %v track shows its progress: %v, want %v", tc.length, got, tc.shown)
		}
	}
}
