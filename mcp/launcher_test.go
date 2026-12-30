package mcp

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops"
)

// admitting is every operation of lysctl that is a tool, which reads its
// arguments and only adds its name to ran when it is run.
func admitting(ran *[]string) []Group {
	groups := NounGroups(ops.Nouns(dial.New()), os.Getenv)
	for _, group := range groups {
		for i := range group.Tools {
			tool := &group.Tools[i]
			begin, name := tool.begin, tool.Name
			tool.begin = func(args json.RawMessage) (call, error) {
				c, err := begin(args)
				c.run = func(context.Context) (Result, error) {
					*ran = append(*ran, name)
					return Result{}, nil
				}
				return c, err
			}
		}
	}
	return groups
}

func denying(change func(*Settings)) Settings {
	settings := DefaultSettings()
	change(&settings)
	return settings
}

func TestARowRunsUnderTheRulesOfTheToolThatDoesTheSame(t *testing.T) {
	noPower := denying(func(s *Settings) { s.DenyTools = []string{"power_*", "session_*"} })
	noSession := denying(func(s *Settings) { s.DenyTools = []string{"session_*"} })
	noReboot := denying(func(s *Settings) { s.DenyTools = []string{"session_reboot"} })
	noApps := denying(func(s *Settings) { s.DenyTools = []string{"app_*"} })
	noSlack := denying(func(s *Settings) { s.DenyApps = []string{"slack"} })
	noRun := denying(func(s *Settings) { s.DenyTools = []string{commandTool} })
	askSlack := denying(func(s *Settings) { s.DenyApps, s.Confirm = []string{"slack"}, []string{rowTool, startTool} })
	askApps := denying(func(s *Settings) { s.Confirm = []string{startTool} })
	defaults := DefaultSettings()
	for name, tc := range map[string]struct {
		row      string
		settings Settings
		refuse   bool
		asked    int
		ran      string
	}{
		"shutdown asks":                   {row: "system/system:shutdown", settings: defaults, asked: 1, ran: "session_shutdown"},
		"reboot asks":                     {row: "system/system:reboot", settings: defaults, asked: 1, ran: "session_reboot"},
		"logout asks":                     {row: "system/system:logout", settings: defaults, asked: 1, ran: "session_logout"},
		"a link to shutdown asks":         {row: "lys-launcher://run/system/system:shutdown", settings: defaults, asked: 1, ran: "session_shutdown"},
		"suspend asks":                    {row: "system/system:suspend", settings: defaults, asked: 1, ran: rowTool},
		"lock runs":                       {row: "system/system:lock", settings: defaults, ran: rowTool},
		"switch user runs":                {row: "system/system:switch-user", settings: defaults, ran: rowTool},
		"a refused shutdown":              {row: "system/system:shutdown", settings: defaults, refuse: true, asked: 1},
		"a refused suspend":               {row: "system/system:suspend", settings: defaults, refuse: true, asked: 1},
		"shutdown without power":          {row: "system/system:shutdown", settings: noPower},
		"suspend without power":           {row: "system/system:suspend", settings: noPower},
		"lock without power":              {row: "system/system:lock", settings: noPower},
		"switch user without power":       {row: "system/system:switch-user", settings: noPower},
		"shutdown without the session":    {row: "system/system:shutdown", settings: noSession},
		"lock without the session":        {row: "system/system:lock", settings: noSession},
		"reboot without its tool":         {row: "system/system:reboot", settings: noReboot},
		"an unknown system row":           {row: "system/system:halt", settings: defaults},
		"an app runs":                     {row: "apps/app:Slack.desktop", settings: defaults, ran: rowTool},
		"a denied app":                    {row: "apps/app:Slack.desktop", settings: noSlack},
		"a denied app by a link":          {row: "lys-launcher://run/apps/app:Slack.desktop", settings: noSlack},
		"a denied app is not asked about": {row: "apps/app:Slack.desktop", settings: askSlack},
		"another app beside a denied one": {row: "apps/app:foot.desktop", settings: noSlack, ran: rowTool},
		"an app without apps":             {row: "apps/app:foot.desktop", settings: noApps},
		"an app that is asked for":        {row: "apps/app:foot.desktop", settings: askApps, asked: 1, ran: rowTool},
		"an app that is refused":          {row: "apps/app:foot.desktop", settings: askApps, refuse: true, asked: 1},
		"a web link asks":                 {row: "apps/link:wiki.desktop", settings: noApps, asked: 1, ran: rowTool},
		"a script asks":                   {row: "scripts/script:x", settings: noPower, asked: 1, ran: rowTool},
		"a script without app_run":        {row: "scripts/script:x", settings: noRun},
		"a script without apps":           {row: "scripts/script:x", settings: noApps},
		"a script that is refused":        {row: "scripts/script:x", settings: defaults, refuse: true, asked: 1},
		"an app without app_run":          {row: "apps/app:foot.desktop", settings: noRun, ran: rowTool},
		"mail":                            {row: "mail/thread:1", settings: defaults},
		"the clipboard by a link":         {row: "lys-launcher://run/clipboard/clipboard:3", settings: defaults},
		"a source there is not":           {row: "nosuch/x", settings: defaults},
		"no row":                          {row: "apps", settings: defaults},
	} {
		t.Run(name, func(t *testing.T) {
			var ran, want []string
			asked := &fakeConfirmer{allow: !tc.refuse}
			reg := NewRegistry(admitting(&ran), tc.settings, asked, nil)
			_, _, err := reg.Call(WithPolicy(t.Context(), Policy{Settings: tc.settings}), rowTool, json.RawMessage(`{"row":"`+tc.row+`"}`))
			if tc.ran != "" {
				want = []string{tc.ran}
			}
			if (err == nil) != (tc.ran != "") || !slices.Equal(ran, want) || asked.calls != tc.asked {
				t.Errorf("ran %q with %v and asked %d times, want %q and %d times", ran, err, asked.calls, want, tc.asked)
			}
		})
	}
}

func TestEveryRouteIsToATool(t *testing.T) {
	var ran []string
	tools := map[string]bool{}
	for _, tool := range toolsOf(admitting(&ran)) {
		tools[tool.Name] = true
	}
	routed := []string{rowTool, startTool, commandTool}
	for _, route := range systemRoutes {
		routed = append(routed, route.Tool)
	}
	for _, name := range routed {
		if !tools[name] {
			t.Errorf("%s is no tool", name)
		}
	}
}

func TestARowThatMayNotRunIsPastTheLimits(t *testing.T) {
	limits := Policy{Settings: denying(func(s *Settings) {
		s.DenyTools = []string{"session_shutdown", commandTool}
		s.DenyApps = []string{"Firefox"}
	})}.Limits()
	for row, within := range map[string]bool{
		"apps/app:firefox.desktop":  false,
		"apps/app:foot.desktop":     true,
		"apps/link:wiki.desktop":    true,
		"links/quicklink:Fireworks": true,
		"scripts/script:x":          false,
		"system/system:shutdown":    false,
		"system/system:reboot":      true,
		"system/system:halt":        false,
		"files//home/me/taxes.pdf":  false,
		"":                          false,
	} {
		if got := limits(op.LauncherRow, row); got != within {
			t.Errorf("%q is within the limits: %t, want %t", row, got, within)
		}
	}
}

func TestOnlyTheLauncherIsLimitedWithoutARule(t *testing.T) {
	for _, noun := range []string{launcherNoun, "shelf"} {
		limited := false
		on := op.Within(aVault, func(s struct{}, _ op.Limits) struct{} { limited = true; return s })
		groups := NounGroups([]op.Noun{{Name: noun, Declare: func() []op.Operation {
			return []op.Operation{op.New(on, op.Spec[struct{}, op.None, op.None]{
				Verb: "search", Effect: op.Read, Summary: locale.Verbatim("Search"), View: op.Done,
				Run: func(context.Context, struct{}, op.None) (op.None, error) { return op.None{}, nil },
			})}
		}}}, os.Getenv)
		if _, _, err := NewRegistry(groups, confirming(), nil, nil).Call(t.Context(), noun+"_search", nil); err != nil || limited != (noun == launcherNoun) {
			t.Errorf("%s is limited: %t, %v", noun, limited, err)
		}
	}
}
