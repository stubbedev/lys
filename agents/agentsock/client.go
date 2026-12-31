package agentsock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"syscall"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// ErrNotRunning is a service nothing answers for.
var ErrNotRunning = errors.New(agentsapi.DaemonProgram + " is not running")

// Client is the service as a client reaches it. It holds no connection, so
// a service that was restarted answers its next request.
type Client struct {
	path   string
	dialer net.Dialer
}

var _ agentsapi.Service = (*Client)(nil)

// NewClient is the service that listens at path.
func NewClient(path string) *Client { return &Client{path: path} }

// exchange sends a request, hands each event to deliver and returns the
// result.
func (c *Client) exchange(ctx context.Context, method string, params any, deliver func(agentsapi.Event) error) (json.RawMessage, error) {
	conn, err := c.dialer.DialContext(ctx, "unix", c.path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
			return nil, fmt.Errorf("%s: %w", method, ErrNotRunning)
		}
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	result, err := converse(conn, method, params, deliver)
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	return result, err
}

func converse(conn net.Conn, method string, params any, deliver func(agentsapi.Event) error) (json.RawMessage, error) {
	data, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	if err := writeLine(conn, request{Protocol: Protocol, Method: method, Params: data}); err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	lines := newLines(conn)
	for {
		var res response
		if err := readLine(lines, &res); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, fmt.Errorf("%s: the service closed the connection: %w", method, err)
			}
			return nil, fmt.Errorf("%s: %w", method, err)
		}
		switch {
		case res.Error != nil:
			return nil, res.Error
		case res.Event != nil:
			if err := deliver(*res.Event); err != nil {
				return nil, err
			}
		default:
			return res.Result, nil
		}
	}
}

func noEvents(e agentsapi.Event) error {
	return fmt.Errorf("the service sent the event %q where none belongs", e.What.EventKind())
}

func ask[Req, Res any](ctx context.Context, c *Client, m call[Req, Res], req Req) (Res, error) {
	var res Res
	data, err := c.exchange(ctx, m.name, req, noEvents)
	if err != nil {
		return res, err
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return res, fmt.Errorf("%s: read the answer: %w", m.name, err)
	}
	return res, nil
}

// Follow implements agentsapi.Events. Deliver may not take long: the
// service closes the connection of a client that takes nothing for a while,
// and what was delivered is then the place to go on from.
func (c *Client) Follow(ctx context.Context, req agentsapi.Follow, deliver func(agentsapi.Event) error) error {
	_, err := c.exchange(ctx, followMethod, req, deliver)
	return err
}

// OpenWorkspace implements agentsapi.Service.
func (c *Client) OpenWorkspace(ctx context.Context, req agentsapi.OpenWorkspace) (agentsapi.Workspace, error) {
	return ask(ctx, c, openWorkspace, req)
}

// Workspaces implements agentsapi.Service.
func (c *Client) Workspaces(ctx context.Context, req agentsapi.None) ([]agentsapi.Workspace, error) {
	return ask(ctx, c, workspaces, req)
}

// TrustWorkspace implements agentsapi.Service.
func (c *Client) TrustWorkspace(ctx context.Context, req agentsapi.TrustWorkspace) (agentsapi.Workspace, error) {
	return ask(ctx, c, trustWorkspace, req)
}

// Brings implements agentsapi.Service.
func (c *Client) Brings(ctx context.Context, req agentsapi.WorkspaceID) (agentsapi.Brings, error) {
	return ask(ctx, c, brings, req)
}

// DeletedSessions implements agentsapi.Service.
func (c *Client) DeletedSessions(ctx context.Context, req agentsapi.None) ([]agentsapi.DeletedSession, error) {
	return ask(ctx, c, deletedSessions, req)
}

// Allowances implements agentsapi.Service.
func (c *Client) Allowances(ctx context.Context, req agentsapi.WorkspaceID) ([]agentsapi.Allowance, error) {
	return ask(ctx, c, allowances, req)
}

// WithdrawAllowance implements agentsapi.Service.
func (c *Client) WithdrawAllowance(ctx context.Context, req agentsapi.WithdrawAllowance) (agentsapi.None, error) {
	return ask(ctx, c, withdrawAllowance, req)
}

// Branches implements agentsapi.Service.
func (c *Client) Branches(ctx context.Context, req agentsapi.WorkspaceID) (agentsapi.Branches, error) {
	return ask(ctx, c, branches, req)
}

// LookAtCopy implements agentsapi.Service.
func (c *Client) LookAtCopy(ctx context.Context, req agentsapi.SessionID) (agentsapi.Copy, error) {
	return ask(ctx, c, lookAtCopy, req)
}

// BringOver implements agentsapi.Service.
func (c *Client) BringOver(ctx context.Context, req agentsapi.SessionID) (agentsapi.BroughtOver, error) {
	return ask(ctx, c, bringOver, req)
}

// TakeBack implements agentsapi.Service.
func (c *Client) TakeBack(ctx context.Context, req agentsapi.TakeBack) (agentsapi.None, error) {
	return ask(ctx, c, takeBack, req)
}

// DropCopy implements agentsapi.Service.
func (c *Client) DropCopy(ctx context.Context, req agentsapi.DropCopy) (agentsapi.Session, error) {
	return ask(ctx, c, dropCopy, req)
}

// CreateSession implements agentsapi.Service.
func (c *Client) CreateSession(ctx context.Context, req agentsapi.NewSession) (agentsapi.Session, error) {
	return ask(ctx, c, createSession, req)
}

// Sessions implements agentsapi.Service.
func (c *Client) Sessions(ctx context.Context, req agentsapi.ListSessions) ([]agentsapi.Session, error) {
	return ask(ctx, c, sessions, req)
}

// SearchSessions implements agentsapi.Service.
func (c *Client) SearchSessions(ctx context.Context, req agentsapi.SearchSessions) (agentsapi.FoundSessions, error) {
	return ask(ctx, c, searchSessions, req)
}

// FindSession implements agentsapi.Service.
func (c *Client) FindSession(ctx context.Context, req agentsapi.FindSession) (agentsapi.Session, error) {
	return ask(ctx, c, findSession, req)
}

// ChangeSession implements agentsapi.Service.
func (c *Client) ChangeSession(ctx context.Context, req agentsapi.ChangeSession) (agentsapi.Session, error) {
	return ask(ctx, c, changeSession, req)
}

// DeleteSession implements agentsapi.Service.
func (c *Client) DeleteSession(ctx context.Context, req agentsapi.SessionID) (agentsapi.None, error) {
	return ask(ctx, c, deleteSession, req)
}

// RestoreSession implements agentsapi.Service.
func (c *Client) RestoreSession(ctx context.Context, req agentsapi.SessionID) (agentsapi.Session, error) {
	return ask(ctx, c, restoreSession, req)
}

// Snapshot implements agentsapi.Service.
func (c *Client) Snapshot(ctx context.Context, req agentsapi.SessionID) (agentsapi.View, error) {
	return ask(ctx, c, snapshot, req)
}

// Messages implements agentsapi.Service.
func (c *Client) Messages(ctx context.Context, req agentsapi.ListMessages) ([]agentsapi.Message, error) {
	return ask(ctx, c, messages, req)
}

// File implements agentsapi.Service.
func (c *Client) File(ctx context.Context, req agentsapi.FileRef) (agentsapi.File, error) {
	return ask(ctx, c, file, req)
}

// Activity implements agentsapi.Service.
func (c *Client) Activity(ctx context.Context, req agentsapi.None) (agentsapi.Activity, error) {
	return ask(ctx, c, activity, req)
}

// Models implements agentsapi.Service.
func (c *Client) Models(ctx context.Context, req agentsapi.None) ([]agentsapi.Model, error) {
	return ask(ctx, c, models, req)
}

// Prompt implements agentsapi.Service.
func (c *Client) Prompt(ctx context.Context, req agentsapi.Prompt) (agentsapi.Accepted, error) {
	return ask(ctx, c, prompt, req)
}

// Cancel implements agentsapi.Service.
func (c *Client) Cancel(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	return ask(ctx, c, cancel, req)
}

// ClearQueue implements agentsapi.Service.
func (c *Client) ClearQueue(ctx context.Context, req agentsapi.SessionID) ([]agentsapi.Waiting, error) {
	return ask(ctx, c, clearQueue, req)
}

// LookBack implements agentsapi.Service.
func (c *Client) LookBack(ctx context.Context, req agentsapi.LookBack) (agentsapi.Past, error) {
	return ask(ctx, c, lookBack, req)
}

// Rewind implements agentsapi.Service.
func (c *Client) Rewind(ctx context.Context, req agentsapi.Rewind) (agentsapi.Rewound, error) {
	return ask(ctx, c, rewind, req)
}

// UndoRewind implements agentsapi.Service.
func (c *Client) UndoRewind(ctx context.Context, req agentsapi.UndoRewind) (agentsapi.Rewound, error) {
	return ask(ctx, c, undoRewind, req)
}

// Compact implements agentsapi.Service.
func (c *Client) Compact(ctx context.Context, req agentsapi.Compact) (agentsapi.None, error) {
	return ask(ctx, c, compact, req)
}

// SetGoal implements agentsapi.Service.
func (c *Client) SetGoal(ctx context.Context, req agentsapi.SetGoal) (agentsapi.Accepted, error) {
	return ask(ctx, c, setGoal, req)
}

// ClearGoal implements agentsapi.Service.
func (c *Client) ClearGoal(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	return ask(ctx, c, clearGoal, id)
}

// Commands implements agentsapi.Service.
func (c *Client) Commands(ctx context.Context, id agentsapi.WorkspaceID) ([]agentsapi.Command, error) {
	return ask(ctx, c, commands, id)
}

// Prompts implements agentsapi.Service.
func (c *Client) Prompts(ctx context.Context, id agentsapi.SessionID) ([]agentsapi.Command, error) {
	return ask(ctx, c, prompts, id)
}

// ServerTools implements agentsapi.Service.
func (c *Client) ServerTools(ctx context.Context, req string) ([]agentsapi.ServerTool, error) {
	return ask(ctx, c, serverTools, req)
}

// ReadCommand implements agentsapi.Service.
func (c *Client) ReadCommand(ctx context.Context, req agentsapi.ReadCommand) (agentsapi.Command, error) {
	return ask(ctx, c, readCommand, req)
}

// RunCommand implements agentsapi.Service.
func (c *Client) RunCommand(ctx context.Context, req agentsapi.RunCommand) (agentsapi.Accepted, error) {
	return ask(ctx, c, runCommand, req)
}

// StopJob implements agentsapi.Service.
func (c *Client) StopJob(ctx context.Context, req agentsapi.StopJob) (agentsapi.None, error) {
	return ask(ctx, c, stopJob, req)
}

// AnswerApproval implements agentsapi.Service.
func (c *Client) AnswerApproval(ctx context.Context, req agentsapi.AnswerApproval) (agentsapi.None, error) {
	return ask(ctx, c, answerApproval, req)
}

// Attend implements agentsapi.Service.
func (c *Client) Attend(ctx context.Context, id agentsapi.SessionID) (agentsapi.None, error) {
	return ask(ctx, c, attend, id)
}

// AnswerForm implements agentsapi.Service.
func (c *Client) AnswerForm(ctx context.Context, req agentsapi.AnswerForm) (agentsapi.None, error) {
	return ask(ctx, c, answerForm, req)
}

// AnswerSecret implements agentsapi.Service.
func (c *Client) AnswerSecret(ctx context.Context, req agentsapi.AnswerSecret) (agentsapi.None, error) {
	return ask(ctx, c, answerSecret, req)
}
