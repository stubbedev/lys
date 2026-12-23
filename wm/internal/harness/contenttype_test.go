package harness

import (
	"errors"
	"fmt"
	"image"
	"maps"
	"regexp"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cct "github.com/stubbedev/lys/wm/internal/protocol/client/contenttype"
	ctc "github.com/stubbedev/lys/wm/internal/protocol/client/tearingcontrol"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func contentTypeManager(t *testing.T, c *testclient.Client) *cct.WpContentTypeManagerV1 {
	t.Helper()
	m, err := cct.NewWpContentTypeManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(m)
	return m
}

func expectContentTypes(t *testing.T, h *Harness, want map[string]wmipc.ContentType) {
	t.Helper()
	waittest.Until(t, func() bool {
		got := map[string]wmipc.ContentType{}
		for _, w := range query(h, (*wmclient.Client).WindowDetails) {
			got[w.Title] = w.ContentType
		}
		return maps.Equal(got, want)
	}, fmt.Sprintf("IPC to report the content types %v", want))
}

func TestIPCReportsEachWindowsContentType(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	c := testclient.Connect(t, h.Socket())
	m := contentTypeManager(t, c)
	tagged := func(title string, ct cct.WpContentTypeV1Type) (*testclient.Window, *cct.WpContentTypeV1) {
		var obj *cct.WpContentTypeV1
		w := c.WindowWith(title, quadrants, func(w *testclient.Window) error {
			var err error
			if obj, err = m.GetSurfaceContentType(w.Surface); err != nil {
				return err
			}
			return obj.SetContentType(ct)
		})
		w.AwaitMapped(title + " to map")
		return w, obj
	}
	_, _ = tagged("video", cct.WpContentTypeV1TypeVideo)
	game, gameType := tagged("game", cct.WpContentTypeV1TypeGame)
	plain := c.Window("plain", quadrants)
	plain.AwaitMapped("plain to map")
	expectContentTypes(t, h, map[string]wmipc.ContentType{"video": wmipc.ContentVideo, "game": wmipc.ContentGame, "plain": wmipc.ContentNone})

	if err := errors.Join(gameType.SetContentType(cct.WpContentTypeV1TypePhoto), game.Surface.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	expectContentTypes(t, h, map[string]wmipc.ContentType{"video": wmipc.ContentVideo, "game": wmipc.ContentPhoto, "plain": wmipc.ContentNone})

	if err := errors.Join(gameType.Destroy(), game.Surface.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	expectContentTypes(t, h, map[string]wmipc.ContentType{"video": wmipc.ContentVideo, "game": wmipc.ContentNone, "plain": wmipc.ContentNone})
}

func TestOneContentTypePerSurfaceUntilItIsGone(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	m := contentTypeManager(t, c)
	s := c.Surface()
	first, err := m.GetSurfaceContentType(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Destroy(); err != nil {
		t.Fatal(err)
	}
	if _, err := m.GetSurfaceContentType(s); err != nil {
		t.Fatal(err)
	}
	if err := c.Display.Roundtrip(); err != nil {
		t.Fatalf("a content type after the first was destroyed: %v", err)
	}
	if _, err := m.GetSurfaceContentType(s); err != nil {
		t.Fatal(err)
	}
	c.ExpectProtocolError(uint32(cct.WpContentTypeManagerV1ErrorAlreadyConstructed))
}

func TestAFullscreenGameTearsLikeARuleWouldMakeIt(t *testing.T) {
	t.Parallel()
	testclientRule := func(tearing wm.RuleTearing) []wm.Rule {
		return []wm.Rule{{Match: wm.Match{AppID: regexp.MustCompile(`^lys-wm\.testclient$`)}, Tearing: tearing}}
	}
	cases := []struct {
		name    string
		tearing bool
		rules   []wm.Rule
		content cct.WpContentTypeV1Type
		vsync   bool
		torn    bool
	}{
		{name: "a game", tearing: true, content: cct.WpContentTypeV1TypeGame, torn: true},
		{name: "a rule that allows tearing", tearing: true, rules: testclientRule(wm.TearingAllow), torn: true},
		{name: "a game with tearing off", content: cct.WpContentTypeV1TypeGame},
		{name: "a video", tearing: true, content: cct.WpContentTypeV1TypeVideo},
		{name: "a game that asks for vsync", tearing: true, content: cct.WpContentTypeV1TypeGame, vsync: true},
		{name: "a game and a rule that denies tearing", tearing: true, rules: testclientRule(wm.TearingDeny), content: cct.WpContentTypeV1TypeGame},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := fullscreenScanout(t, startVulkanDMABUFs, func(cfg *compositor.Config) {
				cfg.Tearing, cfg.Rules = tc.tearing, tc.rules
			})
			if tc.content != cct.WpContentTypeV1TypeNone {
				ct, err := contentTypeManager(t, s.c).GetSurfaceContentType(s.w.Surface)
				if err != nil {
					t.Fatal(err)
				}
				if err := ct.SetContentType(tc.content); err != nil {
					t.Fatal(err)
				}
			}
			if tc.vsync {
				hint, err := tearingManager(t, s.c).GetTearingControl(s.w.Surface)
				if err != nil {
					t.Fatal(err)
				}
				if err := hint.SetPresentationHint(ctc.WpTearingControlV1PresentationHintVsync); err != nil {
					t.Fatal(err)
				}
			}
			s.show(t, "the dmabuf", s.c.DMABUF(image.Pt(160, 100), testclient.Fill(0xff, 0, 0)))
			var torn uint64
			s.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
				torn = b.Outputs()[0].Torn()
				return nil
			})
			if (torn == 1) != tc.torn {
				t.Fatalf("%d torn scanouts, want torn %v", torn, tc.torn)
			}
		})
	}
}

func frameHints(tear, filled bool, content wmipc.ContentType) func(*headless.Backend, *compositor.Compositor) bool {
	return func(b *headless.Backend, _ *compositor.Compositor) bool {
		o := b.Outputs()[0]
		return o.TearsFrames() == tear && o.FillsFrame() == filled && o.ContentType() == content
	}
}

func tearingGame(t *testing.T) *scanoutScene {
	t.Helper()
	s := fullscreenScanout(t, StartVulkan, func(cfg *compositor.Config) {
		zoomConfig(cfg)
		cfg.Tearing = true
	})
	ct, err := contentTypeManager(t, s.c).GetSurfaceContentType(s.w.Surface)
	if err != nil {
		t.Fatal(err)
	}
	if err := ct.SetContentType(cct.WpContentTypeV1TypeGame); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestACompositedFullscreenGameStatesItsFrameHints(t *testing.T) {
	t.Parallel()
	s := tearingGame(t)
	if err := errors.Join(s.w.Redraw(), s.c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	s.h.Eventually("the composited game tearing as a game", frameHints(true, true, wmipc.ContentGame))
}

func TestZoomOverATearingGameResetsTheFrameHints(t *testing.T) {
	t.Parallel()
	testenv.VulkanDMABUFs(t)
	s := tearingGame(t)
	s.show(t, "the game", s.c.DMABUF(image.Pt(160, 100), testclient.Fill(0xff, 0, 0)))
	s.h.Eventually("the game tearing as a game", frameHints(true, true, wmipc.ContentGame))
	movePointer(s.h, 80, 50)
	s.h.dispatch("zoom set 2")
	s.h.Eventually("the zoomed frame neither tearing nor a game", frameHints(false, false, wmipc.ContentNone))
	s.h.dispatch("zoom reset")
	s.h.Eventually("the game tearing as a game again", frameHints(true, true, wmipc.ContentGame))
}
