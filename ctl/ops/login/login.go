// Package login is what a user asks of the login screen from a session.
package login

import (
	"context"
	"os"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/program"
)

// Noun is `lysctl login`.
func Noun() op.Noun {
	return noun(onDisplayManager(dmsocket.DefaultRuntimeDir, os.Getenv), onLockScreen())
}

func noun(on op.Service[displayManager], lock op.Service[lockScreen]) op.Noun {
	return op.Noun{
		Name:    "login",
		Area:    op.System,
		Summary: locale.Key("login-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{switchUser(on), applyConfig(on), recordCursor(on), checkPAM(lock)}
		},
	}
}

func switchUser(on op.Service[displayManager]) op.Operation {
	return op.New(on, op.Spec[displayManager, op.None, op.None]{
		Verb: "switch-user", Effect: op.Write,
		Summary: locale.Key("login-switch-user"),
		Help:    locale.Key("login-switch-user-help"),
		Run: func(ctx context.Context, d displayManager, _ op.None) (op.None, error) {
			return op.None{}, d.SwitchUser(ctx)
		},
		View: op.Done,
	})
}

// Written is the file a request went to.
type Written struct {
	Path string `json:"path"`
}

func applyConfig(on op.Service[displayManager]) op.Operation {
	return op.New(on, op.Spec[displayManager, op.File, Written]{
		Verb: "apply-config", Effect: op.Write, WaitsForUser: true,
		Summary:  locale.Key("login-apply-config"),
		Help:     locale.Say("login-apply-config-help", locale.Str("program", program.Login)),
		Examples: []op.Example{{Args: "greeter.yaml", Does: locale.Key("login-apply-config-example-1")}},
		Params: func(file *op.File) []op.Param {
			return []op.Param{op.Arg("file", file, locale.Key("login-apply-config-file"))}
		},
		Files: func(_ context.Context, _ displayManager, file *op.File) (op.Files, error) {
			return op.Files{Reads: []string{string(*file)}}, nil
		},
		Run: func(ctx context.Context, d displayManager, file op.File) (Written, error) {
			path, err := d.ApplyConfig(ctx, string(file))
			return Written{Path: path}, err
		},
		View: func(w Written) op.Document { return op.Answer(op.Text(w.Path)) },
	})
}

// Recorded is the file the cursor of the session went to, none for a session
// that names no cursor.
type Recorded struct {
	Path string `json:"path,omitempty"`
}

func recordCursor(on op.Service[displayManager]) op.Operation {
	return op.New(on, op.Spec[displayManager, op.None, Recorded]{
		Verb: "record-cursor", Effect: op.Write,
		Summary: locale.Key("login-record-cursor"),
		Help:    locale.Say("login-record-cursor-help", locale.Str("shell", identity.Name)),
		Run: func(ctx context.Context, d displayManager, _ op.None) (Recorded, error) {
			path, err := d.RecordCursor(ctx)
			return Recorded{Path: path}, err
		},
		View: func(r Recorded) op.Document {
			if r.Path == "" {
				return op.Answer(op.Message(locale.Key("login-record-cursor-none")))
			}
			return op.Answer(op.Text(r.Path))
		},
	})
}

func checkPAM(on op.Service[lockScreen]) op.Operation {
	return op.New(on, op.Spec[lockScreen, string, op.None]{
		Verb: "check-pam", Effect: op.Read,
		Summary:  locale.Key("login-check-pam"),
		Help:     locale.Key("login-check-pam-help"),
		Examples: []op.Example{{Args: "login", Does: locale.Key("login-check-pam-example-1")}},
		Params: func(service *string) []op.Param {
			return []op.Param{op.Arg("service", service, locale.Key("login-check-pam-service"))}
		},
		Run: func(ctx context.Context, l lockScreen, service string) (op.None, error) {
			return op.None{}, l.CheckPAM(ctx, service)
		},
		View: op.Done,
	})
}
