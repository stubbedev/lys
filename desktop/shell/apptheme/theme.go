// Package apptheme is what every lys-shell surface loads at start: the
// stylesheet bundle with its hot reload, the stylesheet font resolver, and the
// lys-shell icon registry on the icon search path.
package apptheme

import (
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// Priority is the bundle's provider priority: user priority + 100,
// above the per-widget variable providers (user priority).
const Priority = widget.StylePriorityUser + 100

// ComponentPriority is a widget's own dynamic CSS - an album art or
// avatar background - above the bundle, so no bundle
// rule overrides it. A widget's plain inline style sits at user
// priority, under the bundle.
const ComponentPriority = widget.StylePriorityUser + 200

// Theme owns the stylesheet: the bundle — the built-in CSS, the
// theme's :root variables, and the user's styles/index.css — attached
// to the roots that take it (the Go-painted surfaces keep their
// programmatic styling), plus the resolved palette the Go-painted
// surfaces read.
type Theme struct {
	cfg *config.Config
	// styles is the config directory the user's styles are read from,
	// "" for none.
	styles   string
	Sheet    *widget.Stylesheet
	palette  config.Palette
	rendered *colors.Palette
	// scope keeps Sheet attached from the first reload on: lys-ui
	// installs a stylesheet loaded with no attachment process-wide, so
	// a reload before any root took the bundle, or after every root
	// went away, would style the Go-painted surfaces too.
	scope *widget.Box
	// userStamp fingerprints the user styles tree for the hot-reload
	// poll.
	userStamp string
	// loaded is the bundle Sheet holds; a reload to the same text leaves
	// every root's style alone.
	loaded string
	// paper is the look of a printed page, once there was one.
	paper *paper
	// widgets is the bundle lys-ui's theme is of.
	widgets CompiledBundle
	install func(*widget.ParsedStylesheet)
	parse   func(string) *widget.ParsedStylesheet
	// ready is the bundle Precompile made ahead of SetConfig.
	ready atomic.Pointer[readyBundle]

	styleCheck struct {
		sync.Mutex
		running, again bool
	}
}

type readyBundle struct {
	cfg    *config.Config
	bundle CompiledBundle
}

// CompiledBundle is a bundle compiled off the loop, for Apply on it:
// the stylesheet parsed and lys-ui's theme prepared, so applying it
// parses nothing.
type CompiledBundle struct {
	css         string
	parsed      *widget.ParsedStylesheet
	palette     config.Palette
	rendered    *colors.Palette
	widgetTheme *widget.PreparedTheme
	contrast    bool
}

// New resolves the palette, compiles the bundle of cfg alone and
// installs lys-ui's theme from the palette (WidgetTheme). A provider
// failure logs and falls back to the configured palette.
func New(cfg *config.Config) *Theme { return NewWithUserStyles(cfg, "") }

// NewWithUserStyles is New with the user's styles of the config
// directory dir last in the bundle; a user-stylesheet failure logs and
// leaves them out.
func NewWithUserStyles(cfg *config.Config, dir string) *Theme {
	t := &Theme{cfg: cfg, styles: dir, parse: widget.ParseStylesheet}
	b := t.Compile(cfg)
	t.palette, t.rendered, t.loaded = b.palette, b.rendered, b.css
	t.Sheet = widget.NewStylesheet("", Priority)
	t.install = t.Sheet.LoadParsed
	t.install(b.parsed)
	t.installWidgets(b)
	t.userStamp = userStylesStamp(dir)
	return t
}

// installWidgetTheme gives lys-ui's widgets b's resolved palette, and
// the stylesheet's prefers-contrast media feature its high-contrast
// setting.
func installWidgetTheme(b CompiledBundle) {
	installPreparedWidgetTheme(b.widgetTheme)
	widget.SetMediaContrast(b.contrast)
}

// Bundle builds the bundle's CSS: static, theme,
// the [animations] overrides (the --duration-* tokens and, with
// indicators off, the frozen looping animations), then user styles,
// resolving the palette on the way.
func (t *Theme) Bundle() string {
	b := t.Compile(t.cfg)
	t.palette, t.rendered = b.palette, b.rendered
	return b.css
}

// Compile reads the provider palette and the user's stylesheet and builds the
// bundle of cfg: file reads and string work, safe off the loop.
func (t *Theme) Compile(cfg *config.Config) CompiledBundle {
	palette, rendered, err := styling.ShellPalette(cfg.Styling)
	if err != nil {
		log.Printf("styling: %v", err)
	}
	user := ""
	if t.styles != "" {
		user = styling.UserCSS(t.styles)
	}
	bundle := styling.BundleCSS(cfg, palette, rendered) + "\n" + cfg.Animations.CSSOverrides() + "\n" + user
	return CompiledBundle{
		css: bundle, parsed: t.parse(bundle), palette: palette, rendered: rendered,
		widgetTheme: widget.PrepareTheme(WidgetTheme(rendered, cfg)), contrast: cfg.Styling.HighContrast,
	}
}

// Apply takes a compiled bundle on the loop. A bundle equal to the loaded one
// touches nothing: no parse, no restyle of any root.
func (t *Theme) Apply(b CompiledBundle) {
	t.palette, t.rendered = b.palette, b.rendered
	if b.css == t.loaded {
		return
	}
	if t.scope == nil {
		t.scope = widget.NewBox(widget.Row, 0, 0)
		t.scope.AttachStylesheet(t.Sheet)
	}
	t.loaded = b.css
	t.install(b.parsed)
	t.installWidgets(b)
}

func (t *Theme) installWidgets(b CompiledBundle) {
	t.widgets = b
	installWidgetTheme(b)
}

// OnPaper runs paint, on the loop, with lys-ui's theme and a stylesheet as a
// printed page has them: the light scheme of high contrast at scale 1, whatever the
// desktop's is.
func (t *Theme) OnPaper(paint func(sheet *widget.Stylesheet)) {
	if t.paper == nil {
		t.paper = newPaper()
	}
	installWidgetTheme(t.paper.bundle)
	defer installWidgetTheme(t.widgets)
	paint(t.paper.sheet)
}

type paper struct {
	bundle CompiledBundle
	sheet  *widget.Stylesheet
	// scope keeps sheet attached.
	scope *widget.Box
}

func newPaper() *paper {
	cfg := config.Defaults()
	cfg.Styling.Appearance, cfg.Styling.HighContrast = config.AppearanceLight, true
	p := &paper{
		bundle: (&Theme{cfg: cfg, parse: widget.ParseStylesheet}).Compile(cfg),
		sheet:  widget.NewStylesheet("", Priority),
		scope:  widget.NewBox(widget.Row, 0, 0),
	}
	p.scope.AttachStylesheet(p.sheet)
	p.sheet.LoadParsed(p.bundle.parsed)
	return p
}

// Reload recompiles the bundle into the attached stylesheet and
// reinstalls lys-ui's theme: every root restyles on the next frame.
func (t *Theme) Reload() { t.Apply(t.Compile(t.cfg)) }

// SetConfig recompiles the bundle for a new config snapshot.
func (t *Theme) SetConfig(cfg *config.Config) {
	t.cfg = cfg
	if ready := t.ready.Load(); ready != nil && ready.cfg == cfg {
		t.Apply(ready.bundle)
		return
	}
	t.Reload()
}

// Follow keeps the theme on the snapshots subscribe delivers: each is
// compiled as it arrives, off the loop, and applied on the loop through
// invoke, so a config change costs the loop no parse. One published since
// the theme was made is delivered too. It returns the subscription's
// cancel.
func (t *Theme) Follow(subscribe func(seen *config.Config, fn func(*config.Config)) (cancel func()), invoke func(func())) (stop func()) {
	return subscribe(t.cfg, func(next *config.Config) {
		t.Precompile(next)
		invoke(func() { t.SetConfig(next) })
	})
}

// Precompile compiles cfg's bundle off the loop, for the SetConfig to come.
func (t *Theme) Precompile(cfg *config.Config) {
	t.ready.Store(&readyBundle{cfg, t.Compile(cfg)})
}

// RenderPalette is the resolved palette as render colors, for the
// surfaces the stylesheet does not reach (OSD, popups, dropdowns).
func (t *Theme) RenderPalette() *colors.Palette { return t.rendered }

// FollowDesktopFontSize makes 1rem what it is in a GTK app on this
// desktop - the desktop font's size, GTK's "Sans 10" without one - now
// and on every change: the bundle sizes its text in rem.
func FollowDesktopFontSize(a *app.Application) {
	widget.SetRootFontSize(a.DesktopFontSize())
	a.OnDesktopFontSizeChange(widget.SetRootFontSize)
}

// Attach styles one root.
func (t *Theme) Attach(root interface{ AttachStylesheet(*widget.Stylesheet) }) {
	root.AttachStylesheet(t.Sheet)
}

// WatchUserStyles reloads the bundle when the user stylesheet changed:
// the styles directory is watched on the loop (app.WatchFiles), and the
// stamp filters out changes to other files. While the directory does
// not exist the config directory is watched for it to appear. Without
// inotify it polls once a second. A failed read keeps the stylesheet
// running: UserCSS logs and contributes nothing.
func (t *Theme) WatchUserStyles(application *app.Application) {
	t.watchStyles(application.WatchFiles, func(fn func()) { application.Every(time.Second, fn) }, application.Invoke)
}

// watchFiles is app.WatchFiles.
type watchFiles func(paths []string, fn func()) (stop func(), err error)

// watchStyles is WatchUserStyles over its two mechanisms.
func (t *Theme) watchStyles(watch watchFiles, poll func(fn func()), onLoop func(func())) {
	dir := t.styles
	if dir == "" {
		return
	}
	check := func() { t.checkStyles(t.cfg, onLoop) }
	follow := func(paths []string, fn func()) func() {
		stop, err := watch(paths, fn)
		if err != nil {
			log.Printf("apptheme: polling user styles, cannot watch %v: %v", paths, err)
			poll(check)
			return func() {}
		}
		return stop
	}
	if styles, ok := styling.UserStylesDir(dir); ok {
		follow([]string{styles}, check)
		return
	}
	var stopDir func()
	stopDir = follow([]string{dir}, func() {
		styles, ok := styling.UserStylesDir(dir)
		if !ok {
			return
		}
		stopDir()
		follow([]string{styles}, check)
		check()
	})
}

// checkStyles stats and reads the user's styles off the loop; one check runs
// at a time, a change seen meanwhile asking for one more.
func (t *Theme) checkStyles(cfg *config.Config, onLoop func(func())) {
	t.styleCheck.Lock()
	defer t.styleCheck.Unlock()
	if t.styleCheck.running {
		t.styleCheck.again = true
		return
	}
	t.styleCheck.running = true
	go func() {
		for {
			if stamp := userStylesStamp(t.styles); stamp != t.userStamp {
				t.userStamp = stamp
				compiled := t.Compile(cfg)
				onLoop(func() { t.Apply(compiled) })
			}
			t.styleCheck.Lock()
			if !t.styleCheck.again {
				t.styleCheck.running = false
				t.styleCheck.Unlock()
				return
			}
			t.styleCheck.again = false
			t.styleCheck.Unlock()
		}
	}()
}

// userStylesStamp fingerprints the files UserCSS reads in the config
// directory dir, the stylesheet and the legacy SCSS entry it rejects, by
// path, size, and modification time; empty when there is neither, or no
// dir.
func userStylesStamp(dir string) string {
	if dir == "" {
		return ""
	}
	styles, ok := styling.UserStylesDir(dir)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, name := range []string{styling.UserStylesFile, styling.LegacyUserStylesFile} {
		info, err := os.Stat(filepath.Join(styles, name))
		if err != nil {
			continue
		}
		b.WriteString(name)
		b.WriteByte(0)
		b.WriteString(info.ModTime().String())
		b.WriteByte(0)
		b.WriteString(strconv.FormatInt(info.Size(), 10))
		b.WriteByte(0)
	}
	return b.String()
}

// faceKey keys the resolved-face cache.
type faceKey struct {
	family string
	weight int
}

// faceCache memoizes FontResolver: a label compares faces by identity,
// so one family and weight must resolve to one face (loop goroutine
// only, like every style read).
var faceCache = map[faceKey]render.Font{}

// FontResolver resolves the stylesheet's font-family and font-weight
// declarations through the system font store, so the bundle's
// --weight-* tokens and a user's font-family take effect. A family the
// store lacks declines, keeping the label's own face.
func FontResolver(family string, weight int) (render.Font, bool) {
	if weight == 0 {
		weight = 400
	}
	key := faceKey{family, weight}
	if f, ok := faceCache[key]; ok {
		return f, f != nil
	}
	face, err := app.FontWeighted(family, 14, weight, false)
	if err != nil {
		faceCache[key] = nil
		return nil, false
	}
	f := render.Font(app.FontFallback(face))
	faceCache[key] = f
	return f, true
}
