package opener

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener/openertest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
)

// entry is a desktop entry whose Exec, sh, is installed.
func entry(mimes string, extra ...string) string {
	return "[Desktop Entry]\nType=Application\nName=app\nExec=sh\nMimeType=" + mimes + "\n" + strings.Join(append(extra, ""), "\n")
}

// resolverOver writes files under a scratch desktop's root - config/
// is $XDG_CONFIG_HOME, sysconfig/ $XDG_CONFIG_DIRS, data/
// $XDG_DATA_HOME, sysdata/ $XDG_DATA_DIRS - with desktop as
// $XDG_CURRENT_DESKTOP, and resolves over them, with data/mime's
// aliases and subclasses.
func resolverOver(t *testing.T, desktop string, files map[string]string) Resolver {
	t.Helper()
	d := openertest.New(t)
	t.Setenv(xdg.CurrentDesktopEnv, desktop)
	d.Write(t, "data/mime/aliases", "application/x-pdf application/pdf\n")
	d.Write(t, "data/mime/subclasses", "text/x-python text/x-script\ntext/x-script text/plain\n")
	for _, rel := range slices.Sorted(maps.Keys(files)) {
		d.Write(t, rel, files[rel])
	}
	return NewResolver(xdg.OS, mime.Load([]string{filepath.Join(d.Root, "data")}), desktopentry.AllApps(desktopentry.ApplicationDirs(xdg.OS), nil))
}

func appIDs(apps []desktopentry.App) []string {
	out := make([]string, len(apps))
	for i, a := range apps {
		out[i] = a.ID
	}
	return out
}

const (
	user        = "config/mimeapps.list"
	userDesktop = "config/lys-wm-mimeapps.list"
	sysConfig   = "sysconfig/mimeapps.list"
	userApps    = "data/applications/"
	sysApps     = "sysdata/applications/"
)

// The mime-apps spec's precedence, case by case: which app a type
// opens with (want, "" for none) and what its Open With list offers.
func TestResolverFollowsTheMimeAppsSpec(t *testing.T) {
	pdfApps := map[string]string{
		userApps + "a.desktop": entry("application/pdf;"),
		userApps + "b.desktop": entry("application/pdf;"),
	}
	with := func(base, more map[string]string) map[string]string {
		out := maps.Clone(base)
		maps.Copy(out, more)
		return out
	}
	for _, c := range []struct {
		name     string
		desktop  string
		files    map[string]string
		mimeType string
		want     string
		apps     []string
	}{
		{
			name:     "without a default the first app declaring the type",
			files:    pdfApps,
			mimeType: mediatype.PDF, want: "a.desktop", apps: []string{"a.desktop", "b.desktop"},
		},
		{
			name:     "the user's default over the system's",
			files:    with(pdfApps, map[string]string{user: "[Default Applications]\napplication/pdf=b.desktop;\n", sysConfig: "[Default Applications]\napplication/pdf=a.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop", apps: []string{"b.desktop", "a.desktop"},
		},
		{
			name:     "the current desktop's list before the plain one of its directory",
			desktop:  wmipc.Program,
			files:    with(pdfApps, map[string]string{userDesktop: "[Default Applications]\napplication/pdf=b.desktop;\n", user: "[Default Applications]\napplication/pdf=a.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop",
		},
		{
			name:     "every desktop of the list is tried",
			desktop:  "other:lys-wm",
			files:    with(pdfApps, map[string]string{userDesktop: "[Default Applications]\napplication/pdf=b.desktop;\n", user: "[Default Applications]\napplication/pdf=a.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop",
		},
		{
			name:     "another desktop's list is not read",
			desktop:  "Hyprland",
			files:    with(pdfApps, map[string]string{userDesktop: "[Default Applications]\napplication/pdf=b.desktop;\n", user: "[Default Applications]\napplication/pdf=a.desktop;\n"}),
			mimeType: mediatype.PDF, want: "a.desktop",
		},
		{
			name:     "a desktop list of a lower directory loses to a plain list above it",
			desktop:  wmipc.Program,
			files:    with(pdfApps, map[string]string{"sysconfig/lys-wm-mimeapps.list": "[Default Applications]\napplication/pdf=a.desktop;\n", user: "[Default Applications]\napplication/pdf=b.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop",
		},
		{
			name:    "a desktop list neither adds nor removes associations",
			desktop: wmipc.Program,
			files: with(pdfApps, map[string]string{
				userApps + "c.desktop": entry(""),
				userDesktop:            "[Added Associations]\napplication/pdf=c.desktop;\n[Removed Associations]\napplication/pdf=a.desktop;\n",
			}),
			mimeType: mediatype.PDF, want: "a.desktop", apps: []string{"a.desktop", "b.desktop"},
		},
		{
			name:     "an uninstalled default is skipped for the next one listed",
			files:    with(pdfApps, map[string]string{user: "[Default Applications]\napplication/pdf=gone.desktop;b.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop",
		},
		{
			name:     "a Hidden default is not installed",
			files:    with(pdfApps, map[string]string{userApps + "h.desktop": entry("application/pdf;", "Hidden=true"), user: "[Default Applications]\napplication/pdf=h.desktop;b.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop", apps: []string{"b.desktop", "a.desktop"},
		},
		{
			name:     "a NoDisplay default still opens the type",
			files:    with(pdfApps, map[string]string{userApps + "n.desktop": entry("application/pdf;", "NoDisplay=true"), user: "[Default Applications]\napplication/pdf=n.desktop;\n"}),
			mimeType: mediatype.PDF, want: "n.desktop", apps: []string{"n.desktop", "a.desktop", "b.desktop"},
		},
		{
			name:     "a default not associated with the type is skipped",
			files:    with(pdfApps, map[string]string{userApps + "c.desktop": entry("text/plain;"), user: "[Default Applications]\napplication/pdf=c.desktop;\n"}),
			mimeType: mediatype.PDF, want: "a.desktop",
		},
		{
			name:     "a default associated by an added association",
			files:    with(pdfApps, map[string]string{userApps + "c.desktop": entry(""), user: "[Default Applications]\napplication/pdf=c.desktop;\n[Added Associations]\napplication/pdf=c.desktop;\n"}),
			mimeType: mediatype.PDF, want: "c.desktop", apps: []string{"c.desktop", "a.desktop", "b.desktop"},
		},
		{
			name:     "a removed default is skipped",
			files:    with(pdfApps, map[string]string{user: "[Removed Associations]\napplication/pdf=a.desktop;\n", sysConfig: "[Default Applications]\napplication/pdf=a.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop", apps: []string{"b.desktop"},
		},
		{
			name:     "added associations before the declaring apps, in their order",
			files:    with(pdfApps, map[string]string{userApps + "c.desktop": entry(""), userApps + "d.desktop": entry(""), user: "[Added Associations]\napplication/pdf=d.desktop;c.desktop;\n"}),
			mimeType: mediatype.PDF, want: "d.desktop", apps: []string{"d.desktop", "c.desktop", "a.desktop", "b.desktop"},
		},
		{
			name: "a removal reaches the apps of its own directory and lower ones only",
			files: map[string]string{
				userApps + "mine.desktop":  entry("application/pdf;"),
				sysApps + "vendor.desktop": entry("application/pdf;"),
				sysApps + "mimeapps.list":  "[Removed Associations]\napplication/pdf=mine.desktop;vendor.desktop;\n",
			},
			mimeType: mediatype.PDF, want: "mine.desktop", apps: []string{"mine.desktop"},
		},
		{
			name: "an addition below an app's directory does not reach it",
			files: map[string]string{
				userApps + "mine.desktop":  entry(""),
				sysApps + "vendor.desktop": entry(""),
				sysApps + "mimeapps.list":  "[Added Associations]\napplication/pdf=mine.desktop;vendor.desktop;\n",
			},
			mimeType: mediatype.PDF, want: "vendor.desktop", apps: []string{"vendor.desktop"},
		},
		{
			name:     "a subclass falls back to its parent type's default",
			files:    map[string]string{userApps + "editor.desktop": entry("text/plain;"), userApps + "other.desktop": entry("text/plain;"), user: "[Default Applications]\ntext/plain=other.desktop;\n"},
			mimeType: "text/x-python", want: "other.desktop", apps: []string{"other.desktop", "editor.desktop"},
		},
		{
			name:     "an app for the specific type beats a default for its parent",
			files:    map[string]string{userApps + "editor.desktop": entry("text/plain;"), userApps + "py.desktop": entry("text/x-python;"), user: "[Default Applications]\ntext/plain=editor.desktop;\n"},
			mimeType: "text/x-python", want: "py.desktop", apps: []string{"py.desktop", "editor.desktop"},
		},
		{
			name:     "a removal for the specific type holds for its parents too",
			files:    map[string]string{userApps + "editor.desktop": entry("text/plain;"), userApps + "other.desktop": entry("text/plain;"), user: "[Default Applications]\ntext/plain=editor.desktop;\n[Removed Associations]\ntext/x-python=editor.desktop;\n"},
			mimeType: "text/x-python", want: "other.desktop", apps: []string{"other.desktop"},
		},
		{
			name:     "a removal for a parent keeps an addition for the specific type",
			files:    map[string]string{userApps + "c.desktop": entry(""), user: "[Added Associations]\ntext/x-python=c.desktop;\n", sysConfig: "[Removed Associations]\ntext/plain=c.desktop;\n"},
			mimeType: "text/x-python", want: "c.desktop", apps: []string{"c.desktop"},
		},
		{
			name:     "an alias in MimeType and in the lists is its canonical type",
			files:    map[string]string{userApps + "a.desktop": entry("application/pdf;"), userApps + "old.desktop": entry("application/x-pdf;"), user: "[Default Applications]\napplication/x-pdf=old.desktop;\n"},
			mimeType: mediatype.PDF, want: "old.desktop", apps: []string{"old.desktop", "a.desktop"},
		},
		{
			name:     "a type asked for by its alias",
			files:    map[string]string{userApps + "a.desktop": entry("application/pdf;")},
			mimeType: "application/x-pdf", want: "a.desktop", apps: []string{"a.desktop"},
		},
		{
			name:     "a URI scheme opens with its x-scheme-handler default",
			files:    map[string]string{userApps + "firefox.desktop": entry("x-scheme-handler/https;text/html;"), userApps + "chromium.desktop": entry("x-scheme-handler/https;"), user: "[Default Applications]\nx-scheme-handler/https=chromium.desktop;\n"},
			mimeType: "x-scheme-handler/https", want: "chromium.desktop", apps: []string{"chromium.desktop", "firefox.desktop"},
		},
		{
			name:     "a type no app is associated with opens with none",
			files:    with(pdfApps, map[string]string{user: "[Default Applications]\nvideo/mp4=a.desktop;\n"}),
			mimeType: mediatype.MP4, apps: []string{},
		},
		{
			name:     "a malformed list is skipped and the others still apply",
			files:    with(pdfApps, map[string]string{sysConfig: "no group\n", user: "[Default Applications]\napplication/pdf=b.desktop;\n"}),
			mimeType: mediatype.PDF, want: "b.desktop",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := resolverOver(t, c.desktop, c.files)
			got, ok := r.Default(c.mimeType)
			if ok != (c.want != "") || got.ID != c.want {
				t.Errorf("Default(%s) = %q %v, want %q", c.mimeType, got.ID, ok, c.want)
			}
			if c.apps == nil {
				return
			}
			if apps := appIDs(r.Apps(c.mimeType)); !slices.Equal(apps, c.apps) {
				t.Errorf("Apps(%s) = %q, want %q", c.mimeType, apps, c.apps)
			}
		})
	}
}

// The lists are read from each directory of the search path, the
// configuration directories before the data directories', the
// relative ones the XDG spec voids left out.
func TestResolverReadsTheListsOfTheSearchPath(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv(xdg.ConfigHomeEnv, "relative")
	t.Setenv(xdg.ConfigDirsEnv, filepath.Join(root, "etc")+":relative::"+filepath.Join(root, "etc2"))
	t.Setenv(xdg.DataHomeEnv, filepath.Join(root, "data"))
	t.Setenv(xdg.DataDirsEnv, filepath.Join(root, "usr"))
	t.Setenv(xdg.CurrentDesktopEnv, "")
	got := make([]string, 0, 5)
	for _, l := range readLevels(xdg.OS, mime.Load(nil)) {
		rel, err := filepath.Rel(root, l.dir)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, rel)
	}
	want := []string{"home/.config", "etc", "etc2", "data/applications", "usr/applications"}
	if !slices.Equal(got, want) {
		t.Errorf("levels = %q, want %q", got, want)
	}
	t.Setenv(xdg.ConfigDirsEnv, "")
	if levels := readLevels(xdg.OS, mime.Load(nil)); len(levels) != 4 || levels[1].dir != "/etc/xdg" {
		t.Errorf("without XDG_CONFIG_DIRS the levels are %v, want /etc/xdg second", levels)
	}
}

// Associated is the type's own associations: the added and declaring
// apps without the removed ones, never a parent type's.
func TestAssociatedIsTheTypesOwnAssociations(t *testing.T) {
	r := resolverOver(t, "", map[string]string{
		userApps + "editor.desktop": entry("text/plain;"),
		userApps + "py.desktop":     entry("text/x-python;"),
		userApps + "gone.desktop":   entry("text/x-python;"),
		userApps + "added.desktop":  entry(""),
		user:                        "[Added Associations]\ntext/x-python=added.desktop;\n[Removed Associations]\ntext/x-python=gone.desktop;\n",
	})
	if got := appIDs(r.Associated("text/x-python")); !slices.Equal(got, []string{"added.desktop", "py.desktop"}) {
		t.Errorf("Associated(text/x-python) = %q, want the added and the declaring app", got)
	}
	if got := r.Associated(mediatype.MP4); len(got) != 0 {
		t.Errorf("Associated(video/mp4) = %q, want none", appIDs(got))
	}
}

func TestAppsBesidesLeavesOutTheAskingAppAlone(t *testing.T) {
	r := resolverOver(t, "", map[string]string{
		userApps + "a.desktop":            entry("application/pdf;"),
		userApps + "dev.self.app.desktop": entry("application/pdf;"),
		userApps + "b.desktop":            entry("application/pdf;"),
		user:                              "[Default Applications]\napplication/pdf=dev.self.app.desktop;\n",
	})
	if got := appIDs(r.Apps(mediatype.PDF)); !slices.Equal(got, []string{"dev.self.app.desktop", "a.desktop", "b.desktop"}) {
		t.Fatalf("Apps = %v, want the asking app first as the default", got)
	}
	if got := appIDs(r.AppsBesides(mediatype.PDF, "dev.self.app")); !slices.Equal(got, []string{"a.desktop", "b.desktop"}) {
		t.Errorf("AppsBesides = %v, want the others in order", got)
	}
	if got := appIDs(r.AppsBesides(mediatype.PDF, "dev.other.app")); !slices.Equal(got, []string{"dev.self.app.desktop", "a.desktop", "b.desktop"}) {
		t.Errorf("AppsBesides an app not offered = %v, want every app", got)
	}
	if got := r.AppsBesides(mediatype.PNG, "dev.self.app"); len(got) != 0 {
		t.Errorf("AppsBesides a type nothing opens = %v", got)
	}
}

func TestDescriberNamesAnInstalledAppAndOnlyThatOne(t *testing.T) {
	r := resolverOver(t, "lys", map[string]string{
		userApps + "viewer.desktop": "[Desktop Entry]\nType=Application\nName=Viewer\nIcon=viewer-icon\nExec=sh\n",
	})
	asked := 0
	describe := Describer(func() Resolver {
		asked++
		return r
	})
	if asked != 0 {
		t.Fatalf("Describer resolved %d times before it was asked", asked)
	}
	if name, icon := describe("viewer"); name != "Viewer" || icon != "viewer-icon" {
		t.Errorf("an installed app is described as %q, %q, want its name and icon", name, icon)
	}
	if name, icon := describe("missing.app"); name != "missing.app" || icon != "" {
		t.Errorf("an app not installed is described as %q, %q, want its id and no icon", name, icon)
	}
	if name, icon := describe(""); name != "" || icon != "" {
		t.Errorf("no app id is described as %q, %q, want no name, which the dialog gives", name, icon)
	}
}

func TestTargetAppsBesidesOffersTheOtherBrowsersOfALink(t *testing.T) {
	r := resolverOver(t, "", map[string]string{
		userApps + "firefox.desktop":  entry("x-scheme-handler/https;"),
		userApps + "chromium.desktop": entry("x-scheme-handler/https;"),
		user:                          "[Default Applications]\nx-scheme-handler/https=firefox.desktop;\n",
	})
	link, err := ParseTarget("https://example.org/page")
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.TargetAppsBesides(link, "firefox")
	if err != nil || !slices.Equal(appIDs(got), []string{"chromium.desktop"}) {
		t.Errorf("TargetAppsBesides(https link, firefox) = %v, %v; want chromium alone", appIDs(got), err)
	}
	mail, err := ParseTarget("mailto:me@example.org")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.TargetAppsBesides(mail, "firefox"); err != nil || len(got) != 0 {
		t.Errorf("TargetAppsBesides(a scheme no app opens) = %v, %v; want none", appIDs(got), err)
	}
}
