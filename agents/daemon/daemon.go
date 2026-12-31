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
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/approval"
	"github.com/stubbedev/lys/agents/hook"
	"github.com/stubbedev/lys/agents/internal/announce"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/providers"
	"github.com/stubbedev/lys/agents/internal/signin"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/library"
	"github.com/stubbedev/lys/agents/model/access"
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
	"github.com/stubbedev/lys/lib/desktopnotify"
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
func Kits(env xdg.Env, settings *config.Service, notes memory.Store, key web.Key, signer *signin.Signer) tool.Kit {
	all := files.New(env)
	return tool.Join(all.Kit, shell.Kit(env, time.Now), web.Kit(web.Net, func() config.AgentSearchConfig { return settings.Config().Agents.Search }, key), lsp.Kit(lsp.OwnOf(settings), env, all, lsp.Effects{Start: process.StartServer, Now: time.Now}), mcpserver.Kit(mcpserver.OwnOf(settings), contextServers(signer), time.Now), memory.Kit(notes, time.Now, newID), skill.Kit(library.New(env), env), subagent.Kit(library.New(env)), peer.Kit(), dialog.Kit())
}

func contextServers(signer *signin.Signer) mcpserver.Effects {
	return mcpserver.Effects{Start: process.StartServer, Over: http.DefaultTransport, Signer: signer}
}

func signerWith(keyring credential.Keyring) *signin.Signer {
	return signin.New(signin.Effects{Keyring: keyring, Over: http.DefaultTransport, Now: time.Now, Random: rand.Reader, Pages: func() authcode.Pages {
		return authcode.Pages{Done: locale.Text("agents-page-done"), Refused: locale.Text("agents-page-refused"), Stale: locale.Text("agents-page-stale")}
	}})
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
	bus := &bus{ctx: ctx}
	defer func() { err = errors.Join(err, bus.close()) }()
	keys := keys{bus}
	home, ok := env.Home()
	if !ok {
		return errors.New("find the home folder: HOME is not set")
	}
	signer, scratch, vars := signerWith(keyring{bus}), filepath.Join(dir, "scratch"), environ()
	allowed := access.New(access.Effects{Keyring: keyring{bus}, Over: http.DefaultTransport, Now: time.Now, Env: env})
	offered := models.New(func() models.Settings {
		c := settings.Config()
		return models.Settings{AI: c.Launcher.Search.AI, Agents: c.Agents}
	}, allowed.Source)
	service, err := session.Open(ctx, session.Deps{
		Store:  stored,
		Models: offered,
		Defaults: func() session.Defaults {
			c := settings.Config().Agents
			return session.Defaults{
				Approvals: agentsapi.Approvals(c.Approvals), Effort: agentsapi.EffortOf(c.Effort), Small: agentsapi.EffortOf(c.SmallEffort), MaxOutput: int(c.MaxOutput),
			}
		},
		Kit: Kits(env, settings, stored, keys.read, signer),
		Judge: approval.NewJudge(approval.Deps{
			Settings: func() mcp.Settings { return mcp.SettingsOf(settings) }, Env: env, Logger: logger{logf}, Kept: stored, NewID: newID,
		}),
		Library:     library.New(env),
		ServerTools: mcpserver.NewLister(mcpserver.OwnOf(settings), contextServers(signer), scratch, vars).Tools,
		Hooks:       hook.New(hook.OwnOf(settings)),
		Brought: func(root string, environ []string) ([]steer.Brought, error) {
			return trust.Brought(env, trust.OwnOf(settings), root, environ)
		},
		Instructions: instructions(env, stored),
		Scratch:      scratch,
		Checkpoints:  filepath.Join(dir, "checkpoints"),
		Home:         home,
		MostKept:     session.MostKept,
		Environ:      vars,
		Now:          time.Now,
		NewID:        newID,
		Logf:         logf,
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, service.Close()) }()
	telling, stop := context.WithCancel(ctx)
	var tells sync.WaitGroup
	defer tells.Wait()
	defer stop()
	tells.Go(func() {
		if err := announce.Run(telling, announce.Config{
			Sessions: service, Ask: desktop{bus}, Open: desktop{bus}.open, Home: home, Now: time.Now,
			Tells:  func() config.AgentNotifications { return settings.Config().Agents.Notifications },
			Failed: func(err error) { logf("agents: notify: %v", err) },
		}); telling.Err() == nil {
			logf("agents: notifications: %v", err)
		}
	})
	setUp := providers.New(providers.Deps{Settings: settings, Access: allowed, Models: offered, Changed: service.ProvidersChanged, Now: time.Now, NewID: newID})
	tells.Go(func() { setUp.Run(telling) })
	agentsock.NewServer(struct {
		*session.Service
		agentsapi.Providers
	}{service, setUp}, logf).Serve(ctx, ln)
	return nil
}

// desktop is where the user is told of a session, and where they look at it.
type desktop struct{ bus *bus }

// AskWhile implements announce.Asker.
func (d desktop) AskWhile(ctx context.Context, q desktopnotify.Question) (desktopnotify.Answer, error) {
	conn, err := d.bus.connect()
	if err != nil {
		return desktopnotify.Answer{}, err
	}
	return desktopnotify.NewSender(conn).AskWhile(ctx, q)
}

func (d desktop) open(ctx context.Context, id agentsapi.SessionID, token string) error {
	conn, err := d.bus.connect()
	if err != nil {
		return err
	}
	return agentsapp.Open(ctx, dbusx.NewRemote(conn, agentsapp.Address), id, token)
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

// bus is the session bus. It is connected to when something first needs it, as
// the sessions do not.
type bus struct {
	ctx context.Context

	mu   sync.Mutex
	conn *dbus.Conn
}

// keys reads the keys of the tools from the Secret Service.
type keys struct{ bus *bus }

// read is the secret with attrs.
func (k keys) read(ctx context.Context, attrs map[string]string) (string, error) {
	conn, err := k.bus.connect()
	if err != nil {
		return "", err
	}
	value, err := client.Password(ctx, client.NewKeychain(conn), attrs)
	defer clear(value)
	return strings.TrimSpace(string(value)), err
}

// keyring is the Secret Service as a keyring.
type keyring struct{ bus *bus }

func (k keyring) Lookup(ctx context.Context, attrs map[string]string) (value []byte, found bool, err error) {
	conn, err := k.bus.connect()
	if err != nil {
		return nil, false, err
	}
	return client.NewKeychain(conn).Lookup(ctx, attrs)
}

func (k keyring) Store(ctx context.Context, label string, attrs map[string]string, value []byte) error {
	conn, err := k.bus.connect()
	if err != nil {
		return err
	}
	return client.NewKeychain(conn).Store(ctx, label, attrs, value)
}

func (k keyring) Delete(ctx context.Context, attrs map[string]string) error {
	conn, err := k.bus.connect()
	if err != nil {
		return err
	}
	return client.NewKeychain(conn).Delete(ctx, attrs)
}

func (b *bus) connect() (*dbus.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil && b.conn.Connected() {
		return b.conn, nil
	}
	conn, err := dbusx.DialSession(b.ctx, busTimeout)
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	b.conn = conn
	return conn, nil
}

func (b *bus) close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil {
		return nil
	}
	return b.conn.Close()
}
