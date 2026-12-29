package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// userFile, below the user's configuration, and projectFile, at the top
	// of a project, name the servers.
	userFile    = "mcp.json"
	projectFile = ".mcp.json"
	maxConfig   = 1 << 20
	// maxServers is how many servers one file may name.
	maxServers = 64
)

type transport string

const (
	overPipes transport = "stdio"
	overHTTP  transport = "http"
	// overSSE is what servers spoke over HTTP before that.
	overSSE transport = "sse"
)

// config is a server as its file has it.
type config struct {
	Type    transport         `json:"type,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	OAuth   oauth             `json:"oauth,omitzero"`
	// Timeout is how many seconds the server may take to begin.
	Timeout  int      `json:"timeout,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	Only     []string `json:"enabled_tools,omitempty"`
	Without  []string `json:"disabled_tools,omitempty"`
}

// oauth is the program that the user registered with whoever signs in for a
// server that lets none register itself.
type oauth struct {
	ID     string `json:"client_id,omitempty"`
	Secret string `json:"client_secret,omitempty"`
	Issuer string `json:"issuer,omitempty"`
	// Port is that of the redirect on this machine it was registered with.
	Port uint16 `json:"callback_port,omitempty"`
}

// server is a server that a file names.
type server struct {
	name string
	config
	// project is one that the project names, not the user.
	project bool
}

// plain are the names a rule can hold: nothing in them is a wildcard.
var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// load are the servers of the user of env, and with project those that the
// project at root names. A name of the user's is not taken by a project.
func load(env xdg.Env, root string, project bool) ([]server, error) {
	named := map[string]server{}
	if project {
		if err := read(named, filepath.Join(root, projectFile), true); err != nil {
			return nil, err
		}
	}
	if dir, ok := env.ConfigDir(agentsapi.Program); ok {
		if err := read(named, filepath.Join(dir, userFile), false); err != nil {
			return nil, err
		}
	}
	byRule := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(named)) {
		rule := rulePart(name)
		if other, ok := byRule[rule]; ok {
			return nil, fmt.Errorf("the MCP servers %q and %q are the same to a rule; rename one", other, name)
		}
		byRule[rule] = name
	}
	return slices.SortedFunc(maps.Values(named), func(a, b server) int { return cmp.Compare(a.name, b.name) }), nil
}

func read(into map[string]server, path string, project bool) error {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read the MCP servers: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxConfig+1))
	if err == nil && len(data) > maxConfig {
		err = fmt.Errorf("it is larger than %d bytes", maxConfig)
	}
	var held struct {
		Servers map[string]config `json:"mcpServers"`
	}
	if err == nil {
		err = json.Unmarshal(data, &held)
	}
	if err == nil && len(held.Servers) > maxServers {
		err = fmt.Errorf("it names %d servers, more than %d", len(held.Servers), maxServers)
	}
	if err != nil {
		return fmt.Errorf("read the MCP servers in %s: %w", path, err)
	}
	for name, c := range held.Servers {
		if !plain.MatchString(name) {
			return fmt.Errorf("read the MCP servers in %s: %q is no name for one; take letters, digits, - and _", path, name)
		}
		into[name] = server{name: name, config: c, project: project}
	}
	return nil
}

// rulePart is name in a rule, where _ is what parts the server from its tool.
func rulePart(name string) string { return strings.ReplaceAll(strings.ToLower(name), "_", "-") }

func (s server) transport() transport {
	if s.Type == "" && s.Command == "" && s.URL != "" {
		return overHTTP
	}
	return cmp.Or(s.Type, overPipes)
}

const defaultStart = 30 * time.Second

func (s server) patience() time.Duration {
	if s.Timeout <= 0 {
		return defaultStart
	}
	return time.Duration(s.Timeout) * time.Second
}

// soon is ctx for as long as s may take to begin.
func (s server) soon(ctx context.Context) (context.Context, context.CancelFunc) {
	patience := s.patience()
	return context.WithTimeoutCause(ctx, patience, fmt.Errorf("it did not begin within %v", patience))
}

func (s server) offers(tool string) bool {
	return (len(s.Only) == 0 || slices.Contains(s.Only, tool)) && !slices.Contains(s.Without, tool)
}

// shown is the server as the user is asked about it, with the names of
// variables and not what they hold.
func (s server) shown() string {
	lines := []string{}
	if s.transport() == overPipes {
		lines = append(lines, steer.Shown(append([]string{s.Command}, s.Args...)))
	} else {
		lines = append(lines, s.URL)
	}
	for _, more := range []map[string]string{s.Env, s.Headers} {
		for _, name := range slices.Sorted(maps.Keys(more)) {
			lines = append(lines, name+"="+steer.Shown([]string{more[name]}))
		}
	}
	return strings.Join(lines, "\n")
}

// digest is of the server s and of what the project at root has that decides
// what it does.
func (s server) digest(root string) (string, error) {
	data, err := json.Marshal(s.config)
	if err != nil {
		return "", err
	}
	return steer.Programs(string(data), root, append([]string{s.Command}, s.Args...))
}

// variable is ${NAME} or ${NAME:-what it is otherwise}.
var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-([^}]*))?\}`)

// expanded is text with its variables as env has them. One that is not set
// and has no other value is an error, which names it.
func expanded(text string, env []string) (string, error) {
	var missing []string
	out := variable.ReplaceAllStringFunc(text, func(found string) string {
		m := variable.FindStringSubmatch(found)
		value := process.Variable(env, m[1])
		if value == "" && m[2] == "" {
			missing = append(missing, m[1])
		}
		return cmp.Or(value, m[3])
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("the variable %s is not set", strings.Join(missing, ", "))
	}
	return out, nil
}

// resolved is the server with its variables replaced.
func (s server) resolved(env []string) (server, error) {
	var errs []error
	expand := func(text string) string {
		out, err := expanded(text, env)
		errs = append(errs, err)
		return out
	}
	s.Command, s.URL, s.Args = expand(s.Command), expand(s.URL), slices.Clone(s.Args)
	s.OAuth.ID, s.OAuth.Secret, s.OAuth.Issuer = expand(s.OAuth.ID), expand(s.OAuth.Secret), expand(s.OAuth.Issuer)
	for i, a := range s.Args {
		s.Args[i] = expand(a)
	}
	for _, more := range []*map[string]string{&s.Env, &s.Headers} {
		*more = maps.Clone(*more)
		for name, value := range *more {
			(*more)[name] = expand(value)
		}
	}
	return s, errors.Join(errs...)
}

// kept are the variables that every server gets. Another it needs is named in
// its configuration, so that no server sees the secrets of the others.
var kept = []string{"HOME", "LOGNAME", "PATH", "SHELL", "TERM", "USER", "LANG", "TMPDIR"}

func (s server) environ(env []string) []string {
	var out []string
	for _, name := range kept {
		if value := process.Variable(env, name); value != "" {
			out = append(out, name+"="+value)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.Env)) {
		out = append(out, name+"="+s.Env[name])
	}
	return out
}

func (s server) address() (*url.URL, error) {
	u, err := url.Parse(s.URL)
	if err != nil {
		return nil, fmt.Errorf("the address of the MCP server %s cannot be read", s.name)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("the MCP server %s has no http or https address", s.name)
	}
	return u, nil
}

// hasKey reports whether the headers of s say who the user is.
func (s server) hasKey() bool {
	return slices.ContainsFunc(slices.Collect(maps.Keys(s.Headers)), func(name string) bool { return strings.EqualFold(name, authchallenge.Answer) })
}

func (s server) signIn(at *url.URL) signin.Server {
	return signin.Server{Address: at, Client: signin.Configured{ID: s.OAuth.ID, Secret: s.OAuth.Secret, Issuer: s.OAuth.Issuer, Port: int(s.OAuth.Port)}}
}
