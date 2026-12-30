package apptheme

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/logging"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"
)

// Session is a desktop app on the compositor: its application, its
// theme following the config it started with, the sans-serif face at
// the app's size, and the outputs the compositor announces.
type Session struct {
	App     *app.Application
	Theme   *Theme
	Face    *render.Typeface
	Outputs func() []*app.Output
	undo    []func()
}

// App is an app of the desktop: its program, as lys-files, and its id, which
// is that of its windows and of its desktop entry.
type App struct{ Program, ID string }

// name is what the app's desktop entry calls it in the user's language, and its
// program for an app that is not installed.
func (a App) name(env xdg.Env) string {
	entry, ok := desktopentry.FindApp(desktopentry.ApplicationDirs(env), desktopentry.FileID(a.ID), i18n.LocalesOf(i18n.Languages(env)))
	if !ok {
		log.Printf("%s: no desktop entry %s to be named by", a.Program, desktopentry.FileID(a.ID))
		return a.Program
	}
	return entry.DisplayName()
}

// Start connects the app a to the compositor
// with opts and themes it from svc's config and the user's styles in
// its directory: the toolkit logs through
// desktop/logging before the connection, the app's own icons and
// lys-shell's join the search path, menus move as animations.menu says,
// and the stylesheet follows the user's styles, all before any window
// opens. Close undoes it.
func Start(a App, svc *config.Service, fontPx float64, opts ...app.Option) (*Session, error) {
	cfg := svc.Config()
	app.SetLogger(logging.Library())
	sess, err := app.Connect()
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	opts = append([]app.Option{app.WithAccessibleName(func() string { return a.name(xdg.OS) })}, opts...)
	s := &Session{App: app.NewApplication(sess, opts...), Outputs: sess.Outputs, undo: []func(){sess.Close}}
	s.App.SetPopoverMotion(reveal.PopoverMotion(cfg.Animations))
	ShipIcons(a.Program)
	s.undo = append(s.undo, Setup(s.App))
	s.Theme = NewWithUserStyles(cfg, svc.Dir())
	s.Theme.WatchUserStyles(s.App)
	s.Face, err = app.Font(cfg.General.FontSans, fontPx)
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("font %q: %w", cfg.General.FontSans, err)
	}
	return s, nil
}

// Close stops the icons watch and closes the connection.
func (s *Session) Close() {
	for _, undo := range slices.Backward(s.undo) {
		undo()
	}
	s.undo = nil
}

// ShipIcons puts the icons the app named name installs on the search
// path: they live in its own share directory beside its program, so it
// needs no lys-shell and owns no file of its.
func ShipIcons(name string) { shipIcons(name, os.Executable, lysUIIcons) }

func shipIcons(name string, executable func() (string, error), search iconSearch) {
	exe, err := executable()
	if err != nil {
		log.Printf("%s: icons: find this program: %v", name, err)
		return
	}
	search.set(append(search.paths(), iconsBeside(exe, name)))
}

func iconsBeside(exe, name string) string {
	return filepath.Join(filepath.Dir(exe), "..", "share", name, "icons")
}
