package keeper

import "context"

// Turns has the changes of a service be made one at a time.
type Turns struct{ taken chan struct{} }

// NewTurns is Turns nobody has.
func NewTurns() Turns { return Turns{make(chan struct{}, 1)} }

// Begin waits for its turn, which release ends.
func (t Turns) Begin(ctx context.Context) (release func(), err error) {
	select {
	case t.taken <- struct{}{}:
		return func() { <-t.taken }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
