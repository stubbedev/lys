// Package session is the operations on the session as a whole: locking it,
// suspending the machine, and ending it.
package session

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/logind"
)

// Noun is `lysctl session`.
func Noun(c *dial.Connections) op.Noun { return noun(onShell(c), onLogind(c), onSession(c)) }

func noun(shell op.Service[locker], machine op.Service[machine], session op.Service[leaver]) op.Noun {
	return op.Noun{
		Name:    "session",
		Area:    op.System,
		Summary: "Locking the session, logging out, and suspending or turning off the machine",
		Declare: func() []op.Operation {
			return []op.Operation{lock(shell), logout(session), suspend(machine), reboot(machine), shutdown(machine)}
		},
	}
}

func lock(on op.Service[locker]) op.Operation {
	return op.New(on, op.Spec[locker, op.None, op.None]{
		Verb: "lock", Effect: op.Write, Public: true,
		Summary: "Lock the session, and return once it is locked",
		Help:    "It fails, and the session is not locked, while login.lock.enabled is off or when the compositor refuses the lock.",
		Run:     func(ctx context.Context, l locker, _ op.None) (op.None, error) { return op.None{}, l.Lock(ctx) },
		View:    op.Done,
	})
}

func logout(on op.Service[leaver]) op.Operation {
	return op.New(on, op.Spec[leaver, op.None, op.None]{
		Verb: "logout", Effect: op.Destructive, Public: true,
		Summary: "Log out of the session",
		Help:    "lys-wm exits when it runs. Otherwise logind ends the session of the caller, or the graphical one when the caller has none.",
		Confirm: func(op.None) string { return "Log out and close every app of the session?" },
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
		return fmt.Errorf("logind has no sleep called %q", text)
	}
	s.PowerAction = action
	return nil
}

type suspendParams struct{ How sleep }

func suspend(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, suspendParams, op.None]{
		Verb: "suspend", Effect: op.Write, Public: true, WaitsForUser: true,
		Summary:  "Suspend the machine, or hibernate it",
		Help:     "auto suspends, and hibernates later where logind allows that without asking. The way the idle policy and the power menu sleep is idle.suspend-action.",
		Examples: []op.Example{{Args: logind.Hibernate.String(), Does: "write the memory to disk and turn off"}},
		Params: func(p *suspendParams) []op.Param {
			p.How = sleep{logind.AutoSleep}
			return []op.Param{op.OptionalArg("how", &p.How, "How to sleep")}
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
		Summary: "Restart the machine",
		Confirm: func(op.None) string { return "Restart the machine and close every app?" },
		Run:     func(ctx context.Context, m machine, _ op.None) (op.None, error) { return op.None{}, m.Reboot(ctx) },
		View:    op.Done,
	})
}

func shutdown(on op.Service[machine]) op.Operation {
	return op.New(on, op.Spec[machine, op.None, op.None]{
		Verb: "shutdown", Effect: op.Destructive, Public: true, WaitsForUser: true,
		Summary: "Turn the machine off",
		Confirm: func(op.None) string { return "Turn the machine off and close every app?" },
		Run:     func(ctx context.Context, m machine, _ op.None) (op.None, error) { return op.None{}, m.PowerOff(ctx) },
		View:    op.Done,
	})
}
