package settings

import (
	"cmp"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/glibclocale"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/lib/xkb/registry"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/spell"
)

type choice struct {
	value, label, group string
	// pinned keeps a row for the choice in a list of choices, whether
	// the list holds it or not.
	pinned bool
}

type lister func() []choice

type host struct {
	root     string
	env      xdg.Env
	environ  func() []string
	locales  glibclocale.Source
	files    hostFiles
	lookPath func(program string) (string, error)
	uid      uint32
}

func osHost() host {
	return host{root: "/", env: xdg.OS, environ: os.Environ, locales: glibclocale.System(xdg.OS), files: osFiles{}, lookPath: exec.LookPath, uid: intconv.Must[uint32](os.Getuid())}
}

// entryLocales are the locales desktop entries' names are read for,
// most specific first, as the host's environment asks.
func (h host) entryLocales() []string { return libi18n.LocalesOf(libi18n.Languages(h.env)) }

var errNoConfigHome = errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path")

func (h host) configHome() (string, error) {
	dir, ok := h.env.ConfigHome()
	if !ok {
		return "", errNoConfigHome
	}
	return dir, nil
}

func (h host) path(parts ...string) string {
	return filepath.Join(append([]string{h.root}, parts...)...)
}

func sortedChoices(out []choice) []choice {
	slices.SortFunc(out, func(a, b choice) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(strings.ToLower(a.label), strings.ToLower(b.label)), cmp.Compare(a.value, b.value))
	})
	return slices.CompactFunc(out, func(a, b choice) bool { return a.value == b.value && a.group == b.group })
}

func (h host) readTrimmed(path string) string {
	data, err := h.files.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (h host) entries(dir string) []fs.DirEntry {
	out, err := h.files.ReadDir(dir)
	if err != nil {
		return nil
	}
	return out
}

func (h host) outputs() []choice {
	var out []choice
	for _, e := range h.entries(h.path(kernfs.Classes, kernfs.DRM)) {
		card, connector, ok := strings.Cut(e.Name(), "-")
		if !ok || !strings.HasPrefix(card, "card") {
			continue
		}
		if h.readTrimmed(h.path(kernfs.Classes, kernfs.DRM, e.Name(), "status")) == "connected" {
			out = append(out, choice{value: connector, label: connector})
		}
	}
	return sortedChoices(out)
}

func (h host) drmDevices() []choice {
	var out []choice
	for _, e := range h.entries(h.path("dev", "dri")) {
		name := e.Name()
		if !strings.HasPrefix(name, "card") {
			continue
		}
		label := name
		if driver, err := h.files.Readlink(h.path(kernfs.Classes, kernfs.DRM, name, "device", "driver")); err == nil {
			label = name + " (" + filepath.Base(driver) + ")"
		}
		out = append(out, choice{value: name, label: label})
	}
	return sortedChoices(out)
}

func (h host) interfaces() []choice {
	var out []choice
	for _, e := range h.entries(h.path(kernfs.Classes, kernfs.Net)) {
		if e.Name() == "lo" {
			continue
		}
		state := h.readTrimmed(h.path(kernfs.Classes, kernfs.Net, e.Name(), "operstate"))
		out = append(out, choice{value: e.Name(), label: e.Name(), group: interfaceState(state)})
	}
	return sortedChoices(out)
}

func interfaceState(operstate string) string {
	t := locale.T()
	switch operstate {
	case "up":
		return t.Get("settings-interface-up")
	case "down", "lowerlayerdown", "dormant":
		return t.Get("settings-interface-down")
	}
	return t.Get("settings-interface-unknown")
}

func sensorReading(label, millidegrees string) string {
	m, err := strconv.ParseInt(millidegrees, 10, 64)
	if err != nil {
		return label
	}
	return locale.T().Get("settings-sensor-reading", i18n.Str("sensor", label), i18n.Int("celsius", (m+500)/1000))
}

func (h host) sensors() []choice {
	var out []choice
	base := h.path(kernfs.Classes, kernfs.HWMon)
	for _, chip := range h.entries(base) {
		dir := filepath.Join(base, chip.Name())
		name := h.readTrimmed(filepath.Join(dir, "name"))
		for _, e := range h.entries(dir) {
			sensor, ok := strings.CutSuffix(e.Name(), "_input")
			if !ok || !strings.HasPrefix(sensor, "temp") {
				continue
			}
			label := cmp.Or(h.readTrimmed(filepath.Join(dir, sensor+"_label")), sensor)
			out = append(out, choice{value: label, label: sensorReading(label, h.readTrimmed(filepath.Join(dir, e.Name()))), group: name})
		}
	}
	return sortedChoices(out)
}

func (h host) pamServices() []choice {
	var out []choice
	for _, e := range h.entries(h.path("etc", "pam.d")) {
		if !e.IsDir() {
			out = append(out, choice{value: e.Name(), label: e.Name()})
		}
	}
	return sortedChoices(out)
}

func (h host) iniValue(path, section, key string) string {
	data, err := h.files.ReadFile(path)
	if err != nil {
		return ""
	}
	in := false
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			in = line == "["+section+"]"
			continue
		}
		if k, v, ok := strings.Cut(line, "="); in && ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (h host) themes(holds func(theme, index string) bool) []choice {
	var out []choice
	for _, dir := range xcursor.SearchPath(h.env) {
		for _, e := range h.entries(dir) {
			theme := filepath.Join(dir, e.Name())
			index := filepath.Join(theme, "index.theme")
			if !holds(theme, index) {
				continue
			}
			label := cmp.Or(h.iniValue(index, "Icon Theme", "Name"), e.Name())
			out = append(out, choice{value: e.Name(), label: label})
		}
	}
	return sortedChoices(out)
}

func (h host) iconThemes() []choice { return h.themes(h.holdsIcons) }

func (h host) cursorThemes() []choice { return h.themes(h.holdsCursors) }

func (h host) holdsIcons(_, index string) bool {
	return h.iniValue(index, "Icon Theme", "Directories") != ""
}

func (h host) holdsCursors(theme, _ string) bool {
	info, err := h.files.Stat(filepath.Join(theme, "cursors"))
	return err == nil && info.IsDir()
}

func (h host) programs() []choice {
	var out []choice
	for _, dir := range filepath.SplitList(h.env("PATH")) {
		for _, e := range h.entries(dir) {
			info, err := h.files.Stat(filepath.Join(dir, e.Name()))
			if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0 {
				out = append(out, choice{value: e.Name(), label: e.Name()})
			}
		}
	}
	return sortedChoices(out)
}

const monitorCategory = "Monitor"

func (h host) appsIn(category string) []choice {
	return h.apps(func(entry string) bool { return slices.Contains(h.desktopEntryCategories(entry), category) })
}

// systemMonitors are the apps showing the system's load that open a
// window: one run in a terminal cannot open from a click on the bar.
func (h host) systemMonitors() []choice {
	return h.apps(func(entry string) bool {
		return slices.Contains(h.desktopEntryCategories(entry), monitorCategory) && h.iniValue(entry, "Desktop Entry", "Terminal") != "true"
	})
}

func (h host) desktopEntryCategories(entry string) []string {
	return strings.Split(h.iniValue(entry, "Desktop Entry", "Categories"), ";")
}

// apps are the installed desktop entries keep keeps, by the program
// they run.
func (h host) apps(keep func(entry string) bool) []choice {
	var out []choice
	for _, data := range h.env.DataSearchPath() {
		dir := filepath.Join(data, "applications")
		for _, e := range h.entries(dir) {
			if !strings.HasSuffix(e.Name(), ".desktop") {
				continue
			}
			entry := filepath.Join(dir, e.Name())
			if !keep(entry) {
				continue
			}
			program, ok := execProgram(h.iniValue(entry, "Desktop Entry", "Exec"))
			if !ok {
				continue
			}
			out = append(out, choice{value: program, label: cmp.Or(h.iniValue(entry, "Desktop Entry", "Name"), program)})
		}
	}
	return sortedChoices(out)
}

func execProgram(exec string) (string, bool) {
	fields := strings.Fields(exec)
	if len(fields) == 0 {
		return "", false
	}
	return filepath.Base(fields[0]), true
}

const terminalCategory = "TerminalEmulator"

func (h host) browsers() []choice { return h.appsIn("WebBrowser") }

func (h host) fileManagers() []choice { return h.appsIn("FileManager") }

// listSpellDictionaries lists the installed Hunspell dictionaries.
const listSpellDictionaries = "spell-dictionary"

// spellDictionaries are the Hunspell dictionaries installed where the
// launcher's spelling looks; a folder that cannot be read is said in the
// log and left out.
func (h host) spellDictionaries() []choice {
	installed, err := spell.List(spell.SearchDirs(h.env))
	if err != nil {
		log.Printf("settings: spelling dictionaries: %v", err)
	}
	out := make([]choice, len(installed))
	for i, d := range installed {
		out[i] = choice{value: d.Name, label: d.Name}
	}
	return out
}

var sshClientNames = []string{"ssh", "mosh", "autossh", "et", "dbclient", "tsh"}

func (h host) sshClients() []choice {
	return slices.DeleteFunc(h.programs(), func(c choice) bool { return !slices.Contains(sshClientNames, c.value) })
}

var keymapDirs = [][]string{
	{"usr", "share", "keymaps"},
	{"usr", "share", "kbd", "keymaps"},
	{"usr", "lib", "kbd", "keymaps"},
	{"run", "current-system", "sw", "share", "keymaps"},
}

var keymapExtensions = []string{".map", ".map.gz", ".map.bz2", ".map.xz", ".map.zst"}

func keymapName(file string) (string, bool) {
	for _, ext := range keymapExtensions {
		if name, ok := strings.CutSuffix(file, ext); ok {
			return name, true
		}
	}
	return "", false
}

func (h host) consoleKeymaps() []choice {
	var out []choice
	seen := map[string]bool{}
	for _, parts := range keymapDirs {
		root := h.path(parts...)
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					log.Printf("settings: list the keymaps: %v", err)
				}
				return nil
			}
			if d.IsDir() && d.Name() == "include" {
				return filepath.SkipDir
			}
			name, ok := keymapName(d.Name())
			if d.IsDir() || !ok || seen[name] {
				return nil
			}
			seen[name] = true
			out = append(out, choice{value: name, label: name, group: filepath.Base(filepath.Dir(path))})
			return nil
		})
		if err != nil {
			log.Printf("settings: list the keymaps in %s: %v", root, err)
		}
	}
	return sortedChoices(out)
}

type xkbLists struct {
	layouts, variants, options, models, rules []choice
}

func (h host) xkb() xkbLists {
	var out xkbLists
	seen := map[string]bool{}
	for _, dir := range xkb.NewContext(h.env, xkb.OSFiles{}).IncludePaths() {
		for _, e := range h.entries(filepath.Join(dir, "rules")) {
			name, ok := strings.CutSuffix(e.Name(), ".xml")
			if ok && !strings.HasSuffix(name, ".extras") && !seen[name] {
				seen[name] = true
				out.rules = append(out.rules, choice{value: name, label: name})
			}
		}
	}
	reg, err := registry.NewContext(h.env, xkb.OSFiles{}, 0)
	if err != nil || reg.ParseDefaultRuleset() != nil {
		out.rules = sortedChoices(out.rules)
		return out
	}
	for _, m := range reg.Models() {
		out.models = append(out.models, choice{value: m.Name, label: cmp.Or(m.Description, m.Name)})
	}
	for _, l := range reg.Layouts() {
		if l.Variant == "" {
			out.layouts = append(out.layouts, choice{value: l.Name, label: cmp.Or(l.Description, l.Name)})
			continue
		}
		out.variants = append(out.variants, choice{value: l.Variant, label: cmp.Or(l.Description, l.Variant), group: l.Name})
	}
	for _, g := range reg.OptionGroups() {
		for _, o := range g.Options {
			out.options = append(out.options, choice{value: o.Name, label: cmp.Or(o.Description, o.Name), group: cmp.Or(g.Description, g.Name)})
		}
	}
	out.layouts, out.variants, out.options = sortedChoices(out.layouts), sortedChoices(out.variants), sortedChoices(out.options)
	out.models, out.rules = sortedChoices(out.models), sortedChoices(out.rules)
	return out
}

var soundExtensions = []string{".oga", ".ogg", ".wav"}

// speakerTestPrefix starts the names of the sounds that a theme has to test each
// speaker with, which tell nobody of anything.
const speakerTestPrefix = "audio-channel-"

func (h host) soundNames() []choice {
	var out []choice
	for _, data := range h.env.DataSearchPath() {
		themes := filepath.Join(data, "sounds")
		for _, theme := range h.entries(themes) {
			for _, e := range h.entries(filepath.Join(themes, theme.Name(), "stereo")) {
				ext := filepath.Ext(e.Name())
				name := strings.TrimSuffix(e.Name(), ext)
				if slices.Contains(soundExtensions, ext) && !strings.HasPrefix(name, speakerTestPrefix) {
					out = append(out, choice{value: name, label: soundLabel(name)})
				}
			}
		}
	}
	return sortedChoices(out)
}
