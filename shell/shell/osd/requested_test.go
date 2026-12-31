package osd_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/mpris2"
	"github.com/stubbedev/lys/lib/mpris2/mpristest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/shell/osd"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const vlc = mpris2.BusNamePrefix + "vlc"

type osdWindow struct{}

func (osdWindow) Close()                      {}
func (osdWindow) SetAnchor(app.Anchor) error  { return nil }
func (osdWindow) SetMargin(app.Margins) error { return nil }
func (osdWindow) SetLayer(app.Layer) error    { return nil }

type nowPlayingOSD struct {
	mu     sync.Mutex
	root   widget.Widget
	shown  []string
	shows  chan struct{}
	loop   chan func()
	osd    *osd.Osd
	cancel context.CancelFunc
}

// subscribed is Tracks that says when it is followed.
type subscribed struct {
	osd.Tracks
	followed chan struct{}
}

func (s subscribed) TrackChanges() (<-chan mpris.TrackChange, func()) {
	defer close(s.followed)
	return s.Tracks.TrackChanges()
}

func startNowPlayingOSD(t *testing.T, mode config.OsdMedia, tracks osd.Tracks) *nowPlayingOSD {
	t.Helper()
	cfg := config.Defaults()
	cfg.Animations.Enabled = false
	cfg.Osd.Media = mode
	h := &nowPlayingOSD{shows: make(chan struct{}, 16), loop: make(chan func(), 64)}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		for {
			select {
			case fn := <-h.loop:
				fn()
			case <-ctx.Done():
				return
			}
		}
	}()
	ready := make(chan func(), 1)
	h.osd = osd.New(osd.Deps{
		Open: func(lc app.LayerConfig) (osd.Window, error) {
			h.root = lc.Root
			return osdWindow{}, nil
		},
		Outputs: func() []*app.Output { return []*app.Output{{Name: "DP-1"}} },
		Invoke:  func(fn func()) { h.loop <- fn },
		After: func(d time.Duration, fn func()) func() {
			if d == time.Duration(cfg.Osd.DurationMS)*time.Millisecond {
				h.mu.Lock()
				h.shown = append(h.shown, treetest.WithClass(h.root, "osd-media-title")[0].(*widget.Label).Text())
				h.mu.Unlock()
				h.shows <- struct{}{}
				return func() {}
			}
			ready <- fn
			return func() {}
		},
		Font: treetest.Font(t),
	}, cfg)
	h.loop <- <-ready
	watchDone := make(chan struct{})
	source := subscribed{tracks, make(chan struct{})}
	go func() {
		defer close(watchDone)
		h.osd.Watch(ctx, osd.Sources{Tracks: source})
	}()
	<-source.followed
	t.Cleanup(func() { cancel(); <-watchDone; <-loopDone })
	return h
}

func (h *nowPlayingOSD) titles() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.shown)
}

func osdTrack(title string) map[string]dbus.Variant {
	return mpristest.Metadata(map[string]any{"xesam:title": title, "xesam:artist": []string{"Band"}, "mpris:trackid": dbus.ObjectPath("/t/" + title)})
}

func startPlayer(t *testing.T) *mpristest.Player {
	t.Helper()
	return mpristest.Start(t, dbustest.SessionConn(t), vlc, mpristest.Properties{"Identity": "VLC", "PlaybackStatus": "Playing", "Metadata": osdTrack("First")})
}

// serveMedia is the media service of the shell, once vlc is its active player.
func serveMedia(t *testing.T) *mpris.Service {
	t.Helper()
	conn := dbustest.SessionConn(t)
	service, err := mpris.New(conn, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	shellbustest.Serve(t, conn, mpris.NewDaemon(service).Export)
	waittest.Until(t, func() bool { p, _ := service.Active(); return p.BusName == vlc }, "vlc to be the active player")
	return service
}

func skip(t *testing.T) {
	t.Helper()
	if err := mpris.NewClient(dbustest.SessionConn(t)).Next(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestASkipShowsTheNowPlayingOSD(t *testing.T) {
	dbustest.Session(t)
	player := startPlayer(t)
	c := serveMedia(t)
	h := startNowPlayingOSD(t, config.OsdMediaRequested, c)

	skip(t)
	player.Set("Metadata", osdTrack("Second"))
	waittest.For(t, h.shows, "the now-playing OSD to show")

	player.Set("Metadata", osdTrack("Third"))
	waittest.Until(t, func() bool { p, _ := c.Active(); return p.Title == "Third" }, "the active player to play the third track")
	skip(t)
	player.Set("Metadata", osdTrack("Fourth"))
	waittest.For(t, h.shows, "the now-playing OSD to show")

	if got := h.titles(); !slices.Equal(got, []string{"Second", "Fourth"}) {
		t.Errorf("the OSD showed %q, want the two tracks a caller skipped to and not the playlist advance", got)
	}
}

func TestEveryTrackChangeShowsWithOsdMediaAlways(t *testing.T) {
	dbustest.Session(t)
	player := startPlayer(t)
	c := serveMedia(t)
	h := startNowPlayingOSD(t, config.OsdMediaAlways, c)

	player.Set("Metadata", osdTrack("Second"))
	waittest.For(t, h.shows, "the now-playing OSD to show")
	if got := h.titles(); !slices.Equal(got, []string{"Second"}) {
		t.Errorf("osd.media always showed %q, want the playlist advance", got)
	}
}
