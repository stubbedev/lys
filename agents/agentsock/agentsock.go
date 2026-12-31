// Package agentsock carries agentsapi over a private unix socket, between
// the service and the programs that show its sessions.
//
// A connection carries one request. The client writes a line of JSON with
// the version of the protocol, a method and its parameters; the service
// answers with lines of JSON, any number of events and then one result or
// one error, and closes the connection. A client that closes it first takes
// the request back; a turn it began goes on.
package agentsock

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"runtime/debug"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/peergone"
	"github.com/stubbedev/lys/lib/usersock"
	"github.com/stubbedev/lys/lib/xdg"
)

// Protocol is the version both ends must speak. Any change to what travels
// raises it.
const Protocol = 9

const (
	// maxLine bounds a line either way: a prompt with its attachments, or all
	// that wait.
	maxLine = agentsapi.MaxWaiting + 16<<20
	// stallTimeout is how long a peer may take none of what it is sent.
	stallTimeout = 10 * time.Second
	// writeSize is how much of a line a peer takes within stallTimeout.
	writeSize = 256 << 10
	// requestTimeout is how long a client may take to send its request.
	requestTimeout = 30 * time.Second
)

// SocketName is the socket in the directory of the agents.
const SocketName = "service.sock"

// SocketPath is where the service listens in the session of env.
func SocketPath(env xdg.Env) (string, error) {
	return usersock.Path(env, agentsapi.Program, SocketName)
}

type request struct {
	Protocol int             `json:"protocol"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params"`
}

type response struct {
	Event  *agentsapi.Event `json:"event,omitempty"`
	Result json.RawMessage  `json:"result,omitempty"`
	Error  *agentsapi.Error `json:"error,omitempty"`
}

func writeLine(conn net.Conn, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	for part := range slices.Chunk(append(data, '\n'), writeSize) {
		if err := conn.SetWriteDeadline(time.Now().Add(stallTimeout)); err != nil {
			return err
		}
		if _, err := conn.Write(part); err != nil {
			return err
		}
	}
	return nil
}

func newLines(r io.Reader) *bufio.Scanner {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, maxLine)
	return lines
}

func readLine(lines *bufio.Scanner, v any) error {
	if !lines.Scan() {
		if err := lines.Err(); err != nil {
			return err
		}
		return io.ErrUnexpectedEOF
	}
	return json.Unmarshal(lines.Bytes(), v)
}

// call is a method of the service that answers once.
type call[Req, Res any] struct {
	name string
	do   func(agentsapi.Service, context.Context, Req) (Res, error)
}

type server interface {
	method() string
	serve(ctx context.Context, s agentsapi.Service, params json.RawMessage) (json.RawMessage, error)
}

func (c call[Req, Res]) method() string { return c.name }

func (c call[Req, Res]) serve(ctx context.Context, s agentsapi.Service, params json.RawMessage) (json.RawMessage, error) {
	req, err := readParams[Req](params)
	if err != nil {
		return nil, err
	}
	res, err := c.do(s, ctx, req)
	if err != nil {
		return nil, err
	}
	return json.Marshal(res)
}

func readParams[Req any](params json.RawMessage) (Req, error) {
	var req Req
	if err := json.Unmarshal(params, &req); err != nil {
		return req, agentsapi.Errorf(agentsapi.CodeInvalid, "read the parameters: %v", err)
	}
	return req, nil
}

const followMethod = "follow"

var (
	openWorkspace     = call[agentsapi.OpenWorkspace, agentsapi.Workspace]{"open-workspace", agentsapi.Service.OpenWorkspace}
	workspaces        = call[agentsapi.None, []agentsapi.Workspace]{"workspaces", agentsapi.Service.Workspaces}
	trustWorkspace    = call[agentsapi.TrustWorkspace, agentsapi.Workspace]{"trust-workspace", agentsapi.Service.TrustWorkspace}
	brings            = call[agentsapi.WorkspaceID, agentsapi.Brings]{"brings", agentsapi.Service.Brings}
	answerSecret      = call[agentsapi.AnswerSecret, agentsapi.None]{"answer-secret", agentsapi.Service.AnswerSecret}
	allowances        = call[agentsapi.WorkspaceID, []agentsapi.Allowance]{"allowances", agentsapi.Service.Allowances}
	withdrawAllowance = call[agentsapi.WithdrawAllowance, agentsapi.None]{"withdraw-allowance", agentsapi.Service.WithdrawAllowance}
	restoreSession    = call[agentsapi.SessionID, agentsapi.Session]{"restore-session", agentsapi.Service.RestoreSession}
	deletedSessions   = call[agentsapi.None, []agentsapi.DeletedSession]{"deleted-sessions", agentsapi.Service.DeletedSessions}
	createSession     = call[agentsapi.NewSession, agentsapi.Session]{"create-session", agentsapi.Service.CreateSession}
	sessions          = call[agentsapi.ListSessions, []agentsapi.Session]{"sessions", agentsapi.Service.Sessions}
	searchSessions    = call[agentsapi.SearchSessions, agentsapi.FoundSessions]{"search-sessions", agentsapi.Service.SearchSessions}
	findSession       = call[agentsapi.FindSession, agentsapi.Session]{"find-session", agentsapi.Service.FindSession}
	changeSession     = call[agentsapi.ChangeSession, agentsapi.Session]{"change-session", agentsapi.Service.ChangeSession}
	deleteSession     = call[agentsapi.SessionID, agentsapi.None]{"delete-session", agentsapi.Service.DeleteSession}
	snapshot          = call[agentsapi.SessionID, agentsapi.View]{"snapshot", agentsapi.Service.Snapshot}
	messages          = call[agentsapi.ListMessages, []agentsapi.Message]{"messages", agentsapi.Service.Messages}
	file              = call[agentsapi.FileRef, agentsapi.File]{"file", agentsapi.Service.File}
	activity          = call[agentsapi.None, agentsapi.Activity]{"activity", agentsapi.Service.Activity}
	models            = call[agentsapi.None, []agentsapi.Model]{"models", agentsapi.Service.Models}
	branches          = call[agentsapi.WorkspaceID, agentsapi.Branches]{"branches", agentsapi.Service.Branches}
	lookAtCopy        = call[agentsapi.SessionID, agentsapi.Copy]{"look-at-copy", agentsapi.Service.LookAtCopy}
	bringOver         = call[agentsapi.SessionID, agentsapi.BroughtOver]{"bring-over", agentsapi.Service.BringOver}
	takeBack          = call[agentsapi.TakeBack, agentsapi.None]{"take-back", agentsapi.Service.TakeBack}
	dropCopy          = call[agentsapi.DropCopy, agentsapi.Session]{"drop-copy", agentsapi.Service.DropCopy}
	prompt            = call[agentsapi.Prompt, agentsapi.Accepted]{"prompt", agentsapi.Service.Prompt}
	cancel            = call[agentsapi.SessionID, []agentsapi.Waiting]{"cancel", agentsapi.Service.Cancel}
	clearQueue        = call[agentsapi.SessionID, []agentsapi.Waiting]{"clear-queue", agentsapi.Service.ClearQueue}
	compact           = call[agentsapi.Compact, agentsapi.None]{"compact", agentsapi.Service.Compact}
	setGoal           = call[agentsapi.SetGoal, agentsapi.Accepted]{"set-goal", agentsapi.Service.SetGoal}
	clearGoal         = call[agentsapi.SessionID, agentsapi.None]{"clear-goal", agentsapi.Service.ClearGoal}
	commands          = call[agentsapi.WorkspaceID, []agentsapi.Command]{"commands", agentsapi.Service.Commands}
	prompts           = call[agentsapi.SessionID, []agentsapi.Command]{"prompts", agentsapi.Service.Prompts}
	serverTools       = call[string, []agentsapi.ServerTool]{"server-tools", agentsapi.Service.ServerTools}
	readCommand       = call[agentsapi.ReadCommand, agentsapi.Command]{"read-command", agentsapi.Service.ReadCommand}
	runCommand        = call[agentsapi.RunCommand, agentsapi.Accepted]{"run-command", agentsapi.Service.RunCommand}
	lookBack          = call[agentsapi.LookBack, agentsapi.Past]{"look-back", agentsapi.Service.LookBack}
	rewind            = call[agentsapi.Rewind, agentsapi.Rewound]{"rewind", agentsapi.Service.Rewind}
	undoRewind        = call[agentsapi.UndoRewind, agentsapi.Rewound]{"undo-rewind", agentsapi.Service.UndoRewind}
	stopJob           = call[agentsapi.StopJob, agentsapi.None]{"stop-job", agentsapi.Service.StopJob}
	answerApproval    = call[agentsapi.AnswerApproval, agentsapi.None]{"answer-approval", agentsapi.Service.AnswerApproval}
	attend            = call[agentsapi.SessionID, agentsapi.None]{"attend", agentsapi.Service.Attend}
	answerForm        = call[agentsapi.AnswerForm, agentsapi.None]{"answer-form", agentsapi.Service.AnswerForm}
)

func methods() map[string]server {
	all := []server{
		openWorkspace, workspaces, trustWorkspace, createSession, sessions, searchSessions, findSession, changeSession, deleteSession, restoreSession,
		snapshot, messages, file, activity, models, prompt, cancel, clearQueue, compact, setGoal, clearGoal, commands, prompts, serverTools, readCommand, runCommand, lookBack, rewind, undoRewind, stopJob, answerApproval, answerForm, answerSecret, allowances, withdrawAllowance,
		brings, deletedSessions, branches, lookAtCopy, bringOver, takeBack, dropCopy, attend,
	}
	all = append(all, inspections()...)
	all = append(all, providerCalls()...)
	byName := make(map[string]server, len(all))
	for _, m := range all {
		byName[m.method()] = m
	}
	return byName
}

// Server answers the clients of a service.
type Server struct {
	service agentsapi.Service
	methods map[string]server
	logf    func(format string, args ...any)
}

// NewServer serves service, and logs to logf the faults of its own.
func NewServer(service agentsapi.Service, logf func(format string, args ...any)) *Server {
	return &Server{service: service, methods: methods(), logf: logf}
}

// Serve answers the clients that connect to ln until ctx ends.
func (s *Server) Serve(ctx context.Context, ln *usersock.Listener) {
	ln.Serve(ctx, "agents", func(conn *net.UnixConn) error { return s.handle(ctx, conn) })
}

func (s *Server) handle(ctx context.Context, conn net.Conn) error {
	if err := conn.SetReadDeadline(time.Now().Add(requestTimeout)); err != nil {
		return err
	}
	lines := newLines(conn)
	var req request
	if err := readLine(lines, &req); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil
		}
		return writeLine(conn, response{Error: agentsapi.Errorf(agentsapi.CodeInvalid, "read the request: %v", err)})
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go func() {
		_ = lines.Scan()
		stop()
	}()
	result, err := s.answer(ctx, conn, req)
	if ctx.Err() != nil {
		return nil
	}
	if err := writeLine(conn, response{Result: result, Error: agentsapi.AsError(err)}); !peergone.Is(err) {
		return err
	}
	return nil
}

func (s *Server) answer(ctx context.Context, conn net.Conn, req request) (result json.RawMessage, err error) {
	defer func() {
		if fault := recover(); fault != nil {
			s.logf("agents: %s: panic: %v\n%s", req.Method, fault, debug.Stack())
			err = agentsapi.Errorf(agentsapi.CodeInternal, "%s failed on a fault of the service; its log has more", req.Method)
		}
	}()
	if req.Protocol != Protocol {
		return nil, agentsapi.Errorf(agentsapi.CodeVersion, "the client speaks protocol %d and the service %d; restart the older one", req.Protocol, Protocol)
	}
	if req.Method == followMethod {
		follow, err := readParams[agentsapi.Follow](req.Params)
		if err != nil {
			return nil, err
		}
		return nil, s.service.Follow(ctx, follow, func(e agentsapi.Event) error { return writeLine(conn, response{Event: &e}) })
	}
	m, ok := s.methods[req.Method]
	if !ok {
		return nil, agentsapi.Errorf(agentsapi.CodeInvalid, "unknown method %q", req.Method)
	}
	return m.serve(ctx, s.service, req.Params)
}
