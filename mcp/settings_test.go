package mcp

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/configfile"
	own "github.com/stubbedev/lys/mcp/identity"
)

// saved is the configuration that files are, by their names in the folder of
// all configurations.
func saved(t *testing.T, files map[string]string) *config.Service {
	t.Helper()
	home := t.TempDir()
	for name, text := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return config.Load(filepath.Join(home, shellDir), config.DiscardDiagnostics)
}

func savedSettings(t *testing.T, text string) Settings {
	t.Helper()
	return SettingsOf(saved(t, map[string]string{shellDir + "/" + configfile.Main: text}))
}

func TestTheRulesAreThoseOfTheConfiguration(t *testing.T) {
	const main, runtime = shellDir + "/" + configfile.Main, shellDir + "/" + configfile.Runtime
	for name, tc := range map[string]struct {
		files           map[string]string
		denied, confirm []string
	}{
		"none are saved":        {nil, []string{}, config.DefaultsMCP().Confirm},
		"an empty section":      {map[string]string{main: "mcp: {}\n"}, []string{}, config.DefaultsMCP().Confirm},
		"a file":                {map[string]string{main: "bar: {location: left}\nmcp:\n  deny-tools: [mail_send]\n"}, []string{"mail_send"}, config.DefaultsMCP().Confirm},
		"an import":             {map[string]string{main: "imports: [rules.yaml]\n", shellDir + "/rules.yaml": "mcp:\n  deny-tools: [mail_send]\n"}, []string{"mail_send"}, config.DefaultsMCP().Confirm},
		"changes over the file": {map[string]string{main: "mcp:\n  deny-tools: [mail_send]\n  confirm: [mail_list]\n", runtime: "mcp:\n  confirm: []\n"}, []string{"mail_send"}, []string{}},
	} {
		s := SettingsOf(saved(t, tc.files))
		if s.Unread != nil || !slices.Equal(s.DenyTools, tc.denied) || !slices.Equal(s.Confirm, tc.confirm) {
			t.Errorf("%s: %+v", name, s)
		}
	}
}

func TestRulesThatAreNotInEffectMakeEveryCallAsk(t *testing.T) {
	const main, runtime = shellDir + "/" + configfile.Main, shellDir + "/" + configfile.Runtime
	for name, tc := range map[string]struct {
		files map[string]string
		names string
	}{
		"broken YAML":                    {map[string]string{main: "mcp: ["}, configfile.Main},
		"broken changes":                 {map[string]string{runtime: "mcp: ["}, configfile.Runtime},
		"an import that is not there":    {map[string]string{main: "imports: [rules.yaml]\n"}, "rules.yaml"},
		"a section that is a list":       {map[string]string{main: "mcp: [mail_send]\n"}, "mcp"},
		"a list that is something else":  {map[string]string{main: "mcp:\n  confirm: {a: b}\n"}, "mcp.confirm"},
		"an unknown key":                 {map[string]string{main: "mcp:\n  denied: [mail_list]\n"}, "mcp.denied"},
		"a changed unknown key":          {map[string]string{runtime: "mcp:\n  denied: [mail_list]\n"}, "mcp.denied"},
		"the former groups":              {map[string]string{main: "mcp:\n  deny: {groups: [secret]}\n"}, "mcp.deny-tools"},
		"the former folders":             {map[string]string{main: "mcp:\n  files: {paths: {deny: [~/.ssh]}}\n"}, "mcp.deny-paths"},
		"a former way to write a noun":   {map[string]string{main: "mcp:\n  deny-tools: [power.*]\n"}, "power.*"},
		"a path with a wildcard":         {map[string]string{main: "mcp:\n  deny-paths: [~/secret*]\n"}, "deny-paths"},
		"the former file of the program": {map[string]string{own.Name + "/" + configfile.Main: "mcp:\n  deny: {groups: [secret]}\n"}, own.Name},
	} {
		tc.files[shellDir+"/colors.yaml"] = ""
		s := SettingsOf(saved(t, tc.files))
		if s.Unread == nil || !strings.Contains(s.Unread.Error(), tc.names) || !s.NeedsConfirm("mail_list") {
			t.Errorf("%s: %v, want every tool to ask because of %s", name, s.Unread, tc.names)
		}
	}
	if s := savedSettings(t, "bar: {no-such-key: 1}\n"); s.Unread != nil || s.NeedsConfirm("mail_list") {
		t.Errorf("a wrong key elsewhere: %v, want the default rules", s.Unread)
	}
}

func TestARuleThatIsRightHoldsBesideAWrongOne(t *testing.T) {
	if s := savedSettings(t, "mcp:\n  denied: [mail_list]\n  deny-tools: [mail_send]\n"); s.ToolAllowed("mail_send") || s.Unread == nil {
		t.Errorf("%+v, want mail_send denied and the wrong key told", s)
	}
}
