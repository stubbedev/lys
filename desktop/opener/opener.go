// Package opener is the one place lys decides which app opens what, and
// opens it: the target's mimetype (x-scheme-handler/<scheme> for a URI,
// the shared-mime-info glob and magic answer for a file), the app the
// XDG mime-apps spec resolves for it (Resolver), launched through its
// desktop entry. Every lys component that opens a file or URI, offers
// the apps for one or names a default goes through it, and so does
// lys's portal backend where it picks apps.
package opener

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
)

// Target is what Open opens: an absolute local path, or a URI with a
// scheme other than file.
type Target struct {
	path   string
	uri    string
	scheme string
}

// ParseTarget reads s as an absolute path, a file:// URI (taken as the
// path it names) or a URI with any other scheme.
func ParseTarget(s string) (Target, error) {
	if filepath.IsAbs(s) {
		return Target{path: s}, nil
	}
	name, ok := scheme(s)
	if !ok {
		return Target{}, fmt.Errorf("opener: %q is neither an absolute path nor a URI", s)
	}
	if name != "file" {
		return Target{uri: s, scheme: name}, nil
	}
	path, ok := fileuri.Path(s)
	if !ok {
		return Target{}, fmt.Errorf("opener: file URI %q names no path", s)
	}
	return Target{path: path}, nil
}

// ParseTargetIn reads s as ParseTarget does, except that a relative
// path is the path under the absolute directory dir returns, which is
// asked only for one.
func ParseTargetIn(s string, dir func() (string, error)) (Target, error) {
	if s == "" || filepath.IsAbs(s) {
		return ParseTarget(s)
	}
	if _, ok := scheme(s); ok {
		return ParseTarget(s)
	}
	base, err := dir()
	if err != nil {
		return Target{}, fmt.Errorf("opener: resolve the relative path %q: %w", s, err)
	}
	if !filepath.IsAbs(base) {
		return Target{}, fmt.Errorf("opener: resolve the relative path %q: %q is not an absolute directory", s, base)
	}
	return Target{path: filepath.Join(base, s)}, nil
}

// String is the target as it was given: the path or the URI.
func (t Target) String() string {
	if t.path != "" {
		return t.path
	}
	return t.uri
}

// URI is the target as a URI: a path as its file:// URI.
func (t Target) URI() string {
	if t.path != "" {
		return fileuri.FromPath(t.path)
	}
	return t.uri
}

func scheme(s string) (string, bool) {
	name, _, ok := strings.Cut(s, ":")
	if !ok || name == "" || !isAlpha(name[0]) {
		return "", false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if !isAlpha(c) && (c < '0' || c > '9') && c != '+' && c != '-' && c != '.' {
			return "", false
		}
	}
	return strings.ToLower(name), true
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// NoHandlerError is a target whose mimetype, and every parent type of
// it, no installed app opens.
type NoHandlerError struct {
	Target   Target
	MIMEType string
}

func (e *NoHandlerError) Error() string {
	return fmt.Sprintf("opener: no application opens %s (%s)", e.Target, e.MIMEType)
}

// SchemeType is the mimetype of the URIs of a scheme: what an app that
// opens them declares.
func SchemeType(scheme string) string { return "x-scheme-handler/" + strings.ToLower(scheme) }

// mimeType is t's mimetype: x-scheme-handler/<scheme> for a URI, with a "+" and
// its kind for a link to something in an app of lys, which each app opens its
// own of, and the file's type for a path. A lys: link to nothing is an error:
// what opens those by their scheme alone asks here.
func (r Resolver) mimeType(t Target) (string, error) {
	if t.path == "" {
		if t.scheme+":" != urischeme.Lys {
			return SchemeType(t.scheme), nil
		}
		a, err := link.Parse(t.uri)
		if err != nil {
			return "", err
		}
		return SchemeType(t.scheme + "+" + string(a.Kind)), nil
	}
	return r.mime.TypeOfFile(t.path)
}

// Handler is the app t opens with, its mimetype's Default, and the
// mimetype; a *NoHandlerError when it has none.
func (r Resolver) Handler(t Target) (desktopentry.App, string, error) {
	mimeType, err := r.mimeType(t)
	if err != nil {
		return desktopentry.App{}, "", fmt.Errorf("opener: open %s: %w", t, err)
	}
	app, ok := r.Default(mimeType)
	if !ok {
		return desktopentry.App{}, mimeType, &NoHandlerError{Target: t, MIMEType: mimeType}
	}
	return app, mimeType, nil
}

// Open parses target and opens it in ctx with its default app, typed
// by r's mimetype database.
func (r Resolver) Open(target string, ctx desktopentry.LaunchContext) error {
	t, err := ParseTarget(target)
	if err != nil {
		return err
	}
	app, mimeType, err := r.Handler(t)
	if err != nil {
		return err
	}
	if err := app.Open(t.URI(), ctx); err != nil {
		return fmt.Errorf("opener: open %s (%s) with %s: %w", t, mimeType, app.ID, err)
	}
	return nil
}

// Opener is Open as a lys app's application opens with it
// (app.WithOpener): uri with its default app in the resolver resolve
// gives for each open (an Index's Wait, the last build), raised by
// token, a Terminal=true app inside the terminal terminal finds, its
// Exec started by spawner. It reports a target no app opens as
// unhandled, so the portal's app chooser lets the user pick one.
func Opener(resolve func() Resolver, terminal func() (string, error), spawner *spawn.Spawner) func(uri, token string) (bool, error) {
	return func(uri, token string) (bool, error) {
		err := resolve().Open(uri, desktopentry.LaunchContext{ActivationToken: token, Terminal: terminal, Spawner: spawner})
		if _, none := errors.AsType[*NoHandlerError](err); none {
			return false, nil
		}
		return true, err
	}
}

// OpenOnce opens uri as Opener does, for a program that seldom opens anything
// and keeps no index. That no app opens uri is an error.
func OpenOnce(uri, token string) error {
	apps := NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	opened, err := Opener(apps.Wait, nil, spawn.New())(uri, token)
	if err == nil && !opened {
		return fmt.Errorf("no program opens %s", uri)
	}
	return err
}
