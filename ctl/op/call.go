package op

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"iter"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
)

// Result is what an operation returned.
type Result struct {
	// Data is the typed result, for a program to read.
	Data any
	// View describes Data for a person to read.
	View func() Document
}

// Call is one run of an operation. A frontend gives Params their values,
// with Param.Set or all at once with Decode, asks Question of the person
// if there is one, and calls Run, or Watch for an operation that streams.
type Call struct {
	Params []Param

	path     []string
	service  locale.Text
	provider string
	timeout  time.Duration
	question func() locale.Text
	files    func(context.Context) (Files, error)
	consent  func(context.Context) (locale.Text, error)
	subject  func(context.Context) (locale.Text, error)
	// decoded says that the parameters go by their names in JSON.
	decoded bool
	run     func(context.Context) (Result, error)
	watch   func(context.Context) iter.Seq2[Result, error]
}

// Question is what to ask a person before the call runs, empty for
// nothing. The parameters have their values by then.
func (c *Call) Question() locale.Text {
	if c.question == nil {
		return nil
	}
	return c.question()
}

// Files is the files that Run would touch now, for an operation that
// TellsFiles. The parameters have their values by then.
func (c *Call) Files(ctx context.Context) (Files, error) {
	if c.files == nil {
		return Files{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	files, err := c.files(ctx)
	return files, c.explain(err)
}

// Consent is what to ask a person each time a program makes the call for them,
// empty for nothing. The parameters have their values by then.
func (c *Call) Consent(ctx context.Context) (locale.Text, error) { return c.ask(ctx, c.consent) }

// Subject names the thing the call acts on, empty for nothing to name, and
// fixes the parameters to it. The parameters have their values by then.
func (c *Call) Subject(ctx context.Context) (locale.Text, error) { return c.ask(ctx, c.subject) }

func (c *Call) ask(ctx context.Context, ask func(context.Context) (locale.Text, error)) (locale.Text, error) {
	if ask == nil {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	said, err := ask(ctx)
	return said, c.explain(err)
}

// Run runs the operation once.
func (c *Call) Run(ctx context.Context) (Result, error) {
	if err := c.complete(); err != nil {
		return Result{}, c.explain(err)
	}
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	result, err := c.run(ctx)
	return result, c.explain(err)
}

// Watch yields the operation's values until ctx ends or it fails, which
// its last value tells.
func (c *Call) Watch(ctx context.Context) iter.Seq2[Result, error] {
	return func(yield func(Result, error) bool) {
		if err := c.complete(); err != nil {
			yield(Result{}, c.explain(err))
			return
		}
		for result, err := range c.watch(ctx) {
			if !yield(result, c.explain(err)) {
				return
			}
		}
	}
}

// Check is the error of a call that cannot run because a required
// parameter has no value.
func (c *Call) Check() error { return c.explain(c.complete()) }

func (c *Call) complete() error {
	for i := range c.Params {
		if p := &c.Params[i]; p.Required && !p.given {
			name := p.Label()
			if c.decoded {
				name = p.Property()
			}
			return Fail(Misused, "ctl-error-missing", locale.Str("name", name))
		}
	}
	return nil
}

// Misuse is err as an error in the arguments of the call.
func (c *Call) Misuse(err error) error { return c.explain(&Error{Kind: Misused, Err: err}) }

// Refuse is err as a no to the call.
func (c *Call) Refuse(err error) error {
	return c.explain(&Error{Kind: Refused, Err: err, unasked: true})
}

// Decode gives the parameters the values of a JSON object as Schema
// describes it. An unknown property is an error.
func (c *Call) Decode(arguments jsontext.Value) error {
	c.decoded = true
	if len(arguments) == 0 {
		return nil
	}
	var values map[string]jsontext.Value
	if err := json.Unmarshal(arguments, &values); err != nil {
		return c.Misuse(err)
	}
	for i := range c.Params {
		p := &c.Params[i]
		raw, ok := values[p.Property()]
		if !ok {
			continue
		}
		delete(values, p.Property())
		if err := p.decode(raw); err != nil {
			return c.Misuse(err)
		}
	}
	if len(values) > 0 {
		return c.explain(Fail(Misused, "ctl-error-no-parameter", locale.Str("name", strconv.Quote(slices.Min(slices.Collect(maps.Keys(values)))))))
	}
	return nil
}
