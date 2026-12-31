// Package store keeps the workspaces, sessions and messages of the agents
// service in one SQLite database. What an answer streams is appended, not
// rewritten, and a service that ended in the middle of a turn finds in it
// what the turn left open.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/lib/xdg"
)

// Dir is where the service keeps what it stores, which Path is in.
func Dir(env xdg.Env) (string, error) {
	dir, ok := env.DataDir(agentsapi.Program)
	if !ok {
		return "", errors.New("find a directory for the sessions: neither XDG_DATA_HOME nor HOME is set")
	}
	return dir, nil
}

// Path is the database in dir.
func Path(dir string) string { return filepath.Join(dir, "agents.db") }

// Store is the open database.
type Store struct {
	db     *sqlitedb.DB
	titles *textsearch.Vocabulary
}

func over(db *sqlitedb.DB) *Store {
	return &Store{db: db, titles: textsearch.NewVocabulary(db.Read, "session_titles")}
}

// Open opens the database at path, creating it when there is none.
func Open(path string) (*Store, error) {
	db, err := sqlitedb.Open(context.Background(), sqlitedb.Config{Path: path, Migrations: migrations})
	if err != nil {
		return nil, fmt.Errorf("the agents' store: %w", err)
	}
	return over(db), nil
}

// Close closes it.
func (s *Store) Close() error {
	s.titles.Close()
	return s.db.Close()
}

// Setup is what the requests of a session begin with. It is made once, so
// that a provider's cache of them holds for the whole session.
type Setup struct {
	System []string     `json:"system"`
	Tools  []model.Tool `json:"tools"`
	// Repeatable names the tools whose calls change nothing.
	Repeatable []string `json:"repeatable"`
}

// Session is a session with what no client is told of it.
type Session struct {
	agentsapi.Session
	Unattended bool
	// Setup is nil before the first turn.
	Setup *Setup
	// Role is what an agent that another session started is there for, nil for
	// a session of the user.
	Role *library.Role
	// Off are the servers that the user switched off for it.
	Off []string
}

// Message is a message with what its model needs of it.
type Message struct {
	agentsapi.Message
	Sent       *model.Sent
	Introduced map[agentsapi.CallID][]string
	// Keeps is, for a summary, the first message it does not stand for: that
	// one and all after it are sent as they are.
	Keeps agentsapi.MessageID
}

// Spent is what one request to a model took.
type Spent struct {
	At      time.Time
	Session agentsapi.SessionID
	Model   agentsapi.ModelRef
	agentsapi.Spending
	Took time.Duration
}

func toJSON(v any) (string, error) {
	data, err := json.Marshal(v)
	return string(data), err
}

// optional is v as JSON, NULL when there is none.
func optional(v any, there bool) (sql.NullString, error) {
	if !there {
		return sql.NullString{}, nil
	}
	text, err := toJSON(v)
	return sql.NullString{String: text, Valid: true}, err
}

func fromOptional[T any](text sql.NullString) (*T, error) {
	if !text.Valid {
		return nil, nil
	}
	v := new(T)
	return v, json.Unmarshal([]byte(text.String), v)
}

func millis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

func notFound(err error, format string, args ...any) error {
	if errors.Is(err, sql.ErrNoRows) {
		return agentsapi.Errorf(agentsapi.CodeNotFound, format, args...)
	}
	return err
}

func collect[T any](ctx context.Context, db *sql.DB, what string, scan func(*sql.Rows) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

const (
	workspaceOpenSQL = `INSERT INTO workspaces (id, root, opened) VALUES (?, ?, ?)
		ON CONFLICT (root) DO UPDATE SET opened = excluded.opened
		RETURNING id, root, trusted, opened`
	workspaceTrustSQL = `UPDATE workspaces SET trusted = ? WHERE id = ? RETURNING id, root, trusted, opened`
	workspaceSQL      = `SELECT id, root, trusted, opened FROM workspaces WHERE id = ?`
	workspacesSQL     = `SELECT id, root, trusted, opened FROM workspaces ORDER BY opened DESC, num DESC LIMIT ?`

	// maxWorkspaces bounds a list of workspaces.
	maxWorkspaces = 500
)

type scanner interface{ Scan(dest ...any) error }

func scanWorkspace(row scanner) (agentsapi.Workspace, error) {
	var w agentsapi.Workspace
	var opened int64
	err := row.Scan(&w.ID, &w.Root, &w.Trusted, &opened)
	w.Opened = millis(opened)
	return w, err
}

// OpenWorkspace is the workspace at root, a new one with id when there is
// none, marked opened at now.
func (s *Store) OpenWorkspace(ctx context.Context, id agentsapi.WorkspaceID, root string, now time.Time) (agentsapi.Workspace, error) {
	w, err := scanWorkspace(s.db.Write.QueryRowContext(ctx, workspaceOpenSQL, id, root, now.UnixMilli()))
	if err != nil {
		return agentsapi.Workspace{}, fmt.Errorf("open the workspace %s: %w", root, err)
	}
	return w, nil
}

// TrustWorkspace sets whether a workspace is trusted. One that is no more
// also loses what was let start in it and what was allowed in it for good.
func (s *Store) TrustWorkspace(ctx context.Context, id agentsapi.WorkspaceID, trusted bool) (w agentsapi.Workspace, err error) {
	err = s.db.InTx(ctx, "trust the workspace", func(tx *sql.Tx) error {
		if w, err = scanWorkspace(tx.QueryRowContext(ctx, workspaceTrustSQL, trusted, id)); err != nil {
			return notFound(err, "there is no workspace %q", id)
		}
		if trusted {
			return nil
		}
		if _, err := tx.ExecContext(ctx, consentsOfSQL, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, allowancesOfSQL, id)
		return err
	})
	return w, err
}

// TrustReviewed has a workspace trusted, and what the user reviewed of it start
// as the digests in consents have it.
func (s *Store) TrustReviewed(ctx context.Context, id agentsapi.WorkspaceID, consents map[string]string) (w agentsapi.Workspace, err error) {
	list, err := toJSON(consents)
	if err != nil {
		return w, fmt.Errorf("trust the workspace: %w", err)
	}
	err = s.db.InTx(ctx, "trust the workspace", func(tx *sql.Tx) error {
		if w, err = scanWorkspace(tx.QueryRowContext(ctx, workspaceTrustSQL, true, id)); err != nil {
			return notFound(err, "there is no workspace %q", id)
		}
		_, err := tx.ExecContext(ctx, consentsSetSQL, id, list)
		return err
	})
	return w, err
}

// Workspace is the workspace id.
func (s *Store) Workspace(ctx context.Context, id agentsapi.WorkspaceID) (agentsapi.Workspace, error) {
	w, err := scanWorkspace(s.db.Read.QueryRowContext(ctx, workspaceSQL, id))
	return w, notFound(err, "there is no workspace %q", id)
}

// Workspaces lists the workspaces, the latest opened first.
func (s *Store) Workspaces(ctx context.Context) ([]agentsapi.Workspace, error) {
	return collect(ctx, s.db.Read, "list the workspaces", func(r *sql.Rows) (agentsapi.Workspace, error) { return scanWorkspace(r) }, workspacesSQL, maxWorkspaces)
}

const (
	consentSetSQL  = `INSERT INTO consents (workspace, what, digest) VALUES (?, ?, ?) ON CONFLICT (workspace, what) DO UPDATE SET digest = excluded.digest`
	consentsSetSQL = `INSERT INTO consents (workspace, what, digest) SELECT ?, key, value FROM json_each(?) WHERE true
		ON CONFLICT (workspace, what) DO UPDATE SET digest = excluded.digest`
	consentsSQL   = `SELECT what, digest FROM consents WHERE workspace = ? AND what IN (SELECT value FROM json_each(?))`
	consentSQL    = `SELECT digest FROM consents WHERE workspace = ? AND what = ?`
	consentsOfSQL = `DELETE FROM consents WHERE workspace = ?`
)

// Consent records that the user let what of a workspace start, as digest has
// it.
func (s *Store) Consent(ctx context.Context, id agentsapi.WorkspaceID, what, digest string) error {
	if _, err := s.db.Write.ExecContext(ctx, consentSetSQL, id, what, digest); err != nil {
		return fmt.Errorf("record that %s may start: %w", what, err)
	}
	return nil
}

// Consented reports whether the user let what start as digest has it.
func (s *Store) Consented(ctx context.Context, id agentsapi.WorkspaceID, what, digest string) (bool, error) {
	var held string
	err := s.db.Read.QueryRowContext(ctx, consentSQL, id, what).Scan(&held)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("look up whether %s may start: %w", what, err)
	}
	return err == nil && held == digest, nil
}

// Consents are the digests that the user let each of what start as, without
// those they were not asked about.
func (s *Store) Consents(ctx context.Context, id agentsapi.WorkspaceID, what []string) (map[string]string, error) {
	list, err := toJSON(what)
	if err != nil {
		return nil, fmt.Errorf("look up what may start: %w", err)
	}
	type consent struct{ what, digest string }
	held, err := collect(ctx, s.db.Read, "look up what may start", func(r *sql.Rows) (c consent, err error) {
		return c, r.Scan(&c.what, &c.digest)
	}, consentsSQL, id, list)
	out := make(map[string]string, len(held))
	for _, c := range held {
		out[c.what] = c.digest
	}
	return out, err
}

const (
	sessionAddSQL = `INSERT INTO sessions (id, workspace, parent, title, updated, unattended, session, role) VALUES (?, ?, nullif(?, ''), ?, ?, ?, ?, ?)`
	sessionSetSQL = `UPDATE sessions SET title = ?, updated = ?, session = ? WHERE id = ?`
	setupSetSQL   = `UPDATE sessions SET setup = ? WHERE id = ?`
	offSetSQL     = `UPDATE sessions SET off = ? WHERE id = ?`
	sessionSQL    = `SELECT session, unattended, setup, role, off FROM sessions WHERE id = ? AND deleted IS NULL`

	sessionsByPrefixSQL = `SELECT session FROM sessions WHERE id >= ? AND id < ? AND deleted IS NULL ORDER BY id LIMIT 2`

	sessionsSQL            = `SELECT session FROM sessions WHERE parent IS NULL AND deleted IS NULL AND (updated, num) < (?, ?) ORDER BY updated DESC, num DESC LIMIT ?`
	sessionsOfWorkspaceSQL = `SELECT session FROM sessions WHERE parent IS NULL AND deleted IS NULL AND workspace = ? AND (updated, num) < (?, ?) ORDER BY updated DESC, num DESC LIMIT ?`
	sessionsByTitleSQL     = `SELECT s.session FROM session_titles t JOIN sessions s ON s.num = t.rowid
		WHERE session_titles MATCH ? AND s.deleted IS NULL ORDER BY t.rowid DESC LIMIT ?`
	sessionsOfParentSQL = `SELECT session FROM sessions WHERE parent = ? AND deleted IS NULL AND num > ? ORDER BY num LIMIT ?`

	sessionPlaceSQL = `SELECT updated, num FROM sessions WHERE id = ?`

	descendantsSQL = `WITH RECURSIVE under (id) AS (
			SELECT id FROM sessions WHERE id = ?
			UNION ALL SELECT s.id FROM under u JOIN sessions s ON s.parent = u.id AND s.deleted IS NULL
		) SELECT id FROM under`
)

// AddSession stores a new session.
func (s *Store) AddSession(ctx context.Context, session Session) error {
	text, err := toJSON(session.Session)
	if err != nil {
		return fmt.Errorf("store the new session: %w", err)
	}
	role, err := optional(session.Role, session.Role != nil)
	if err != nil {
		return fmt.Errorf("store the new session: %w", err)
	}
	if _, err := s.db.Write.ExecContext(ctx, sessionAddSQL, session.ID, session.Workspace, session.Parent, session.Title, session.Updated.UnixMilli(), session.Unattended, text, role); err != nil {
		return fmt.Errorf("store the new session: %w", err)
	}
	return nil
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func setSession(ctx context.Context, db execer, session agentsapi.Session) error {
	text, err := toJSON(session)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, sessionSetSQL, session.Title, session.Updated.UnixMilli(), text, session.ID)
	return err
}

// SetSession stores a session that changed.
func (s *Store) SetSession(ctx context.Context, session agentsapi.Session) error {
	if err := setSession(ctx, s.db.Write, session); err != nil {
		return fmt.Errorf("store the session %s: %w", session.ID, err)
	}
	return nil
}

// SetSetup stores what the requests of a session begin with, nil for what is
// made anew.
func (s *Store) SetSetup(ctx context.Context, id agentsapi.SessionID, setup *Setup) error {
	text, err := optional(setup, setup != nil)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, setupSetSQL, text, id)
	}
	if err != nil {
		return fmt.Errorf("store the setup of the session %s: %w", id, err)
	}
	return nil
}

// SetOff stores which servers the user switched off for a session.
func (s *Store) SetOff(ctx context.Context, id agentsapi.SessionID, names []string) error {
	text, err := optional(names, len(names) > 0)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, offSetSQL, text, id)
	}
	if err != nil {
		return fmt.Errorf("store the servers that are off for the session %s: %w", id, err)
	}
	return nil
}

func scanSession(row scanner) (agentsapi.Session, error) {
	var session agentsapi.Session
	var text []byte
	if err := row.Scan(&text); err != nil {
		return session, err
	}
	return session, json.Unmarshal(text, &session)
}

// Session is the session id.
func (s *Store) Session(ctx context.Context, id agentsapi.SessionID) (Session, error) {
	var out Session
	var text []byte
	var setup, role, off sql.NullString
	if err := s.db.Read.QueryRowContext(ctx, sessionSQL, id).Scan(&text, &out.Unattended, &setup, &role, &off); err != nil {
		return Session{}, notFound(err, "there is no session %q", id)
	}
	if err := json.Unmarshal(text, &out.Session); err != nil {
		return Session{}, fmt.Errorf("read the session %s: %w", id, err)
	}
	var err error
	if out.Setup, err = fromOptional[Setup](setup); err != nil {
		return Session{}, fmt.Errorf("read the setup of the session %s: %w", id, err)
	}
	if out.Role, err = fromOptional[library.Role](role); err != nil {
		return Session{}, fmt.Errorf("read what the session %s is for: %w", id, err)
	}
	names, err := fromOptional[[]string](off)
	if err != nil {
		return Session{}, fmt.Errorf("read the servers that are off for the session %s: %w", id, err)
	}
	if names != nil {
		out.Off = *names
	}
	return out, nil
}

func sessionsIn(ctx context.Context, db *sql.DB, what, query string, args ...any) ([]agentsapi.Session, error) {
	return collect(ctx, db, what, func(r *sql.Rows) (agentsapi.Session, error) { return scanSession(r) }, query, args...)
}

// FindSession is the one session whose id begins with prefix.
func (s *Store) FindSession(ctx context.Context, prefix string) (agentsapi.Session, error) {
	if prefix == "" {
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "name a session by the beginning of its id")
	}
	found, err := sessionsIn(ctx, s.db.Read, "find the session "+prefix, sessionsByPrefixSQL, prefix, prefix+"\U0010FFFF")
	switch {
	case err != nil:
		return agentsapi.Session{}, err
	case len(found) == 0:
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeNotFound, "there is no session %q", prefix)
	case len(found) > 1 && string(found[0].ID) != prefix:
		return agentsapi.Session{}, agentsapi.Errorf(agentsapi.CodeInvalid, "more than one session begins with %q", prefix)
	}
	return found[0], nil
}

const (
	defaultSessions = 50
	maxSessions     = 500
	last            = int64(1<<63 - 1)
)

func limited(asked, usual, most int) int {
	if asked <= 0 {
		return usual
	}
	return min(asked, most)
}

// Sessions lists the sessions that have no parent, or those that one
// started.
func (s *Store) Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	const what = "list the sessions"
	updated, num := last, last
	if req.After != "" {
		if err := s.db.Read.QueryRowContext(ctx, sessionPlaceSQL, req.After).Scan(&updated, &num); err != nil {
			return nil, fmt.Errorf("%s: %w", what, notFound(err, "there is no session %q to list after", req.After))
		}
	}
	limit := limited(req.Limit, defaultSessions, maxSessions)
	switch {
	case req.Parent != "":
		if req.After == "" {
			num = 0
		}
		return sessionsIn(ctx, s.db.Read, what, sessionsOfParentSQL, req.Parent, num, limit)
	case req.Workspace != "":
		return sessionsIn(ctx, s.db.Read, what, sessionsOfWorkspaceSQL, req.Workspace, updated, num, limit)
	}
	return sessionsIn(ctx, s.db.Read, what, sessionsSQL, updated, num, limit)
}

// SearchSessions finds sessions by their titles, those of one turn of a
// textsearch.Search after those of the one before.
func (s *Store) SearchSessions(ctx context.Context, req agentsapi.SearchSessions) (agentsapi.FoundSessions, error) {
	what, look := fmt.Sprintf("search the sessions for %q", req.Words), s.titles.Search(req.Words, textsearch.LastBegins)
	found, err := textsearch.All(ctx, look, limited(req.Limit, defaultSessions, maxSessions), func(q textsearch.Query, limit int) ([]agentsapi.Session, error) {
		return sessionsIn(ctx, s.db.Read, what, sessionsByTitleSQL, q.Match(), limit)
	})
	return agentsapi.FoundSessions{Sessions: found, Instead: look.Reach().Instead}, err
}

func scanID(r *sql.Rows) (id agentsapi.SessionID, err error) { return id, r.Scan(&id) }

// WithDescendants are the ids of a session and of those it started, those
// they started and so on.
func (s *Store) WithDescendants(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.SessionID, error) {
	return collect(ctx, s.db.Read, fmt.Sprintf("list what the session %s started", id), scanID, descendantsSQL, id)
}

const (
	seenSetSQL = `INSERT INTO seen (session, path, version) VALUES (?, ?, ?) ON CONFLICT (session, path) DO UPDATE SET version = excluded.version`
	seenSQL    = `SELECT version FROM seen WHERE session = ? AND path = ?`
)

// SetSeen records the version of a file that the model of a session saw.
func (s *Store) SetSeen(ctx context.Context, id agentsapi.SessionID, path, version string) error {
	if _, err := s.db.Write.ExecContext(ctx, seenSetSQL, id, path, version); err != nil {
		return fmt.Errorf("record %s as seen: %w", path, err)
	}
	return nil
}

// Seen is the version of a file that the model of a session last saw, ""
// for a file it never did.
func (s *Store) Seen(ctx context.Context, id agentsapi.SessionID, path string) (string, error) {
	var version string
	err := s.db.Read.QueryRowContext(ctx, seenSQL, id, path).Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("look up whether %s was seen: %w", path, err)
	}
	return version, nil
}

const (
	usageAddSQL = `INSERT INTO usage (at, session, provider, model, input, cache_read, cache_write, output, reasoning, cost, priced, took) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	usageSQL    = `SELECT at, session, provider, model, input, cache_read, cache_write, output, reasoning, cost, priced, took FROM usage WHERE at >= ? AND at < ? ORDER BY at, id LIMIT ?`

	// maxSpent bounds the requests that Spent lists.
	maxSpent = 100_000
)

func addSpent(ctx context.Context, db execer, u Spent) error {
	_, err := db.ExecContext(ctx, usageAddSQL, u.At.UnixMilli(), u.Session, u.Model.Provider, u.Model.Model,
		u.Usage.Input, u.Usage.CacheRead, u.Usage.CacheWrite, u.Usage.Output, u.Usage.Reasoning, u.Cost, u.Priced, u.Took)
	return err
}

// AddSpent counts a request that no message of the session came of, and
// stores the session with it.
func (s *Store) AddSpent(ctx context.Context, session agentsapi.Session, u Spent) error {
	return s.db.InTx(ctx, "count a request", func(tx *sql.Tx) error {
		return errors.Join(addSpent(ctx, tx, u), setSession(ctx, tx, session))
	})
}

// Spent are the requests made from one time to before another, in order.
func (s *Store) Spent(ctx context.Context, from, to time.Time) ([]Spent, error) {
	return collect(ctx, s.db.Read, "list the requests", func(r *sql.Rows) (Spent, error) {
		var u Spent
		var at int64
		err := r.Scan(&at, &u.Session, &u.Model.Provider, &u.Model.Model, &u.Usage.Input, &u.Usage.CacheRead, &u.Usage.CacheWrite, &u.Usage.Output, &u.Usage.Reasoning, &u.Cost, &u.Priced, &u.Took)
		u.At = millis(at)
		return u, err
	}, usageSQL, from.UnixMilli(), to.UnixMilli(), maxSpent)
}
