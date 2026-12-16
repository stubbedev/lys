package groups

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stubbedev/lys/mcp"
)

type fakeLauncher struct {
	rows        []LauncherRow
	err         error
	searchQuery string
	searchLimit int
	runRow      string
	runResult   LauncherRunResult
	historyMode string
	history     []string
	cleared     int
}

func (f *fakeLauncher) Search(_ context.Context, query string, limit int) ([]LauncherRow, error) {
	f.searchQuery, f.searchLimit = query, limit
	return f.rows, f.err
}

func (f *fakeLauncher) Run(_ context.Context, row string) (LauncherRunResult, error) {
	if f.err != nil {
		return LauncherRunResult{}, f.err
	}
	f.runRow = row
	return f.runResult, nil
}

func (f *fakeLauncher) History(_ context.Context, mode string) ([]string, error) {
	f.historyMode = mode
	return f.history, f.err
}

func (f *fakeLauncher) ClearHistory(context.Context) error {
	f.cleared++
	return f.err
}

func launcherFixture() *fakeLauncher {
	history := make([]string, 250)
	for i := range history {
		history[i] = fmt.Sprintf("item-%d", i)
	}
	return &fakeLauncher{
		rows: []LauncherRow{
			{ID: "apps/app:firefox", Title: "Firefox", Section: "Applications"},
			{ID: "apps/app:foot", Title: "Foot", Section: "Applications"},
			{ID: "calc/1+1", Title: "2", Section: "Answers"},
		},
		runResult: LauncherRunResult{Action: "closed"},
		history:   history,
	}
}

func TestLauncherSearchRunHistoryAndClear(t *testing.T) {
	fl := launcherFixture()
	g := NewLauncherGroup(fl)
	res, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.search", `{"query":"fire","limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	rows := res.Data.([]LauncherRow)
	if len(rows) != 3 || fl.searchQuery != "fire" || fl.searchLimit != 100 {
		t.Fatalf("rows=%+v query=%q limit=%d", rows, fl.searchQuery, fl.searchLimit)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "launcher.run", `{"row":"apps/app:firefox"}`)
	if err != nil {
		t.Fatal(err)
	}
	if result := res.Data.(LauncherRunResult); result.Action != "closed" || fl.runRow != "apps/app:firefox" {
		t.Fatalf("run = %+v row=%q", result, fl.runRow)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "launcher.history", `{"mode":"run","limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	history := res.Data.(mcp.Page[string])
	if len(history.Items) != 200 || history.NextCursor != "200" || fl.historyMode != "run" {
		t.Fatalf("history = %d cursor=%q mode=%q", len(history.Items), history.NextCursor, fl.historyMode)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), nil, "launcher.history", `{"cursor":"200"}`)
	if err != nil {
		t.Fatal(err)
	}
	if history = res.Data.(mcp.Page[string]); len(history.Items) != 50 || history.NextCursor != "" || fl.historyMode != "drun" {
		t.Fatalf("history last page = %d cursor=%q mode=%q", len(history.Items), history.NextCursor, fl.historyMode)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.clear_history", ""); err != nil {
		t.Fatal(err)
	}
	if fl.cleared != 1 {
		t.Fatalf("clear calls = %d", fl.cleared)
	}
}

func TestLauncherRefusesBadRowsAndServiceErrors(t *testing.T) {
	g := NewLauncherGroup(launcherFixture())
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.run", `{}`); err == nil {
		t.Fatal("run without row succeeded")
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.history", `{"cursor":"bad"}`); err == nil {
		t.Fatal("bad cursor accepted")
	}
	sentinel := errors.New("launcher unavailable")
	g = NewLauncherGroup(&fakeLauncher{err: sentinel})
	for _, tc := range []struct{ tool, args string }{
		{"launcher.search", `{"query":"x"}`},
		{"launcher.run", `{"row":"apps/app:firefox"}`},
		{"launcher.history", `{}`},
		{"launcher.clear_history", `{}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, tc.tool, tc.args); !errors.Is(err, sentinel) {
			t.Errorf("%s error = %v, want %v", tc.tool, err, sentinel)
		}
	}
}
