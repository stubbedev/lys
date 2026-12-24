package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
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
type TrashSource struct {
	trash Trash
	env   Env
}

// NewTrash offers the trash without an environment override.
func NewTrash(trash Trash) *TrashSource { return &TrashSource{trash: trash} }

// NewTrashWithEnv offers the trash using env for its actions.
func NewTrashWithEnv(trash Trash, env Env) *TrashSource {
	return &TrashSource{trash: trash, env: env}
}

// Spec implements Provider.
func (*TrashSource) Spec() Spec { return Spec{Section: SectionCommands, MinQuery: 2} }

// emptyTrashRow is the Empty Trash row.
type emptyTrashRow struct{}

type openTrashRow struct{}

func (t *TrashSource) openAction(title string) Action {
	return Action{Title: title, Icon: symbolic.FolderOpen, Run: func(context.Context) Outcome {
		return t.env.open(title, "trash:///")
	}}
}

// Load implements Loader: no row for an empty trash, or one that cannot
// be read, which is logged.
func (t *TrashSource) Load(ctx context.Context, publish func([]Entry)) {
	n, err := t.trash.Count(ctx)
	if err != nil {
		logRead(ctx, "the trash", err)
		return
	}
	var entries []Entry
	if t.env.Open != nil {
		entries = append(entries, Entry{
			ID: "trash:open", Learn: "trash:open", Title: shelllocale.T("file-chooser-place-trash"),
			Subtitle: shelllocale.T("launcher-action-open-in-files"), Keywords: "trash bin wastebasket",
			Icon: launcher.IconName(symbolic.FolderOpen), Data: openTrashRow{},
		})
	}
	if n > 0 {
		entries = append(entries, Entry{
			ID: "trash:empty", Learn: "trash:empty", Title: shelllocale.T("launcher-trash-empty"),
			Subtitle: shelllocale.T("launcher-trash-items", i18n.Int("count", int64(n))), Keywords: "trash bin wastebasket delete",
			Icon: launcher.IconName(symbolic.Delete), Data: emptyTrashRow{},
		})
	}
	publish(entries)
}

// Actions implements Provider: Empty Trash behind a confirmation; a
// trash emptied since it was counted says so.
func (t *TrashSource) Actions(e Entry) []Action {
	switch e.Data.(type) {
	case openTrashRow:
		if t.env.Open == nil {
			return nil
		}
		return []Action{t.openAction(shelllocale.T("launcher-action-open-in-files"))}
	case emptyTrashRow:
		actions := []Action{confirmed(Action{Title: e.Title, Icon: symbolic.Delete, Run: func(ctx context.Context) Outcome {
			n, err := t.trash.Count(ctx)
			if err != nil {
				return failed(e.Title, err)
			}
			if n == 0 {
				return Stay{Message: shelllocale.T("launcher-trash-already-empty")}
			}
			if err := t.trash.Empty(ctx); err != nil {
				return failed(e.Title, err)
			}
			return Close{}
		}})}
		if t.env.Open != nil {
			actions = append(actions, t.openAction(shelllocale.T("launcher-action-open-in-files")))
		}
		return actions
	}
	return nil
}
