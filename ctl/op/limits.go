package op

import (
	"context"

	"github.com/stubbedev/lys/ctl/locale"
)

// Scope is a kind of thing that whoever runs an operation may be kept off.
type Scope string

const (
	// Account is a mail account, by its id.
	Account Scope = "account"
	// Folder is a mail folder, by its name.
	Folder Scope = "folder"
	// App is an app, by its id.
	App Scope = "app"
	// Path is a file on this computer.
	Path Scope = "path"
	// Tree is a file on this computer with all that is below it.
	Tree Scope = "tree"
	// LauncherRow is what the launcher finds, by its id.
	LauncherRow Scope = "launcher row"
)

// Limits reports whether whoever runs an operation may reach what is called
// name in scope. What they may not is not there for them: it is in no result,
// and naming it fails as any other unknown name does.
type Limits func(scope Scope, name string) bool

// Require is the error of an operation that needs what is called name.
func (l Limits) Require(scope Scope, name string) error {
	if l(scope, name) {
		return nil
	}
	return Fail(Failed, scope.unknown(), locale.Str("name", name))
}

// unknown is the message of a name in the scope that is not there.
func (s Scope) unknown() locale.Key {
	switch s {
	case Account:
		return "ctl-error-unknown-account"
	case Folder:
		return "ctl-error-unknown-folder"
	case App:
		return "ctl-error-unknown-app"
	case Path, Tree:
		return "ctl-error-unknown-path"
	case LauncherRow:
		return "ctl-error-unknown-launcher-row"
	}
	panic("op: no scope " + string(s))
}

type limitsKey struct{}

// WithLimits runs operations within limits.
func WithLimits(ctx context.Context, limits Limits) context.Context {
	return context.WithValue(ctx, limitsKey{}, limits)
}

// Within is service whose client keep narrows to limits, for a run that has
// some. A run without them, such as one of lysctl, gets the client as it is.
func Within[S any](service Service[S], keep func(S, Limits) S) Service[S] {
	dial := service.Dial
	service.limited = true
	service.Dial = func(ctx context.Context) (S, error) {
		client, err := dial(ctx)
		limits, ok := ctx.Value(limitsKey{}).(Limits)
		if err != nil || !ok {
			return client, err
		}
		return keep(client, limits), nil
	}
	return service
}
