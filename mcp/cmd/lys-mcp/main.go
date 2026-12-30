package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"reflect"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/desktop/config"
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
	saved, err := config.Open(os.Getenv)
	if saved == nil {
		l.Fatalf("read the configuration of lys: %v", err)
	}
	defer saved.Close()
	if err != nil {
		l.Printf("changes of the configuration are not seen: %v", err)
	}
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
	reg := mcp.NewRegistry(mcp.NounGroups(ops.Nouns(connections), os.Getenv), mcp.SettingsOf(saved), confirmer, logger{l})
	home := os.Getenv("HOME")
	chats := mcp.NewChatScopes()
	audit := mcp.NewAuditLog()
	audit.SetLogger(logger{l})
	srv := mcp.NewServer(reg, func(chatID string) mcp.Policy {
		settings := mcp.SettingsOf(saved)
		reg.SetSettings(settings)
		return mcp.Policy{Settings: settings, Home: home, Chat: chats.For(chatID), Audit: audit}
	})
	shown := saved.Config()
	defer saved.Subscribe(shown, func(now *config.Config) {
		before := shown
		if shown = now; reflect.DeepEqual(before.MCP, now.MCP) {
			return
		}
		reg.SetSettings(mcp.SettingsOf(saved))
		srv.NotifyToolsChanged()
	})()
	if err := srv.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		l.Printf("serve: %v", err)
		os.Exit(1)
	}
}
