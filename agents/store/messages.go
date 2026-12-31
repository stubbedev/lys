package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/model"
)

const (
	messageColumns = `id, kind, provider, model, created, finish, sent, introduced, keeps`

	messageAddSQL    = `INSERT INTO messages (session, kind, provider, model, created, finish, sent, introduced, keeps, open, said) VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, (SELECT workspace FROM sessions WHERE id = ? AND parent IS NULL)) RETURNING id`
	messageFinishSQL = `UPDATE messages SET finish = ?, sent = ?, open = ? WHERE id = ?`
	messageCloseSQL  = `UPDATE messages SET open = 0 WHERE id = ?`
	introducedSetSQL = `UPDATE messages SET introduced = ? WHERE id = ?`

	partSetSQL     = `INSERT INTO parts (message, idx, part) VALUES (?, ?, ?) ON CONFLICT (message, idx) DO UPDATE SET part = excluded.part`
	partsClearSQL  = `DELETE FROM parts WHERE message = ?`
	deltaAddSQL    = `INSERT INTO deltas (message, idx, start, text) VALUES (?, ?, ?, ?)`
	deltasClearSQL = `DELETE FROM deltas WHERE message = ? AND idx = ?`

	latestMessagesSQL = `SELECT ` + messageColumns + ` FROM messages WHERE session = ? AND dropped IS NULL AND id < ? ORDER BY id DESC LIMIT ?`
	messagesFromSQL   = `SELECT ` + messageColumns + ` FROM messages WHERE session = ? AND dropped IS NULL AND id >= ? AND keeps IS NULL ORDER BY id`
	summarySQL        = `SELECT ` + messageColumns + ` FROM messages WHERE session = ? AND dropped IS NULL AND keeps IS NOT NULL ORDER BY id DESC LIMIT 1`
	partsSQL          = `SELECT p.message, p.part FROM json_each(?) j CROSS JOIN parts p ON p.message = j.value ORDER BY j.key, p.idx`
	partSQL           = `SELECT p.part FROM messages m JOIN parts p ON p.message = m.id WHERE m.id = ? AND m.session = ? AND m.dropped IS NULL AND p.idx = ?`
	deltasSQL         = `SELECT d.message, d.idx, d.start, d.text FROM json_each(?) j CROSS JOIN deltas d ON d.message = j.value ORDER BY j.key, d.idx, d.start`
	openSQL           = `SELECT id, session FROM messages WHERE open = 1 ORDER BY id`
)

// saidIn is the session of whose workspace a message of a kind is in the
// history, "" when it is in none. One of an agent is in none either.
func saidIn(session agentsapi.SessionID, kind agentsapi.Kind) agentsapi.SessionID {
	if kind == agentsapi.KindPrompt || kind == agentsapi.KindCommand {
		return session
	}
	return ""
}

func addMessage(ctx context.Context, tx *sql.Tx, session agentsapi.SessionID, m *Message) error {
	finish, err := optional(m.Finish, m.Finish != nil)
	if err != nil {
		return err
	}
	sent, err := optional(m.Sent, m.Sent != nil)
	if err != nil {
		return err
	}
	introduced, err := optional(m.Introduced, len(m.Introduced) > 0)
	if err != nil {
		return err
	}
	open := m.Kind == agentsapi.KindAnswer && m.Finish == nil
	if err := tx.QueryRowContext(ctx, messageAddSQL, session, m.Kind, m.Model.Provider, m.Model.Model, m.Created.UnixMilli(), finish, sent, introduced, m.Keeps, open, saidIn(session, m.Kind)).Scan(&m.ID); err != nil {
		return err
	}
	for i, p := range m.Parts {
		if err := setPart(ctx, tx, m.ID, i, p); err != nil {
			return err
		}
	}
	return nil
}

func setPart(ctx context.Context, db execer, id agentsapi.MessageID, index int, p agentsapi.Part) error {
	data, err := agentsapi.MarshalPart(p)
	if err != nil {
		return err
	}
	if _, err = db.ExecContext(ctx, partSetSQL, id, index, string(data)); err != nil {
		return err
	}
	result, ok := p.(agentsapi.Result)
	if !ok {
		return nil
	}
	changed := result.Detail.Changes()
	if len(changed) == 0 {
		return nil
	}
	list, err := toJSON(changed)
	if err == nil {
		_, err = db.ExecContext(ctx, changesAddSQL, id, index, list)
	}
	return err
}

// AddMessage stores a message at the end of a session and returns it with
// its id. The prompts of the orders said, which it is made of, wait no longer.
func (s *Store) AddMessage(ctx context.Context, session agentsapi.SessionID, m Message, said ...int64) (Message, error) {
	err := s.db.InTx(ctx, fmt.Sprintf("store a message of kind %s", m.Kind), func(tx *sql.Tx) error {
		if err := addMessage(ctx, tx, session, &m); err != nil || len(said) == 0 {
			return err
		}
		return dropPrompts(ctx, tx, session, said)
	})
	return m, err
}

// spent is what the request that wrote m took.
func (m Message) spent(session agentsapi.SessionID) Spent {
	return Spent{At: m.Created.Add(m.Finish.Took), Session: session, Model: m.Model, Spending: m.Finish.Spending, Took: m.Finish.Took}
}

// AddSummary stores a summary, which is finished, with the session it is in.
func (s *Store) AddSummary(ctx context.Context, session agentsapi.Session, m Message) (Message, error) {
	err := s.db.InTx(ctx, "store a summary", func(tx *sql.Tx) error {
		if err := addMessage(ctx, tx, session.ID, &m); err != nil {
			return err
		}
		if err := addSpent(ctx, tx, m.spent(session.ID)); err != nil {
			return err
		}
		return setSession(ctx, tx, session)
	})
	return m, err
}

// Write stores what an answer streamed, or the results that came: the
// PartSet, PartGrown and MessageCleared events of it, in order.
func (s *Store) Write(ctx context.Context, changes []agentsapi.What) error {
	return s.db.InTx(ctx, "store what was streamed", func(tx *sql.Tx) error {
		for _, change := range changes {
			var err error
			switch c := change.(type) {
			case agentsapi.PartSet:
				if err = setPart(ctx, tx, c.Message, c.Index, c.Part); err == nil {
					_, err = tx.ExecContext(ctx, deltasClearSQL, c.Message, c.Index)
				}
			case agentsapi.PartGrown:
				_, err = tx.ExecContext(ctx, deltaAddSQL, c.Message, c.Index, c.Offset, c.Text)
			case agentsapi.MessageCleared:
				_, err = tx.ExecContext(ctx, partsClearSQL, c.Message)
			default:
				err = fmt.Errorf("%s is nothing a message streams", change.EventKind())
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// Finish stores the end of an answer whose parts are written, with the
// session it is in. One with calls stays open until CloseCalls says that
// each has its result.
func (s *Store) Finish(ctx context.Context, session agentsapi.Session, m Message) error {
	return s.db.InTx(ctx, "store how an answer ended", func(tx *sql.Tx) error {
		if err := finishMessage(ctx, tx, m); err != nil {
			return err
		}
		if err := addSpent(ctx, tx, m.spent(session.ID)); err != nil {
			return err
		}
		return setSession(ctx, tx, session)
	})
}

func finishMessage(ctx context.Context, tx *sql.Tx, m Message) error {
	finish, err := optional(m.Finish, true)
	if err != nil {
		return err
	}
	sent, err := optional(m.Sent, m.Sent != nil)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, messageFinishSQL, finish, sent, len(m.Calls()) > 0, m.ID)
	return err
}

// Introduce records the tools that results are the first to offer.
func (s *Store) Introduce(ctx context.Context, id agentsapi.MessageID, introduced map[agentsapi.CallID][]string) error {
	text, err := toJSON(introduced)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, introducedSetSQL, text, id)
	}
	if err != nil {
		return fmt.Errorf("record the tools of message %d: %w", id, err)
	}
	return nil
}

// CloseCalls stores that each call of an answer has its result.
func (s *Store) CloseCalls(ctx context.Context, id agentsapi.MessageID) error {
	if _, err := s.db.Write.ExecContext(ctx, messageCloseSQL, id); err != nil {
		return fmt.Errorf("close the calls of message %d: %w", id, err)
	}
	return nil
}

func scanMessage(r *sql.Rows) (Message, error) {
	var m Message
	var created int64
	var finish, sent, introduced sql.NullString
	var keeps sql.NullInt64
	if err := r.Scan(&m.ID, &m.Kind, &m.Model.Provider, &m.Model.Model, &created, &finish, &sent, &introduced, &keeps); err != nil {
		return m, err
	}
	m.Created, m.Keeps = millis(created), agentsapi.MessageID(keeps.Int64)
	var err error
	if m.Finish, err = fromOptional[agentsapi.Finish](finish); err != nil {
		return m, err
	}
	if m.Sent, err = fromOptional[model.Sent](sent); err != nil {
		return m, err
	}
	if introduced.Valid {
		err = json.Unmarshal([]byte(introduced.String), &m.Introduced)
	}
	return m, err
}

type storedPart struct {
	message agentsapi.MessageID
	part    agentsapi.Part
}

type delta struct {
	message    agentsapi.MessageID
	idx, start int
	text       string
}

// messages reads messages with their parts.
func (s *Store) messages(ctx context.Context, what, query string, args ...any) ([]Message, error) {
	return s.messagesAs(ctx, func(p agentsapi.Part) agentsapi.Part { return p }, what, query, args...)
}

// messagesAs reads messages with what as makes of each of their parts.
func (s *Store) messagesAs(ctx context.Context, as func(agentsapi.Part) agentsapi.Part, what, query string, args ...any) ([]Message, error) {
	out, err := collect(ctx, s.db.Read, what, scanMessage, query, args...)
	if err != nil || len(out) == 0 {
		return out, err
	}
	at := make(map[agentsapi.MessageID]*Message, len(out))
	ids := make([]agentsapi.MessageID, len(out))
	for i := range out {
		ids[i], at[out[i].ID] = out[i].ID, &out[i]
	}
	wanted, err := toJSON(ids)
	if err != nil {
		return nil, err
	}
	parts, err := collect(ctx, s.db.Read, what, func(r *sql.Rows) (storedPart, error) {
		var p storedPart
		var data []byte
		if err := r.Scan(&p.message, &data); err != nil {
			return p, err
		}
		part, err := agentsapi.UnmarshalPart(data)
		if err != nil {
			return p, err
		}
		p.part = as(part)
		return p, nil
	}, partsSQL, wanted)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		m := at[p.message]
		m.Parts = append(m.Parts, p.part)
	}
	deltas, err := collect(ctx, s.db.Read, what, func(r *sql.Rows) (d delta, err error) {
		return d, r.Scan(&d.message, &d.idx, &d.start, &d.text)
	}, deltasSQL, wanted)
	if err != nil {
		return nil, err
	}
	for _, d := range deltas {
		m := at[d.message]
		if m.Parts[d.idx], err = agentsapi.Extend(m.Parts[d.idx], d.start, d.text); err != nil {
			return nil, fmt.Errorf("%s: message %d: %w", what, d.message, err)
		}
	}
	return out, nil
}

const (
	// PageMessages is how many messages a page has when nobody says.
	PageMessages = 100
	maxMessages  = 1000
)

// Messages are the messages of a session before one, or the last ones, in
// order, without the data of their files. More reports that there are others
// before them.
func (s *Store) Messages(ctx context.Context, req agentsapi.ListMessages) (page []Message, more bool, err error) {
	limit := limited(req.Limit, PageMessages, maxMessages)
	before := req.Before
	if before <= 0 {
		before = agentsapi.MessageID(last)
	}
	page, err = s.messagesAs(ctx, agentsapi.Light, fmt.Sprintf("read messages of the session %s", req.Session), latestMessagesSQL, req.Session, before, limit+1)
	if err != nil {
		return nil, false, err
	}
	if more = len(page) > limit; more {
		page = page[:limit]
	}
	slices.Reverse(page)
	return page, more, nil
}

// File is a file of a message.
func (s *Store) File(ctx context.Context, at agentsapi.FileRef) (agentsapi.File, error) {
	fail := func(err error) (agentsapi.File, error) {
		return agentsapi.File{}, fmt.Errorf("read file %d of part %d of message %d: %w", at.Nth, at.Part, at.Message, err)
	}
	none := agentsapi.Errorf(agentsapi.CodeNotFound, "the session %s has none there", at.Session)
	var data []byte
	switch err := s.db.Read.QueryRowContext(ctx, partSQL, at.Message, at.Session, at.Part).Scan(&data); {
	case errors.Is(err, sql.ErrNoRows):
		return fail(none)
	case err != nil:
		return fail(err)
	}
	part, err := agentsapi.UnmarshalPart(data)
	if err != nil {
		return fail(err)
	}
	var files []agentsapi.File
	switch p := part.(type) {
	case agentsapi.File:
		files = []agentsapi.File{p}
	case agentsapi.Result:
		files = p.Files
	}
	if at.Nth < 0 || at.Nth >= len(files) {
		return fail(none)
	}
	return files[at.Nth], nil
}

// History is what the model of a session is sent: the latest summary, if
// there is one, and every message it does not stand for.
func (s *Store) History(ctx context.Context, id agentsapi.SessionID) ([]Message, error) {
	what := fmt.Sprintf("read the history of the session %s", id)
	history, err := s.messages(ctx, what, summarySQL, id)
	if err != nil {
		return nil, err
	}
	var from agentsapi.MessageID
	if len(history) > 0 {
		from = history[0].Keeps
	}
	kept, err := s.messages(ctx, what, messagesFromSQL, id, from)
	return append(history, kept...), err
}
