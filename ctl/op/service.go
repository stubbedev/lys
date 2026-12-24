package op

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
)

// answerTimeout bounds an operation that waits for a service and not for
// a person, and that sets no Timeout: a bus daemon's own reply timeout.
const answerTimeout = 25 * time.Second

// Service is what an operation runs on: S is the interface it needs of
// it, no wider than what it calls.
type Service[S any] struct {
	// Name is what errors call the service, as in "the audio service".
	Name locale.Text
	// Provider is the program that runs it, which an error names when the
	// service is not running.
	Provider string
	// Dial reaches the service. It is called by the operations that run and
	// no other, so nothing else opens a connection. Its error means that the
	// service is not running, unless it is an *Error that says otherwise.
	Dial func(context.Context) (S, error)
	// Kind tells what the errors of the service's client mean; nil when
	// they all mean the operation failed.
	Kind func(error) Kind

	limited bool
}

func (s Service[S]) dial(ctx context.Context) (S, error) {
	client, err := s.Dial(ctx)
	if err == nil {
		return client, nil
	}
	if _, ok := errors.AsType[*Error](err); !ok {
		err = &Error{Kind: NotRunning, Err: err}
	}
	return client, err
}

func (s Service[S]) explain(err error) error {
	if _, ok := errors.AsType[*Error](err); ok || s.Kind == nil {
		return err
	}
	kind := s.Kind(err)
	return &Error{Kind: kind, Err: err, implied: kind == NotRunning}
}
