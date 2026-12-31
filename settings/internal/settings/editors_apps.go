package settings

import (
	"cmp"
	"fmt"
	"hash/maphash"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	appIconPx = 16
)

// appIconRow is a dropdown row's theme icon at the app icon size, every
// such row's icon sizing alike.
func appIconRow(icon string) widget.DropdownIcon {
	return widget.NewDropdownIcon("app-icon", func() widget.Widget { return widget.NewThemeIcon(icon, widget.Current().Px(appIconPx)) })
}

// dropdownIcons are the icons of a dropdown's rows by what each shows: rows
// that show the same hold the same icon, which tells them alike.
type dropdownIcons[K comparable] struct {
	build func(K) widget.DropdownIcon
	made  map[K]widget.DropdownIcon
}

func newDropdownIcons[K comparable](build func(K) widget.DropdownIcon) *dropdownIcons[K] {
	return &dropdownIcons[K]{build: build, made: map[K]widget.DropdownIcon{}}
}

func (d *dropdownIcons[K]) of(shows K) widget.DropdownIcon {
	icon, ok := d.made[shows]
	if !ok {
		icon = d.build(shows)
		d.made[shows] = icon
	}
	return icon
}

type installedApps struct {
	byID  map[string]desktopentry.App
	shown []desktopentry.App
}

func scanInstalled(scan appScanner, dirs, locales, desktops []string) installedApps {
	all := scan(dirs, locales)
	ix := installedApps{byID: make(map[string]desktopentry.App, len(all))}
	for _, a := range all {
		ix.byID[a.AppID()] = a
		if a.ShouldShow(desktops) {
			ix.shown = append(ix.shown, a)
		}
	}
	slices.SortFunc(ix.shown, byDisplayName)
	return ix
}

// withInstalledApps hands the installed apps to use on the loop: those
// scanned last while the application directories stand as they did, else
// scanned anew off the loop.
func (k *kit) withInstalledApps(use func(installedApps)) {
	dirs := desktopentry.ApplicationDirs(k.env)
	c := k.installedApps()
	async(k, func() installedApps { return c.get(dirs) }, use)
}

// installedApps is the window's one cache of the installed apps, which
// every editor listing them reads.
func (k *kit) installedApps() *installedCache {
	if k.installed == nil {
		k.installed = &installedCache{scan: k.scanApps, files: k.host.files, locales: k.host.entryLocales(), desktops: desktopentry.CurrentDesktops(k.env)}
	}
	return k.installed
}

// installedCache is the installed apps last scanned, their names read
// for locales, the application directories' state they were scanned at,
// and how many scans it ran.
type installedCache struct {
	scan     appScanner
	files    hostFiles
	locales  []string
	desktops []string
	mu       sync.Mutex
	stamp    []dirStamp
	apps     installedApps
	ok       bool
	scans    int
}

// dirStamp is a directory's entries' names and its last change, or that
// it is missing: an app installed or removed changes it, even within a
// tick of the clock its times keep.
type dirStamp struct {
	exists bool
	names  uint64
	mod    time.Time
}

// get is the installed apps under dirs, scanned again only when a
// directory's stamp moved.
func (c *installedCache) get(dirs []string) installedApps {
	stamp := stampDirs(c.files, dirs)
	c.mu.Lock()
	if c.ok && slices.Equal(c.stamp, stamp) {
		apps := c.apps
		c.mu.Unlock()
		return apps
	}
	c.mu.Unlock()
	apps := scanInstalled(c.scan, dirs, c.locales, c.desktops)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stamp, c.apps, c.ok = stamp, apps, true
	c.scans++
	return apps
}

var dirStampSeed = maphash.MakeSeed()

func stampDirs(files hostFiles, dirs []string) []dirStamp {
	out := make([]dirStamp, len(dirs))
	var h maphash.Hash
	h.SetSeed(dirStampSeed)
	for i, dir := range dirs {
		info, err := files.Stat(dir)
		if err != nil {
			continue
		}
		entries, err := files.ReadDir(dir)
		if err != nil {
			continue
		}
		h.Reset()
		for _, e := range entries {
			_, _ = h.WriteString(e.Name())
			_ = h.WriteByte(0)
		}
		out[i] = dirStamp{exists: true, names: h.Sum64(), mod: info.ModTime()}
	}
	return out
}

func isTerminal(a desktopentry.App) bool {
	return slices.Contains(strings.Split(a.Categories(), ";"), terminalCategory)
}

func byDisplayName(a, b desktopentry.App) int {
	return cmp.Or(cmp.Compare(strings.ToLower(a.DisplayName()), strings.ToLower(b.DisplayName())), cmp.Compare(a.ID, b.ID))
}

func appFace(k *kit, icon, name, tooltip string) *widget.Box {
	row := gapBox(widget.Row)
	row.SetTooltip(tooltip)
	row.AppendAligned(widget.NewThemeIcon(cmp.Or(icon, symbolic.NoApp), k.px(appIconPx)), false, widget.AlignCenter)
	label := k.label(name)
	label.SetEllipsize(widget.EllipsizeEnd)
	row.AppendAligned(label, true, widget.AlignCenter)
	return row
}

func installedFace(k *kit, a desktopentry.App) *widget.Box {
	return appFace(k, a.Icon(), cmp.Or(a.DisplayName(), a.AppID()), a.AppID())
}

// openAppPicker opens the picker of apps under anchor, saying no app is
// installed when there is none to pick.
func openAppPicker(k *kit, anchor widget.Widget, apps []desktopentry.App, onPick func(desktopentry.App)) *searchPicker {
	ids := make([]string, len(apps))
	byID := make(map[string]desktopentry.App, len(apps))
	for i, a := range apps {
		ids[i] = a.ID
		byID[a.ID] = a
	}
	return openSearchPicker(k, anchor, ids, pickerSpec{
		class: "choice-popover", placeholder: "settings-choice-search", maxH: choiceListPx, empty: "settings-apps-none-installed",
		row:  func(k *kit, id string) widget.Widget { return installedFace(k, byID[id]) },
		text: func(id string) string { return byID[id].DisplayName() + "\n" + byID[id].AppID() },
	}, func(id string) { onPick(byID[id]) })
}

func appCommand(a desktopentry.App) (string, error) {
	argv, err := a.ExpandExec(a.Exec())
	if err != nil {
		return "", fmt.Errorf("the command of %s: %w", a.ID, err)
	}
	words := make([]string, len(argv))
	for i, w := range argv {
		if words[i], err = shlex.Quote(w); err != nil {
			return "", fmt.Errorf("the command of %s: %w", a.ID, err)
		}
	}
	return strings.Join(words, " "), nil
}

// appCommands are the installed apps a launcher shows as choices: each
// app's command, named by the app.
func (k *kit) appCommands() []choice {
	shown := k.installedApps().get(desktopentry.ApplicationDirs(k.env)).shown
	out := make([]choice, 0, len(shown))
	for _, a := range shown {
		cmd, err := appCommand(a)
		if err != nil {
			log.Printf("settings: %v", err)
			continue
		}
		out = append(out, choice{value: cmd, label: a.DisplayName()})
	}
	return out
}

func (k *kit) appCommandButton(pick func(string)) *widget.Button {
	var b *widget.Button
	b = k.pickerIconButton(symbolic.AppWindow, "settings-command-app", func() {
		if k.pickers == nil {
			return
		}
		k.withInstalledApps(func(ix installedApps) {
			openAppPicker(k, b, ix.shown, func(a desktopentry.App) {
				cmd, err := appCommand(a)
				if err != nil {
					log.Printf("settings: %v", err)
					return
				}
				pick(cmd)
			})
		})
	})
	return b
}
