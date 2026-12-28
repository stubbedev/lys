package agentsapi

import (
	"context"
	"errors"
)

// Watched is what Keep needs of the service.
type Watched interface {
	Snapshot(ctx context.Context, id SessionID) (View, error)
	Events
}

// Keep holds v at the state of the session id until ctx ends or the service
// is lost, and returns why. It goes on from where v stands, so a client that
// lost the service calls it again with the view it has, and takes a snapshot
// only when it must. Changed hears of each event once v has it, and of a
// snapshot as nil; an error of its own ends Keep.
func Keep(ctx context.Context, s Watched, id SessionID, v *View, changed func(What) error) error {
	for {
		if v.Cursor == (Cursor{}) {
			snapshot, err := s.Snapshot(ctx, id)
			if err != nil {
				return err
			}
			*v = snapshot
			if err := changed(nil); err != nil {
				return err
			}
		}
		err := s.Follow(ctx, Follow{Topic: TopicOf(id), After: v.Cursor}, func(e Event) error {
			if err := v.Apply(e); err != nil {
				return err
			}
			return changed(e.What)
		})
		if !errors.Is(err, ErrSnapshotNeeded) && !errors.Is(err, ErrGap) {
			return err
		}
		v.Cursor = Cursor{}
	}
}
