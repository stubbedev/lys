package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/greeterconfig"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

type fakeDaemon struct {
	requests chan greeterconfig.Change
}

func serveFakeDaemon(t *testing.T, answer dmsocket.Reply) (string, *fakeDaemon) {
	t.Helper()
	dir := sockdir.Dir(t)
	ln, err := net.Listen("unix", dmsocket.Apply.Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	d := &fakeDaemon{requests: make(chan greeterconfig.Change, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		var c greeterconfig.Change
		if err := json.NewDecoder(conn).Decode(&c); err != nil {
			t.Errorf("the fake daemon read %v", err)
			return
		}
		d.requests <- c
		_ = json.NewEncoder(conn).Encode(answer)
	}()
	return dir, d
}

func (d *fakeDaemon) request(t *testing.T) greeterconfig.Change {
	t.Helper()
	select {
	case c := <-d.requests:
		return c
	default:
		t.Fatal("nothing reached the display manager")
		return greeterconfig.Change{}
	}
}

func noPrograms(t *testing.T) {
	t.Helper()
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the tests build lys-wm with go: %v", err)
	}
	t.Setenv("PATH", t.TempDir()+string(os.PathListSeparator)+filepath.Dir(goTool))
}

func TestGreeterApplySendsTheAllowedKeys(t *testing.T) {
	noPrograms(t)
	k := testKit(t, "")
	_ = k.store.set("login.greeter.cursor-size", int64(32))
	_ = k.store.set("login.lock.pam-service", "secret-service")
	dir, daemon := serveFakeDaemon(t, dmsocket.Answer("/etc/lys-shell/runtime.yaml", nil))
	k.greeter.runtimeDir = dir
	if err := applyGreeter(k.store, k.greeter); err != nil {
		t.Fatal(err)
	}
	c := daemon.request(t)
	doc, err := config.ParseYAML(c.Staged)
	if err != nil {
		t.Fatalf("staged %q: %v", c.Staged, err)
	}
	login, _ := doc["login"].(map[string]any)
	if v, _ := config.PathValue(login, "greeter.cursor-size"); len(doc) != 1 || v != int64(32) || login["show-clock"] == nil {
		t.Errorf("staged:\n%s", c.Staged)
	}
	if _, ok := login["lock"]; ok {
		t.Errorf("the lock screen's keys were staged for the greeter:\n%s", c.Staged)
	}
	for key, v := range login {
		if sub, ok := v.(map[string]any); ok {
			for inner := range sub {
				if !slices.Contains(config.GreeterApplyKeys, key+"."+inner) {
					t.Errorf("%s.%s is outside the allowlist but was staged", key, inner)
				}
			}
			continue
		}
		if !slices.Contains(config.GreeterApplyKeys, key) {
			t.Errorf("%s is outside the allowlist but was staged", key)
		}
	}
	if c.Image != nil {
		t.Errorf("a color background carried an image: %+v", c.Image)
	}
}

func TestGreeterApplyCarriesTheImageNotItsPath(t *testing.T) {
	noPrograms(t)
	k := testKit(t, "")
	wall := filepath.Join(t.TempDir(), "wall.png")
	if err := os.WriteFile(wall, []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = k.store.set("login.background-mode", "image")
	_ = k.store.set("login.background-image", wall)
	dir, daemon := serveFakeDaemon(t, dmsocket.Answer("/etc/lys-shell/runtime.yaml", nil))
	k.greeter.runtimeDir = dir
	if err := applyGreeter(k.store, k.greeter); err != nil {
		t.Fatal(err)
	}
	if c := daemon.request(t); c.Image == nil || string(c.Image.Data) != "PNGDATA" || c.Image.Ext != ".png" {
		t.Errorf("image = %+v", c.Image)
	}
}

func greeterApplyButton(t *testing.T, footer *widget.Box) *widget.Button {
	t.Helper()
	return treetest.Button(t, footer, locale.T().Get("settings-apply"))
}

func clickGreeterApply(t *testing.T, runtimeDir string) *greeterFooter {
	t.Helper()
	k := testKit(t, "")
	k.greeter.runtimeDir = runtimeDir
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	footer := newGreeterFooter(k)
	greeterApplyButton(t, footer.Box).ClickAt(widget.Point{})
	return footer
}

func TestGreeterApplyNamesWhatHappened(t *testing.T) {
	noPrograms(t)
	tr := locale.T()
	for _, c := range []struct {
		name   string
		answer dmsocket.Reply
		want   string
		reason string
		status string
	}{
		{"applied", dmsocket.Answer("/etc/lys-shell/runtime.yaml", nil), greeterApplyDone, "", greeterApplied},
		{"invalid", dmsocket.Answer("", dmsocket.Refuse(dmsocket.Invalid, "no recognised login screen keys")), greeterApplyInvalid, "no recognised login screen keys", greeterPending},
		{"not authorized", dmsocket.Answer("", dmsocket.Refuse(dmsocket.Unauthorized, "polkit does not authorize uid 1000")), greeterApplyUnauthorized, "polkit does not authorize uid 1000", greeterPending},
		{"dismissed", dmsocket.Answer("", dmsocket.Refuse(dmsocket.Dismissed, "the authentication was dismissed")), greeterApplyDismissed, "the authentication was dismissed", greeterPending},
		{"failed", dmsocket.Answer("", dmsocket.Refuse(dmsocket.Failed, "write /etc/lys-shell/runtime.yaml: disk full")), greeterApplyFailed, "write /etc/lys-shell/runtime.yaml: disk full", greeterPending},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, daemon := serveFakeDaemon(t, c.answer)
			f := clickGreeterApply(t, dir)
			daemon.request(t)
			if f.status.Text() != tr.Get(c.status) || f.row.Description() != "" {
				t.Errorf("the footer says %q, its description %q", f.status.Text(), f.row.Description())
			}
			if c.reason == "" {
				if !f.outcome.Visible() || f.outcome.kind == stateError || f.outcome.Text() != tr.Get(c.want) {
					t.Errorf("the outcome reads %v %q, want %q", f.outcome.kind, f.outcome.Text(), tr.Get(c.want))
				}
				return
			}
			if !failedWith(f.outcome, tr.Get(c.want), c.reason) {
				t.Errorf("the outcome reads %q over %q, want %q over %q", f.outcome.Text(), f.outcome.detail.Text(), tr.Get(c.want), c.reason)
			}
		})
	}
}

func TestGreeterApplyWithoutTheDisplayManagerOrRoot(t *testing.T) {
	noPrograms(t)
	tr := locale.T()
	f := clickGreeterApply(t, sockdir.Dir(t))
	if f.status.Text() != tr.Get(greeterPending) || !failedWith(f.outcome, tr.Get(greeterApplyNoDaemon), dmsocket.ErrNoDaemon.Error()) {
		t.Errorf("without a daemon the footer says %q, the outcome %q over %q", f.status.Text(), f.outcome.Text(), f.outcome.detail.Text())
	}
}

// fakePrograms puts empty programs on PATH, ones the route looks up and never
// runs: the fake runner is what says how a run ended.
func fakePrograms(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestGreeterApplyAsRootWhenNoDisplayManagerRuns(t *testing.T) {
	fakePrograms(t, loginProgram, greeterPrivilegedProgram)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var argv []string
	var staged string
	k := testKit(t, "")
	k.greeter = greeterTarget{runtimeDir: sockdir.Dir(t), run: func(_ context.Context, args ...string) ([]byte, error) {
		argv = args
		data, err := os.ReadFile(args[len(args)-1])
		staged = string(data)
		return nil, err
	}}
	_ = k.store.set("login.show-clock", false)
	if err := applyGreeter(k.store, k.greeter); err != nil {
		t.Fatal(err)
	}
	login, err := exec.LookPath(loginProgram)
	if err != nil {
		t.Fatal(err)
	}
	pkexec, err := exec.LookPath(greeterPrivilegedProgram)
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) != 5 || argv[0] != pkexec || argv[1] != "--disable-internal-agent" || argv[2] != login || argv[3] != "apply-config" {
		t.Fatalf("root is asked with %q, want %s --disable-internal-agent %s apply-config STAGED", argv, pkexec, login)
	}
	doc, err := config.ParseYAML(staged)
	if err != nil {
		t.Fatalf("staged %q: %v", staged, err)
	}
	loginKeys, _ := doc["login"].(map[string]any)
	if v, _ := config.PathValue(loginKeys, "show-clock"); len(doc) != 1 || v != false {
		t.Errorf("the staged document reads:\n%s", staged)
	}
	if _, err := os.Stat(argv[4]); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the staged file %s is left behind: %v", argv[4], err)
	}
}

func TestGreeterApplyLeavesRootOutWhenTheDisplayManagerListens(t *testing.T) {
	noPrograms(t)
	dir, daemon := serveFakeDaemon(t, dmsocket.Answer(config.GreeterRuntimePath, nil))
	k := testKit(t, "")
	k.greeter = greeterTarget{runtimeDir: dir, run: func(context.Context, ...string) ([]byte, error) {
		t.Error("a change the display manager takes was applied as root")
		return nil, nil
	}}
	if err := applyGreeter(k.store, k.greeter); err != nil {
		t.Fatal(err)
	}
	daemon.request(t)
}

func TestGreeterApplyAsRootNamesWhatItSaid(t *testing.T) {
	for _, c := range []struct {
		name    string
		exit    int
		stderr  string
		refusal dmsocket.Refusal
	}{{"dismissed", 126, "the reason", dmsocket.Dismissed}, {"not authorized", 127, "the reason", dmsocket.Unauthorized}, {"failed", 1, "the reason", dmsocket.Failed}, {"silent", 1, "", dmsocket.Failed}} {
		err := greeterPrivilegedFailure(&wmconfig.ToolError{Exit: c.exit, Stderr: c.stderr})
		refused, ok := errors.AsType[*dmsocket.RefusedError](err)
		reason := c.stderr
		if reason == "" {
			reason = fmt.Sprintf("%s exited %d", greeterPrivilegedProgram, c.exit)
		}
		if !ok || refused.Refusal != c.refusal || refused.Reason != reason {
			t.Errorf("%s: %T %v, want a %s refusal saying %q", c.name, err, err, c.refusal, reason)
		}
	}
	if err := greeterPrivilegedFailure(errors.New("never ran")); err == nil || err.Error() != "never ran" {
		t.Errorf("a run that never happened reads %v", err)
	}
}

func TestGreeterApplyFooterStartsWithWhatApplyingChanges(t *testing.T) {
	tr := locale.T()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	f := newGreeterFooter(testKit(t, ""))
	if f.status.Text() != tr.Get(greeterPending) || f.row.Description() != tr.Get(greeterApplyHint) || f.outcome.Visible() {
		t.Errorf("the footer says %q, its description %q, outcome shown %v", f.status.Text(), f.row.Description(), f.outcome.Visible())
	}
}

func TestTheLockPageLinksToWhenItLocksAndTheFingerprints(t *testing.T) {
	k := testKit(t, "")
	k.nav = layout(k.store.svc.Config(), bothParts)
	related := lockPage(nil).relatedGroups()
	if opened := relatedOpens(k, related); !slices.Equal(opened, []string{motionPageID, "idle", "users"}) {
		t.Errorf("opened %q", opened)
	}
	section, _ := relatedSection(k, related)
	if heads := treetest.Labels(treetest.WithClass(section, "settings-link-group")[0]); !slices.Equal(heads, []string{locale.T().Get("settings-lock-section-related")}) {
		t.Errorf("idle and users are grouped under %q, want Locking and Unlocking", heads)
	}
	k.nav = nil
	if _, ok := relatedSection(k, related); ok {
		t.Error("without those pages the page still has related links")
	}
}

func TestTheLoginScreenSaysWhetherItsSettingsWereApplied(t *testing.T) {
	noPrograms(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	tr := locale.T()
	k := testKit(t, "")
	spec, _ := pageByID(layout(k.store.svc.Config(), bothParts), "lock")
	p := buildPage(k, spec)
	f := treetest.All[*greeterFooter](p)[0]
	if got := f.status.Text(); got != tr.Get(greeterPending) {
		t.Fatalf("never applied, the footer says %q", got)
	}
	dir, daemon := serveFakeDaemon(t, dmsocket.Answer("/etc/lys-shell/runtime.yaml", nil))
	k.greeter.runtimeDir = dir
	if err := applyGreeter(k.store, k.greeter); err != nil {
		t.Fatal(err)
	}
	daemon.request(t)
	p.refresh()
	if got := f.status.Text(); got != tr.Get(greeterApplied) {
		t.Fatalf("after applying, the footer says %q", got)
	}
	if err := k.store.set("login.max-attempts", int64(3)); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if got := f.status.Text(); got != tr.Get(greeterApplied) {
		t.Errorf("a lock-screen-only change marks the login screen pending: %q", got)
	}
	if err := k.store.set("login.show-clock", false); err != nil {
		t.Fatal(err)
	}
	p.refresh()
	if got := f.status.Text(); got != tr.Get(greeterPending) {
		t.Errorf("after changing the shared clock, the footer says %q", got)
	}
}

func TestGreeterApplyOutcomesReadApartInEveryLanguage(t *testing.T) {
	const reason = "the daemon's own words"
	for _, c := range []struct {
		name string
		err  error
		id   string
	}{
		{"no daemon", dmsocket.ErrNoDaemon, greeterApplyNoDaemon},
		{"invalid before it is sent", fmt.Errorf("%w: %s", greeterconfig.ErrInvalid, reason), greeterApplyInvalid},
		{"invalid", dmsocket.Refuse(dmsocket.Invalid, reason), greeterApplyInvalid},
		{"not authorized", dmsocket.Refuse(dmsocket.Unauthorized, reason), greeterApplyUnauthorized},
		{"dismissed", dmsocket.Refuse(dmsocket.Dismissed, reason), greeterApplyDismissed},
		{"as root, dismissed", greeterPrivilegedFailure(&wmconfig.ToolError{Exit: 126, Stderr: reason}), greeterApplyDismissed},
		{"as root, not authorized", greeterPrivilegedFailure(&wmconfig.ToolError{Exit: 127, Stderr: reason}), greeterApplyUnauthorized},
		{"as root, failed", greeterPrivilegedFailure(&wmconfig.ToolError{Exit: 1, Stderr: reason}), greeterApplyFailed},
		{"failed", dmsocket.Refuse(dmsocket.Failed, reason), greeterApplyFailed},
		{"failed before an answer", errors.New(reason), greeterApplyFailed},
	} {
		if got := greeterApplyFailure(c.err); got != c.id {
			t.Errorf("%s says %s, want %s", c.name, got, c.id)
		}
	}
	ids := []string{
		greeterApplyLabel, greeterApplyHint, greeterApplyDone, greeterApplyNoDaemon,
		greeterApplyInvalid, greeterApplyUnauthorized, greeterApplyDismissed, greeterApplyFailed,
	}
	read := func(lang i18n.LangID) []string {
		tr, err := i18n.Select(locale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		texts := make([]string, len(ids))
		for i, id := range ids {
			if !tr.Has(id) {
				t.Errorf("%s: no %s", lang, id)
			}
			texts[i] = tr.Get(id)
			if rawError(texts[i]) {
				t.Errorf("%s: %s reads as an error chain: %q", lang, id, texts[i])
			}
			if same := slices.Index(texts[:i], texts[i]); same >= 0 {
				t.Errorf("%s: %s and %s both read %q", lang, ids[same], id, texts[i])
			}
		}
		return texts
	}
	langs, err := locale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	if len(langs) < 2 {
		t.Fatalf("languages %v, want the fallback and a translation at least", langs)
	}
	fallback := read(i18n.Fallback)
	for _, lang := range langs {
		if lang.Equal(i18n.Fallback) {
			continue
		}
		for i, text := range read(lang) {
			if text == fallback[i] {
				t.Errorf("%s: %s is the %s text, not a translation: %q", lang, ids[i], i18n.Fallback, text)
			}
		}
	}
}

// The hint under Apply to login screen read in the bright body style
// while every other description on the page is dim and small. It is
// the description of the action's row.
func TestTheGreeterApplyHintReadsAsADescription(t *testing.T) {
	f := newGreeterFooter(testKit(t, ""))
	if got := rowDescription(f.row).Text(); got != locale.T().Get(greeterApplyHint) {
		t.Errorf("the row's description reads %q, want the hint", got)
	}
}

// Apply to login screen was a caption, a primary button at the start of
// the line and a hint, on no card. It is an action's row on a card of
// its own: its button ends on the control edge with the page's switches.
func TestApplyToLoginScreenIsAnActionsRowOnTheControlEdge(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	win := laidOutPage(t, "", "lock", sweepW)
	f := treetest.First[*greeterFooter](t, win.page)
	var shownButtons []*widget.Button
	for _, b := range treetest.All[*widget.Button](f) {
		if shown(b) {
			shownButtons = append(shownButtons, b)
		}
	}
	if len(shownButtons) != 1 {
		t.Fatalf("the footer shows %d buttons, want Apply alone", len(shownButtons))
	}
	apply := shownButtons[0].Bounds()
	edge := -1
	for _, r := range win.page.rows {
		if sw, ok := r.ctl.(*toggle); ok && shown(sw) {
			edge = sw.Bounds().X + sw.Bounds().W
			break
		}
	}
	if edge < 0 {
		t.Fatal("the lock page shows no switch row")
	}
	if end := apply.X + apply.W; end != edge {
		t.Errorf("Apply ends at x=%d, the page's switches at %d", end, edge)
	}
	if !f.HasClass(css.Card) {
		t.Error("the action stands on no card")
	}
}
