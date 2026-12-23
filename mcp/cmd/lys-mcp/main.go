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
	"github.com/stubbedev/lys/ctl/ops/media"
	"github.com/stubbedev/lys/ctl/ops/system"
	"github.com/stubbedev/lys/ctl/ops/tray"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/groups"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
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
	settings, _, err := mcp.LoadSettings(os.Getenv)
	if err != nil {
		l.Printf("settings: %v", err)
	}
	connections := dial.New()
	defer func() { _ = connections.Close() }()
	session, err := connections.SessionBus(context.Background())
	if err != nil {
		l.Printf("session bus: %v", err)
	}
	systemBus, err := connections.SystemBus(context.Background())
	if err != nil {
		l.Printf("system bus: %v", err)
	}
	var confirmer mcp.Confirmer
	if session != nil {
		confirmer = mcp.NewDBusConfirmer(session)
	}
	reg := mcp.NewRegistry(desktopGroups(connections, session, systemBus), settings, confirmer, logger{l})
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
		go mcp.WatchSettings(context.Background(), logger{l}, paths, 500*time.Millisecond, func() (mcp.Settings, error) {
			next, _, err := mcp.LoadSettings(os.Getenv)
			return next, err
		}, func(next mcp.Settings) {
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

func desktopGroups(connections *dial.Connections, session, systemBus *dbus.Conn) []mcp.Group {
	secrets := groups.NewRealSecrets(session)
	wm := wmclient.Session(os.Getenv)
	operations := mcp.NounGroups([]op.Noun{
		audio.Noun(connections), calendar.Noun(connections), media.Noun(connections), system.Noun(), tray.Noun(connections),
	})
	return append(operations,
		groups.NewMailGroup(groups.NewRealMail(session)),
		groups.NewWindowsGroup(wm),
		groups.NewNotificationsGroup(groups.NewRealNotifications(session)),
		groups.NewClipboardGroup(clipboardipc.NewClient(session)),
		groups.NewFilesGroup(groups.NewRealFiles(session, systemBus)),
		groups.NewAppsGroup(groups.NewRealApps()),
		groups.NewPowerGroup(groups.NewRealPower(session, systemBus, wm)),
		groups.NewCaptureGroup(screenshotipc.NewClient(session), recorderipc.NewClient(session)),
		groups.NewDisplaysGroup(groups.NewRealDisplays(wm)),
		groups.NewNetworkGroup(groups.NewRealNetwork(systemBus)),
		groups.NewSecretsGroup(secrets, secrets),
		groups.NewSettingsGroup(groups.NewRealSettings()),
		groups.NewLauncherGroup(launcherbus.NewClient(session)),
	)
}
