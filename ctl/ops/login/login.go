// Package login is what a user asks of the login screen from a session.
package login

import (
	"context"
	"os"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/login/dmsocket"
)

// Noun is `lysctl login`.
func Noun() op.Noun {
	return noun(onDisplayManager(dmsocket.DefaultRuntimeDir, os.Getenv), onLockScreen())
}

func noun(on op.Service[displayManager], lock op.Service[lockScreen]) op.Noun {
	return op.Noun{
		Name:    "login",
		Area:    op.System,
		Summary: "The login screen, and switching to another user",
		Declare: func() []op.Operation {
			return []op.Operation{switchUser(on), applyConfig(on), recordCursor(on), checkPAM(lock)}
		},
	}
}

func switchUser(on op.Service[displayManager]) op.Operation {
	return op.New(on, op.Spec[displayManager, op.None, op.None]{
		Verb: "switch-user", Effect: op.Write,
		Summary: "Lock the sessions that run and show the login screen for another user",
		Help:    "Only root and the users with a session started from the login screen may.",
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
		Summary:  "Change the login screen to the login settings of a file",
		Help:     "The file holds a login table, or its keys at the top level. It answers with the file the change was written to. Without a session started from the login screen, polkit asks for an administrator. Where greetd runs the login screen, root changes it with lys-login apply-config.",
		Examples: []op.Example{{Args: "greeter.yaml", Does: "show what greeter.yaml sets on the next login screen"}},
		Params:   func(file *op.File) []op.Param { return []op.Param{op.Arg("file", file, "The YAML file")} },
		Files: func(_ context.Context, _ displayManager, file op.File) (op.Files, error) {
			return op.Files{Reads: []string{string(file)}}, nil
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
		Summary: "Have the next login screen show the cursor of this session",
		Help:    "It reads XCURSOR_THEME, and XCURSOR_SIZE or HYPRCURSOR_SIZE. lys-shell does this as it starts.",
		Run: func(ctx context.Context, d displayManager, _ op.None) (Recorded, error) {
			path, err := d.RecordCursor(ctx)
			return Recorded{Path: path}, err
		},
		View: func(r Recorded) op.Document {
			if r.Path == "" {
				return op.Answer(op.Text("The session names no cursor, so nothing was recorded"))
			}
			return op.Answer(op.Text(r.Path))
		},
	})
}

func checkPAM(on op.Service[lockScreen]) op.Operation {
	return op.New(on, op.Spec[lockScreen, string, op.None]{
		Verb: "check-pam", Effect: op.Read,
		Summary:  "Check that the lock screen can unlock you through a PAM service",
		Help:     "It asks for no password and counts no failed attempt. It fails with the reason when the service cannot.",
		Examples: []op.Example{{Args: "login", Does: "check the service before login.lock.pam-service names it"}},
		Params:   func(service *string) []op.Param { return []op.Param{op.Arg("service", service, "The PAM service")} },
		Run: func(ctx context.Context, l lockScreen, service string) (op.None, error) {
			return op.None{}, l.CheckPAM(ctx, service)
		},
		View: op.Done,
	})
}
