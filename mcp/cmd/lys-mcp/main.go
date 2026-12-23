package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/groups"
	"github.com/stubbedev/lys/shell/service/clipboardipc"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/recorderipc"
	"github.com/stubbedev/lys/shell/service/screenshotipc"
	"github.com/stubbedev/lys/shell/service/trayipc"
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
	session, err := dbus.ConnectSessionBus()
	if err != nil {
		l.Printf("session bus: %v", err)
	}
	var system *dbus.Conn
	if conn, err := logind.Dial(context.Background()); err == nil {
		system = conn
	}
	groupsList := desktopGroups(session, system)
	var confirmer mcp.Confirmer
	if session != nil {
		confirmer = mcp.NewDBusConfirmer(session)
	}
	reg := mcp.NewRegistry(groupsList, settings, confirmer, logger{l})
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

func desktopGroups(session, system *dbus.Conn) []mcp.Group {
	secrets := groups.NewRealSecrets(session)
	wm := wmclient.Session(os.Getenv)
	return []mcp.Group{
		groups.NewMailGroup(groups.NewRealMail(session)),
		groups.NewWindowsGroup(wm),
		groups.NewAudioGroup(pulse.NewClient(session)),
		groups.NewMediaGroup(mpris.NewClient(session), groups.NewRealLyrics()),
		groups.NewNotificationsGroup(groups.NewRealNotifications(session)),
		groups.NewClipboardGroup(clipboardipc.NewClient(session)),
		groups.NewFilesGroup(groups.NewRealFiles(session, system)),
		groups.NewAppsGroup(groups.NewRealApps()),
		groups.NewPowerGroup(groups.NewRealPower(session, system, wm)),
		groups.NewCaptureGroup(screenshotipc.NewClient(session), recorderipc.NewClient(session)),
		groups.NewTrayGroup(trayipc.NewClient(session)),
		groups.NewCalendarGroup(groups.NewRealCalendar()),
		groups.NewDisplaysGroup(groups.NewRealDisplays(wm)),
		groups.NewNetworkGroup(groups.NewRealNetwork(system)),
		groups.NewSecretsGroup(secrets, secrets),
		groups.NewSettingsGroup(groups.NewRealSettings()),
		groups.NewSystemGroup(groups.NewRealSystem()),
		groups.NewLauncherGroup(launcherbus.NewClient(session)),
	}
}
