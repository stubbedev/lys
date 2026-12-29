package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/stubbedev/lys/agents/agentsapi"
)

const (
	allowanceAddSQL  = `INSERT INTO allowances (id, workspace, rule, folders, says) VALUES (?, ?, ?, ?, ?) ON CONFLICT (workspace, rule, folders) DO NOTHING`
	allowancesSQL    = `SELECT id, rule, folders, says FROM allowances WHERE workspace = ? ORDER BY num DESC LIMIT ?`
	allowanceDropSQL = `DELETE FROM allowances WHERE id = ? AND workspace = ?`
	allowancesOfSQL  = `DELETE FROM allowances WHERE workspace = ?`

	// maxAllowances bounds what is allowed in a workspace: the user is asked
	// again about what is older.
	maxAllowances = 1000
)

// AddAllowances records what the user allowed in a workspace for good.
func (s *Store) AddAllowances(ctx context.Context, id agentsapi.WorkspaceID, allowed []agentsapi.Allowance) error {
	return s.db.InTx(ctx, "record what is always allowed", func(tx *sql.Tx) error {
		for _, a := range allowed {
			folders, err := toJSON(a.Folders)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, allowanceAddSQL, a.ID, id, a.Rule, folders, a.Says); err != nil {
				return err
			}
		}
		return nil
	})
}

// Allowances lists what the user allowed in a workspace for good, the latest
// first.
func (s *Store) Allowances(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return collect(ctx, s.db.Read, "list what is always allowed", func(r *sql.Rows) (a agentsapi.Allowance, err error) {
		var folders []byte
		if err := r.Scan(&a.ID, &a.Rule, &folders, &a.Says); err != nil {
			return a, err
		}
		return a, json.Unmarshal(folders, &a.Folders)
	}, allowancesSQL, id, maxAllowances)
}

// DropAllowance takes one of them back.
func (s *Store) DropAllowance(ctx context.Context, id agentsapi.WorkspaceID, allowance agentsapi.AllowanceID) error {
	if _, err := s.db.Write.ExecContext(ctx, allowanceDropSQL, allowance, id); err != nil {
		return fmt.Errorf("take back what is always allowed: %w", err)
	}
	return nil
}
