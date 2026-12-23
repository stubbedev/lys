package styling

import (
	"context"
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/ui/widget"
)

// TestSheetOrderCoversEveryFile pins sheetOrder to the css/ tree: a
// file left out of the order would never load, and a listed file that
// is gone would panic at startup.
func TestSheetOrderCoversEveryFile(t *testing.T) {
	if gaps := orderGaps(sheets, "css", sheetOrder); gaps != nil {
		t.Errorf("sheetOrder against css/: %v", gaps)
	}
}

func TestOrderGapsNamesEachMismatch(t *testing.T) {
	fsys := fstest.MapFS{
		"css/a.css":     {},
		"css/sub/b.css": {},
		"css/notes.txt": {},
	}
	if gaps := orderGaps(fsys, "css", []string{"a.css", "sub/b.css"}); gaps != nil {
		t.Errorf("a matching order reported %v", gaps)
	}
	gaps := orderGaps(fsys, "css", []string{"a.css", "a.css", "gone.css"})
	want := []string{"listed twice: a.css", "listed but absent: gone.css", "not listed: sub/b.css"}
	if !slices.Equal(gaps, want) {
		t.Errorf("gaps = %q, want %q", gaps, want)
	}
}

// orderGaps lists every way order disagrees with the .css files under
// root in fsys, nil when it lists each exactly once.
func orderGaps(fsys fs.FS, root string, order []string) []string {
	files := map[string]bool{}
	_ = fs.WalkDir(fsys, root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && path.Ext(p) == ".css" {
			files[strings.TrimPrefix(p, root+"/")] = true
		}
		return err
	})
	var gaps []string
	seen := map[string]bool{}
	for _, name := range order {
		switch {
		case seen[name]:
			gaps = append(gaps, "listed twice: "+name)
		case !files[name]:
			gaps = append(gaps, "listed but absent: "+name)
		}
		seen[name] = true
	}
	var unlisted []string
	for name := range files {
		if !seen[name] {
			unlisted = append(unlisted, "not listed: "+name)
		}
	}
	slices.Sort(unlisted)
	return append(gaps, unlisted...)
}

// TestStaticCSSIsTheBundle spot-checks the concatenation: the
// non-color tokens and the bar rules the Go bar relies on, and no
// palette or color token, which ThemeCSS and TokensCSS declare from the
// configured palette. No rule resets every node: lys-ui's theme layer
// styles the widgets the shell does not, and a universal `all: unset`
// would erase it.
func TestStaticCSSIsTheBundle(t *testing.T) {
	if strings.Contains(StaticCSS(), "--palette-bg:") {
		t.Error("StaticCSS declares a palette of its own")
	}
	for _, tok := range config.CssTokens() {
		if strings.Contains(StaticCSS(), "--"+string(tok)+":") {
			t.Errorf("StaticCSS restates the %s token", tok)
		}
	}
	if strings.Contains(StaticCSS(), "* {\n  all: unset;") {
		t.Error("StaticCSS resets every node, erasing lys-ui's theme layer")
	}
	for _, m := range spaces {
		if strings.Contains(StaticCSS(), "--space-"+m.name+":") {
			t.Errorf("StaticCSS restates the space-%s token", m.name)
		}
	}
	for _, m := range radii {
		if strings.Contains(StaticCSS(), "--radius-"+m.name+":") {
			t.Errorf("StaticCSS restates the radius-%s token", m.name)
		}
	}
	for _, want := range []string{
		"button.bar-button {",
		".bar-group {",
	} {
		if !strings.Contains(StaticCSS(), want) {
			t.Errorf("StaticCSS lacks %q", want)
		}
	}
}

// TestStaticCSSParsesClean pins engine completeness: the built-in
// stylesheet goes through lys-ui's CSS engine with zero parse warnings.
// Every declaration the engine cannot honor warns — a property the
// stylesheet starts using before the engine grows it, or a rule regression —
// so this fails naming it instead of silently rendering wrong.
func TestStaticCSSParsesClean(t *testing.T) {
	warns := captureWarnings(t, func() { widget.NewStylesheet(StaticCSS(), 200) })
	if len(warns) == 0 {
		return
	}
	t.Fatalf("the built-in stylesheet trips the CSS engine %d times:", len(warns))
	for _, w := range warns {
		t.Errorf("  %s", w)
	}
}

// The treeman icon draws its own motion in every state, so no rule
// animates the bar's treeman icon on top of it; a failure still tints
// it with the error color.
func TestTreemanIconCarriesNoStylesheetAnimation(t *testing.T) {
	var failedTint bool
	for rule := range strings.SplitSeq(StaticCSS(), "}") {
		selector, body, ok := strings.Cut(rule, "{")
		if !ok || !strings.Contains(selector, ".treeman") {
			continue
		}
		if strings.Contains(body, "animation") {
			t.Errorf("rule %q animates the treeman icon:%s", strings.TrimSpace(selector), body)
		}
		if strings.Contains(selector, ".treeman.failed") && strings.Contains(body, "--status-error") {
			failedTint = true
		}
	}
	if !failedTint {
		t.Error("no rule tints a failed treeman icon with --status-error")
	}
}

// captureWarnings runs fn with a recorder as the library logger and
// returns the Warn and above messages it logged.
func captureWarnings(t *testing.T, fn func()) []string {
	t.Helper()
	r := &warnRecorder{}
	logutil.Set(slog.New(r))
	defer logutil.Set(nil)
	fn()
	return r.warns
}

// warnRecorder is a log handler keeping the Warn and above messages.
type warnRecorder struct{ warns []string }

func (r *warnRecorder) Enabled(_ context.Context, l slog.Level) bool { return l >= slog.LevelWarn }

func (r *warnRecorder) Handle(_ context.Context, rec slog.Record) error {
	r.warns = append(r.warns, rec.Message)
	return nil
}

func (r *warnRecorder) WithAttrs([]slog.Attr) slog.Handler { return r }
func (r *warnRecorder) WithGroup(string) slog.Handler      { return r }
