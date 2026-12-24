// Package session is the operations on the session as a whole: locking it,
// suspending the machine, and ending it.
package session

import (
	"context"
	"strconv"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/logind"
)

// Noun is `lysctl session`.
func Noun(c *dial.Connections) op.Noun { return noun(onShell(c), onLogind(c), onSession(c)) }

func noun(shell op.Service[locker], machine op.Service[machine], session op.Service[leaver]) op.Noun {
	return op.Noun{
		Name:    "session",
		Area:    op.System,
		Summary: locale.Key("session-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{lock(shell), logout(session), suspend(machine), reboot(machine), shutdown(machine)}
		},
	}
}

func lock(on op.Service[locker]) op.Operation {
	return op.New(on, op.Spec[locker, op.None, op.None]{
		Verb: "lock", Effect: op.Write, Public: true,
		Summary: locale.Key("session-lock"),
		Help:    locale.Key("session-lock-help"),
		Run:     func(ctx context.Context, l locker, _ op.None) (op.None, error) { return op.None{}, l.Lock(ctx) },
		View:    op.Done,
	})
}

func logout(on op.Service[leaver]) op.Operation {
	return op.New(on, op.Spec[leaver, op.None, op.None]{
		Verb: "logout", Effect: op.Destructive, Public: true,
		Summary: locale.Key("session-logout"),
		Help:    locale.Key("session-logout-help"),
		Confirm: func(op.None) locale.Text { return locale.Key("session-logout-confirm") },
		Run:     func(ctx context.Context, l leaver, _ op.None) (op.None, error) { return op.None{}, l.Logout(ctx) },
		View:    op.Done,
	})
}

// sleep is a way for the machine to sleep, by logind's name for it.
type sleep struct{ logind.PowerAction }

func (sleep) Values() []string {
	all := logind.SleepActions()
	names := make([]string, len(all))
	for i, a := range all {
		names[i] = a.String()
	}
	return names
}

func (s *sleep) UnmarshalText(text []byte) error {
	action, ok := logind.SleepActionNamed(string(text))
	if !ok {
		return locale.Fail("session-error-no-sleep", locale.Str("value", strconv.Quote(string(text))))
	}
	s.PowerAction = action
	return nil
}

type suspendParams struct{ How sleep }

func suspend(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, suspendParams, op.None]{
		Verb: "suspend", Effect: op.Write, Public: true, WaitsForUser: true,
		Summary:  locale.Key("session-suspend"),
		Help:     locale.Say("session-suspend-help", locale.Str("auto", logind.AutoSleep.String())),
		Examples: []op.Example{{Args: logind.Hibernate.String(), Does: locale.Key("session-suspend-example-1")}},
		Params: func(p *suspendParams) []op.Param {
			p.How = sleep{logind.AutoSleep}
			return []op.Param{op.OptionalArg("how", &p.How, locale.Key("session-suspend-how"))}
		},
		Run: func(ctx context.Context, m machine, p suspendParams) (op.None, error) {
			return op.None{}, m.Suspend(ctx, p.How.PowerAction)
		},
		View: op.Done,
	})
}

func reboot(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, op.None]{
		Verb: "reboot", Effect: op.Destructive, Public: true, WaitsForUser: true,
		Summary: locale.Key("session-reboot"),
		Confirm: func(op.None) locale.Text { return locale.Key("session-reboot-confirm") },
		Run:     func(ctx context.Context, m machine, _ op.None) (op.None, error) { return op.None{}, m.Reboot(ctx) },
		View:    op.Done,
	})
}

func shutdown(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, op.None]{
		Verb: "shutdown", Effect: op.Destructive, Public: true, WaitsForUser: true,
		Summary: locale.Key("session-shutdown"),
		Confirm: func(op.None) locale.Text { return locale.Key("session-shutdown-confirm") },
		Run:     func(ctx context.Context, m machine, _ op.None) (op.None, error) { return op.None{}, m.PowerOff(ctx) },
		View:    op.Done,
	})
}
