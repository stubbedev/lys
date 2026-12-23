package desktopentry

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/shlex"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/fileuri"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
)

// App is one application desktop entry, the GDesktopAppInfo a gio
// app list yields.
type App struct {
	// ID is the desktop id: the path under applications/ with '/' as
	// '-' (org.gnome.Nautilus.desktop, kde4-dolphin.desktop).
	ID string
	// Path is the file the entry was read from.
	Path string
	file *KeyFile
}

// AppID is the application id the entry is for: the desktop id
// without ".desktop", the form the desktop portal speaks.
func (a App) AppID() string { return AppIDOf(a.ID) }

// AppIDOf is the application id of the entry of desktop id id, the
// inverse of FileID.
func AppIDOf(id string) string { return strings.TrimSuffix(id, ".desktop") }

// FileID is the desktop id of the entry for appID, the inverse of
// AppID.
func FileID(appID string) string { return appID + ".desktop" }

// FileIDsOf are the desktop ids the entry of appID may have, in the
// order to try them: the id as it is, then lowercased, as app ids often
// differ from their entry only in case.
func FileIDsOf(appID string) []string {
	ids := []string{FileID(appID)}
	if lower := strings.ToLower(appID); lower != appID {
		ids = append(ids, FileID(lower))
	}
	return ids
}

// Link is a Type=Link entry, which gio's app list skips and rofi shows.
type Link struct {
	ID   string
	Name string
	URL  string
	Icon string
}

// ApplicationDirs is the XDG applications search order of env: the
// applications directory of each directory of the XDG data search path
// ($XDG_DATA_HOME, then $XDG_DATA_DIRS).
func ApplicationDirs(env xdg.Env) []string {
	dirs := env.DataSearchPath()
	for i, dir := range dirs {
		dirs[i] = filepath.Join(dir, "applications")
	}
	return dirs
}

// entryFile is one .desktop file under an applications directory.
type entryFile struct {
	id, path string
}

// walk lists the .desktop files of the application dirs, a dir that is
// a symlink followed and its files named under it, the earlier dir
// winning a desktop id.
func walk(dirs []string) []entryFile {
	seen := map[string]bool{}
	var out []entryFile
	for _, dir := range dirs {
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".desktop" {
				return nil //nolint:nilerr // an unreadable subtree is skipped, as gio does
			}
			rel, rerr := filepath.Rel(root, path)
			if rerr != nil {
				return nil //nolint:nilerr // cannot happen under WalkDir
			}
			id := strings.ReplaceAll(rel, string(filepath.Separator), "-")
			if seen[id] {
				return nil
			}
			seen[id] = true
			out = append(out, entryFile{id: id, path: filepath.Join(dir, rel)})
			return nil
		})
	}
	return out
}

// AllApps is g_app_info_get_all: every loadable Type=Application
// entry, one per desktop id. An entry is not loadable when it is
// Hidden, when its TryExec or its Exec program is not installed, or
// when its Exec does not parse - gio's load_from_keyfile rules, so a
// remnant of an uninstalled package does not show.
func AllApps(dirs, locales []string) []App { return Installed(dirs, locales).Apps }

// Entries are what the application dirs install: the apps AllApps
// lists, the Type=Link entries gio's app list skips, which a launcher
// shows too, and the programs which apps are listed depends on.
type Entries struct {
	Apps     []App
	Links    []Link
	Programs Programs
}

// Programs are the programs the entries' TryExec and Exec name, each a
// bare name looked up on $PATH or a path, and whether it was installed.
type Programs map[string]bool

// Installed is every app and link of the application dirs, each file
// read once, earlier dirs winning a desktop id, its names read for
// locales (ParseKeyFile). A link is a top-level entry of its dir with a
// name and a URL, neither NoDisplay nor Hidden.
func Installed(dirs, locales []string) Entries {
	var out Entries
	programs := listPrograms()
	out.Programs = programs.known
	for _, f := range walk(dirs) {
		kf, err := LoadKeyFile(f.path, locales)
		if err != nil || !kf.HasGroup(DesktopGroup) {
			continue
		}
		switch t, _ := kf.String(DesktopGroup, "Type"); t {
		case "Application":
			if app, ok := appOf(f.id, f.path, kf, programs.installed); ok {
				out.Apps = append(out.Apps, app)
			}
		case "Link":
			if link, ok := linkOf(f, kf); ok {
				out.Links = append(out.Links, link)
			}
		}
	}
	return out
}

// FindApp looks one desktop id up in the application dirs, its names
// read for locales.
func FindApp(dirs []string, id string, locales []string) (App, bool) {
	for _, f := range walk(dirs) {
		if f.id == id {
			return LoadApp(f.id, f.path, locales)
		}
	}
	return App{}, false
}

// FindApps looks the desktop ids up in the application dirs in one
// walk, in the order given, skipping the ones not found or loadable,
// their names read for locales.
func FindApps(dirs, ids, locales []string) []App {
	paths := make(map[string]string, len(ids))
	for _, f := range walk(dirs) {
		if slices.Contains(ids, f.id) {
			paths[f.id] = f.path
		}
	}
	apps := make([]App, 0, len(paths))
	for _, id := range ids {
		if path, ok := paths[id]; ok {
			if app, ok := LoadApp(id, path, locales); ok {
				apps = append(apps, app)
			}
		}
	}
	return apps
}

// LoadApp reads one entry, its names read for locales, applying gio's
// load rules (see AllApps).
func LoadApp(id, path string, locales []string) (App, bool) {
	kf, err := LoadKeyFile(path, locales)
	if err != nil || !kf.HasGroup(DesktopGroup) {
		return App{}, false
	}
	if t, _ := kf.String(DesktopGroup, "Type"); t != "Application" {
		return App{}, false
	}
	return appOf(id, path, kf, ProgramInstalled)
}

// appOf is the Type=Application entry kf, read from path, when gio's
// load rules let it load.
func appOf(id, path string, kf *KeyFile, installed func(program string) bool) (App, bool) {
	if kf.Bool(DesktopGroup, "Hidden") {
		return App{}, false
	}
	workdir, _ := kf.String(DesktopGroup, "Path")
	if try, _ := kf.String(DesktopGroup, "TryExec"); try != "" && !installed(programIn(workdir, try)) {
		return App{}, false
	}
	if execLine, _ := kf.String(DesktopGroup, "Exec"); execLine != "" {
		argv, ok := shlex.Split(execLine)
		if !ok || len(argv) == 0 || !installed(programIn(workdir, argv[0])) {
			return App{}, false
		}
	}
	return App{ID: id, Path: path, file: kf}, true
}

// programIn is program as an entry whose Path is workdir names it: a
// relative path is workdir's.
func programIn(workdir, program string) string {
	if isPath(program) && !filepath.IsAbs(program) && workdir != "" {
		return filepath.Join(workdir, program)
	}
	return program
}

func isPath(program string) bool { return strings.ContainsRune(program, '/') }

// ProgramInstalled is g_find_program_for_path: a path is checked as is,
// a bare name in each $PATH directory.
func ProgramInstalled(program string) bool {
	if isPath(program) {
		return executable(program)
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if executable(filepath.Join(dir, program)) {
			return true
		}
	}
	return false
}

// programList is ProgramInstalled for looking up many programs: $PATH's
// directories are listed once, so a name no directory holds costs no
// stat, a listed name costs one in the first directory holding it rather
// than one in every directory before it, and a program asked for again
// costs none: the answers are kept in known.
type programList struct {
	first map[string]string
	known Programs
}

func listPrograms() programList {
	l := programList{first: map[string]string{}, known: Programs{}}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		names, err := dirNames(dir)
		if err != nil {
			continue
		}
		for _, name := range names {
			if _, seen := l.first[name]; !seen {
				l.first[name] = dir
			}
		}
	}
	return l
}

func (l programList) installed(program string) bool {
	ok, asked := l.known[program]
	if !asked {
		ok = l.look(program)
		l.known[program] = ok
	}
	return ok
}

func (l programList) look(program string) bool {
	if isPath(program) {
		return executable(program)
	}
	dir, listed := l.first[program]
	// A first match that cannot run is rare enough to search the rest.
	return listed && (executable(filepath.Join(dir, program)) || ProgramInstalled(program))
}

func executable(path string) bool {
	st, err := os.Stat(path) //nolint:gosec // a program lookup, as g_find_program_for_path
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

// DisplayName is g_app_info_get_display_name: X-GNOME-FullName, else
// Name, localized.
func (a App) DisplayName() string {
	if v, ok := a.file.LocaleString(DesktopGroup, "X-GNOME-FullName"); ok && v != "" {
		return v
	}
	v, _ := a.file.LocaleString(DesktopGroup, "Name")
	return v
}

// GenericName is the localized GenericName.
func (a App) GenericName() string {
	v, _ := a.file.LocaleString(DesktopGroup, "GenericName")
	return v
}

// Comment is the localized Comment (gio's description).
func (a App) Comment() string {
	v, _ := a.file.LocaleString(DesktopGroup, "Comment")
	return v
}

// Exec is the Exec line as written (gio's commandline).
func (a App) Exec() string {
	v, _ := a.file.String(DesktopGroup, "Exec")
	return v
}

// Categories is the raw Categories string.
func (a App) Categories() string {
	v, _ := a.file.String(DesktopGroup, "Categories")
	return v
}

// Keywords is the localized Keywords list.
func (a App) Keywords() []string { return a.file.LocaleList(DesktopGroup, "Keywords") }

// Icon is the Icon key: a theme name or an absolute path; empty for
// none.
func (a App) Icon() string {
	v, _ := a.file.LocaleString(DesktopGroup, "Icon")
	return v
}

// Terminal reports Terminal=true.
func (a App) Terminal() bool { return a.file.Bool(DesktopGroup, "Terminal") }

// Actions is the Actions list: the ids of [Desktop Action <id>]
// groups.
func (a App) Actions() []string {
	var out []string
	for _, id := range a.file.List(DesktopGroup, "Actions") {
		if id != "" && a.file.HasGroup("Desktop Action "+id) {
			out = append(out, id)
		}
	}
	return out
}

// ActionName is an action's localized Name.
func (a App) ActionName(action string) string {
	v, _ := a.file.LocaleString("Desktop Action "+action, "Name")
	return v
}

// ShouldShow is g_app_info_should_show: not NoDisplay, and shown in
// desktops, the current ones (CurrentDesktops), per
// OnlyShowIn/NotShowIn.
func (a App) ShouldShow(desktops []string) bool {
	if a.file.Bool(DesktopGroup, "NoDisplay") {
		return false
	}
	return a.ShownIn(desktops)
}

// ShownIn is g_desktop_app_info_get_show_in over explicit desktop
// names: the first desktop listed in OnlyShowIn or NotShowIn decides;
// none listed means shown unless OnlyShowIn restricts it.
func (a App) ShownIn(desktops []string) bool { return a.file.ShownIn(desktops) }

// ShownIn is the entry's OnlyShowIn and NotShowIn applied to desktops,
// for a key file read whatever its Hidden or Type (an autostart entry).
func (kf *KeyFile) ShownIn(desktops []string) bool {
	only := kf.List(DesktopGroup, "OnlyShowIn")
	not := kf.List(DesktopGroup, "NotShowIn")
	for _, d := range desktops {
		if slices.Contains(only, d) {
			return true
		}
		if slices.Contains(not, d) {
			return false
		}
	}
	return len(only) == 0
}

// CurrentDesktops splits env's $XDG_CURRENT_DESKTOP.
func CurrentDesktops(env xdg.Env) []string {
	var out []string
	for d := range strings.SplitSeq(env("XDG_CURRENT_DESKTOP"), ":") {
		if d != "" {
			out = append(out, d)
		}
	}
	return out
}

// dbusActivatable reports DBusActivatable=true.
func (a App) dbusActivatable() bool { return a.file.Bool(DesktopGroup, "DBusActivatable") }

// ExpandExec is gio's expand_macro over an Exec line launched with no
// files: %f %F %u %U vanish, %i is --icon <Icon>, %c the name, %k the
// entry's path, %% a percent; the deprecated codes vanish. A token that
// was only a vanishing code is dropped.
func (a App) ExpandExec(execLine string) ([]string, error) {
	argv, _, err := a.expandExec(execLine, nil)
	return argv, err
}

// launchTarget is one file or URI an app is opened on.
type launchTarget struct {
	uri  string
	path string
}

func newLaunchTarget(uri string) launchTarget {
	path, _ := fileuri.Path(uri)
	return launchTarget{uri: uri, path: path}
}

func (t launchTarget) local(a App) (string, error) {
	if t.path == "" {
		return "", fmt.Errorf("desktopentry: %s opens only local files, not %s", a.ID, t.uri)
	}
	return t.path, nil
}

// expandExec expands an Exec line for one launch over targets, as the
// Desktop Entry spec and gio do: a list code (%F, %U) takes every
// target, each its own argument, the first joined to what precedes the
// code in its word and the last to what follows; a single code (%f,
// %u) takes the first target; a line with neither has the first
// target's path appended, as %f would put it. It returns how many of
// targets the launch takes, the rest left for further launches, also
// when a target cannot be expanded.
func (a App) expandExec(execLine string, targets []launchTarget) ([]string, int, error) {
	words, ok := shlex.Split(execLine)
	if !ok || len(words) == 0 {
		return nil, len(targets), fmt.Errorf("desktopentry: %s: unparseable Exec %q", a.ID, execLine)
	}
	var argv []string
	var errs []error
	took, list := false, false
	name := func(t launchTarget, uri bool) string {
		if uri {
			return t.uri
		}
		path, err := t.local(a)
		errs = append(errs, err)
		return path
	}
	for _, w := range words {
		if w == "%i" {
			if icon := a.Icon(); icon != "" {
				argv = append(argv, "--icon", icon)
			}
			continue
		}
		var b strings.Builder
		var parts []string
		codeOnly := true
		for i := 0; i < len(w); i++ {
			if w[i] != '%' || i+1 >= len(w) {
				b.WriteByte(w[i])
				codeOnly = false
				continue
			}
			i++
			switch c := w[i]; c {
			case '%':
				b.WriteByte('%')
				codeOnly = false
			case 'c':
				b.WriteString(a.DisplayName())
				codeOnly = false
			case 'k':
				b.WriteString(a.Path)
				codeOnly = false
			case 'u', 'f':
				if len(targets) > 0 {
					b.WriteString(name(targets[0], c == 'u'))
					codeOnly, took = false, true
				}
			case 'U', 'F':
				for j, t := range targets {
					if j > 0 {
						parts = append(parts, b.String())
						b.Reset()
					}
					b.WriteString(name(t, c == 'U'))
					codeOnly, took, list = false, true, true
				}
			case 'd', 'D', 'n', 'N', 'v', 'm', 'i':
			default:
				b.WriteByte('%')
				b.WriteByte(c)
				codeOnly = false
			}
		}
		argv = append(argv, parts...)
		if b.Len() == 0 && codeOnly {
			continue
		}
		argv = append(argv, b.String())
	}
	if len(targets) > 0 && !took {
		argv = append(argv, name(targets[0], false))
	}
	n := min(len(targets), 1)
	if list {
		n = len(targets)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, n, err
	}
	return argv, n, nil
}

// ActivationTokenEnv carries the XDG activation token into a program that
// is started.
const ActivationTokenEnv = "XDG_ACTIVATION_TOKEN"

// LaunchContext is what an app is opened with beside its file: the
// XDG activation token that lets it raise its window ("" for none), and
// Terminal, which names the terminal emulator a Terminal=true entry runs
// in, as `<terminal> -e <command>`. It is asked only when such an entry is
// about to run, and its error is why the entry does not open; nil refuses
// such an entry. Spawner starts the entry's Exec; with none, an entry
// that has to run its Exec does not open (ErrNoSpawner).
type LaunchContext struct {
	ActivationToken string
	Terminal        func() (string, error)
	Spawner         *spawn.Spawner
}

// ErrNoSpawner is an Exec to run with no Spawner to start it.
var ErrNoSpawner = errors.New("no spawner to start it")

// Launch starts the application with no files (g_app_info_launch). A
// DBusActivatable entry is activated over the session bus
// (org.freedesktop.Application.Activate), raised by ctx's activation
// token; if that fails, or the entry is not activatable, its Exec runs
// detached in its Path, field codes expanded with no files, inside ctx's
// terminal for a Terminal=true entry.
func (a App) Launch(ctx LaunchContext) error {
	if a.dbusActivatable() {
		err := a.activate("Activate", nil, ctx.ActivationToken)
		if err == nil {
			return nil
		}
		if a.Exec() == "" {
			return err
		}
	}
	argv, err := a.ExpandExec(a.Exec())
	if err != nil {
		return err
	}
	return a.runIn(argv, ctx, "run")
}

// Open starts the application on one file or URI, as OpenAll does.
func (a App) Open(uri string, ctx LaunchContext) error {
	return a.OpenAll([]string{uri}, ctx)
}

// OpenAll starts the application on files or URIs
// (g_app_info_launch_uris), a local file passed as its file:// URI. A
// DBusActivatable entry is sent org.freedesktop.Application.Open with
// every one; if that fails, or the entry is not activatable, its Exec
// runs detached, inside ctx's terminal for a Terminal=true entry: once
// with them all when it takes a list (%F, %U), else once for each, in
// place of its %f or %u or appended as %f would be when it has none. A
// launch that fails leaves the others to run, and every failure is in
// the error.
func (a App) OpenAll(uris []string, ctx LaunchContext) error {
	if len(uris) == 0 {
		return fmt.Errorf("desktopentry: %s: nothing to open", a.ID)
	}
	if a.dbusActivatable() {
		err := a.activate("Open", []any{uris}, ctx.ActivationToken)
		if err == nil {
			return nil
		}
		if a.Exec() == "" {
			return err
		}
	}
	targets := make([]launchTarget, len(uris))
	for i, uri := range uris {
		targets[i] = newLaunchTarget(uri)
	}
	var errs []error
	for len(targets) > 0 {
		argv, n, err := a.expandExec(a.Exec(), targets)
		launch := targets[:n]
		targets = targets[n:]
		if err != nil {
			errs = append(errs, err)
			continue
		}
		names := make([]string, len(launch))
		for i, t := range launch {
			names[i] = t.uri
		}
		errs = append(errs, a.runIn(argv, ctx, "open "+strings.Join(names, " ")))
	}
	return errors.Join(errs...)
}

// LaunchArgs starts the application on a command line of its own: its
// Exec expanded as Launch expands it, with no files, then args, for a
// program driven by options of its own rather than one file field code
// (a mail composer handed its recipients and attachments). It runs
// detached inside ctx's terminal for a Terminal=true entry, raised by
// ctx's activation token; a DBusActivatable entry runs its Exec too,
// since org.freedesktop.Application carries no arguments.
func (a App) LaunchArgs(args []string, ctx LaunchContext) error {
	argv, err := a.ExpandExec(a.Exec())
	if err != nil {
		return err
	}
	return a.runIn(append(argv, args...), ctx, "run "+strings.Join(args, " "))
}

// runIn runs argv inside ctx's terminal for a Terminal=true entry, then
// as run does; purpose names what the entry was started for in an
// error.
func (a App) runIn(argv []string, ctx LaunchContext, purpose string) error {
	if a.Terminal() {
		if ctx.Terminal == nil {
			return fmt.Errorf("desktopentry: %s runs in a terminal and none was given to %s in", a.ID, purpose)
		}
		terminal, err := ctx.Terminal()
		if err != nil {
			return fmt.Errorf("desktopentry: %s needs a terminal to %s in: %w", a.ID, purpose, err)
		}
		argv = append([]string{terminal, "-e"}, argv...)
	}
	return a.run(argv, ctx)
}

// LaunchAction runs a desktop action (g_desktop_app_info_launch_action):
// ActivateAction over D-Bus for an activatable entry, raised by ctx's
// activation token; if that fails, or the entry is not activatable, the
// action group's Exec runs as Launch runs the entry's, inside ctx's
// terminal for a Terminal=true entry.
func (a App) LaunchAction(action string, ctx LaunchContext) error {
	group := "Desktop Action " + action
	if !a.file.HasGroup(group) {
		return fmt.Errorf("desktopentry: %s has no action %q", a.ID, action)
	}
	execLine, _ := a.file.String(group, "Exec")
	if a.dbusActivatable() {
		err := a.activate("ActivateAction", []any{action, []dbus.Variant{}}, ctx.ActivationToken)
		if err == nil {
			return nil
		}
		if execLine == "" {
			return err
		}
	}
	argv, err := a.ExpandExec(execLine)
	if err != nil {
		return err
	}
	return a.runIn(argv, ctx, "run its action "+action)
}

// run starts argv detached through ctx's Spawner, in the entry's Path,
// with gio's GIO_LAUNCHED_DESKTOP_FILE marker and ctx's activation
// token, if any.
func (a App) run(argv []string, ctx LaunchContext) error {
	if len(argv) == 0 {
		return fmt.Errorf("desktopentry: %s: empty Exec", a.ID)
	}
	if ctx.Spawner == nil {
		return fmt.Errorf("desktopentry: run %s: %w", a.ID, ErrNoSpawner)
	}
	activationToken := ctx.ActivationToken
	cmd := exec.Command(argv[0], argv[1:]...) //nolint:gosec // the entry's own command
	if dir, _ := a.file.String(DesktopGroup, "Path"); dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIO_LAUNCHED_DESKTOP_FILE="+a.Path)
	if activationToken != "" {
		cmd.Env = append(cmd.Env, ActivationTokenEnv+"="+activationToken)
	}
	return ctx.Spawner.Detached(cmd, a.AppID())
}

// errNotActivatable is an id with no D-Bus name form.
var errNotActivatable = errors.New("desktopentry: desktop id is not a D-Bus name")

// activate calls org.freedesktop.Application on the entry's bus name,
// the desktop id without .desktop (the D-Bus activation spec), handing
// it the activation token in the platform data.
func (a App) activate(method string, args []any, activationToken string) error {
	name, ok := strings.CutSuffix(a.ID, ".desktop")
	if !ok || !strings.Contains(name, ".") {
		return errNotActivatable
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	path := dbus.ObjectPath("/" + strings.ReplaceAll(strings.ReplaceAll(name, ".", "/"), "-", "_"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	platform := map[string]dbus.Variant{}
	if activationToken != "" {
		platform["activation-token"] = dbus.MakeVariant(activationToken)
		platform["desktop-startup-id"] = dbus.MakeVariant(activationToken)
	}
	call := append(args, platform)
	return conn.Object(name, path).CallWithContext(ctx, "org.freedesktop.Application."+method, 0, call...).Err
}

// String returns a raw Desktop Entry key, for callers that need a key
// App does not model.
func (a App) String(key string) (string, bool) { return a.file.String(DesktopGroup, key) }

// linkOf is the Type=Link entry kf of f, when it is a link a launcher
// shows: top-level in its dir, named, with a URL, and neither NoDisplay
// nor Hidden.
func linkOf(f entryFile, kf *KeyFile) (Link, bool) {
	if filepath.Base(f.path) != f.id {
		return Link{}, false
	}
	if kf.Bool(DesktopGroup, "NoDisplay") || kf.Bool(DesktopGroup, "Hidden") {
		return Link{}, false
	}
	name, ok := kf.LocaleString(DesktopGroup, "Name")
	if !ok {
		return Link{}, false
	}
	url, ok := kf.String(DesktopGroup, "URL")
	if !ok {
		return Link{}, false
	}
	icon, _ := kf.String(DesktopGroup, "Icon")
	return Link{ID: f.id, Name: name, URL: url, Icon: icon}, true
}

// Describe names the app a desktop-portal request comes from, for the
// dialogs asking on its behalf: the desktop entry's display name and
// icon for appID (a desktop id without ".desktop") as find looks its
// desktop id up, the bare id when no entry matches, and "An
// application" for a host app (no id).
func Describe(find func(id string) (App, bool), appID string) (name, icon string) {
	if appID == "" {
		return "An application", ""
	}
	app, ok := find(FileID(appID))
	if !ok {
		return appID, ""
	}
	return app.DisplayName(), app.Icon()
}

// dirNames lists the names in dir, unsorted, without a DirEntry each.
func dirNames(dir string) ([]string, error) {
	f, err := os.Open(dir) //nolint:gosec // an application or PATH directory the caller lists
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Readdirnames(-1)
}
