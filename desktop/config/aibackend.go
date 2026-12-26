package config

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
)

// LauncherAIBackend is a [launcher] schema type.
//
// One external chat backend, keyed in `launcher.search.ai.backends` by its
// id. The harness keeps its own configuration and credentials; the shell
// adds no secret to the command line and runs nothing until a chat sends a
// turn.
type LauncherAIBackend struct {
	// Connection kind: a child `command` on stdin/stdout, a Unix `socket`,
	// a `peer` file advertising one, or the local `harness` peer sessions.
	Kind LauncherBackendKind `cfg:"kind"`
	// Executable of a `command` backend, or the harness executable of a
	// `harness` backend, resolved on `$PATH` when the backend is used.
	Command string `cfg:"command,type=Program"`
	// Arguments of a `command` backend, passed literally.
	Args []string `cfg:"args,program"`
	// Unix socket of a `socket` backend, connected when a turn is sent.
	Socket string `cfg:"socket"`
	// Peer file of a `peer` backend; the file holds the socket path of a
	// local harness peer.
	Peer string `cfg:"peer"`
	// Working directory of a `command` backend or a new `harness` session;
	// empty uses the shell's.
	WorkingDir string `cfg:"working-dir,type=Directory"`
	// Timeout in seconds for one turn; zero uses the shared AI timeout.
	TimeoutSeconds uint32 `cfg:"timeout-seconds"`

	// Name is the backend id, the key in `launcher.search.ai.backends`. It
	// is not a config file key.
	Name string `cfg:"-"`
}

// AIBackendList is a [launcher] schema type.
//
// The external chat backend registry, keyed by backend id in the config and
// exposed as a slice, each backend's Name holding its key.
type AIBackendList []LauncherAIBackend

// UnmarshalConfig implements Unmarshaler, accepting the registry keyed by id.
func (l *AIBackendList) UnmarshalConfig(v any) error {
	var out AIBackendList
	if arr, isList := v.([]any); isList {
		out = make(AIBackendList, len(arr))
		for i, item := range arr {
			if err := decodeInto(reflect.ValueOf(&out[i]).Elem(), item); err != nil {
				return &indexError{Index: i, Err: err}
			}
		}
		*l = out
		return nil
	}
	keys, get, ok := tableEntries(v)
	if !ok {
		return invalidType(v, "a map of chat backends keyed by id")
	}
	slices.Sort(keys)
	out = make(AIBackendList, 0, len(keys))
	for _, id := range keys {
		var b LauncherAIBackend
		if err := decodeInto(reflect.ValueOf(&b).Elem(), get(id)); err != nil {
			return &fieldError{Key: id, Err: err}
		}
		b.Name = id
		out = append(out, b)
	}
	*l = out
	return nil
}

// MarshalConfig implements Marshaler, serializing the registry keyed by id.
func (l AIBackendList) MarshalConfig() any {
	out := make(map[string]any, len(l))
	for _, b := range l {
		if b.Name == "" {
			continue
		}
		out[b.Name] = b.MarshalConfig()
	}
	return out
}

// configSchema documents the registry as an object keyed by backend id.
func (AIBackendList) configSchema(g *schemaGen) Schema {
	return Schema{Type: jsontype.Object, AdditionalProperties: new(g.subschema(reflect.TypeFor[LauncherAIBackend]()))}
}

// MarshalConfig implements Marshaler, writing the configured connection
// details of a backend.
func (b LauncherAIBackend) MarshalConfig() any {
	out := map[string]any{"kind": string(b.Kind)}
	if b.Command != "" {
		out["command"] = b.Command
	}
	if len(b.Args) > 0 {
		args := make([]any, len(b.Args))
		for i, a := range b.Args {
			args[i] = a
		}
		out["args"] = args
	}
	if b.Socket != "" {
		out["socket"] = b.Socket
	}
	if b.Peer != "" {
		out["peer"] = b.Peer
	}
	if b.WorkingDir != "" {
		out["working-dir"] = b.WorkingDir
	}
	if b.TimeoutSeconds > 0 {
		out["timeout-seconds"] = int64(b.TimeoutSeconds)
	}
	return out
}

// LauncherBackendKind is a [launcher] schema type.
//
// How an external chat backend is reached.
type LauncherBackendKind string

// LauncherBackendKind values.
const (
	// A child process speaking the line-delimited JSON protocol on its
	// stdin and stdout.
	BackendCommand LauncherBackendKind = "command"
	// A Unix socket speaking the same line-delimited JSON protocol.
	BackendSocket LauncherBackendKind = "socket"
	// A Unix socket named by a local harness peer file.
	BackendPeer LauncherBackendKind = "peer"
	// The local harness and Claude Code peer sessions, discovered from their
	// session records and messaged over their inbox sockets.
	BackendHarness LauncherBackendKind = "harness"
)

func (LauncherBackendKind) variants() []string {
	return names(BackendCommand, BackendSocket, BackendPeer)
}

// UnmarshalConfig implements Unmarshaler, accepting the four connection
// kinds including `harness` even though its label has no settings editor
// entry yet.
func (k *LauncherBackendKind) UnmarshalConfig(v any) error {
	variants := []string{string(BackendCommand), string(BackendSocket), string(BackendPeer), string(BackendHarness)}
	s, err := decodeEnum(variants, v)
	if err != nil {
		return err
	}
	*k = LauncherBackendKind(s)
	return nil
}

// configSchema documents every backend kind, including `harness`.
func (LauncherBackendKind) configSchema(g *schemaGen) Schema {
	return g.enumSchema(reflect.TypeFor[LauncherBackendKind](), []string{
		string(BackendCommand), string(BackendSocket), string(BackendPeer), string(BackendHarness),
	})
}

// BackendMap is the backend registry keyed by backend id.
func (c LauncherAIConfig) BackendMap() map[string]LauncherAIBackend {
	out := make(map[string]LauncherAIBackend, len(c.Backends))
	for _, b := range c.Backends {
		id := strings.TrimSpace(b.Name)
		if id == "" {
			continue
		}
		out[id] = b
	}
	return out
}

// BackendIDs are the configured backend ids, sorted.
func (c LauncherAIConfig) BackendIDs() []string {
	ids := make([]string, 0, len(c.Backends))
	for id := range c.BackendMap() {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// BackendByID looks up the backend with id.
func (c LauncherAIConfig) BackendByID(id string) (LauncherAIBackend, bool) {
	b, ok := c.BackendMap()[id]
	return b, ok
}

// Validate checks the backend with id: its kind, connection details and
// timeout.
func (b LauncherAIBackend) Validate(id string) error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	rawID := id
	id = strings.TrimSpace(id)
	switch {
	case id == "":
		add("backend id is empty")
	case id != rawID:
		add("backend id %q has surrounding whitespace", rawID)
	case strings.ContainsAny(id, "/\r\n\t"):
		add("backend id %q holds a slash or control character", id)
	}
	switch b.Kind {
	case BackendCommand:
		if strings.TrimSpace(b.Command) == "" {
			add("backend %q: kind `command` needs a command", id)
		}
	case BackendSocket:
		if strings.TrimSpace(b.Socket) == "" {
			add("backend %q: kind `socket` needs a socket path", id)
		}
	case BackendPeer:
		if strings.TrimSpace(b.Peer) == "" {
			add("backend %q: kind `peer` needs a peer file", id)
		}
	case BackendHarness:
		// The harness executable and its session records are resolved when
		// the backend is used; nothing else is required here.
	case "":
		add("backend %q: kind is missing", id)
	default:
		add("backend %q: unknown kind %q (expected `command`, `socket`, `peer` or `harness`)", id, b.Kind)
	}
	for i, arg := range b.Args {
		if strings.ContainsAny(arg, "\x00\r\n") {
			add("backend %q: argument %d holds a control character", id, i)
		}
	}
	if strings.ContainsAny(b.Command, "\x00\r\n") {
		add("backend %q: command holds a control character", id)
	}
	if strings.ContainsAny(b.Socket, "\x00\r\n") {
		add("backend %q: socket path holds a control character", id)
	}
	if strings.ContainsAny(b.Peer, "\x00\r\n") {
		add("backend %q: peer file holds a control character", id)
	}
	if strings.ContainsAny(b.WorkingDir, "\x00\r\n") {
		add("backend %q: working directory holds a control character", id)
	}
	return joinErrors(problems)
}
