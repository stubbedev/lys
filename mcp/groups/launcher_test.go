package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/session"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

type fakeLauncher struct {
	rows        []launcherbus.Row
	err         error
	searchQuery string
	searchLimit uint32
	runRow      string
	runResult   launcherbus.Result
	historyMode string
	history     []string
	cleared     int
}

func (f *fakeLauncher) Search(_ context.Context, query string, limit uint32) ([]launcherbus.Row, error) {
	f.searchQuery, f.searchLimit = query, limit
	return f.rows, f.err
}

func (f *fakeLauncher) Run(_ context.Context, row string) (launcherbus.Result, error) {
	if f.err != nil {
		return launcherbus.Result{}, f.err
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

// fakeApps launches nothing: a row of an app starts through the shell.
type fakeApps struct{ AppsService }

// fakeSession has the operations of the session, which only keep their verb.
type fakeSession struct{ actions []string }

func (f *fakeSession) noun() op.Noun {
	noun := session.Noun(dial.New())
	operations := noun.Operations()
	noun.Declare = func() []op.Operation {
		kept := make([]op.Operation, len(operations))
		for i, o := range operations {
			spec := op.Spec[*fakeSession, op.None, op.None]{
				Verb: o.Verb, Effect: o.Effect, Summary: o.Summary, View: op.Done,
				Run: func(_ context.Context, f *fakeSession, _ op.None) (op.None, error) {
					f.actions = append(f.actions, o.Verb)
					return op.None{}, nil
				},
			}
			if o.Confirms {
				spec.Confirm = func(op.None) string { return o.Summary + "?" }
			}
			kept[i] = op.New(clitest.Service(f), spec)
		}
		return kept
	}
	return noun
}

// callLauncher calls a tool of the launcher beside the groups whose rules
// its rows follow.
func callLauncher(t *testing.T, svc launcherbus.Launcher, session *fakeSession, settings mcp.Settings, conf mcp.Confirmer, name, args string) (mcp.Result, error) {
	t.Helper()
	groups := append(mcp.NounGroups([]op.Noun{session.noun()}), NewLauncherGroup(svc), NewAppsGroup(fakeApps{}))
	reg := mcp.NewRegistry(groups, settings, conf, nil)
	res, _, err := reg.Call(mcp.WithPolicy(t.Context(), mcp.Policy{Settings: settings}), name, json.RawMessage(args))
	return res, err
}

func launcherFixture() *fakeLauncher {
	history := make([]string, 250)
	for i := range history {
		history[i] = fmt.Sprintf("item-%d", i)
	}
	return &fakeLauncher{
		rows: []launcherbus.Row{
			{ID: "apps/app:firefox", Title: "Firefox", Section: "Applications"},
			{ID: "apps/app:foot", Title: "Foot", Section: "Applications"},
			{ID: "mail/thread:1", Title: "Salary", Section: "Mail"},
			{ID: "files//home/me/taxes.pdf", Title: "taxes.pdf", Section: "Files"},
			{Title: "2", Section: "Answers"},
			{ID: "links/quicklink:Fireworks", Title: "Fireworks", Section: "Links"},
		},
		runResult: launcherbus.Result{Did: launcherbus.Closed},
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
	rows := res.Data.([]launcherbus.Row)
	if len(rows) != 3 || fl.searchQuery != "fire" || fl.searchLimit != launcherbus.All {
		t.Fatalf("rows=%+v query=%q limit=%d", rows, fl.searchQuery, fl.searchLimit)
	}
	res, err = callLauncher(t, fl, &fakeSession{}, mcp.DefaultSettings(), nil, "launcher.run", `{"row":"apps/app:firefox"}`)
	if err != nil {
		t.Fatal(err)
	}
	if result := res.Data.(launcherbus.Result); result.Did != launcherbus.Closed || fl.runRow != "apps/app:firefox" {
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
	if _, err := callTool(t, g, mcp.DefaultSettings(), &recordingConfirmer{allow: true}, "launcher.clear_history", ""); err != nil {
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
	failing := &fakeLauncher{err: sentinel}
	for _, tc := range []struct{ tool, args string }{
		{"launcher.search", `{"query":"x"}`},
		{"launcher.run", `{"row":"apps/app:firefox"}`},
		{"launcher.history", `{}`},
		{"launcher.clear_history", `{}`},
	} {
		if _, err := callLauncher(t, failing, &fakeSession{}, mcp.DefaultSettings(), &recordingConfirmer{allow: true}, tc.tool, tc.args); !errors.Is(err, sentinel) {
			t.Errorf("%s error = %v, want %v", tc.tool, err, sentinel)
		}
	}
}

func TestLauncherKeepsToTheSourcesNoOtherGroupServes(t *testing.T) {
	fl := launcherFixture()
	g := NewLauncherGroup(fl)
	for limit, want := range map[string][]string{
		"100": {"apps/app:firefox", "apps/app:foot", "links/quicklink:Fireworks"},
		"2":   {"apps/app:firefox", "apps/app:foot"},
	} {
		fl.rows = launcherFixture().rows
		res, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.search", `{"query":"fire","limit":`+limit+`}`)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, row := range res.Data.([]launcherbus.Row) {
			got = append(got, row.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("limit %s: rows %q, want %q", limit, got, want)
		}
	}
	for _, row := range []string{"mail/thread:1", "lys-launcher://run/clipboard/clipboard:3", "nosuch/x", "apps"} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "launcher.run", `{"row":"`+row+`"}`); err == nil || fl.runRow != "" {
			t.Errorf("run %s = %v, asked the shell for %q", row, err, fl.runRow)
		}
	}
	if _, err := callLauncher(t, fl, &fakeSession{}, mcp.DefaultSettings(), nil, "launcher.run", `{"row":"lys-launcher://run/apps/app:foot"}`); err != nil || fl.runRow != "apps/app:foot" {
		t.Errorf("a link ran %q: %v", fl.runRow, err)
	}
}

func TestARowRunsUnderTheRulesOfTheToolThatDoesTheSame(t *testing.T) {
	denied := func(change func(*mcp.Settings)) mcp.Settings {
		settings := mcp.DefaultSettings()
		change(&settings)
		return settings
	}
	noPower := denied(func(s *mcp.Settings) { s.Deny.Groups = []string{"power"} })
	noSession := denied(func(s *mcp.Settings) { s.Deny.Groups = []string{"session"} })
	noReboot := denied(func(s *mcp.Settings) { s.Deny.Tools = []string{"session_reboot"} })
	noApps := denied(func(s *mcp.Settings) { s.Deny.Groups = []string{"apps"} })
	noSlack := denied(func(s *mcp.Settings) { s.Apps.Deny = []string{"slack"} })
	noRun := denied(func(s *mcp.Settings) { s.Deny.Tools = []string{"apps.run"} })
	askRun := denied(func(s *mcp.Settings) { s.Confirm = &[]string{"apps.run"} })
	askApps := denied(func(s *mcp.Settings) { s.Confirm = &[]string{"apps.launch"} })
	defaults := mcp.DefaultSettings()
	for name, tc := range map[string]struct {
		row      string
		settings mcp.Settings
		refuse   bool
		asked    int
		shell    bool
		action   string
	}{
		"shutdown asks":                   {row: "system/system:shutdown", settings: defaults, asked: 1, action: "shutdown"},
		"reboot asks":                     {row: "system/system:reboot", settings: defaults, asked: 1, action: "reboot"},
		"logout asks":                     {row: "system/system:logout", settings: defaults, asked: 1, action: "logout"},
		"a link to shutdown asks":         {row: "lys-launcher://run/system/system:shutdown", settings: defaults, asked: 1, action: "shutdown"},
		"suspend asks":                    {row: "system/system:suspend", settings: defaults, asked: 1, shell: true},
		"lock runs":                       {row: "system/system:lock", settings: defaults, shell: true},
		"switch user runs":                {row: "system/system:switch-user", settings: defaults, shell: true},
		"a refused shutdown":              {row: "system/system:shutdown", settings: defaults, refuse: true, asked: 1},
		"a refused suspend":               {row: "system/system:suspend", settings: defaults, refuse: true, asked: 1},
		"shutdown without power":          {row: "system/system:shutdown", settings: noPower},
		"suspend without power":           {row: "system/system:suspend", settings: noPower},
		"lock without power":              {row: "system/system:lock", settings: noPower},
		"switch user without power":       {row: "system/system:switch-user", settings: noPower},
		"shutdown without the session":    {row: "system/system:shutdown", settings: noSession},
		"lock without the session":        {row: "system/system:lock", settings: noSession},
		"reboot without its tool":         {row: "system/system:reboot", settings: noReboot},
		"an unknown system row":           {row: "system/system:halt", settings: defaults, asked: 1},
		"an app runs":                     {row: "apps/app:Slack.desktop", settings: defaults, shell: true},
		"a denied app":                    {row: "apps/app:Slack.desktop", settings: noSlack},
		"another app beside a denied one": {row: "apps/app:foot.desktop", settings: noSlack, shell: true},
		"an app without apps":             {row: "apps/app:foot.desktop", settings: noApps},
		"an app that is asked for":        {row: "apps/app:foot.desktop", settings: askApps, asked: 1, shell: true},
		"an app that is refused":          {row: "apps/app:foot.desktop", settings: askApps, refuse: true, asked: 1},
		"a web link asks":                 {row: "apps/link:wiki.desktop", settings: noApps, asked: 1, shell: true},
		"a script asks":                   {row: "scripts/script:x", settings: noPower, asked: 1, shell: true},
		"a script without apps.run":       {row: "scripts/script:x", settings: noRun},
		"a script without apps":           {row: "scripts/script:x", settings: noApps},
		"a script that is asked for":      {row: "scripts/script:x", settings: askRun, asked: 1, shell: true},
		"a script that is refused":        {row: "scripts/script:x", settings: askRun, refuse: true, asked: 1},
		"an app without apps.run":         {row: "apps/app:foot.desktop", settings: noRun, shell: true},
	} {
		t.Run(name, func(t *testing.T) {
			fl, session, conf := &fakeLauncher{}, &fakeSession{}, &recordingConfirmer{allow: !tc.refuse}
			_, err := callLauncher(t, fl, session, tc.settings, conf, "launcher.run", `{"row":"`+tc.row+`"}`)
			if ran := tc.shell || tc.action != ""; (err == nil) != ran {
				t.Errorf("err = %v, want it to run: %v", err, ran)
			}
			if conf.calls != tc.asked {
				t.Errorf("asked %d times, want %d", conf.calls, tc.asked)
			}
			if (fl.runRow != "") != tc.shell {
				t.Errorf("the shell ran %q, want it to run the row: %v", fl.runRow, tc.shell)
			}
			if got := strings.Join(session.actions, " "); got != tc.action {
				t.Errorf("session actions = %q, want %q", got, tc.action)
			}
		})
	}
}

func TestASearchHidesTheRowsThatMayNotRun(t *testing.T) {
	settings := mcp.DefaultSettings()
	settings.Deny.Tools = []string{"session_shutdown", "apps.run"}
	settings.Apps.Deny = []string{"Firefox"}
	fl := &fakeLauncher{rows: []launcherbus.Row{
		{ID: "apps/app:firefox.desktop"},
		{ID: "apps/app:foot.desktop"},
		{ID: "apps/link:wiki.desktop"},
		{ID: "scripts/script:x"},
		{ID: "system/system:shutdown"},
		{ID: "system/system:reboot"},
		{ID: "system/system:halt"},
	}}
	res, err := callLauncher(t, fl, &fakeSession{}, settings, nil, "launcher.search", `{"query":"f"}`)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range res.Data.([]launcherbus.Row) {
		got = append(got, row.ID)
	}
	if want := []string{"apps/app:foot.desktop", "apps/link:wiki.desktop", "system/system:reboot"}; !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}
