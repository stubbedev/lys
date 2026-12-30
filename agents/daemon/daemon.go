// Package daemon puts the agents' service together: the sessions, the models
// the user has set up, the tools and the socket.
package daemon

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/accounts/credential"
	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/models"
	"github.com/stubbedev/lys/agents/prompt"
	"github.com/stubbedev/lys/agents/session"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/dialog"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/tool/lsp"
	"github.com/stubbedev/lys/agents/tool/mcpserver"
	"github.com/stubbedev/lys/agents/tool/memory"
	"github.com/stubbedev/lys/agents/tool/peer"
	"github.com/stubbedev/lys/agents/tool/shell"
	"github.com/stubbedev/lys/agents/tool/skill"
	"github.com/stubbedev/lys/agents/tool/subagent"
	"github.com/stubbedev/lys/agents/tool/web"
	"github.com/stubbedev/lys/agents/trust"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/authcode"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/posixsh"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/usersock"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/client"
)

const busTimeout = 5 * time.Second

// Logf writes a line of the log.
type Logf func(format string, args ...any)

// logger is a Logf as mcp takes one.
type logger struct{ logf Logf }

func (l logger) Logf(format string, args ...any) { l.logf(format, args...) }

// Kits are the tools of every session.
func Kits(env xdg.Env, notes memory.Store, search func() config.AgentSearchConfig, key web.Key, keyring credential.Keyring) tool.Kit {
	all := files.New(env)
	signer := signin.New(signin.Effects{Keyring: keyring, Over: http.DefaultTransport, Now: time.Now, Random: rand.Reader, Pages: func() authcode.Pages {
		return authcode.Pages{Done: locale.Text("agents-page-done"), Refused: locale.Text("agents-page-refused"), Stale: locale.Text("agents-page-stale")}
	}})
	return tool.Join(all.Kit, shell.Kit(env, time.Now), web.Kit(web.Net, search, key), lsp.Kit(env, all, process.StartServer), mcpserver.Kit(env, process.StartServer, http.DefaultTransport, signer), memory.Kit(notes, time.Now, newID), skill.Kit(library.New(env), env), subagent.Kit(library.New(env)), peer.Kit(), dialog.Kit())
}

// Run serves the sessions of the user of env until ctx ends. The commands of
// a workspace that was opened without an environment have environ.
func Run(ctx context.Context, env xdg.Env, environ func() []string, logf Logf) (err error) {
	// The socket comes first: whoever holds it owns what is stored, and only
	// they may recover what another service left.
	ln, err := listen(env, logf)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	dir, err := store.Dir(env)
	if err != nil {
		return err
	}
	stored, err := store.Open(store.Path(dir))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, stored.Close()) }()
	settings, err := config.Open(env)
	if err != nil {
		return fmt.Errorf("read the configuration of lys: %w", err)
	}
	defer settings.Close()
	keys := &keys{ctx: ctx}
	defer func() { err = errors.Join(err, keys.close()) }()
	home, ok := env.Home()
	if !ok {
		return errors.New("find the home folder: HOME is not set")
	}
	service, err := session.Open(ctx, session.Deps{
		Store: stored,
		Models: models.New(func() models.Settings {
			c := settings.Config()
			return models.Settings{AI: c.Launcher.Search.AI, Agents: c.Agents}
		}, keys.lookup),
		Defaults: func() session.Defaults {
			c := settings.Config().Agents
			return session.Defaults{
				Approvals: agentsapi.Approvals(c.Approvals), Effort: agentsapi.EffortOf(c.Effort), Small: agentsapi.EffortOf(c.SmallEffort), MaxOutput: int(c.MaxOutput),
			}
		},
		Kit: Kits(env, stored, func() config.AgentSearchConfig { return settings.Config().Agents.Search }, keys.read, keyring{keys}),
		Judge: approval.NewJudge(approval.Deps{
			Settings: func() mcp.Settings { s, _ := mcp.LoadSettings(env); return s }, Env: env, Logger: logger{logf}, Kept: stored, NewID: newID,
		}),
		Library:      library.New(env),
		Hooks:        hook.New(env),
		Brought:      func(root string, environ []string) ([]steer.Brought, error) { return trust.Brought(env, root, environ) },
		Instructions: instructions(env, stored),
		Scratch:      filepath.Join(dir, "scratch"),
		Checkpoints:  filepath.Join(dir, "checkpoints"),
		Home:         home,
		MostKept:     session.MostKept,
		Environ:      environ(),
		Now:          time.Now,
		NewID:        newID,
		Logf:         logf,
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, service.Close()) }()
	agentsock.NewServer(service, logf).Serve(ctx, ln)
	return nil
}

func listen(env xdg.Env, logf Logf) (*usersock.Listener, error) {
	if ln, err := usersock.Passed(logf); ln != nil || err != nil {
		return ln, err
	}
	path, err := agentsock.SocketPath(env)
	if err != nil {
		return nil, err
	}
	return usersock.Listen(path, logf)
}

const idLength = 16

func newID() string { return strings.ToLower(rand.Text()[:idLength]) }

func instructions(env xdg.Env, notes memory.Store) func(ctx context.Context, in session.Where, trusted bool) ([]string, error) {
	return func(ctx context.Context, in session.Where, trusted bool) ([]string, error) {
		home, _ := env.Home()
		system, err := prompt.System(prompt.Facts{Root: in.Root, Home: home, Now: time.Now(), OS: runtime.GOOS, Shell: posixsh.Path})
		if err != nil {
			return nil, err
		}
		index, err := memory.Index(ctx, notes, in.Workspace, trusted)
		if index != "" {
			system = append(system, index)
		}
		return system, err
	}
}

// keys reads the API keys from the Secret Service. It connects when the first
// one is asked for, as a local model needs none.
type keys struct {
	ctx context.Context

	mu   sync.Mutex
	conn *dbus.Conn
}

func (k *keys) lookup(ctx context.Context, provider string) (string, error) {
	conn, err := k.connect()
	if err != nil {
		return "", err
	}
	return config.LookupAIProviderKey(ctx, client.NewKeychain(conn), provider)
}

// read is the secret with attrs.
func (k *keys) read(ctx context.Context, attrs map[string]string) (string, error) {
	conn, err := k.connect()
	if err != nil {
		return "", err
	}
	value, err := client.Password(ctx, client.NewKeychain(conn), attrs)
	defer clear(value)
	return strings.TrimSpace(string(value)), err
}

// keyring is the Secret Service as a keyring.
type keyring struct{ keys *keys }

func (k keyring) Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error) {
	conn, err := k.keys.connect()
	if err != nil {
		return nil, false, err
	}
	return client.NewKeychain(conn).Lookup(ctx, attrs)
}

func (k keyring) Store(ctx context.Context, label string, attrs map[string]string, value []byte) error {
	conn, err := k.keys.connect()
	if err != nil {
		return err
	}
	return client.NewKeychain(conn).Store(ctx, label, attrs, value)
}

func (k keyring) Delete(ctx context.Context, attrs map[string]string) error {
	conn, err := k.keys.connect()
	if err != nil {
		return err
	}
	return client.NewKeychain(conn).Delete(ctx, attrs)
}

func (k *keys) connect() (*dbus.Conn, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.conn != nil && k.conn.Connected() {
		return k.conn, nil
	}
	conn, err := dbusx.DialSession(k.ctx, busTimeout)
	if err != nil {
		return nil, fmt.Errorf("reach the Secret Service: %w", err)
	}
	k.conn = conn
	return conn, nil
}

func (k *keys) close() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.conn == nil {
		return nil
	}
	return k.conn.Close()
}
