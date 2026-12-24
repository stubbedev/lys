// Package op declares what lysctl and lys-mcp can do. An Operation is
// declared once, over a typed set of parameters and a typed result; the
// command with its flags, help and completions, the JSON schema of its
// parameters and the reference of the manual all derive from it. The
// package knows nothing of how a result is shown: a view describes it as
// a Document, which a frontend renders.
package op

import (
	"cmp"
	"context"
	"iter"
	"reflect"
	"slices"
	"time"
)

// Effect says what running an operation does to the desktop.
type Effect uint8

const (
	// Read only reads state.
	Read Effect = iota + 1
	// Write changes state in a way that can be undone or redone.
	Write
	// Destructive loses data, reaches the outside world for good or ends
	// the session: deleting, sending, running commands, powering off.
	Destructive
)

func (e Effect) String() string {
	return [...]string{Read: "read", Write: "write", Destructive: "destructive"}[e]
}

// Area is the part of the desktop a noun belongs to, which the help and
// the reference group the nouns by.
type Area uint8

// The areas, in the order they are listed.
const (
	Shell Area = iota
	Compositor
	Media
	System
	Apps
	areaCount
)

func (a Area) String() string {
	return [areaCount]string{Shell: "Shell", Compositor: "Compositor", Media: "Media and capture", System: "System", Apps: "Apps"}[a]
}

// Areas is every area, in the order they are listed.
func Areas() []Area { return []Area{Shell, Compositor, Media, System, Apps} }

// Noun is one thing of the desktop and the operations on it: the first
// word of their commands.
type Noun struct {
	Name    string
	Summary string
	Area    Area
	// Declare makes the noun's operations. It runs only for a noun that is
	// used, so a command pays for the operations of its own noun alone.
	Declare func() []Operation
	// Compat is the program whose command line the noun takes too, nil for
	// none.
	Compat *Compat
}

// Operations is the noun's operations, each knowing its noun.
func (n Noun) Operations() []Operation {
	operations := n.Declare()
	for i := range operations {
		operations[i].noun = n.Name
	}
	return operations
}

// Example is one use of an operation: the arguments after its path, and
// what they do.
type Example struct {
	Args string
	Does string
}

// None is the parameters of an operation that takes none, and the result of
// one that has nothing to answer.
type None struct{}

// Done is the view of None.
func Done(None) Document { return nil }

// Spec declares an operation that runs once: S is the service it uses, P
// its parameters and R its result, which --json and an MCP client get as
// encoding/json writes it.
type Spec[S, P, R any] struct {
	Verb     string
	Summary  string
	Help     string
	Examples []Example
	Effect   Effect
	// Public says that none of its arguments and results can hold a secret,
	// or what somebody wrote for few to read, so that a log or a saved chat
	// may repeat them. Unless it is said, they are masked there. An argument
	// that is an op.Secret always is.
	Public bool
	// Params binds the parameters to the fields of a fresh P. A value it
	// gives an optional field is that parameter's default.
	Params func(*P) []Param
	// Confirm is the question a person answers before the operation runs,
	// for one that loses something for good; empty for no question.
	Confirm func(P) string
	// Changes is the files on this computer that a run puts somewhere, writes
	// over or takes away because its arguments name them or where they go. A
	// folder stands for all that is in it.
	Changes func(context.Context, S, P) ([]string, error)
	// WaitsForUser marks an operation that ends when the person has done
	// something, such as picking a region, so no answer is overdue.
	WaitsForUser bool
	// Timeout is how long the answer may take, for an operation that needs
	// more than the 25 seconds of any other.
	Timeout time.Duration
	Run     func(context.Context, S, P) (R, error)
	View    func(R) Document
}

// WatchSpec declares an operation that yields a value whenever what it
// watches changes, until its context ends.
type WatchSpec[S, P, R any] struct {
	Verb     string
	Summary  string
	Help     string
	Examples []Example
	Params   func(*P) []Param
	Run      func(context.Context, S, P) iter.Seq2[R, error]
	View     func(R) Document
}

// Operation is a declared operation, whatever its parameters and result.
type Operation struct {
	Verb     string
	Summary  string
	Help     string
	Examples []Example
	Effect   Effect
	// Streams reports a watch, which is run with Call.Watch; every other
	// operation is run with Call.Run.
	Streams bool
	// Confirms reports an operation whose calls may have a question.
	Confirms bool
	// ChangesFiles reports an operation whose calls tell which files they
	// change.
	ChangesFiles bool
	// Public reports that a log may repeat the arguments and the result.
	Public bool
	// Limited reports an operation that keeps to the limits of WithLimits.
	Limited bool
	// Returns is the type of Result.Data.
	Returns reflect.Type

	noun string
	call func() *Call
}

// Path is the operation's name: its noun, then its verb.
func (o Operation) Path() []string { return []string{o.noun, o.Verb} }

// Call prepares one run of the operation: its parameters, waiting for
// their values.
func (o Operation) Call() *Call {
	call := o.call()
	call.path = o.Path()
	return call
}

// New declares an operation on service.
func New[S, P, R any](service Service[S], spec Spec[S, P, R]) Operation {
	timeout := cmp.Or(spec.Timeout, answerTimeout)
	if spec.WaitsForUser {
		timeout = 0
	}
	params, confirm, changes, run, view := spec.Params, spec.Confirm, spec.Changes, spec.Run, spec.View
	return Operation{
		Verb: spec.Verb, Summary: spec.Summary, Help: spec.Help, Examples: spec.Examples,
		Effect: spec.Effect, Confirms: spec.Confirm != nil, ChangesFiles: spec.Changes != nil, Public: spec.Public, Limited: service.limited, Returns: reflect.TypeFor[R](),
		call: func() *Call {
			values, call := bind(service, params)
			call.timeout = timeout
			if confirm != nil {
				call.question = func() string { return confirm(*values) }
			}
			if changes != nil {
				call.changes = func(ctx context.Context) ([]string, error) {
					client, err := service.dial(ctx)
					if err != nil {
						return nil, err
					}
					return changes(ctx, client, *values)
				}
			}
			call.run = func(ctx context.Context) (Result, error) {
				client, err := service.dial(ctx)
				if err != nil {
					return Result{}, err
				}
				result, err := run(ctx, client, *values)
				if err != nil {
					return Result{}, service.explain(err)
				}
				return resultOf(result, view), nil
			}
			return call
		},
	}
}

// Watch declares an operation on service that streams.
func Watch[S, P, R any](service Service[S], spec WatchSpec[S, P, R]) Operation {
	return Operation{
		Verb: spec.Verb, Summary: spec.Summary, Help: spec.Help, Examples: spec.Examples,
		Effect: Read, Streams: true, Limited: service.limited, Returns: reflect.TypeFor[R](),
		call: func() *Call {
			values, call := bind(service, spec.Params)
			call.watch = func(ctx context.Context) iter.Seq2[Result, error] {
				return func(yield func(Result, error) bool) {
					client, err := service.dial(ctx)
					if err != nil {
						yield(Result{}, err)
						return
					}
					for result, err := range spec.Run(ctx, client, *values) {
						if err != nil {
							yield(Result{}, service.explain(err))
							return
						}
						if !yield(resultOf(result, spec.View), nil) {
							return
						}
					}
				}
			}
			return call
		},
	}
}

func bind[S, P any](service Service[S], params func(*P) []Param) (*P, *Call) {
	values := new(P)
	call := &Call{service: service.Name, provider: service.Provider}
	if params != nil {
		call.Params = slices.Clip(params(values))
	}
	return values, call
}

func resultOf[R any](result R, view func(R) Document) Result {
	return Result{Data: result, View: func() Document { return view(result) }}
}
