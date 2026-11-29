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

	"github.com/stubbedev/lys/lib/fileuri"

	"github.com/stubbedev/lys/desktop/desktopentry"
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

// String is the target as it was given: the path or the URI.
func (t Target) String() string {
	if t.path != "" {
		return t.path
	}
	return t.uri
}

func (t Target) launchURI() string {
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

// mimeType is t's mimetype: x-scheme-handler/<scheme> for a URI, the
// file's type for a path.
func (r Resolver) mimeType(t Target) (string, error) {
	if t.path == "" {
		return "x-scheme-handler/" + t.scheme, nil
	}
	return r.mime.TypeOfFile(t.path)
}

// handler is the app t opens with, its mimetype's Default, and the
// mimetype; a *NoHandlerError when it has none.
func (r Resolver) handler(t Target) (desktopentry.App, string, error) {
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

// open opens t with its handler in ctx.
func (r Resolver) open(t Target, ctx desktopentry.LaunchContext) error {
	app, mimeType, err := r.handler(t)
	if err != nil {
		return err
	}
	if err := app.Open(t.launchURI(), ctx); err != nil {
		return fmt.Errorf("opener: open %s (%s) with %s: %w", t, mimeType, app.ID, err)
	}
	return nil
}

// Open parses target and opens it with the user's default app for it,
// from the apps and mimeapps.list files as they are now.
func Open(target string, ctx desktopentry.LaunchContext) error {
	t, err := ParseTarget(target)
	if err != nil {
		return err
	}
	return System().open(t, ctx)
}

// Opener is Open as a lys app's application opens with it
// (app.WithOpener): uri with its default app, raised by token, a
// Terminal=true app inside the terminal terminal finds. It reports a
// target no app opens as unhandled, so the portal's app chooser lets
// the user pick one.
func Opener(terminal func() (string, error)) func(uri, token string) (bool, error) {
	return func(uri, token string) (bool, error) {
		err := Open(uri, desktopentry.LaunchContext{ActivationToken: token, Terminal: terminal})
		if _, none := errors.AsType[*NoHandlerError](err); none {
			return false, nil
		}
		return true, err
	}
}
