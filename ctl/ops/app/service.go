package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
)

// apps is what the operations need of the installed apps. An app is named
// by its id or its name, a type as typeHelp says.
type apps interface {
	Installed(context.Context) ([]App, error)
	Show(ctx context.Context, name string) (Details, error)
	Start(ctx context.Context, name string, targets []launch.Target) (App, error)
	StartAction(ctx context.Context, name, action string) (App, error)
	Run(ctx context.Context, command []string) error
	// Handlers is the apps that open a type, the default one marked.
	Handlers(ctx context.Context, kind string) (Handlers, error)
	SetDefault(ctx context.Context, kind, name string) (Default, error)
	// ResetDefault forgets the user's choice; what it returns opens the
	// type now.
	ResetDefault(ctx context.Context, kind string) (Default, error)
}

func onDesktopEntries(c *dial.Connections) op.Service[apps] {
	session := dial.Session(c, dial.Identity{}, func(conn *dbus.Conn) *dbus.Conn { return conn })
	return op.Service[apps]{
		Dial: func(context.Context) (apps, error) {
			return service{Apps: launch.On(session.Dial), session: session.Dial}, nil
		},
	}
}

// service is the apps of the user's desktop entries. The portal keeps
// defaults of its own, which it is told of over the session bus.
type service struct {
	launch.Apps
	session func(context.Context) (*dbus.Conn, error)
}

func (s service) Installed(context.Context) ([]App, error) {
	return appsOf(s.Resolver().All()), nil
}

func appsOf(entries []desktopentry.App) []App {
	desktops := desktopentry.CurrentDesktops(xdg.OS)
	apps := make([]App, len(entries))
	for i, entry := range entries {
		apps[i] = appOf(entry)
		apps[i].Hidden = !entry.ShouldShow(desktops)
	}
	return apps
}

func appOf(entry desktopentry.App) App {
	app := App{ID: entry.AppID(), Name: entry.DisplayName(), Comment: entry.Comment(), Icon: entry.Icon()}
	for _, id := range entry.Actions() {
		app.Actions = append(app.Actions, Action{ID: id, Name: entry.ActionName(id)})
	}
	return app
}

func (s service) Show(_ context.Context, name string) (Details, error) {
	entry, err := s.Find(name)
	if err != nil {
		return Details{}, err
	}
	return Details{App: appsOf([]desktopentry.App{entry})[0], Command: entry.Exec(), Opens: entry.MimeTypes(), File: entry.Path}, nil
}

func (s service) Start(_ context.Context, name string, targets []launch.Target) (App, error) {
	return s.start(name, func(entry desktopentry.App) error { return s.Launch(entry, targets) })
}

func (s service) StartAction(_ context.Context, name, action string) (App, error) {
	return s.start(name, func(entry desktopentry.App) error { return s.Action(entry, action) })
}

func (s service) start(name string, how func(desktopentry.App) error) (App, error) {
	entry, err := s.Find(name)
	if err != nil {
		return App{}, err
	}
	return appOf(entry), how(entry)
}

func (s service) Run(_ context.Context, command []string) error { return s.Apps.Run(command) }

func (s service) Handlers(_ context.Context, kind string) (Handlers, error) {
	mimeType, err := typeOf(s.Files, kind)
	if err != nil {
		return Handlers{}, err
	}
	handlers := Handlers{Type: mimeType, Apps: appsOf(s.Resolver().Apps(mimeType))}
	if len(handlers.Apps) > 0 {
		handlers.Apps[0].Default = true
	}
	return handlers, nil
}

func (s service) SetDefault(ctx context.Context, kind, name string) (Default, error) {
	mimeType, err := typeOf(s.Files, kind)
	if err != nil {
		return Default{}, err
	}
	entry, err := s.Find(name)
	if err != nil {
		return Default{}, err
	}
	store, err := s.portal(ctx)
	if err != nil {
		return Default{}, err
	}
	app := appOf(entry)
	app.Default = true
	return Default{Type: mimeType, App: &app}, s.Resolver().SetDefaults(ctx, store, entry.ID, []string{mimeType}, permissions.HostApp)
}

func (s service) ResetDefault(ctx context.Context, kind string) (Default, error) {
	mimeType, err := typeOf(s.Files, kind)
	if err != nil {
		return Default{}, err
	}
	store, err := s.portal(ctx)
	if err != nil {
		return Default{}, err
	}
	if err := s.Resolver().ResetDefaults(ctx, store, []string{mimeType}); err != nil {
		return Default{}, err
	}
	s.Apps = launch.On(s.session)
	return currentDefault(ctx, s, mimeType)
}

func (s service) portal(ctx context.Context) (permissions.Store, error) {
	conn, err := s.session(ctx)
	if err != nil {
		return permissions.Store{}, locale.Wrap(err, "app-error-reach-portal")
	}
	return permissions.Store{Conn: conn}, nil
}

// typeOf is the MIME type that kind says: itself, a file name's ending
// such as .png, or a link's beginning such as https:.
func typeOf(files *mime.Database, kind string) (string, error) {
	if scheme, ok := strings.CutSuffix(kind, ":"); ok && scheme != "" {
		return opener.SchemeType(scheme), nil
	}
	if strings.Contains(kind, "/") {
		return files.Canonical(kind), nil
	}
	if strings.HasPrefix(kind, ".") {
		if known := files.TypeByName("file" + kind); known != mime.Unknown {
			return known, nil
		}
		return "", locale.Fail("app-error-unknown-ending", locale.Str("ending", kind))
	}
	return "", op.Fail(op.Misused, "app-error-not-type", locale.Str("value", strconv.Quote(kind)))
}
