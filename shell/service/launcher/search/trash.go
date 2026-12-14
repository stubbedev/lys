package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/launcher"
)

// Trash is the user's trash: how many files it holds, and emptying it.
type Trash interface {
	Count(ctx context.Context) (int, error)
	Empty(ctx context.Context) error
}

// TrashSource offers Empty Trash from two typed letters while the trash
// holds anything, asking for a second Enter. It counts the trash once
// as the panel opens.
type TrashSource struct{ trash Trash }

// NewTrash offers trash.
func NewTrash(trash Trash) *TrashSource { return &TrashSource{trash: trash} }

// Spec implements Provider.
func (*TrashSource) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// emptyTrashRow is the Empty Trash row.
type emptyTrashRow struct{}

// Load implements Loader: no row for an empty trash, or one that cannot
// be read, which is logged.
func (t *TrashSource) Load(ctx context.Context, publish func([]Entry)) {
	n, err := t.trash.Count(ctx)
	if err != nil {
		logRead(ctx, "the trash", err)
		return
	}
	if n == 0 {
		publish(nil)
		return
	}
	publish([]Entry{{
		ID: "trash:empty", Learn: "trash:empty", Title: i18n.T("launcher-trash-empty"),
		Subtitle: i18n.T("launcher-trash-items", i18n.Int("count", int64(n))), Keywords: "trash bin wastebasket delete",
		Icon: launcher.IconName("ld-trash-2-symbolic"), Data: emptyTrashRow{},
	}})
}

// Actions implements Provider: Empty Trash behind a confirmation; a
// trash emptied since it was counted says so.
func (t *TrashSource) Actions(e Entry) []Action {
	if _, ok := e.Data.(emptyTrashRow); !ok {
		return nil
	}
	return []Action{confirmed(Action{Title: e.Title, Icon: "ld-trash-2-symbolic", Run: func(ctx context.Context) Outcome {
		n, err := t.trash.Count(ctx)
		if err != nil {
			return failed(e.Title, err)
		}
		if n == 0 {
			return Stay{Message: i18n.T("launcher-trash-already-empty")}
		}
		if err := t.trash.Empty(ctx); err != nil {
			return failed(e.Title, err)
		}
		return Close{}
	}})}
}
