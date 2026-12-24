package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/modes"
)

// browserTab is one open tab: its page now, the window it is in by the
// session's own numbering, and whether it is that window's selected tab.
type browserTab struct {
	page     browserPage
	window   int
	selected bool
}

// sessionMaxBytes bounds a session file read: one past it is not a
// browser's own.
const sessionMaxBytes = 64 << 20

// firefoxSession is where a running Firefox profile keeps its session.
var firefoxSession = filepath.Join("sessionstore-backups", "recovery.jsonlz4")

// chromiumSessions is the directory of a Chromium profile's session
// files, each "Session_" and the time it was started; chromiumLegacy is
// the one file older versions wrote.
const (
	chromiumSessions      = "Sessions"
	chromiumSessionPrefix = "Session_"
	chromiumLegacy        = "Current Session"
)

// firefoxSessionFile is a Firefox profile's session file.
func firefoxSessionFile(profile string) (string, error) {
	return filepath.Join(profile, firefoxSession), nil
}

// chromiumSessionFile is a Chromium profile's session file now written:
// the newest of its Sessions directory, else the legacy one.
func chromiumSessionFile(profile string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(profile, chromiumSessions))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	newest, newestAt := "", int64(-1)
	for _, e := range entries {
		at, err := strconv.ParseInt(strings.TrimPrefix(e.Name(), chromiumSessionPrefix), 10, 64)
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), chromiumSessionPrefix) || err != nil || at <= newestAt {
			continue
		}
		newest, newestAt = e.Name(), at
	}
	if newest != "" {
		return filepath.Join(profile, chromiumSessions, newest), nil
	}
	return filepath.Join(profile, chromiumLegacy), nil
}

// firefoxSessionJSON is what a Firefox session holds of its windows'
// tabs: each tab's history, the 1-based index of its current entry, and
// each window's 1-based selected tab.
type firefoxSessionJSON struct {
	Windows []struct {
		Selected int `json:"selected"`
		Tabs     []struct {
			Index   int `json:"index"`
			Entries []struct {
				URL   string `json:"url"`
				Title string `json:"title"`
			} `json:"entries"`
		} `json:"tabs"`
	} `json:"windows"`
}

// parseFirefoxSession is the open tabs of a Firefox recovery.jsonlz4.
func parseFirefoxSession(raw []byte) ([]browserTab, error) {
	data, err := decodeMozLz4(raw)
	if err != nil {
		return nil, err
	}
	var session firefoxSessionJSON
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("a Firefox session: %w", err)
	}
	var tabs []browserTab
	for w, win := range session.Windows {
		for t, tab := range win.Tabs {
			if tab.Index < 1 || tab.Index > len(tab.Entries) {
				continue
			}
			e := tab.Entries[tab.Index-1]
			tabs = append(tabs, browserTab{page: browserPage{url: e.URL, title: e.Title}, window: w, selected: t+1 == win.Selected})
		}
	}
	return tabs, nil
}

// sessionRead is a session file's tabs as last read.
type sessionRead struct {
	stamp fileStamp
	tabs  []browserTab
}

// tabsAt is the open tabs of the session file at path, read again only
// once it changed; no file is no tabs.
func (b *BrowserIndex) tabsAt(path string, parse func([]byte) ([]browserTab, error)) ([]browserTab, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stamp := fileStamp{size: info.Size(), modTime: info.ModTime()}
	b.sessionsMu.Lock()
	last, ok := b.sessions[path]
	b.sessionsMu.Unlock()
	if ok && last.stamp == stamp {
		return last.tabs, nil
	}
	if info.Size() > sessionMaxBytes {
		return nil, fmt.Errorf("%s holds %d bytes, more than a session's %d", path, info.Size(), sessionMaxBytes)
	}
	raw, err := os.ReadFile(path) //nolint:gosec // a browser's own session, found under its profile directory
	if err != nil {
		return nil, err
	}
	tabs, err := parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	b.sessionsMu.Lock()
	b.sessions[path] = sessionRead{stamp: stamp, tabs: tabs}
	b.sessionsMu.Unlock()
	return tabs, nil
}

// openTab is a tab and where it is open: the browser's root and the
// session file it was read from.
type openTab struct {
	browserTab
	root    browserRoot
	session string
}

// openTabs is the tabs of every profile of the browsers running reports
// running. A profile whose session cannot be read is logged and left out.
func (b *BrowserIndex) openTabs(running func(class string) bool) []openTab {
	var out []openTab
	for _, root := range b.roots {
		if !running(root.class) {
			continue
		}
		dirs, err := profileDirs(root.dir)
		if err != nil {
			log.Printf("launcher: listing browser profiles in %s: %v", root.dir, err)
			continue
		}
		for _, dir := range dirs {
			path, err := root.format.session(dir)
			if err == nil {
				var tabs []browserTab
				if tabs, err = b.tabsAt(path, root.format.tabs); err == nil {
					for _, t := range tabs {
						if isWebURL(t.page.url) {
							out = append(out, openTab{browserTab: t, root: root, session: path})
						}
					}
					continue
				}
			}
			log.Printf("launcher: the open tabs of browser profile %s: %v", dir, err)
		}
	}
	return out
}

// browserWindows are the windows of the app id class among list, most
// recently focused first.
func browserWindows(list []modes.WindowInfo, class string) []modes.WindowInfo {
	var out []modes.WindowInfo
	for _, w := range list {
		if strings.HasPrefix(strings.ToLower(w.Class), class) {
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(a, b modes.WindowInfo) int { return int(a.FocusOrder - b.FocusOrder) })
	return out
}

var iconTab launcher.Icon = launcher.IconName(symbolic.AppWindow)

// BrowserTabs offers the open tabs of the browsers with a window open,
// from two typed letters, read from their session files: Enter shows the
// browser window holding the tab and copies its URL, as no browser lets
// another program switch its tabs; Copy URL, Copy as Markdown Link and
// Open in Another Browser.
type BrowserTabs struct {
	env     Env
	index   *BrowserIndex
	windows modes.WindowBackend
}

// NewBrowserTabs offers the tabs index reads, the browsers' windows
// found through windows.
func NewBrowserTabs(env Env, index *BrowserIndex, windows modes.WindowBackend) *BrowserTabs {
	return &BrowserTabs{env: env, index: index, windows: windows}
}

// Spec implements Provider.
func (*BrowserTabs) Spec() Spec { return Spec{Section: SectionTabs, MinQuery: 2} }

// Load implements Loader: a browser without a window lists no tabs.
func (b *BrowserTabs) Load(ctx context.Context, publish func([]Entry)) {
	list, err := b.windows.List(ctx)
	if err != nil {
		logRead(ctx, "the windows", err)
		return
	}
	tabs := b.index.openTabs(func(class string) bool { return len(browserWindows(list, class)) > 0 })
	var icons map[string]string
	if pages := b.index.merged.Load(); pages != nil {
		icons = pages.icons
	}
	entries := make([]Entry, len(tabs))
	for i, t := range tabs {
		icon := iconTab
		if path, ok := icons[pageHost(t.page.url)]; ok {
			icon = launcher.IconFile(path)
		}
		entries[i] = Entry{
			ID: fmt.Sprintf("tab:%s:%d:%d", t.session, t.window, i), Learn: browserRowLearn + t.page.url,
			Title: pageTitle(t.page), Subtitle: displayURL(t.page.url), Keywords: "tab " + t.root.class, Icon: icon, Data: t,
		}
	}
	publish(entries)
}

// Actions implements Provider.
func (b *BrowserTabs) Actions(e Entry) []Action {
	t, ok := e.Data.(openTab)
	if !ok {
		return nil
	}
	show := shelllocale.T("launcher-action-show-tab")
	actions := []Action{
		{Title: show, Icon: symbolic.AppWindow, Run: func(ctx context.Context) Outcome { return b.show(ctx, show, t) }},
		copyAction(shelllocale.T("launcher-action-copy-url"), t.page.url),
		copyAction(shelllocale.T("launcher-action-copy-markdown-link"), markdownLink(pageTitle(t.page), t.page.url)),
	}
	if b.env.URLAppsBesides != nil {
		other := shelllocale.T("launcher-action-open-other-browser")
		actions = append(actions, Action{Title: other, Icon: symbolic.Open, Run: func(context.Context) Outcome {
			apps, err := b.env.URLAppsBesides(t.page.url, t.root.class)
			if err != nil {
				return failed(other, err)
			}
			return appsLevel(other, pageTitle(t.page), apps, func() Outcome { return nil })
		}})
	}
	return actions
}

// show focuses the window of t's browser that holds it, the one showing
// it when its title says so, and copies its URL. A tab closed since,
// or a browser without a window now, says so.
func (b *BrowserTabs) show(ctx context.Context, title string, t openTab) Outcome {
	tabs, err := b.index.tabsAt(t.session, t.root.format.tabs)
	if err != nil {
		return failed(title, err)
	}
	if !slices.ContainsFunc(tabs, func(o browserTab) bool { return o.page.url == t.page.url }) {
		return Failed{Summary: shelllocale.T("launcher-tab-gone", i18n.Str("tab", pageTitle(t.page))), Err: errors.New("the tab is no longer in its browser's session")}
	}
	list, err := b.windows.List(ctx)
	if err != nil {
		return failed(title, err)
	}
	windows := browserWindows(list, t.root.class)
	if len(windows) == 0 {
		return Failed{Summary: shelllocale.T("launcher-tab-browser-gone", i18n.Str("tab", pageTitle(t.page))), Err: errors.New("the browser has no window open")}
	}
	win := windows[0]
	if i := slices.IndexFunc(windows, func(w modes.WindowInfo) bool { return t.page.title != "" && strings.Contains(w.Title, t.page.title) }); i >= 0 {
		win = windows[i]
	}
	if err := b.windows.Focus(ctx, win.ID); err != nil {
		return failed(title, err)
	}
	return Copy{Text: t.page.url}
}

// markdownLink is a Markdown link to url titled title, its brackets
// escaped.
func markdownLink(title, url string) string {
	return "[" + markdownTitle.Replace(title) + "](" + strings.ReplaceAll(url, ")", "%29") + ")"
}

var markdownTitle = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)
