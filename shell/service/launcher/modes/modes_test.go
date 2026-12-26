package modes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/pango"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/desktop/service/clipboard/historybudget"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/gvariant"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/launchertest"
	"github.com/stubbedev/lys/shell/service/mango"
)

var bg = context.Background()

func TestIsIgnored(t *testing.T) {
	prefixes := []string{"sudo ", "tmp-"}
	if !IsIgnored("sudo vim", prefixes) || !IsIgnored("tmp-script", prefixes) {
		t.Error("prefixed entries are kept out of history")
	}
	if IsIgnored("vim", prefixes) || IsIgnored("run sudo vim", prefixes) || IsIgnored("vim", nil) || IsIgnored("vim", []string{""}) {
		t.Error("everything else is still recorded")
	}
}

func dmenuWith(rows []string, cfg DmenuConfig) *Dmenu {
	ch := make(chan []string, 1)
	ch <- rows
	close(ch)
	return NewDmenu(cfg, ch)
}

func TestDmenuRowsBecomeItemsWithFlags(t *testing.T) {
	m := dmenuWith([]string{"alpha", "beta\x00icon\x1ffirefox"}, DmenuConfig{Urgent: []uint32{0, 9}})
	st := m.Load(bg)
	if len(st.Items) != 2 || !st.Items[0].Flags.Has(launcher.FlagUrgent) || st.Items[1].Icon == nil || !st.UseHotKeys {
		t.Errorf("state = %+v", st)
	}
	if st.Prompt != "dmenu" {
		t.Errorf("default prompt = %q", st.Prompt)
	}
}

func TestDmenuAcceptExitsWithIndexAndText(t *testing.T) {
	m := dmenuWith([]string{"alpha", "beta"}, DmenuConfig{})
	m.Load(bg)
	exit, ok := m.Activate(bg, launcher.RowTarget(1), launcher.ActivateDefault{}, "be").(launcher.ActionExit)
	if !ok || exit.Code != 0 || !reflect.DeepEqual(exit.Selected, []launcher.Selection{{Index: 1, Text: "beta"}}) {
		t.Errorf("exit = %#v", exit)
	}
	exit, _ = m.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "typed"}, "typed").(launcher.ActionExit)
	if !reflect.DeepEqual(exit.Selected, []launcher.Selection{{Index: -1, Text: "typed"}}) {
		t.Errorf("custom = %#v", exit)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(7), launcher.ActivateDefault{}, "").(launcher.ActionNothing); !ok {
		t.Error("a row past the end accepts nothing")
	}
}

func TestDmenuKbCustomMapsToRofiCodes(t *testing.T) {
	m := dmenuWith([]string{"alpha"}, DmenuConfig{})
	m.Load(bg)
	exit, _ := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: 3}, "").(launcher.ActionExit)
	if exit.Code != 12 {
		t.Errorf("code = %d, want 12", exit.Code)
	}
}

func TestDmenuMultiSelectCarriesAll(t *testing.T) {
	m := dmenuWith([]string{"a", "b", "c"}, DmenuConfig{})
	m.Load(bg)
	exit, _ := m.ActivateMany(bg, []uint32{0, 2}, "").(launcher.ActionExit)
	if !reflect.DeepEqual(exit.Selected, []launcher.Selection{{Index: 0, Text: "a"}, {Index: 2, Text: "c"}}) {
		t.Errorf("selected = %#v", exit.Selected)
	}
	if _, ok := m.ActivateMany(bg, nil, "").(launcher.ActionNothing); !ok {
		t.Error("an empty pick accepts nothing")
	}
}

type staticChild struct {
	name    string
	entries []string
	custom  bool
}

func (s *staticChild) Name() string { return s.name }

func (s *staticChild) Load(context.Context) launcher.ModeState {
	items := make([]launcher.Item, len(s.entries))
	for i, e := range s.entries {
		items[i] = launcher.NewItem(e)
	}
	return launcher.ModeState{Items: items}
}

func (s *staticChild) Activate(_ context.Context, target launcher.Target, _ launcher.ActivateKind, _ string) launcher.Action {
	i, ok := target.Row()
	if !ok {
		return launcher.ActionSetInput{Text: s.name + ":custom"}
	}
	return launcher.ActionSetInput{Text: s.name + ":" + s.entries[i]}
}

func (s *staticChild) AllowsCustom() bool { return s.custom }

func combiFixture() *Combi {
	return NewCombi([]launcher.Mode{
		&staticChild{name: "window", entries: []string{"term", "browser"}},
		&staticChild{name: "drun", entries: []string{"Firefox"}, custom: true},
	}, "{mode} {text}")
}

func TestCombiMergesChildrenWithFormat(t *testing.T) {
	st := combiFixture().Load(bg)
	if len(st.Items) != 3 || st.Items[0].Display != "window term" || st.Items[2].Display != "drun Firefox" || st.Prompt != "combi" {
		t.Errorf("state = %+v", st)
	}
}

func TestCombiBangSubsetMasksOtherChildren(t *testing.T) {
	c := combiFixture()
	c.Load(bg)
	if mask := c.Subset("dr"); !c.Restricts("dr") || !reflect.DeepEqual(mask, []bool{false, false, true}) {
		t.Errorf("mask = %v", mask)
	}
	if c.Restricts("xyz") {
		t.Error("a bang naming no child is no subset")
	}
	if c.Restricts("") {
		t.Error("an empty bang is no subset")
	}
}

func TestCombiRoutesToTheOwner(t *testing.T) {
	c := combiFixture()
	c.Load(bg)
	if a, _ := c.Activate(bg, launcher.RowTarget(2), launcher.ActivateDefault{}, "").(launcher.ActionSetInput); a.Text != "drun:Firefox" {
		t.Errorf("row 2 = %q", a.Text)
	}
	if a, _ := c.Activate(bg, launcher.RowTarget(1), launcher.ActivateDefault{}, "").(launcher.ActionSetInput); a.Text != "window:browser" {
		t.Errorf("row 1 = %q (the child's own index)", a.Text)
	}
	if a, _ := c.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "x"}, "x").(launcher.ActionSetInput); a.Text != "drun:custom" {
		t.Errorf("custom = %q (the first child that accepts it)", a.Text)
	}
}

func TestRunScanFindsOnlyExecutables(t *testing.T) {
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"mytool": 0o755, "notexec": 0o644} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "mytool"), filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	collectExecutables(bg, dir, names)
	if !names["mytool"] || names["notexec"] || !names["linked"] {
		t.Errorf("names = %v (a symlinked executable counts)", names)
	}
}

func TestRunLoadForAnEndedSessionScansAndAsksNothing(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "mytool"), []byte("#!/bin/sh\n"))
	t.Setenv("PATH", dir+string(filepath.ListSeparator)+filepath.Dir(sh))
	listed := filepath.Join(dir, "listed")
	opened := false
	h := launcher.DeferHistory(func() (*launcher.History, error) {
		opened = true
		return nil, errors.New("the history of an ended session")
	}, time.Now)
	defer func() { _ = h.Close() }()
	cfg := testRunConfig(t)
	cfg.ListCommand = "touch " + listed
	cfg.Path = dir
	ctx, cancel := context.WithCancel(bg)
	cancel()
	if got := NewRun(cfg, h).Load(ctx); len(got.Items) != 0 {
		t.Errorf("an ended session's load listed %d commands", len(got.Items))
	}
	if opened {
		t.Error("an ended session's load opened the history")
	}
	if _, err := os.Stat(listed); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an ended session's load ran the list command: %v", err)
	}
	liveCfg := testRunConfig(t)
	liveCfg.Path = dir
	live := NewRun(liveCfg, nil)
	live.Load(bg)
	if !slices.Contains(live.commands, "mytool") {
		t.Errorf("a live session's load listed %v, want mytool among them", live.commands)
	}
}

func TestAnUnreadableHistoryIsLoggedAndTheRowsListed(t *testing.T) {
	logged := logtest.Capture(t)
	h := launcher.DeferHistory(func() (*launcher.History, error) { return nil, errors.New("the disk is gone") }, time.Now)
	defer func() { _ = h.Close() }()
	dir := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(dir, "mytool"), []byte("#!/bin/sh\n"))
	cfg := testRunConfig(t)
	cfg.Path = dir
	if got := NewRun(cfg, h).Load(bg); len(got.Items) != 1 {
		t.Errorf("run lists %d commands, want the one there is", len(got.Items))
	}
	NewDrun(DefaultDrunConfig(testSpawner(t), testTerminal()), h, systemResolver).Load(bg)
	for _, mode := range []string{config.LauncherModeRun, config.LauncherModeDrun} {
		if got := logged.String(); !strings.Contains(got, "launcher: "+mode+" history read failed: ") {
			t.Errorf("the log %q does not say the %s history failed", got, mode)
		}
	}
	logged.Reset()
	if recent := recentIn(nil, config.LauncherModeSSH); recent != nil || logged.String() != "" {
		t.Errorf("no history = %q, logged %q", recent, logged)
	}
}

func TestAMalformedEmojiTableIsRefused(t *testing.T) {
	row := gvariant.Tuple{[]any{uint32(0x1f600)}, "grinning", "grinning", []any{"face"}, []any{"face"}, uint32(0)}
	good, err := gvariant.Encode(emojiDataType, []any{row})
	if err != nil {
		t.Fatal(err)
	}
	if table, err := parseEmojiTable(good); err != nil || len(table) != 1 {
		t.Errorf("a whole table = %+v, %v", table, err)
	}
	unterminated := bytes.Replace(good, []byte("grinning\x00"), []byte("grinning!"), 1)
	if table, err := parseEmojiTable(unterminated); err == nil {
		t.Errorf("a table whose name has no end = %+v, want an error", table)
	}
}

func TestRecentCommandsOrderFirst(t *testing.T) {
	got := orderByRecent(map[string]bool{"alpha": true, "mytool": true, "zeta": true}, []string{"mytool", "gone"})
	if !reflect.DeepEqual(got, []string{"mytool", "alpha", "zeta"}) {
		t.Errorf("got %v", got)
	}
}

func TestRunRecordsLaunchesUnlessIgnored(t *testing.T) {
	h, err := launcher.OpenHistoryAt(":memory:", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	cfg := testRunConfig(t)
	cfg.RunCommand = "true {cmd}"
	cfg.IgnoredPrefixes = []string{"secret"}
	r := NewRun(cfg, h)
	r.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "visible"}, "")
	r.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "secret-thing"}, "")
	if _, ok := r.Activate(bg, launcher.NoRow, launcher.ActivateDefault{}, "").(launcher.ActionNothing); !ok {
		t.Error("a plain accept with no row does nothing")
	}
	if got, _ := h.Recent(config.LauncherModeRun); !reflect.DeepEqual(got, []string{"visible"}) {
		t.Errorf("history = %v", got)
	}
}

func TestDrunCategoryFiltering(t *testing.T) {
	cfg := DefaultDrunConfig(testSpawner(t), testTerminal())
	if !categoryAllowed("Network;WebBrowser;", cfg) {
		t.Error("no filter allows all")
	}
	cfg.ExcludeCategories = []string{"WebBrowser"}
	if categoryAllowed("Network;WebBrowser;", cfg) {
		t.Error("an excluded category hides")
	}
	cfg.ExcludeCategories = nil
	cfg.Categories = []string{"Development"}
	if categoryAllowed("Network;WebBrowser;", cfg) || !categoryAllowed("Development;IDE;", cfg) {
		t.Error("an allow list restricts")
	}
}

func TestDrunMatchTextRespectsSelectedFields(t *testing.T) {
	got := buildMatchText([]DrunField{DrunFieldName, DrunFieldKeywords}, []fieldValue{
		{DrunFieldName, "Firefox"}, {DrunFieldExec, "firefox"}, {DrunFieldKeywords, "web browser"},
	})
	if got != "Firefox web browser" {
		t.Errorf("got %q", got)
	}
}

func TestDrunListsAppsAndLinks(t *testing.T) {
	bin := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(bin, "mytool"), []byte("#!/bin/sh\n"))
	t.Setenv("PATH", bin)
	t.Setenv(xdg.CurrentDesktopEnv, "")
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("b.desktop", "[Desktop Entry]\nType=Application\nName=Beta & Co\nGenericName=Tool\nExec=mytool\nIcon=beta\n")
	write("a.desktop", "[Desktop Entry]\nType=Application\nName=Alpha\nExec=mytool\nNoDisplay=true\n")
	write("link.desktop", "[Desktop Entry]\nType=Link\nName=Example\nURL=https://example.com\n")
	d := NewDrun(DefaultDrunConfig(testSpawner(t), testTerminal()), nil, systemResolver)
	d.dirs = []string{dir}
	st := d.Load(bg)
	if len(st.Items) != 2 || !st.MarkupRows {
		t.Fatalf("items = %+v", st.Items)
	}
	if st.Items[0].Display != "Beta &amp; Co <span weight='light' size='small'><i>(Tool)</i></span>" {
		t.Errorf("display = %q (escaped name, optional generic block)", st.Items[0].Display)
	}
	if st.Items[0].Icon != launcher.IconName("beta") {
		t.Errorf("icon = %#v", st.Items[0].Icon)
	}
	if st.Items[1].MatchText != "Example https://example.com" {
		t.Errorf("link match text = %q", st.Items[1].MatchText)
	}
}

func TestSwayTreeWalkExtractsViews(t *testing.T) {
	tree := `{"type":"root","nodes":[{"type":"workspace","name":"3","nodes":[
		{"type":"con","id":7,"name":"vim","app_id":"foot","focused":true,"nodes":[]},
		{"type":"con","id":9,"name":null,"nodes":[]}],
		"floating_nodes":[{"type":"floating_con","id":11,"name":"calc","window_properties":{"class":"Galculator"},"focused":false,"nodes":[]}]}]}`
	windows, err := parseSwayTree([]byte(tree))
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) != 2 || windows[0].Class != "foot" || windows[0].Workspace != "3" || !windows[0].Focused || windows[1].Class != "Galculator" {
		t.Errorf("windows = %+v", windows)
	}
	if !windows[1].OnCurrentWorkspace {
		t.Error("the focused window's workspace is current")
	}
}

func TestASwayViewOutsideANamedWorkspaceHasNoWorkspace(t *testing.T) {
	tree := `{"type":"root","nodes":[
		{"type":"con","id":1,"name":"loose","app_id":"foot","nodes":[]},
		{"type":"workspace","name":"3","nodes":[{"type":"workspace","name":7,"nodes":[
			{"type":"con","id":2,"name":"unnamed","app_id":"foot","nodes":[]}]}]}]}`
	windows, err := parseSwayTree([]byte(tree))
	if err != nil {
		t.Fatal(err)
	}
	if len(windows) != 2 || windows[0].Workspace != "" || windows[1].Workspace != "" {
		t.Errorf("windows = %+v, want both without a workspace", windows)
	}
}

func TestASwayTreeWithAMistypedClassIsRefused(t *testing.T) {
	const view = `{"type":"con","id":1,"name":"calc","window_properties":%s,"nodes":[]}`
	for props, class := range map[string]string{
		`{"class":"Galculator"}`: "Galculator",
		`{"class":null}`:         "",
		`{}`:                     "",
	} {
		windows, err := parseSwayTree(fmt.Appendf(nil, view, props))
		if err != nil || len(windows) != 1 || windows[0].Class != class {
			t.Errorf("window_properties %s: %+v, %v, want one window of class %q", props, windows, err, class)
		}
	}
	for _, props := range []string{`{"class":7}`, `"Galculator"`} {
		if windows, err := parseSwayTree(fmt.Appendf(nil, view, props)); err == nil {
			t.Errorf("window_properties %s: %+v, want an error", props, windows)
		}
	}
}

type listedWindows []WindowInfo

func (l listedWindows) List(context.Context) ([]WindowInfo, error) { return l, nil }

func (listedWindows) Focus(context.Context, string) error { return nil }

func (listedWindows) Close(context.Context, string) error { return nil }

func TestTheCurrentWorkspaceWindowModeListsOnlyItsWindows(t *testing.T) {
	backend := listedWindows{{ID: "1", Title: "here", OnCurrentWorkspace: true}, {ID: "2", Title: "there"}}
	titles := func(w *Window) []string {
		var out []string
		for _, it := range w.Load(bg).Items {
			out = append(out, it.MatchText)
		}
		return out
	}
	cfg := DefaultWindowConfig(testSpawner(t))
	cfg.MatchFields = []WindowField{WindowFieldTitle}
	cfg.Backend = backend
	current := NewCurrentWorkspaceWindow(cfg)
	if got := titles(current); !slices.Equal(got, []string{"here"}) || current.Name() != "windowcd" {
		t.Errorf("%s lists %v, want only the current workspace's window", current.Name(), got)
	}
	every := NewWindow(cfg)
	if got := titles(every); len(got) != 2 || every.Name() != "window" {
		t.Errorf("%s lists %v, want both windows", every.Name(), got)
	}
}

func TestHyprlandClientsParse(t *testing.T) {
	active := int64(2)
	windows, err := parseHyprlandClients([]byte(`[
		{"address":"0x1","title":"a","class":"foot","mapped":true,"workspace":{"id":2,"name":"2"},"focusHistoryID":0},
		{"address":"0x2","title":"b","class":"kitty","mapped":false,"workspace":{"id":2,"name":"2"},"focusHistoryID":1},
		{"address":"0x5a3f","title":"c","class":"zen","workspace":{"id":3,"name":"web"},"focusHistoryID":2}]`), &active)
	if err != nil {
		t.Fatal(err)
	}
	if windows[0].HyprlandAddress != 0x1 || windows[1].HyprlandAddress != 0x5a3f {
		t.Errorf("addresses %#x %#x, want the clients' to capture them by", windows[0].HyprlandAddress, windows[1].HyprlandAddress)
	}
	if len(windows) != 2 || !windows[0].Focused || !windows[0].OnCurrentWorkspace || windows[1].OnCurrentWorkspace || windows[1].Workspace != "web" {
		t.Errorf("windows = %+v (an unmapped client is left out)", windows)
	}
}

func TestAHyprlandClientWithoutAReadableAddressFailsTheList(t *testing.T) {
	for _, address := range []string{"", "0x", "0xzz", "0x1ffffffffffffffff"} {
		if windows, err := parseHyprlandClients(fmt.Appendf(nil, `[{"address":%q,"title":"a"}]`, address), nil); err == nil {
			t.Errorf("address %q: %+v, want an error", address, windows)
		}
	}
}

func TestWindowFormatAndMatchText(t *testing.T) {
	item := windowItem(WindowInfo{ID: "0x1", Title: "README.md - vim", Class: "foot", Workspace: "3"}, DefaultWindowConfig(testSpawner(t)))
	if item.Display != "3   foot   README.md - vim" || item.MatchText != "README.md - vim foot" || item.Icon != launcher.IconName("foot") {
		t.Errorf("item = %+v", item)
	}
}

func TestWindowModeWithoutACompositorIsEmpty(t *testing.T) {
	w := &Window{cfg: DefaultWindowConfig(testSpawner(t)), scope: everyWorkspace{}}
	st := w.Load(bg)
	if len(st.Items) != 0 || !st.NoCustom || st.Prompt != "window" {
		t.Errorf("state = %+v", st)
	}
	if _, ok := w.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionNothing); !ok {
		t.Error("activating without a compositor does nothing")
	}
}

func TestSSHConfigHostsSkipWildcards(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	_ = os.WriteFile(path, []byte("Host github.com\n  User git\nHost *.internal !bad prod-1 prod-2\nHost ?\n"), 0o600)
	hosts := map[string]bool{}
	parseSSHConfig(path, t.TempDir(), hosts)
	if !reflect.DeepEqual(hosts, map[string]bool{"github.com": true, "prod-1": true, "prod-2": true}) {
		t.Errorf("hosts = %v", hosts)
	}
}

func TestSSHIncludeIsFollowedOneLevel(t *testing.T) {
	home := t.TempDir()
	_ = os.MkdirAll(filepath.Join(home, ".ssh", "conf.d"), 0o700)
	_ = os.WriteFile(filepath.Join(home, ".ssh", "conf.d", "work"), []byte("Host work-box\nInclude deeper\n"), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte("Include conf.d/*\n"), 0o600)
	hosts := map[string]bool{}
	parseSSHConfig(filepath.Join(home, ".ssh", "config"), home, hosts)
	if !reflect.DeepEqual(hosts, map[string]bool{"work-box": true}) {
		t.Errorf("hosts = %v", hosts)
	}
}

func TestKnownHostsStripPortsAndHashes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "known_hosts")
	_ = os.WriteFile(path, []byte("github.com ssh-ed25519 AAAA\n[bastion.example.com]:2222,10.0.0.1 ecdsa AAAA\n|1|hashed|entry ssh-rsa AAAA\n"), 0o600)
	hosts := map[string]bool{}
	parseKnownHosts(path, hosts)
	if !reflect.DeepEqual(hosts, map[string]bool{"10.0.0.1": true, "bastion.example.com": true, "github.com": true}) {
		t.Errorf("hosts = %v", hosts)
	}
}

func TestEtcHostsSkipsLocalhost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	_ = os.WriteFile(path, []byte("127.0.0.1 localhost\n::1 ip6-localhost ip6-loopback\n10.0.0.5 nas nas.lan # media box\n"), 0o600)
	hosts := map[string]bool{}
	parseEtcHosts(path, hosts)
	if !reflect.DeepEqual(hosts, map[string]bool{"nas": true, "nas.lan": true}) {
		t.Errorf("hosts = %v", hosts)
	}
}

func fbFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	for name, body := range map[string]string{"b.txt": "b", "a.txt": "a", ".hidden": "h", "sub/deep.txt": "d"} {
		_ = os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
	}
	return dir
}

func TestListingSortsDirsFirstAndHidesDotfiles(t *testing.T) {
	entries := directoryListing{}.list(bg, fbFixture(t))
	FileOrder{By: FileSortName, DirectoriesFirst: true}.sort(entries)
	var names []string
	for _, e := range entries {
		names = append(names, filepath.Base(e.path))
	}
	if !reflect.DeepEqual(names, []string{"sub", "a.txt", "b.txt"}) {
		t.Errorf("names = %v", names)
	}
}

// The recursive browser walks as the file index does: dependency trees
// and hidden names stay out unless shown, and it stops at the index's
// depth.
func TestRecursiveWalkLeavesOutWhatTheIndexLeavesOut(t *testing.T) {
	root := t.TempDir()
	deep := root
	for i := range fileindex.MaxDepth + 1 {
		deep = filepath.Join(deep, "d"+strconv.Itoa(i))
	}
	for _, name := range []string{"node_modules/pkg/index.js", ".git/config", "src/main.go", ".env", filepath.Join(deep, "bottom.txt")} {
		path := filepath.Join(root, name)
		if filepath.IsAbs(name) {
			path = name
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := func(showHidden bool) []string {
		var out []string
		for _, e := range (recursiveListing{rules: fileindex.Rules{ShowHidden: showHidden}}).list(bg, root) {
			rel, _ := filepath.Rel(root, e.path)
			out = append(out, rel)
		}
		slices.Sort(out)
		return out
	}
	if got := names(false); !slices.Equal(got, []string{"src/main.go"}) {
		t.Errorf("walk = %v, want only src/main.go", got)
	}
	if got := names(true); !slices.Equal(got, []string{".env", ".git/config", "src/main.go"}) {
		t.Errorf("walk showing hidden = %v", got)
	}
}

func TestRecursiveWalkFindsNestedFiles(t *testing.T) {
	entries := recursiveListing{}.list(bg, fbFixture(t))
	found := false
	for _, e := range entries {
		if e.isDir {
			t.Errorf("the recursive listing holds files only: %s", e.path)
		}
		found = found || strings.HasSuffix(e.path, "sub/deep.txt")
	}
	if !found {
		t.Error("the nested file is listed")
	}
}

func TestHiddenFilesShownWhenEnabled(t *testing.T) {
	found := false
	for _, e := range (directoryListing{showHidden: true}).list(bg, fbFixture(t)) {
		found = found || strings.HasSuffix(e.path, ".hidden")
	}
	if !found {
		t.Error("dotfiles are listed with show-hidden")
	}
}

func TestFileBrowserNavigates(t *testing.T) {
	dir := fbFixture(t)
	cfg := DefaultFileBrowserConfig(testSpawner(t), t.TempDir(), testTerminal())
	cfg.Directory = dir
	f := NewFileBrowser(cfg, systemResolver)
	st := f.Load(bg)
	if st.Items[0].Display != ".." || st.Items[1].Display != "sub" {
		t.Fatalf("items = %v", st.Items)
	}
	r, ok := f.Activate(bg, launcher.RowTarget(1), launcher.ActivateDefault{}, "").(launcher.ActionReload)
	if !ok || r.State.Items[1].Display != "deep.txt" {
		t.Errorf("entering sub = %#v", r)
	}
	if _, ok := f.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: filepath.Join(dir, "missing")}, "").(launcher.ActionNothing); !ok {
		t.Error("a typed path that does not exist does nothing")
	}
}

func TestTheRecursiveBrowserListsFilesBelowByTheirPathAndTheFileBrowserOneLevel(t *testing.T) {
	dir := fbFixture(t)
	cfg := DefaultFileBrowserConfig(testSpawner(t), t.TempDir(), testTerminal())
	cfg.Directory = dir
	displays := func(st launcher.ModeState) []string {
		var out []string
		for _, it := range st.Items {
			out = append(out, it.Display)
		}
		return out
	}
	r := NewRecursiveBrowser(cfg, systemResolver)
	if got, want := displays(r.Load(bg)), []string{"a.txt", "b.txt", "sub/deep.txt"}; !slices.Equal(got, want) {
		t.Errorf("recursive rows = %v, want %v", got, want)
	}
	if r.Name() != "recursivebrowser" {
		t.Errorf("the recursive browser is named %q", r.Name())
	}
	f := NewFileBrowser(cfg, systemResolver)
	if got, want := displays(f.Load(bg)), []string{"..", "sub", "a.txt", "b.txt"}; !slices.Equal(got, want) {
		t.Errorf("file browser rows = %v, want %v", got, want)
	}
	if f.Name() != "filebrowser" {
		t.Errorf("the file browser is named %q", f.Name())
	}
}

// The browser expands only ~ and ~/… to the home directory and shows a
// directory under home as ~/…; a sibling of home that shares its name
// as a prefix is shown whole, and ~name is no home path.
func TestFileBrowserExpandsAndShowsHomeByWholeElements(t *testing.T) {
	root := t.TempDir()
	home, sibling := filepath.Join(root, "me"), filepath.Join(root, "me2")
	for _, d := range []string{filepath.Join(home, "docs"), sibling} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfg := DefaultFileBrowserConfig(testSpawner(t), home, testTerminal())
	cfg.Directory = "~/docs"
	if got := NewFileBrowser(cfg, systemResolver).Load(bg).Prompt; got != "~/docs" {
		t.Errorf("~/docs shows as %q", got)
	}
	cfg.Directory = sibling
	if got := NewFileBrowser(cfg, systemResolver).Load(bg).Prompt; got != sibling {
		t.Errorf("the sibling of home %s shows as %q", sibling, got)
	}
	f := NewFileBrowser(cfg, systemResolver)
	if _, ok := f.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "~2"}, "").(launcher.ActionNothing); !ok {
		t.Error("~2 was taken for a path under home")
	}
	r, ok := f.Activate(bg, launcher.NoRow, launcher.ActivateCustom{Text: "~"}, "").(launcher.ActionReload)
	if !ok || r.State.Prompt != "~" {
		t.Errorf("~ opened %#v, want home", r)
	}
}

func TestCalcArithmetic(t *testing.T) {
	calc := func(in string) string {
		v, ok := Eval(in)
		if !ok {
			return "<none>"
		}
		return FormatResult(v)
	}
	for in, want := range map[string]string{
		"1+2": "3", "2+3*4": "14", "(2+3)*4": "20", "10/4": "2.5", "10 % 3": "1", "2^10": "1024",
		"2^3^2": "512", "10-3-2": "5", "-5+3": "-2", "3 - -2": "5", "  1   +   1  ": "2", "0.1+0.2": "0.3",
		".5*4": "2", "sqrt(16)": "4", "round(pi*100)/100": "3.14", "abs(3-10)": "7", "log(1000)": "3",
		"floor(2.7)+ceil(0.2)": "3",
	} {
		if got := calc(in); got != want {
			t.Errorf("%q = %s, want %s", in, got, want)
		}
	}
	for _, in := range []string{"", "1+", "(1+2", "1+2)", "sqrt", "sqrt(", "sqrt(4", "*", "hello", "1 2", "1+*2", "nope(4)", "()", "1/0", "0/0", "ln(-1)"} {
		if got := calc(in); got != "<none>" {
			t.Errorf("%q must not evaluate, got %s", in, got)
		}
	}
	if FormatResult(1.0/3.0) != "0.3333333333" || FormatResult(-7) != "-7" {
		t.Error("formatting")
	}
}

func TestCalcModeReloadsOnlyOnANewAnswer(t *testing.T) {
	m := NewCalc()
	st, changed := m.Query(bg, "1+2")
	if !changed || len(st.Items) != 1 || st.Items[0].Display != "= 3" || !st.Items[0].Flags.Has(launcher.FlagPermanent) {
		t.Fatalf("state = %+v", st)
	}
	if _, changed := m.Query(bg, "1 + 2"); changed {
		t.Error("the same answer must not reload")
	}
	st, changed = m.Query(bg, "1+")
	if !changed || len(st.Items) != 0 {
		t.Error("losing the answer clears the row")
	}
	m.Query(bg, "6*7")
	if c, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionCopy); !ok || c.Text != "42" {
		t.Errorf("accept = %#v", c)
	}
	if s, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateAlt{}, "").(launcher.ActionSetInput); !ok || s.Text != "42" {
		t.Errorf("alt accept = %#v", s)
	}
	if m.AllowsCustom() {
		t.Error("typed text is never the answer")
	}
	if _, ok := NewCalc().Activate(bg, launcher.NoRow, launcher.ActivateDefault{}, "x").(launcher.ActionNothing); !ok {
		t.Error("accepting nothing does nothing")
	}
}

func TestEmojiGlyphs(t *testing.T) {
	if GlyphFromCodes([]uint32{0x1f600}) != "😀" || GlyphFromCodes([]uint32{0x1f1e9, 0x1f1f0}) != "🇩🇰" {
		t.Error("codepoints to glyphs")
	}
	if GlyphFromCodes([]uint32{0x2764, 0}) != "❤️" {
		t.Error("a zero becomes VS16")
	}
	if got := GlyphFromCodes([]uint32{0x1f44d, 0x1f3fb}); got != "👍" {
		t.Errorf("thumbs up with no tone = %q, want the default yellow", got)
	}
	if got := GlyphFromCodes([]uint32{0x261d, 0x1f3fb}); got != "☝️" {
		t.Errorf("index pointing up with no tone = %q, want it kept an emoji with VS16", got)
	}
	if _, ok := rowToEmoji(emojiRow{nameEn: "grinning", name: "grinning"}); ok {
		t.Error("no codepoints is no emoji")
	}
	if _, ok := rowToEmoji(emojiRow{codes: []uint32{0xd800}, nameEn: "bad", name: "bad"}); ok {
		t.Error("a surrogate is no emoji")
	}
	if _, ok := rowToEmoji(emojiRow{codes: []uint32{0x1f600}}); ok {
		t.Error("an unnamed glyph is no emoji")
	}
}

func TestEmojiSkinTones(t *testing.T) {
	thumbs, _ := rowToEmoji(emojiRow{codes: []uint32{0x1f44d, 0x1f3fb}, nameEn: "thumbs up"})
	if !thumbs.Toneable() {
		t.Fatal("thumbs up takes no tone")
	}
	want := map[SkinTone]string{ToneNone: "👍", ToneLight: "👍🏻", ToneMediumLight: "👍🏼", ToneMedium: "👍🏽", ToneMediumDark: "👍🏾", ToneDark: "👍🏿"}
	for tone, glyph := range want {
		if got := thumbs.WithTone(tone); got != glyph {
			t.Errorf("tone %d = %q, want %q", tone, got, glyph)
		}
	}
	pair, _ := rowToEmoji(emojiRow{codes: []uint32{0x1f9d1, 0x1f3fb, 0x200d, 0x1f91d, 0x200d, 0x1f9d1, 0x1f3fb}, nameEn: "people holding hands"})
	if got := pair.WithTone(ToneDark); got != "🧑🏿‍🤝‍🧑🏿" {
		t.Errorf("both people take the tone: %q", got)
	}
	heart, _ := rowToEmoji(emojiRow{codes: []uint32{0x2764, 0}, nameEn: "red heart"})
	if heart.Toneable() || heart.WithTone(ToneMedium) != "❤️" {
		t.Errorf("an emoji without a placeholder changed: toneable %v, %q", heart.Toneable(), heart.WithTone(ToneMedium))
	}
}

func TestTheEmbeddedTableTonesThumbsUp(t *testing.T) {
	englishLocale(t)
	for _, e := range EmojiTable(os.Getenv)() {
		switch e.Name {
		case "thumbs up":
			if e.Glyph != "👍" || e.WithTone(ToneMedium) != "👍🏽" {
				t.Errorf("thumbs up = %q, medium %q", e.Glyph, e.WithTone(ToneMedium))
			}
		case "red heart":
			if e.Toneable() {
				t.Error("red heart takes a tone")
			}
		}
	}
	m := NewEmoji(EmojiTable(os.Getenv), ToneDark)
	for i, e := range m.emojis {
		if e.Name != "thumbs up" {
			continue
		}
		if c, ok := m.Activate(bg, launcher.RowTarget(uint32(i)), launcher.ActivateDefault{}, "").(launcher.ActionType); !ok || c.Text != "👍🏿" {
			t.Errorf("the dark emoji mode entered %#v", c)
		}
		if items := m.Load(bg).Items; *items[i].Info != "👍🏿" {
			t.Errorf("the row shows %q", *items[i].Info)
		}
		return
	}
	t.Fatal("no thumbs up in the table")
}

func TestEmojiNamesAndKeywords(t *testing.T) {
	e, _ := rowToEmoji(emojiRow{codes: []uint32{0x1f37a}, nameEn: "beer mug", name: "chope de bière", keywordsEn: []string{"beer"}, keywords: []string{"bière"}})
	if e.Name != "chope de bière" || !reflect.DeepEqual(e.Keywords, []string{"beer mug", "bière", "beer"}) {
		t.Errorf("localized = %+v", e)
	}
	e, _ = rowToEmoji(emojiRow{codes: []uint32{0x1f37a}, nameEn: "beer mug", keywordsEn: []string{"beer"}})
	if e.Name != "beer mug" || !reflect.DeepEqual(e.Keywords, []string{"beer"}) {
		t.Errorf("untranslated = %+v", e)
	}
	e, _ = rowToEmoji(emojiRow{codes: []uint32{0x1f600}, nameEn: "grin", name: "grin", keywordsEn: []string{"face", "smile"}, keywords: []string{"face"}})
	if !reflect.DeepEqual(e.Keywords, []string{"face", "smile"}) {
		t.Errorf("deduped = %q", e.Keywords)
	}
	item := emojiItem(Emoji{Glyph: "🍺", Name: "beer mug", Keywords: []string{"bar", "drink"}}, ToneDark)
	if item.Display != "🍺  beer mug" || !strings.Contains(item.MatchText, "drink") || *item.Info != "🍺" {
		t.Errorf("item = %+v", item)
	}
}

func TestEmojiLanguagesWiden(t *testing.T) {
	for locale, want := range map[string][]string{
		"fr_CA.UTF-8": {"fr-ca", "fr", "en"}, "de_DE@euro": {"de-de", "de", "en"}, "fr": {"fr", "en"},
		"C": {"en"}, "C.UTF-8": {"en"}, "POSIX": {"en"}, "": {"en"}, "en_GB.UTF-8": {"en-gb", "en"},
	} {
		if got := emojiLanguages(func(k string) string { return map[string]string{posixlocale.LangEnv: locale}[k] }); !reflect.DeepEqual(got, want) {
			t.Errorf(posixlocale.LangEnv+"=%q = %q, want %q", locale, got, want)
		}
	}
}

func TestEmojiLanguagesPutLANGUAGEBeforeLANG(t *testing.T) {
	env := map[string]string{"LANGUAGE": "de:pt_BR", posixlocale.LangEnv: "en_US.UTF-8"}
	want := []string{"de", "pt-br", "pt", "en-us", "en"}
	if got := emojiLanguages(func(k string) string { return env[k] }); !reflect.DeepEqual(got, want) {
		t.Errorf("%v = %q, want %q", env, got, want)
	}
}

func TestEmojiLanguagesWithoutLANGUAGETakeTheFirstSetCategory(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want []string
	}{
		{map[string]string{posixlocale.AllEnv: "fr_FR.UTF-8", posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "nl_NL.UTF-8"}, []string{"fr-fr", "fr", "en"}},
		{map[string]string{posixlocale.AllEnv: "", posixlocale.Messages: "de_DE.UTF-8", posixlocale.LangEnv: "nl_NL.UTF-8"}, []string{"de-de", "de", "en"}},
		{map[string]string{posixlocale.AllEnv: "C", posixlocale.LangEnv: "de_DE.UTF-8"}, []string{"en"}},
	} {
		if got := emojiLanguages(func(k string) string { return c.env[k] }); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v = %q, want %q", c.env, got, c.want)
		}
	}
}

// englishLocale names no language in any variable a table is chosen
// by, so a host LANGUAGE, LC_ALL or LC_MESSAGES cannot override it.
func englishLocale(t *testing.T) {
	t.Helper()
	for _, k := range []string{"LANGUAGE", posixlocale.AllEnv, posixlocale.Messages} {
		t.Setenv(k, "")
	}
	t.Setenv(posixlocale.LangEnv, "C")
}

func TestTheEmbeddedEmojiTableLoads(t *testing.T) {
	englishLocale(t)
	emojis := EmojiTable(os.Getenv)()
	if len(emojis) < 1000 {
		t.Fatalf("only %d emoji", len(emojis))
	}
	found := false
	for _, e := range emojis {
		if strings.HasPrefix(e.Glyph, "😀") {
			found = true
			break
		}
	}
	if !found {
		t.Error("grinning face missing from GTK's table")
	}
	m := NewEmoji(EmojiTable(os.Getenv), ToneNone)
	if c, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionType); !ok || c.Text != emojis[0].Glyph {
		t.Errorf("accept copies the glyph: %#v", c)
	}
}

// fakeClipboard is a ClipboardHistory double over a real history,
// recording restores of entries it holds instead of claiming the
// selection.
type fakeClipboard struct {
	history *clipboard.History
	copied  []uint64
	pasted  []uint64
	cleared bool
	// pinErr refuses every pin.
	pinErr error
	// noPins is a history that keeps no pins.
	noPins bool
}

// newFakeClipboard remembers each selection, oldest first, and
// returns the ids they are stored under.
func newFakeClipboard(t *testing.T, selections ...[2]string) (*fakeClipboard, []uint64) {
	t.Helper()
	h, err := clipboard.NewHistory(clipboard.DefaultCapacity, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes, historybudget.MaxEntryBytes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	ids := make([]uint64, len(selections))
	for i, sel := range selections {
		id, ok, err := h.Push(sel[0], []byte(sel[1]))
		if err != nil || !ok {
			t.Fatalf("remembering %q: %v, %v", sel[1], ok, err)
		}
		ids[i] = id
	}
	return &fakeClipboard{history: h}, ids
}

func (f *fakeClipboard) Entries() *clipboard.Snapshot   { return f.history.Entries() }
func (f *fakeClipboard) Read(id uint64) ([]byte, error) { return f.history.Read(id) }

func (f *fakeClipboard) Forget(id uint64) bool { return f.history.Remove(id) }

func (f *fakeClipboard) ClearUnpinned() { f.history.ClearUnpinned(); f.cleared = true }

func (f *fakeClipboard) CanPin() bool { return !f.noPins }

func (f *fakeClipboard) Pin(id uint64) error {
	if f.pinErr != nil {
		return f.pinErr
	}
	return f.history.Pin(id)
}

func (f *fakeClipboard) Unpin(id uint64) error {
	return f.history.Unpin(id)
}

func (f *fakeClipboard) Copy(id uint64) bool { return f.restore(&f.copied, id) }

func (f *fakeClipboard) CopyForPaste(id uint64) bool { return f.restore(&f.pasted, id) }

// restore records id in to when the history holds it.
func (f *fakeClipboard) restore(to *[]uint64, id uint64) bool {
	snap := f.history.Entries()
	defer snap.Release()
	if !slices.ContainsFunc(snap.Entries(), func(e clipboard.Entry) bool { return e.ID == id }) {
		return false
	}
	*to = append(*to, id)
	return true
}

func TestClipboardKindsHaveTheirOwnIcons(t *testing.T) {
	f, _ := newFakeClipboard(t,
		[2]string{mediatype.UTF8Text, "hi"},
		[2]string{mediatype.URIList, "file:///a\nfile:///b\n"},
		[2]string{mediatype.PNG, "\x89PNG"},
		[2]string{mediatype.PDF, "%PDF"},
		[2]string{mediatype.URIList, "file:///tmp/a.png\n"},
	)
	snap := f.Entries()
	defer snap.Release()
	entries := snap.Entries()
	seen := map[launcher.Icon]bool{}
	for _, e := range entries[1:] {
		seen[iconFor(e)] = true
	}
	if len(seen) != 4 {
		t.Errorf("two kinds share an icon: %v", seen)
	}
	one := iconFor(entries[0])
	if th, ok := one.(launcher.IconThumbnail); !ok || th.Path != "/tmp/a.png" || th.Fallback != launcher.IconName(KindIcon(clipboard.KindFiles)) {
		t.Errorf("one copied file is pictured: %#v", one)
	}
}

func TestClipboardWithoutAHistorySaysSo(t *testing.T) {
	m := NewClipboard(nil)
	st := m.Load(bg)
	if len(st.Items) != 0 || st.Message == nil || !strings.Contains(*st.Message, "wlr-data-control") || !st.NoCustom || m.AllowsCustom() {
		t.Errorf("state = %+v", st)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionNothing); !ok {
		t.Error("activating without a clipboard does nothing")
	}
}

func TestClipboardRestoresAndForgets(t *testing.T) {
	f, ids := newFakeClipboard(t, [2]string{mediatype.Text, "four"}, [2]string{mediatype.Text, "seven"})
	m := NewClipboard(f)
	m.Load(bg)
	if _, ok := m.Activate(bg, launcher.RowTarget(1), launcher.ActivateAlt{}, "").(launcher.ActionClose); !ok || !reflect.DeepEqual(f.copied, ids[:1]) {
		t.Errorf("restore = %v", f.copied)
	}
	r, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: 1}, "").(launcher.ActionReload)
	if !ok || len(r.State.Items) != 1 || r.State.Items[0].Display != "four" {
		t.Errorf("forget one = %#v", r)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: 2}, "").(launcher.ActionReload); !ok || !f.cleared {
		t.Error("kb-custom-2 forgets every unpinned entry")
	}
	if _, ok := m.rowAt(launcher.RowTarget(5)); ok {
		t.Error("a row past the end resolves to nothing")
	}
}

func TestClipboardAcceptPastesAndTheAlternateOnlyCopies(t *testing.T) {
	f, ids := newFakeClipboard(t, [2]string{mediatype.Text, "older"}, [2]string{mediatype.PNG, "\x89PNG"})
	m := NewClipboard(f)
	m.Load(bg)
	if _, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionPaste); !ok || !slices.Equal(f.pasted, ids[1:]) || len(f.copied) != 0 {
		t.Fatalf("accept: pasted %v, copied %v, want the image for a paste", f.pasted, f.copied)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(1), launcher.ActivateAlt{}, "").(launcher.ActionClose); !ok || !slices.Equal(f.copied, ids[:1]) || len(f.pasted) != 1 {
		t.Fatalf("alternate accept: copied %v, pasted %v, want the text copied alone", f.copied, f.pasted)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: togglePin}, "").(launcher.ActionReload); !ok || len(f.pasted) != 1 {
		t.Errorf("a pin pasted: %v", f.pasted)
	}
}

func TestClipboardAcceptOfAGoneEntrySaysSoAndPastesNothing(t *testing.T) {
	for name, kind := range map[string]launcher.ActivateKind{"accept": launcher.ActivateDefault{}, "alternate": launcher.ActivateAlt{}} {
		t.Run(name, func(t *testing.T) {
			f, ids := newFakeClipboard(t, [2]string{mediatype.Text, "gone"})
			m := NewClipboard(f)
			m.Load(bg)
			f.history.Remove(ids[0])
			r, ok := m.Activate(bg, launcher.RowTarget(0), kind, "").(launcher.ActionReload)
			if !ok || r.State.Message == nil {
				t.Fatalf("activate = %#v, want the list again with a message", r)
			}
			if text, ok := pango.PlainText(*r.State.Message); !ok || text != shelllocale.T("launcher-clipboard-gone") {
				t.Errorf("message %q", *r.State.Message)
			}
			if len(f.pasted) != 0 || len(f.copied) != 0 {
				t.Errorf("pasted %v, copied %v", f.pasted, f.copied)
			}
		})
	}
}

func TestClipboardKbCustom3TogglesThePin(t *testing.T) {
	f, ids := newFakeClipboard(t, [2]string{mediatype.Text, "keep"}, [2]string{mediatype.Text, "newer"})
	m := NewClipboard(f)
	m.Load(bg)
	r, ok := m.Activate(bg, launcher.RowTarget(1), launcher.ActivateKbCustom{N: 3}, "").(launcher.ActionReload)
	if !ok || r.State.Items[0].Display != "keep" || !r.State.Items[0].Flags.Has(launcher.FlagActive) || r.State.Items[1].Flags.Has(launcher.FlagActive) {
		t.Fatalf("pin = %#v, want the pin first and active", r)
	}
	m.Activate(bg, launcher.RowTarget(1), launcher.ActivateKbCustom{N: 2}, "")
	st := m.Load(bg)
	if len(st.Items) != 1 || st.Items[0].Display != "keep" {
		t.Fatalf("kb-custom-2 took the pin: %#v", st.Items)
	}
	r, _ = m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: 3}, "").(launcher.ActionReload)
	if r.State.Items[0].Flags.Has(launcher.FlagActive) {
		t.Error("kb-custom-3 on a pin did not unpin it")
	}
	f.history.Remove(ids[0])
	if r, _ := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: 3}, "").(launcher.ActionReload); r.State.Message == nil {
		t.Error("a refused pin must say why")
	}
}

// A refused pin is said as its text: what the error holds of markup
// reaches the message row escaped, and nothing is pinned.
func TestClipboardARefusedPinIsSaidInTheLaunchersWords(t *testing.T) {
	logged := logtest.Capture(t)
	f, _ := newFakeClipboard(t, [2]string{mediatype.Text, "keep"})
	f.pinErr = errors.New(`pinning <b>"keep"</b> & the rest failed`)
	m := NewClipboard(f)
	m.Load(bg)
	r, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateKbCustom{N: togglePin}, "").(launcher.ActionReload)
	if !ok || r.State.Message == nil {
		t.Fatalf("a refused pin = %#v, want a reload saying so", r)
	}
	if text, ok := pango.PlainText(*r.State.Message); !ok || text != shelllocale.T("launcher-clipboard-pin-failed") {
		t.Errorf("the message %q reads %q (markup parsed: %v), want the summary without the error", *r.State.Message, text, ok)
	}
	if !strings.Contains(logged.String(), f.pinErr.Error()) {
		t.Errorf("log %q, want the refusal", logged.String())
	}
	if r.State.Items[0].Flags.Has(launcher.FlagActive) {
		t.Error("the refused pin shows as pinned")
	}
}

func TestPinFailureSaysWhatWasRefused(t *testing.T) {
	for _, c := range []struct {
		say  func(error) string
		err  error
		want string
	}{
		{PinFailure, fmt.Errorf("clipboard: pin entry 3: %w", clipboard.ErrPinnedFull), "launcher-clipboard-pinned-full"},
		{PinFailure, fmt.Errorf("clipboard: pin entry 3: %w", clipboard.ErrEntryGone), "launcher-clipboard-gone"},
		{UnpinFailure, fmt.Errorf("clipboard: unpin entry 3: %w", clipboard.ErrEntryGone), "launcher-clipboard-gone"},
		{PinFailure, errors.New("disk full"), "launcher-clipboard-pin-failed"},
		{UnpinFailure, errors.New("disk full"), "launcher-clipboard-unpin-failed"},
	} {
		if got := c.say(c.err); got != shelllocale.T(c.want) {
			t.Errorf("failure of %v = %q, want %s", c.err, got, c.want)
		}
	}
}

func TestKeysListsBindingsReadOnly(t *testing.T) {
	m := NewKeys([]config.LauncherBinding{{Action: "cancel", Keys: "Escape"}})
	st := m.Load(bg)
	if len(st.Items) != 1 || st.Items[0].Display != "kb-cancel: Escape" || !st.Items[0].Flags.Has(launcher.FlagNonselectable) || !st.NoCustom {
		t.Errorf("state = %+v", st)
	}
	if _, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionNothing); !ok || m.AllowsCustom() {
		t.Error("keys is read-only")
	}
}

func TestLysWMWindows(t *testing.T) {
	got := lysWMWindows([]wmipc.Window{
		{ID: 1, AppID: "foot", Title: "a", Workspace: 1},
		{ID: 2, AppID: "firefox", Title: "b", Workspace: 2, Focused: true},
		{ID: 3, AppID: "mpv", Title: "c", Workspace: 2},
	})
	if len(got) != 3 || got[1].ID != "2" || got[1].Class != "firefox" || got[1].Workspace != "2" || !got[1].Focused {
		t.Fatalf("mapped %+v", got)
	}
	if got[1].ToplevelIdentifier != "lys-wm-2" || got[1].HyprlandAddress != 0 {
		t.Errorf("window 2 captures as %q/%#x, want lys-wm's foreign-toplevel identifier", got[1].ToplevelIdentifier, got[1].HyprlandAddress)
	}
	if got[0].OnCurrentWorkspace || !got[2].OnCurrentWorkspace {
		t.Errorf("current workspace: %+v", got)
	}
	if got[2].FocusOrder >= got[0].FocusOrder {
		t.Errorf("the newest window must rank first: %+v", got)
	}
	if none := lysWMWindows([]wmipc.Window{{ID: 1, Workspace: 0}}); none[0].OnCurrentWorkspace {
		t.Errorf("nothing focused means no current workspace, not workspace 0: %+v", none)
	}
}

func TestMangoWindows(t *testing.T) {
	got := mangoWindows([]mango.Client{
		{ID: 7, Title: "a", AppID: "foot", Tags: []uint32{2}, IsFocused: true},
		{ID: 8, Title: "b", AppID: "mpv", Tags: []uint32{3}},
		{ID: 9, Title: "untagged"},
	})
	if got[0].ID != "7" || got[0].Workspace != "2" || !got[0].OnCurrentWorkspace {
		t.Errorf("focused client: %+v", got[0])
	}
	if got[1].OnCurrentWorkspace || got[2].OnCurrentWorkspace || got[2].Workspace != "" {
		t.Errorf("others: %+v", got[1:])
	}
}

func TestCalcModeShowsTheLocalesDigitsAndCopiesThePlainOnes(t *testing.T) {
	for _, c := range []struct {
		locale, shown string
	}{
		{"en-US", "= 1,234.5"},
		{"de", "= 1.234,5"},
		{"fr", "= 1\u202f234,5"},
	} {
		m := newCalcIn(loaderIn(t, c.locale))
		st, changed := m.Query(bg, "2469/2")
		if !changed || len(st.Items) != 1 || st.Items[0].Display != c.shown {
			t.Fatalf("%s state = %+v, want %q", c.locale, st, c.shown)
		}
		if cp, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateDefault{}, "").(launcher.ActionCopy); !ok || cp.Text != "1234.5" {
			t.Errorf("%s accept = %#v, want the plain digits whatever the locale shows", c.locale, cp)
		}
		in, ok := m.Activate(bg, launcher.RowTarget(0), launcher.ActivateAlt{}, "").(launcher.ActionSetInput)
		if !ok || in.Text != "1234.5" {
			t.Fatalf("%s alt accept = %#v, want the plain digits", c.locale, in)
		}
		if v, ok := Eval(in.Text + "*2"); !ok || v != 2469 {
			t.Errorf("%s: the continued %q does not read back, got %v, %v", c.locale, in.Text, v, ok)
		}
	}
}

func TestCalcResultsKeepTenDecimalsShownAndPlain(t *testing.T) {
	de := loaderIn(t, "de")
	for _, c := range []struct {
		v            float64
		plain, shown string
	}{
		{1.0 / 3.0, "0.3333333333", "0,3333333333"},
		{-7, "-7", "-7"},
		{1e15, "1000000000000000", "1.000.000.000.000.000"},
		{0, "0", "0"},
		{2.5, "2.5", "2,5"},
	} {
		if got := FormatResult(c.v); got != c.plain {
			t.Errorf("FormatResult(%v) = %q, want %q", c.v, got, c.plain)
		}
		if got := ShowResult(de, c.v); got != c.shown {
			t.Errorf("de ShowResult(%v) = %q, want %q", c.v, got, c.shown)
		}
	}
}

// testRunConfig is the run mode's defaults over the test's environment:
// its terminal and its search path.
func testRunConfig(t *testing.T) RunConfig {
	cfg := DefaultRunConfig(testSpawner(t), testTerminal())
	cfg.Path = os.Getenv("PATH")
	return cfg
}

// testTerminal finds the terminal in the test's environment.
func testTerminal() launcher.TerminalFinder { return launcher.FindTerminal("", os.Getenv) }

func testSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	sp := spawn.New()
	t.Cleanup(sp.Settle)
	return sp
}

func TestTheFileBrowserAndSSHReadTheHomeTheyAreGivenNotTheEnvironment(t *testing.T) {
	given := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	if err := os.MkdirAll(filepath.Join(given, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(given, ".ssh", "config"), []byte("Host given-box\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := NewFileBrowser(DefaultFileBrowserConfig(testSpawner(t), given, testTerminal()), systemResolver).Load(bg).Prompt; got != "~" {
		t.Errorf("the file browser starts at %q, want the given home", got)
	}
	ssh := DefaultSSHConfig(testSpawner(t), given, testTerminal())
	ssh.ParseKnownHosts = false
	items := NewSSH(ssh, nil).Load(bg).Items
	if len(items) != 1 || items[0].Display != "given-box" {
		t.Errorf("ssh lists %v, want the given home's host", items)
	}
}

func TestTheRunModeListsTheSearchPathItIsGivenNotTheEnvironments(t *testing.T) {
	launchertest.OnlyOnPath(t, "fromenv")
	given := t.TempDir()
	fdtest.WriteExecutable(t, filepath.Join(given, "given"), []byte("#!/bin/sh\n"))
	cfg := DefaultRunConfig(testSpawner(t), testTerminal())
	cfg.Path = given
	r := NewRun(cfg, nil)
	r.Load(bg)
	if !slices.Equal(r.commands, []string{"given"}) {
		t.Errorf("the run mode lists %v, want only the given path's program", r.commands)
	}
}

func TestEveryClipboardKindHasAnIconALabelAndAPreview(t *testing.T) {
	for k := clipboard.KindText; k <= clipboard.KindOther; k++ {
		v := kindViews[k]
		if v.icon == "" || v.label == nil || v.preview == nil {
			t.Errorf("clipboard kind %v has no full view: %+v", k, v)
		}
	}
	if len(kindViews) != int(clipboard.KindOther)+1 {
		t.Errorf("%d kind views for %d kinds", len(kindViews), clipboard.KindOther+1)
	}
}
