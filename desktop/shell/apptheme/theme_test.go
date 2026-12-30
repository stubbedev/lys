package apptheme

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

func TestBundleCarriesStaticThemeAndUserCSS(t *testing.T) {
	dir := filepath.Join(t.TempDir(), identity.Name)
	cfg := config.Defaults()
	theme := NewWithUserStyles(cfg, dir)
	bundle := theme.Bundle()
	if !strings.HasPrefix(bundle, styling.StaticCSS()) {
		t.Error("the bundle does not open with the built-in CSS")
	}
	if !strings.Contains(bundle, ":root {\n    --palette-bg: ") {
		t.Error("the bundle lacks the theme :root block")
	}
	// The animation overrides follow the theme, before the user part.
	anim := cfg.Animations.CSSOverrides()
	if i, j := strings.Index(bundle, ":root {\n    --palette-bg: "), strings.Index(bundle, anim); j < 0 || j < i {
		t.Error("the [animations] overrides are missing or precede the theme")
	}
	cfg.Animations.Indicators = false
	if !strings.Contains(theme.Bundle(), "--cfg-anim-media-spin: 0s;") {
		t.Error("indicators off did not freeze the looping animations")
	}
	cfg.Animations.Indicators = true
	// Building a theme writes nothing (the shell scaffolds at startup),
	// and a user rule lands last.
	if _, err := os.Stat(filepath.Join(dir, "styles")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("building a theme touched the config dir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "styles"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "styles", "index.css"), []byte(".bar .x { color: red; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b := theme.Bundle(); !strings.HasSuffix(b, "\n.bar .x { color: red; }") {
		t.Errorf("the user CSS is not the bundle tail: %q", b[max(0, len(b)-80):])
	}
	// A failing user stylesheet drops only the user part.
	if err := os.WriteFile(filepath.Join(dir, "styles", "index.scss"), []byte(".bar { .x { color: red; } }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b := theme.Bundle(); !strings.HasPrefix(b, styling.StaticCSS()) || strings.Contains(b, ".bar .x") {
		t.Error("a rejected user stylesheet broke the bundle or still applied")
	}
}

func TestUserStylesStampFollowsEdits(t *testing.T) {
	dir := filepath.Join(t.TempDir(), identity.Name)
	if userStylesStamp("") != "" {
		t.Error("stamp without a config dir")
	}
	if userStylesStamp(dir) != "" {
		t.Error("stamp without a styles dir")
	}
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(styles, "index.css"), []byte("a {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	first := userStylesStamp(dir)
	for _, other := range []string{"notes.txt", "other.css"} {
		if err := os.WriteFile(filepath.Join(styles, other), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if userStylesStamp(dir) != first {
		t.Error("a file UserCSS never reads moved the stamp")
	}
	if err := os.WriteFile(filepath.Join(styles, "index.css"), []byte("a { b: c; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	edited := userStylesStamp(dir)
	if edited == first {
		t.Error("an index.css edit did not move the stamp")
	}
	if err := os.WriteFile(filepath.Join(styles, "index.scss"), []byte("a {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if userStylesStamp(dir) == edited {
		t.Error("a legacy index.scss appearing did not move the stamp")
	}
}

func TestUserStylesReloadOnAWatchedChange(t *testing.T) {
	dir := filepath.Join(t.TempDir(), identity.Name)
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0o700); err != nil {
		t.Fatal(err)
	}
	theme := NewWithUserStyles(config.Defaults(), dir)
	var changed func()
	var watched []string
	applied := make(chan struct{}, 1)
	polled := false
	theme.watchStyles(func(paths []string, fn func()) (func(), error) {
		watched, changed = paths, fn
		return func() {}, nil
	}, func(func()) { polled = true }, func(fn func()) {
		fn()
		applied <- struct{}{}
	})
	if len(watched) != 1 || watched[0] != styles || polled {
		t.Fatalf("watched %v polled %v, want the styles directory watched", watched, polled)
	}
	if err := os.WriteFile(filepath.Join(styles, "index.css"), []byte(".bar .x { color: red; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed()
	waittest.For(t, applied, "a watched edit to reload the stylesheet")
	if !strings.Contains(theme.loaded, ".bar .x { color: red; }") {
		t.Error("the reload did not carry the edit")
	}

	// No watcher: the styles poll instead.
	theme.watchStyles(func([]string, func()) (func(), error) { return nil, errors.New("no inotify") },
		func(func()) { polled = true }, func(func()) {})
	if !polled {
		t.Error("a failed watch did not fall back to polling")
	}
}

func TestUserStylesAppearingLaterAreWatchedWithoutPolling(t *testing.T) {
	dir := filepath.Join(t.TempDir(), identity.Name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	theme := NewWithUserStyles(config.Defaults(), dir)
	var watched [][]string
	var changed []func()
	stops, polls := 0, 0
	applied := make(chan struct{}, 1)
	theme.watchStyles(func(paths []string, fn func()) (func(), error) {
		watched, changed = append(watched, paths), append(changed, fn)
		return func() { stops++ }, nil
	}, func(func()) { polls++ }, func(fn func()) {
		fn()
		applied <- struct{}{}
	})
	if len(watched) != 1 || !slices.Equal(watched[0], []string{dir}) || polls != 0 {
		t.Fatalf("without a styles directory watched %v and polled %d times, want the config directory watched alone", watched, polls)
	}
	changed[0]()
	if len(watched) != 1 || stops != 0 || polls != 0 {
		t.Fatalf("another config file changing watched %v, stopped %d and polled %d", watched, stops, polls)
	}
	styles := filepath.Join(dir, "styles")
	if err := os.MkdirAll(styles, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(styles, "index.css"), []byte(".bar .y { color: blue; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	changed[0]()
	if len(watched) != 2 || !slices.Equal(watched[1], []string{styles}) || stops != 1 || polls != 0 {
		t.Fatalf("the styles directory appearing watched %v, stopped %d and polled %d, want styles watched in place of the config directory", watched, stops, polls)
	}
	waittest.For(t, applied, "the new styles directory to reload the stylesheet")
	if !strings.Contains(theme.loaded, ".bar .y { color: blue; }") {
		t.Error("the reload did not carry the new stylesheet")
	}
}

// spacedWidth is the natural width of a .yaml-editor box of two 10px
// spacers, which the bundle pads, under whatever stylesheets
// reach it.
func spacedWidth(attach func(*widget.Box)) int {
	box := widget.NewBox(widget.Row, 0, 0)
	box.AddClass("yaml-editor")
	box.Append(widget.NewSpacer(10, 10), false)
	box.Append(widget.NewSpacer(10, 10), false)
	attach(box)
	widget.CollectDamage(box)
	return widget.SizeWithin(box, widget.Size{W: 1000, H: 1000}).W
}

// The bundle styles only the roots it is attached to: reloading a theme
// no root took yet never installs it process-wide over every surface.
func TestReloadStylesOnlyAttachedRoots(t *testing.T) {
	bare := spacedWidth(func(*widget.Box) {})
	theme := New(config.Defaults())
	theme.Reload()
	if got := spacedWidth(func(*widget.Box) {}); got != bare {
		t.Errorf("an unattached root measures %d after a reload, want its unstyled %d: the bundle went global", got, bare)
	}
	styled := spacedWidth(func(b *widget.Box) { theme.Attach(b) })
	if styled == bare {
		t.Fatalf("an attached root measures its unstyled %d: the bundle does not reach it", bare)
	}
	theme.Reload()
	if got := spacedWidth(func(b *widget.Box) { theme.Attach(b) }); got != styled {
		t.Errorf("an attached root measures %d after a reload, want %d", got, styled)
	}
}

func TestAnIdenticalBundleTouchesNoStylesheet(t *testing.T) {
	theme := New(config.Defaults())
	loads := 0
	theme.install = func(*widget.ParsedStylesheet) { loads++ }
	for range 3 {
		theme.Apply(theme.Compile(theme.cfg))
	}
	if loads != 0 {
		t.Errorf("%d stylesheet loads for an unchanged bundle, want none", loads)
	}
	next := config.Defaults()
	next.Bar.Scale = 2
	theme.SetConfig(next)
	if loads != 1 {
		t.Errorf("%d stylesheet loads for a changed bundle, want 1", loads)
	}
}

func TestAChangedBundleInstallsWithNoParseOnTheLoop(t *testing.T) {
	theme := New(config.Defaults())
	var parses atomic.Int32
	parse := theme.parse
	theme.parse = func(css string) *widget.ParsedStylesheet {
		parses.Add(1)
		return parse(css)
	}
	next := config.Defaults()
	next.Bar.Scale = 2
	compiled := make(chan CompiledBundle, 1)
	go func() { compiled <- theme.Compile(next) }()
	b := <-compiled
	if got := parses.Load(); got != 1 {
		t.Fatalf("%d parses compiling, want 1 off the loop", got)
	}
	installs := 0
	install := theme.install
	theme.install = func(p *widget.ParsedStylesheet) {
		installs++
		install(p)
	}
	if got, limit := testbuild.Mallocs(func() { theme.Apply(b) }), uint64(400); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("applying a compiled bundle allocates %d times on the loop, budget %d: lys-ui's theme layer parses there", got, limit)
	}
	if got := parses.Load(); got != 1 {
		t.Errorf("%d parses applying a changed bundle on the loop, want 0", got-1)
	}
	if installs != 1 || theme.loaded != b.css {
		t.Errorf("%d installs, want the changed bundle installed once", installs)
	}
}

func TestHighContrastReachesTheWidgetThemeAndTheBundle(t *testing.T) {
	cfg := config.Defaults()
	cfg.Styling.HighContrast = true
	th := New(cfg)
	t.Cleanup(func() { widget.SetMediaContrast(false) })
	if p := th.RenderPalette(); !p.HighContrast || *p != *mustHighContrast(t) {
		t.Errorf("render palette %+v, want the dark high-contrast palette", p)
	}
	wt := widget.Current()
	if wt.Text != render.RGB(0xff, 0xff, 0xff) || wt.Bg != render.RGB(0, 0, 0) {
		t.Errorf("widget theme text %v on %v, want white on black", wt.Text, wt.Bg)
	}
	if !strings.Contains(th.Bundle(), "--fg-muted: #ffffff;") {
		t.Error("the bundle's muted text is not the high-contrast text color")
	}
}

func mustHighContrast(t *testing.T) *colors.Palette {
	t.Helper()
	p, err := colors.PaletteFromHex(styling.HighContrastPalette(tokens.Dark))
	if err != nil {
		t.Fatal(err)
	}
	p.HighContrast = true
	return p
}

// Every GUI process compiles the bundle at start: parsing the static
// stylesheet and preparing lys-ui's theme layer are the bulk of it, and
// each stays within the allocations the parser's slabs and stack-held
// token views reach (8,222 and 6,015 before the slabs, 14,539 for the
// whole compile; 798, 793 and 1,792 before the views) and the bytes it
// reaches keeping one value per longhand a var-free declaration sets
// (3.42 MB, 3.14 MB and 6.86 MB with a whole Values per declaration),
// the token slice reserved once rather than grown (3.05 MB, 1.74 MB and
// 5.08 MB when it grew) and lexing a rule at a time (2.77 MB and 4.40 MB for
// the first and the last with the tokens of the whole sheet at once).
func TestCompilingTheStartBundleStaysWithinItsAllocationBudget(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	cfg := config.Defaults()
	_, rendered, err := styling.ShellPalette(cfg.Styling)
	if err != nil {
		t.Fatal(err)
	}
	theme := WidgetTheme(rendered, cfg)
	compiler := New(cfg)
	compiler.Compile(cfg)
	for _, c := range []struct {
		what           string
		mallocs, bytes uint64
		run            func()
	}{
		{"parsing the static stylesheet", 440, 1_700_000, func() { widget.ParseStylesheet(styling.StaticCSS()) }},
		{"preparing lys-ui's theme layer", 505, 1_050_000, func() { widget.PrepareTheme(theme) }},
		{"compiling the bundle", 1130, 3_010_000, func() { compiler.Compile(cfg) }},
	} {
		got := testbuild.Allocated(c.run)
		if got.Mallocs > c.mallocs {
			t.Errorf("%s allocates %d times, budget %d", c.what, got.Mallocs, c.mallocs)
		}
		if got.Bytes > c.bytes {
			t.Errorf("%s allocates %d bytes, budget %d", c.what, got.Bytes, c.bytes)
		}
	}
}

func TestPaperIsLightAndLeavesTheWindowsThemeAsItWas(t *testing.T) {
	was := widget.Current()
	t.Cleanup(func() { widget.SetTheme(was) })
	cfg := config.Defaults()
	cfg.Styling.Appearance = config.AppearanceDark
	theme := New(cfg)
	theme.Reload()
	window := widget.Current()
	ran := false
	theme.OnPaper(func(sheet *widget.Stylesheet) {
		ran = true
		if sheet == nil || widget.Current().IsDark() || !window.IsDark() {
			t.Errorf("paper is dark %v, the window %v", widget.Current().IsDark(), window.IsDark())
		}
	})
	if !ran || widget.Current() != window {
		t.Error("the window has another theme after a page")
	}
}
