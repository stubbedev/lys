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
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/mcp"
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
	var confirmer mcp.Confirmer
	if sessionBus != nil {
		confirmer = mcp.NewDBusConfirmer(sessionBus)
	}
	reg := mcp.NewRegistry(mcp.NounGroups(ops.Nouns(connections), os.Getenv), settings, confirmer, logger{l})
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
