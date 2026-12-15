package main

import (
	"context"
	"log"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/groups"
)

type logger struct{ l *log.Logger }

func (l logger) Logf(format string, args ...any) { l.l.Printf(format, args...) }

func main() {
	l := log.New(os.Stderr, "lys-mcp: ", log.LstdFlags)
	settings, path, err := mcp.LoadSettings(os.Getenv)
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
	secrets := groups.NewRealSecrets(session)
	groupsList := []mcp.Group{
		groups.NewMailGroup(groups.NewRealMail(session)),
		groups.NewWindowsGroup(groups.RealWMImpl{}),
		groups.NewAudioGroup(pulse.NewClient(session)),
		groups.NewMediaGroup(groups.NewRealMedia(session), groups.NewRealLyrics()),
		groups.NewNotificationsGroup(groups.NewRealNotifications(session)),
		groups.NewClipboardGroup(groups.NewRealClipboard(session)),
		groups.NewFilesGroup(groups.NewRealFiles(session, system)),
		groups.NewAppsGroup(groups.NewRealApps()),
		groups.NewPowerGroup(groups.NewRealPower(system)),
		groups.NewCaptureGroup(groups.NewRealCapture(session)),
		groups.NewTrayGroup(groups.NewRealTray(session)),
		groups.NewCalendarGroup(groups.NewRealCalendar()),
		groups.NewDisplaysGroup(groups.NewRealDisplays()),
		groups.NewNetworkGroup(groups.NewRealNetwork(system)),
		groups.NewSecretsGroup(secrets, secrets),
		groups.NewSettingsGroup(groups.NewRealSettings()),
		groups.NewSystemGroup(groups.NewRealSystem()),
		groups.NewLauncherGroup(groups.NewRealLauncher(session)),
	}
	var confirmer mcp.Confirmer
	if session != nil {
		confirmer = mcp.NewDBusConfirmer(session)
	}
	reg := mcp.NewRegistry(groupsList, settings, confirmer, logger{l})
	home := os.Getenv("HOME")
	var mu sync.RWMutex
	cur := settings
	policy := func() mcp.Policy {
		mu.RLock()
		defer mu.RUnlock()
		return mcp.Policy{Settings: cur, Home: home}
	}
	srv := mcp.NewServer(reg, policy)
	if path != "" {
		go watchSettings(l, path, srv, reg, &mu, &cur)
	}
	if err := srv.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		l.Printf("serve: %v", err)
		os.Exit(1)
	}
}

func watchSettings(l *log.Logger, path string, srv *mcp.Server, reg *mcp.Registry, mu *sync.RWMutex, cur *mcp.Settings) {
	var lastSize int64
	var lastMod time.Time
	if st, err := os.Stat(path); err == nil {
		lastSize, lastMod = st.Size(), st.ModTime()
	}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if st.Size() == lastSize && st.ModTime().Equal(lastMod) {
			continue
		}
		lastSize, lastMod = st.Size(), st.ModTime()
		next, err := mcp.LoadSettingsFile(path)
		if err != nil {
			l.Printf("settings reload: %v", err)
			continue
		}
		mu.Lock()
		*cur = next
		mu.Unlock()
		reg.SetSettings(next)
		if err := srv.NotifyToolsChanged(); err != nil {
			l.Printf("notify tools changed: %v", err)
		}
	}
}
