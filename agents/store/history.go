package store

import (
	"context"
	"database/sql"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	historyColumns = `m.id, p.part FROM messages m CROSS JOIN sessions s ON s.id = m.session CROSS JOIN parts p ON p.message = m.id`
	historyIs      = `m.said IS NOT NULL AND m.dropped IS NULL AND m.id < ? AND s.deleted IS NULL AND p.part ->> '$.kind' IN (?, ?) ORDER BY m.id DESC LIMIT ?`

	historySQL          = `SELECT ` + historyColumns + ` WHERE m.said = ? AND ` + historyIs
	historyOfSessionSQL = `SELECT ` + historyColumns + ` WHERE m.session = ? AND ` + historyIs

	defaultHistory = 100
	maxHistory     = 1000
	// historyPage is how many messages are read at once, and historyPages how
	// often, so that one prompt said over and over is not looked through to
	// its beginning.
	historyPage  = 500
	historyPages = 10
)

// PromptHistory is what the user said in a workspace, or in a session of it,
// the latest first and each once.
func (s *Store) PromptHistory(ctx context.Context, req agentsapi.HistoryOf) ([]agentsapi.PastPrompt, error) {
	query, in := historySQL, string(req.Workspace)
	if req.Session != "" {
		query, in = historyOfSessionSQL, string(req.Session)
	}
	type row struct {
		id   agentsapi.MessageID
		past agentsapi.PastPrompt
	}
	limit, before := limited(req.Limit, defaultHistory, maxHistory), agentsapi.MessageID(last)
	var out []agentsapi.PastPrompt
	seen := map[agentsapi.PastPrompt]bool{}
	for range historyPages {
		page, err := collect(ctx, s.db.Read, "read what the user said", func(r *sql.Rows) (one row, err error) {
			var data []byte
			if err := r.Scan(&one.id, &data); err != nil {
				return one, err
			}
			part, err := agentsapi.UnmarshalPart(data)
			switch p := part.(type) {
			case agentsapi.Text:
				one.past = agentsapi.PastPrompt{Text: p.Text}
			case agentsapi.Ran:
				one.past = agentsapi.PastPrompt{Text: p.Command, Command: true}
			}
			return one, err
		}, query, in, before, agentsapi.Text{}.PartKind(), agentsapi.Ran{}.PartKind(), historyPage)
		if err != nil {
			return nil, err
		}
		for _, one := range page {
			if seen[one.past] {
				continue
			}
			seen[one.past] = true
			if out = append(out, one.past); len(out) == limit {
				return out, nil
			}
		}
		if len(page) < historyPage {
			break
		}
		before = page[len(page)-1].id
	}
	return out, nil
}
