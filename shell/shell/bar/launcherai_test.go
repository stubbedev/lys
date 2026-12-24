package bar

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

const fakeMCPEnv = "LYS_TEST_FAKE_MCP"

func TestFakeMCPHelperProcess(t *testing.T) {
	if os.Getenv(fakeMCPEnv) != "serve" {
		return
	}
	reg := mcp.NewRegistry(nil, mcp.Settings{}, nil, nil)
	_ = mcp.NewServer(reg, func(string) mcp.Policy { return mcp.Policy{} }).Serve(context.Background(), os.Stdin, os.Stdout)
	os.Exit(0)
}

func fakeMCPOnPath(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nexec \"" + os.Args[0] + "\" -test.run='^TestFakeMCPHelperProcess$'\n"
	if err := os.WriteFile(filepath.Join(dir, mcp.Program), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv(fakeMCPEnv, "serve")
}

func openTools(ctx context.Context, t *testing.T) *launcherAIToolSession {
	t.Helper()
	type opened struct {
		sess search.AIToolSession
		err  error
	}
	done := make(chan opened, 1)
	go func() {
		sess, err := launcherAITools{}.Open(ctx)
		done <- opened{sess, err}
	}()
	select {
	case o := <-done:
		if o.err != nil {
			t.Fatalf("open with lys-mcp running: %v", o.err)
		}
		t.Cleanup(o.sess.Close)
		return o.sess.(*launcherAIToolSession)
	case <-ctx.Done():
		t.Fatal("opening the tools hung while lys-mcp runs")
		return nil
	}
}

func TestLauncherAIToolsOpenWhileLysMCPRuns(t *testing.T) {
	fakeMCPOnPath(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	live := openTools(ctx, t)
	if !live.Alive() {
		t.Fatal("the session is not alive while lys-mcp runs")
	}
	if err := live.Refresh(ctx); err != nil {
		t.Fatalf("refresh with lys-mcp running: %v", err)
	}
}

func TestLauncherAIToolsSessionDiesWithLysMCP(t *testing.T) {
	fakeMCPOnPath(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	live := openTools(ctx, t)
	if err := live.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-live.done:
	case <-ctx.Done():
		t.Fatal("the session never saw lys-mcp exit")
	}
	if live.Alive() {
		t.Error("the session is alive after lys-mcp exited")
	}
	if _, err := live.Call(ctx, "anything", nil); err == nil {
		t.Error("a call after lys-mcp exited succeeded")
	}
}
