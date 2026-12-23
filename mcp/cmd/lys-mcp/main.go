package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/audio"
	"github.com/stubbedev/lys/ctl/ops/calendar"
	"github.com/stubbedev/lys/ctl/ops/clipboard"
	"github.com/stubbedev/lys/ctl/ops/config"
	"github.com/stubbedev/lys/ctl/ops/media"
	"github.com/stubbedev/lys/ctl/ops/network"
	"github.com/stubbedev/lys/ctl/ops/notification"
	"github.com/stubbedev/lys/ctl/ops/output"
	"github.com/stubbedev/lys/ctl/ops/power"
	"github.com/stubbedev/lys/ctl/ops/secret"
	"github.com/stubbedev/lys/ctl/ops/session"
	"github.com/stubbedev/lys/ctl/ops/system"
	"github.com/stubbedev/lys/ctl/ops/tray"
	"github.com/stubbedev/lys/ctl/ops/vault"
	"github.com/stubbedev/lys/ctl/ops/vpn"
	"github.com/stubbedev/lys/ctl/ops/wifi"
	"github.com/stubbedev/lys/ctl/ops/window"
	"github.com/stubbedev/lys/ctl/ops/wm"
	"github.com/stubbedev/lys/ctl/ops/workspace"
	shellconfig "github.com/stubbedev/lys/desktop/config"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/groups"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
)

type logger struct{ l *log.Logger }

func (l logger) Logf(format string, args ...any) { l.l.Printf(format, args...) }

func main() {
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: %s\n\n"+
			"Serves the lys desktop to an MCP client as JSON-RPC over stdin and stdout.\n"+
			"An MCP client starts it; it takes no arguments.\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	l := log.New(os.Stderr, "lys-mcp: ", log.LstdFlags)
	settings, _ := mcp.LoadSettings(os.Getenv)
	connections := dial.New()
	defer func() { _ = connections.Close() }()
	sessionBus, err := connections.SessionBus(context.Background())
	if err != nil {
		l.Printf("session bus: %v", err)
	}
	systemBus, err := connections.SystemBus(context.Background())
	if err != nil {
		l.Printf("system bus: %v", err)
	}
	var confirmer mcp.Confirmer
	if sessionBus != nil {
		confirmer = mcp.NewDBusConfirmer(sessionBus)
	}
	reg := mcp.NewRegistry(desktopGroups(connections, sessionBus, systemBus), settings, confirmer, logger{l})
	home := os.Getenv("HOME")
	chats := mcp.NewChatScopes()
	audit := mcp.NewAuditLog()
	audit.SetLogger(logger{l})
	var mu sync.RWMutex
	cur := settings
	policy := func(chatID string) mcp.Policy {
		mu.RLock()
		defer mu.RUnlock()
		return mcp.Policy{Settings: cur, Home: home, Chat: chats.For(chatID), Audit: audit}
	}
	srv := mcp.NewServer(reg, policy)
	if paths := mcp.SettingsWatchPaths(os.Getenv); len(paths) > 0 {
		go mcp.WatchSettings(context.Background(), logger{l}, paths, 500*time.Millisecond, func() {
			next, _ := mcp.LoadSettings(os.Getenv)
			mu.Lock()
			cur = next
			mu.Unlock()
			reg.SetSettings(next)
			if err := srv.NotifyToolsChanged(); err != nil {
				l.Printf("notify tools changed: %v", err)
			}
		})
	}
	if err := srv.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		l.Printf("serve: %v", err)
		os.Exit(1)
	}
}

func desktopGroups(connections *dial.Connections, sessionBus, systemBus *dbus.Conn) []mcp.Group {
	operations := mcp.NounGroups([]op.Noun{
		audio.Noun(connections), calendar.Noun(connections), clipboard.Noun(connections),
		config.Noun(shellconfig.DiscardDiagnostics), media.Noun(connections), network.Noun(connections),
		notification.Noun(connections), output.Noun(connections), power.Noun(connections), secret.Noun(connections),
		session.Noun(connections), system.Noun(), tray.Noun(connections), vault.Noun(connections),
		vpn.Noun(connections), wifi.Noun(connections), window.Noun(), wm.Noun(), workspace.Noun(),
	})
	return append(operations,
		groups.NewMailGroup(groups.NewRealMail(sessionBus)),
		groups.NewFilesGroup(groups.NewRealFiles(sessionBus, systemBus)),
		groups.NewAppsGroup(groups.NewRealApps()),
		groups.NewCaptureGroup(screenshotipc.NewClient(sessionBus), recorderipc.NewClient(sessionBus)),
		groups.NewDisplaysGroup(groups.NewRealDisplays(wmclient.Session(os.Getenv))),
		groups.NewLauncherGroup(launcherbus.NewClient(sessionBus)),
	)
}
