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

	"github.com/stubbedev/lys/ctl/locale"
)

// Effect says what running an operation does to the desktop.
type Effect uint8

const (
	// Read only reads state.
	Read Effect = iota + 1
	// Write changes state in a way that can be undone or redone.
	Write
	// Destructive loses data, reaches the outside world or ends the session:
	// deleting, sending, running commands, powering off. Some of it can be
	// taken back, which Undoes says.
	Destructive
)

func (e Effect) String() string {
	return [...]string{Read: "read", Write: "write", Destructive: "destructive"}[e]
}

// Undoes says when the result of an operation tells how to take back what it did.
type Undoes uint8

// When a result tells it.
const (
	Never Undoes = iota
	Sometimes
	Always
)

// Undoer is a result that tells how to take back what the operation did.
type Undoer interface{ Undoes() Undoes }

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

// Title is what the help calls the area.
func (a Area) Title() locale.Text {
	return [areaCount]locale.Key{Shell: "ctl-area-shell", Compositor: "ctl-area-compositor", Media: "ctl-area-media", System: "ctl-area-system", Apps: "ctl-area-apps"}[a]
}

// Areas is every area, in the order they are listed.
func Areas() []Area { return []Area{Shell, Compositor, Media, System, Apps} }

// Noun is one thing of the desktop and the operations on it: the first
// word of their commands.
type Noun struct {
	Name    string
	Summary locale.Text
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
	Does locale.Text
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
	Summary  locale.Text
	Help     locale.Text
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
	Confirm func(P) locale.Text
	// Files is the files that a run touches because its arguments name them or
	// where they go. It may change P to those files, which Run then touches and
	// nothing else.
	Files func(context.Context, S, *P) (Files, error)
	// Consent is the question a person answers each time a program makes the
	// call for them, as things are now; empty for no question. It may change P
	// to what it asked about, which Run then does that to and nothing else.
	Consent func(context.Context, S, *P) (locale.Text, error)
	// Subject names the thing a run acts on, as things are now, for a person
	// asked about the call; empty for nothing to name. It may change P to that
	// thing, which Run then acts on and nothing else.
	Subject func(context.Context, S, *P) (locale.Text, error)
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
	Summary  locale.Text
	Help     locale.Text
	Examples []Example
	// Effect is Read unless it says otherwise.
	Effect Effect
	Params func(*P) []Param
	Run    func(context.Context, S, P) iter.Seq2[R, error]
	View   func(R) Document
}

// Files is files on this computer. A folder stands for all that is in it.
type Files struct {
	// Reads is those whose content a run hands on, to its caller or elsewhere.
	Reads []string
	// Changes is those that a run puts somewhere, writes over or takes away.
	Changes []string
}

// Operation is a declared operation, whatever its parameters and result.
type Operation struct {
	Verb     string
	Summary  locale.Text
	Help     locale.Text
	Examples []Example
	Effect   Effect
	// Streams reports a watch, which is run with Call.Watch; every other
	// operation is run with Call.Run.
	Streams bool
	// Confirms reports an operation whose calls may have a question.
	Confirms bool
	// TellsFiles reports an operation whose calls tell which files they touch.
	TellsFiles bool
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

// Undoes says when the result tells how to take back what the operation did.
func (o Operation) Undoes() Undoes {
	if u, ok := reflect.TypeAssert[Undoer](reflect.Zero(o.Returns)); ok {
		return u.Undoes()
	}
	return Never
}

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
	params, confirm, touched, run, view := spec.Params, spec.Confirm, spec.Files, spec.Run, spec.View
	return Operation{
		Verb: spec.Verb, Summary: spec.Summary, Help: spec.Help, Examples: spec.Examples,
		Effect: spec.Effect, Confirms: spec.Confirm != nil, TellsFiles: spec.Files != nil, Public: spec.Public, Limited: service.limited, Returns: reflect.TypeFor[R](),
		call: func() *Call {
			values, call := bind(service, params)
			call.timeout = timeout
			if confirm != nil {
				call.question = func() locale.Text { return confirm(*values) }
			}
			if touched != nil {
				call.files = func(ctx context.Context) (Files, error) {
					client, err := service.dial(ctx)
					if err != nil {
						return Files{}, err
					}
					return touched(ctx, client, values)
				}
			}
			call.consent = asking(service, values, spec.Consent)
			call.subject = asking(service, values, spec.Subject)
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

// asking is what ask says of the call's values on the service, nil for no
// ask.
func asking[S, P any](service Service[S], values *P, ask func(context.Context, S, *P) (locale.Text, error)) func(context.Context) (locale.Text, error) {
	if ask == nil {
		return nil
	}
	return func(ctx context.Context) (locale.Text, error) {
		client, err := service.dial(ctx)
		if err != nil {
			return nil, err
		}
		said, err := ask(ctx, client, values)
		if err != nil {
			return nil, service.explain(err)
		}
		return said, nil
	}
}

// Watch declares an operation on service that streams.
func Watch[S, P, R any](service Service[S], spec WatchSpec[S, P, R]) Operation {
	return Operation{
		Verb: spec.Verb, Summary: spec.Summary, Help: spec.Help, Examples: spec.Examples,
		Effect: cmp.Or(spec.Effect, Read), Streams: true, Limited: service.limited, Returns: reflect.TypeFor[R](),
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
