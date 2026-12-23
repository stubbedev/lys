package opener

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/xdg"
)

// Resolver is the one answer, for every lys component and lys's portal
// backend, to which installed app opens a mimetype: the XDG mime-apps
// spec over the mimeapps.list files and the apps' MimeType lists, read
// once, every type and every listed type with its alias resolved.
type Resolver struct {
	mime *mime.Database
	apps []desktopentry.App
	byID map[string]int
	// rank is each app's level: the index of the level holding its
	// applications directory, len(levels) for one outside the search
	// path.
	rank []int
	// declared is, by type, the apps whose MimeType lists it, in apps'
	// order.
	declared map[string][]int
	levels   []level
}

// level is one directory of the mimeapps.list search path: the
// defaults its desktop-specific lists then its mimeapps.list name, and
// the associations its mimeapps.list adds and removes, each by type.
// Only mimeapps.list adds or removes, as the spec has it.
type level struct {
	dir                      string
	defaults, added, removed map[string][]string
}

// NewResolver resolves over apps (desktopentry.AllApps of the
// application directories) and the mimeapps.list files env's XDG
// directories and $XDG_CURRENT_DESKTOP name now.
func NewResolver(env xdg.Env, db *mime.Database, apps []desktopentry.App) Resolver {
	r := Resolver{
		mime:     db,
		apps:     apps,
		byID:     make(map[string]int, len(apps)),
		rank:     make([]int, len(apps)),
		declared: map[string][]int{},
		levels:   readLevels(env, db),
	}
	for i, a := range apps {
		if _, dup := r.byID[a.ID]; !dup {
			r.byID[a.ID] = i
		}
		r.rank[i] = r.levelOf(a.Path)
		for _, t := range a.MimeTypes() {
			t = db.Canonical(t)
			if !slices.Contains(r.declared[t], i) {
				r.declared[t] = append(r.declared[t], i)
			}
		}
	}
	return r
}

// Scan is the resolver over the mimetype database db, env's installed
// apps, their names read for the locales env asks for, and its
// mimeapps.list files as they are now, read on the caller's goroutine:
// for a process that resolves once, or a test. A process that resolves
// again, or on a UI loop, reads an Index.
func Scan(env xdg.Env, db *mime.Database) Resolver { return scan(env, db).resolver }

// built is one scan: its resolver, and the programs it asked for.
type built struct {
	resolver Resolver
	programs desktopentry.Programs
}

func scan(env xdg.Env, db *mime.Database) built {
	entries := desktopentry.Installed(desktopentry.ApplicationDirs(env), i18n.LocalesOf(i18n.Languages(env)))
	return built{resolver: NewResolver(env, db, entries.Apps), programs: entries.Programs}
}

// readLevels reads the search path's lists, highest priority first:
// each directory of $XDG_CONFIG_HOME and $XDG_CONFIG_DIRS, then each
// applications directory of $XDG_DATA_HOME and $XDG_DATA_DIRS; in each
// the current desktops' $desktop-mimeapps.list before mimeapps.list,
// all of env's.
func readLevels(env xdg.Env, db *mime.Database) []level {
	desktops := desktopentry.CurrentDesktops(env)
	dirs := slices.Concat(env.ConfigSearchPath(), desktopentry.ApplicationDirs(env))
	levels := make([]level, len(dirs))
	for i, dir := range dirs {
		l := level{dir: dir, defaults: map[string][]string{}, added: map[string][]string{}, removed: map[string][]string{}}
		for _, desktop := range desktops {
			if kf, ok := readList(filepath.Join(dir, strings.ToLower(desktop)+"-"+desktopentry.MimeAppsList)); ok {
				addGroup(l.defaults, db, kf, desktopentry.DefaultApplications)
			}
		}
		if kf, ok := readList(filepath.Join(dir, desktopentry.MimeAppsList)); ok {
			addGroup(l.defaults, db, kf, desktopentry.DefaultApplications)
			addGroup(l.added, db, kf, desktopentry.AddedAssociations)
			addGroup(l.removed, db, kf, desktopentry.RemovedAssociations)
		}
		levels[i] = l
	}
	return levels
}

// readList reads one list; one that is absent is no list, and one that
// cannot be read is logged and skipped, so a broken system list keeps
// no file from opening.
func readList(path string) (*desktopentry.KeyFile, bool) {
	kf, err := desktopentry.LoadKeyFile(path, nil)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false
	case err != nil:
		log.Printf("opener: skipping %s: %v", path, err)
		return nil, false
	}
	return kf, true
}

// addGroup appends the desktop ids group lists for each type to into,
// under the type with its alias resolved.
func addGroup(into map[string][]string, db *mime.Database, kf *desktopentry.KeyFile, group string) {
	for _, key := range kf.Keys(group) {
		t := db.Canonical(key)
		into[t] = append(into[t], kf.List(group, key)...)
	}
}

// levelOf is the level of the applications directory holding path.
func (r Resolver) levelOf(path string) int {
	for i, l := range r.levels {
		if strings.HasPrefix(path, l.dir+string(filepath.Separator)) {
			return i
		}
	}
	return len(r.levels)
}

// associate appends to into the apps associated with t that are not
// in it yet, by the spec's lookup: level by level, the level's added
// associations unless blocked, then its removals blocked, then the apps
// its directory installs that declare t, unless blocked. An addition or
// a removal reaches only an app of its own level or a lower one.
// blocked carries over from the more specific types already looked up.
func (r Resolver) associate(t string, blocked map[string]bool, into []int) []int {
	add := func(i int) {
		if !blocked[r.apps[i].ID] && !slices.Contains(into, i) {
			into = append(into, i)
		}
	}
	for li := range len(r.levels) + 1 {
		if li < len(r.levels) {
			l := r.levels[li]
			for _, id := range l.added[t] {
				if i, ok := r.byID[id]; ok && r.rank[i] >= li {
					add(i)
				}
			}
			for _, id := range l.removed[t] {
				if i, ok := r.byID[id]; ok && r.rank[i] >= li {
					blocked[id] = true
				}
			}
		}
		for _, i := range r.declared[t] {
			if r.rank[i] == li {
				add(i)
			}
		}
	}
	return into
}

// explicitDefault is the first default the lists name for t that is
// installed and among associated, t's associated apps.
func (r Resolver) explicitDefault(t string, associated []int) (int, bool) {
	for _, l := range r.levels {
		for _, id := range l.defaults[t] {
			if i, ok := r.byID[id]; ok && slices.Contains(associated, i) {
				return i, true
			}
		}
	}
	return 0, false
}

// Default is the app mimeType opens with, by the spec: for the type,
// then each type it subclasses, nearest first, the first installed
// default the lists name that is associated with it, else its
// most-preferred associated app. An app associated with a more
// specific type wins over a default for a less specific one.
func (r Resolver) Default(mimeType string) (desktopentry.App, bool) {
	blocked := map[string]bool{}
	for _, t := range r.mime.Lineage(mimeType) {
		associated := r.associate(t, blocked, nil)
		if i, ok := r.explicitDefault(t, associated); ok {
			return r.apps[i], true
		}
		if len(associated) > 0 {
			return r.apps[associated[0]], true
		}
	}
	return desktopentry.App{}, false
}

// Apps is what an Open With list offers for mimeType: its Default
// first, then the apps associated with the type and with each type it
// subclasses, most specific first, each once.
func (r Resolver) Apps(mimeType string) []desktopentry.App {
	def, ok := r.Default(mimeType)
	if !ok {
		return nil
	}
	order := []int{r.byID[def.ID]}
	blocked := map[string]bool{}
	for _, t := range r.mime.Lineage(mimeType) {
		order = r.associate(t, blocked, order)
	}
	return r.appsAt(order)
}

// FileApps is Apps for the file at path, by the type its name and
// contents give it: what a file's Open With offers.
func (r Resolver) FileApps(path string) ([]desktopentry.App, error) {
	mimeType, err := r.mime.TypeOfFile(path)
	if err != nil {
		return nil, fmt.Errorf("opener: the apps that open %s: %w", path, err)
	}
	return r.Apps(mimeType), nil
}

// AppsBesides is Apps without the app whose window and desktop entry
// are named appID: what an app's own Open With offers.
func (r Resolver) AppsBesides(mimeType, appID string) []desktopentry.App {
	own := desktopentry.FileID(appID)
	return slices.DeleteFunc(r.Apps(mimeType), func(a desktopentry.App) bool { return a.ID == own })
}

// TargetAppsBesides is AppsBesides for target's mimetype: what opens it
// but the app named appID.
func (r Resolver) TargetAppsBesides(target Target, appID string) ([]desktopentry.App, error) {
	mimeType, err := r.mimeType(target)
	if err != nil {
		return nil, fmt.Errorf("opener: the apps that open %s: %w", target, err)
	}
	return r.AppsBesides(mimeType, appID), nil
}

// Associated is the apps associated with mimeType itself, by the
// spec's lookup, most preferred first: what can be made its default.
func (r Resolver) Associated(mimeType string) []desktopentry.App {
	return r.appsAt(r.associate(r.mime.Canonical(mimeType), map[string]bool{}, nil))
}

func (r Resolver) appsAt(order []int) []desktopentry.App {
	out := make([]desktopentry.App, len(order))
	for i, at := range order {
		out[i] = r.apps[at]
	}
	return out
}

// App is the installed app of desktop id.
func (r Resolver) App(id string) (desktopentry.App, bool) {
	i, ok := r.byID[id]
	if !ok {
		return desktopentry.App{}, false
	}
	return r.apps[i], true
}

// Describer names an app id by the installed app of the resolver
// resolve returns when it is asked, as desktopentry.Describe does.
func Describer(resolve func() Resolver) func(appID string) (name, icon string) {
	return func(appID string) (string, string) { return desktopentry.Describe(resolve().App, appID) }
}

// All is every app the resolver knows.
func (r Resolver) All() []desktopentry.App { return r.apps }
