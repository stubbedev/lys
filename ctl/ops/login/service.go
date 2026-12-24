package login

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/greeterconfig"
	"github.com/stubbedev/lys/login/program"
)

type displayManager interface {
	SwitchUser(context.Context) error
	// ApplyConfig changes the login screen to what file says and is the file
	// the change went to.
	ApplyConfig(ctx context.Context, file string) (string, error)
	// RecordCursor is the file the session's cursor went to, "" when the
	// session names none.
	RecordCursor(context.Context) (string, error)
}

type lockScreen interface {
	CheckPAM(ctx context.Context, service string) error
}

func onDisplayManager(runtimeDir string, env xdg.Env) op.Service[displayManager] {
	return op.Service[displayManager]{
		Name: locale.Key("login-service-display-manager"), Provider: program.Daemon, Kind: kindOf,
		Dial: func(context.Context) (displayManager, error) { return sockets{dir: runtimeDir, env: env}, nil },
	}
}

func kindOf(err error) op.Kind {
	if errors.Is(err, dmsocket.ErrNoDaemon) {
		return op.NotRunning
	}
	refused, ok := errors.AsType[*dmsocket.RefusedError](err)
	if errors.Is(err, greeterconfig.ErrInvalid) || ok && refused.Refusal != dmsocket.Failed {
		return op.Refused
	}
	return op.Failed
}

type sockets struct {
	dir string
	env xdg.Env
}

func (s sockets) SwitchUser(ctx context.Context) error {
	_, err := dmsocket.Switch.Send(ctx, s.dir, dmsocket.SwitchRequest{})
	return err
}

func (s sockets) ApplyConfig(ctx context.Context, file string) (string, error) {
	change, err := greeterconfig.Stage(file)
	if err != nil {
		return "", err
	}
	return dmsocket.Apply.Send(ctx, s.dir, change)
}

func (s sockets) RecordCursor(ctx context.Context) (string, error) {
	cursor, ok, err := cursorrecord.FromEnv(s.env)
	if err != nil || !ok {
		return "", err
	}
	return dmsocket.Cursor.Send(ctx, s.dir, cursor)
}

func onLockScreen() op.Service[lockScreen] {
	return op.Service[lockScreen]{
		Name: locale.Key("login-service-lock-screen"), Provider: program.Login,
		Dial: func(context.Context) (lockScreen, error) {
			path, err := exec.LookPath(program.Login)
			if err != nil {
				return nil, op.Kinded(op.NotRunning, err)
			}
			return installed(path), nil
		},
	}
}

// installed is the path of lys-login, which asks PAM itself: the answer is
// about the PAM that the lock screen loads.
type installed string

const checkPAMMode = "check-pam"

func (l installed) CheckPAM(ctx context.Context, service string) error {
	var said strings.Builder
	cmd := exec.CommandContext(ctx, string(l), checkPAMMode, service) //nolint:gosec // the installed lys-login
	cmd.Stderr = &said
	err := cmd.Run()
	if _, ended := errors.AsType[*exec.ExitError](err); ended && ctx.Err() == nil && said.Len() > 0 {
		return &locale.Error{Text: locale.Verbatim(strings.TrimPrefix(strings.TrimSpace(said.String()), program.Login+" "+checkPAMMode+": "))}
	}
	if err != nil {
		return locale.Wrap(errors.Join(ctx.Err(), err), "login-error-run", locale.Str("program", string(l)), locale.Str("mode", checkPAMMode))
	}
	return nil
}
