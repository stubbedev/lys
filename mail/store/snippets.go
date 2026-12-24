package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/mail/envelope"
)

const (
	snippetPageSQL = `SELECT id, snippet FROM messages WHERE id > ? ORDER BY id LIMIT ?`
	snippetSetSQL  = `UPDATE messages SET snippet = u.value ->> 'Snippet' FROM json_each(?) u WHERE messages.id = u.value ->> 'ID'`
)

type snippet struct {
	ID      MessageID
	Snippet string
}

func snippetPage(ctx context.Context, tx *statements, after MessageID) ([]snippet, error) {
	rows, err := tx.QueryContext(ctx, snippetPageSQL, after, fillPage)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]snippet, 0, fillPage)
	for rows.Next() {
		var s snippet
		if err := rows.Scan(&s.ID, &s.Snippet); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// clearSnippets takes the characters nobody sees out of the snippets stored
// before they were left out of new ones: senders fill them up with those to
// show nothing else.
func clearSnippets(ctx context.Context, sqlTx *sql.Tx) error {
	tx := newStatements(sqlTx)
	var after MessageID
	for {
		page, err := snippetPage(ctx, tx, after)
		if err != nil {
			return fmt.Errorf("read the snippets after %d: %w", after, err)
		}
		if len(page) == 0 {
			return nil
		}
		after = page[len(page)-1].ID
		changed := page[:0]
		for _, s := range page {
			if seen := envelope.Text(envelope.Seen(s.Snippet), len(s.Snippet)); seen != s.Snippet {
				changed = append(changed, snippet{ID: s.ID, Snippet: seen})
			}
		}
		if len(changed) == 0 {
			continue
		}
		list, err := json.Marshal(changed)
		if err != nil {
			return fmt.Errorf("the snippets up to %d: %w", after, err)
		}
		if _, err := tx.ExecContext(ctx, snippetSetSQL, string(list)); err != nil {
			return fmt.Errorf("store the snippets up to %d: %w", after, err)
		}
	}
}
