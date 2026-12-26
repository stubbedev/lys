// Command xdg-open is the lys session's xdg-open: it opens one file or
// URL with the app lys's opener resolves for it, as every lys component
// opens one, and asks through the OpenURI portal, whose app chooser
// lets the user pick, for a type no app is the default for. It keeps
// xdg-utils' command line and exit statuses, so callers of xdg-open
// see no difference but the app that opens.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/buildinfo"
	"github.com/stubbedev/lys/lib/xdg"
)

// status is what xdg-open exits with, as xdg-utils documents it.
type status int

const (
	statusOK status = iota
	statusSyntax
	statusMissingFile
	statusNoTool
	statusFailed
)

// failure is what went wrong and the status it ends xdg-open with.
type failure struct {
	status status
	err    error
}

func fail(s status, err error) *failure { return &failure{status: s, err: err} }

const usage = `xdg-open - opens a file or URL in the user's preferred application

Synopsis

xdg-open { file | URL }

xdg-open { --help | --manual | --version }

Use 'man xdg-open' or 'xdg-open --manual' for additional info.
`

const manual = `NAME
    xdg-open - opens a file or URL in the user's preferred application

SYNOPSIS
    xdg-open { file | URL }
    xdg-open { --help | --manual | --version }

DESCRIPTION
    xdg-open opens a file or URL in the user's preferred application: the
    app the XDG mime-apps lists name the default for its type, which lys
    reads as every lys app does. A type no app is the default for is
    handed to the OpenURI portal, whose app chooser asks the user. A
    relative path is taken under the working directory; a file:// URL
    names a local file.

EXIT CODES
    0  Success
    1  Error in command line syntax
    2  The file passed on the command line does not exist
    3  A required tool could not be found: no OpenURI portal answers
    4  The action failed
`

// session is what xdg-open opens with: the opener's resolver, the
// terminal a Terminal=true app runs in, the spawner that starts the app
// and is waited on for it to reach a systemd scope of its own, the
// OpenURI portal, and the working directory a relative path is taken
// under.
type session struct {
	resolve  func() opener.Resolver
	terminal func() (string, error)
	spawner  *spawn.Spawner
	portal   func(uri string) error
	dir      func() (string, error)
}

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr, session{
		resolve:  func() opener.Resolver { return opener.Scan(xdg.OS, mime.Load(xdg.OS.DataSearchPath())) },
		terminal: configuredTerminal,
		spawner:  spawn.New(),
		portal:   func(uri string) error { return portalOpen(context.Background(), uri) },
		dir:      os.Getwd,
	})))
}

// configuredTerminal is the terminal the desktop config's launcher
// names, found as every lys component finds it.
func configuredTerminal() (string, error) {
	svc, err := config.LoadUser(os.Getenv, config.StderrDiagnostics)
	if err != nil {
		return "", err
	}
	return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv)
}

// run is xdg-open with args, having said on stderr what went wrong.
func run(args []string, stdout, stderr io.Writer, s session) status {
	if text, ok := common(args); ok {
		if _, err := io.WriteString(stdout, text); err != nil {
			_, _ = fmt.Fprintf(stderr, "xdg-open: %v\n", err)
			return statusFailed
		}
		return statusOK
	}
	f := open(args, s)
	if f == nil {
		return statusOK
	}
	_, _ = fmt.Fprintf(stderr, "xdg-open: %v\n", f.err)
	if f.status == statusSyntax {
		_, _ = io.WriteString(stderr, "Try 'xdg-open --help' for more information.\n")
	}
	return f.status
}

// common is what the first of xdg-utils' common options among args
// prints, as xdg-utils looks for them before anything else.
func common(args []string) (string, bool) {
	i := slices.IndexFunc(args, func(a string) bool { return a == "--help" || a == "--manual" || a == "--version" })
	if i < 0 {
		return "", false
	}
	switch args[i] {
	case "--help":
		return usage, true
	case "--manual":
		return manual, true
	default:
		return "xdg-open (lys) " + buildinfo.Version() + "\n", true
	}
}

// argument is the one file or URL args name.
func argument(args []string) (string, *failure) {
	target := ""
	for _, a := range args {
		switch {
		case len(a) > 0 && a[0] == '-':
			return "", fail(statusSyntax, fmt.Errorf("unexpected option '%s'", a))
		case target != "":
			return "", fail(statusSyntax, fmt.Errorf("unexpected argument '%s'", a))
		}
		target = a
	}
	if target == "" {
		return "", fail(statusSyntax, errors.New("file or URL argument missing"))
	}
	return target, nil
}

// open opens the target args name with its default app, or through the
// portal when it has none.
func open(args []string, s session) *failure {
	arg, f := argument(args)
	if f != nil {
		return f
	}
	target, err := opener.ParseTargetIn(arg, s.dir)
	if err != nil {
		return fail(statusSyntax, err)
	}
	app, mimeType, err := s.resolve().Handler(target)
	if _, none := errors.AsType[*opener.NoHandlerError](err); none {
		err := s.portal(target.URI())
		if err == nil {
			return nil
		}
		code := statusFailed
		if errors.Is(err, errNoPortal) {
			code = statusNoTool
		}
		return fail(code, fmt.Errorf("no application is the default for %s (%s), and asking the portal failed: %w", target, mimeType, err))
	}
	if errors.Is(err, fs.ErrNotExist) {
		return fail(statusMissingFile, fmt.Errorf("file '%s' does not exist: %w", target, err))
	}
	if err != nil {
		return fail(statusFailed, err)
	}
	err = app.Open(target.URI(), desktopentry.LaunchContext{Terminal: s.terminal, Spawner: s.spawner})
	s.spawner.Settle()
	if err != nil {
		return fail(statusFailed, fmt.Errorf("open %s (%s) with %s: %w", target, mimeType, app.ID, err))
	}
	return nil
}
