package settings

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/mcp/toollist"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

func anyStrings(v any) []string {
	var out []string
	switch listed := v.(type) {
	case []string:
		return listed
	case []any:
		for _, item := range listed {
			out = append(out, item.(string))
		}
	}
	return out
}

func mcpChoices(t *testing.T, k *kit, path string) *choiceListEditor[string] {
	t.Helper()
	c, ok := partAt[*choiceListEditor[string]](fieldControl(k, k.store, pageRow(t, mcpPageID, path)).widget())
	if !ok {
		t.Fatalf("%s is not chosen from a list", path)
	}
	return c
}

func (c *choiceListEditor[E]) offered(t *testing.T) []string {
	t.Helper()
	c.end.add.ClickAt(widget.Point{})
	if c.picker == nil {
		t.Fatal("nothing is offered")
	}
	return treetest.Labels(c.k.pickers.(*fakePickers).content)
}

func TestTheMCPPageHasARowForEveryRule(t *testing.T) {
	p, ok := pageByID(layout(config.Defaults(), bothParts), mcpPageID)
	if !ok {
		t.Fatal("no mcp page in the navigation")
	}
	var rows []string
	for _, sec := range p.sections {
		for _, r := range sec.flatRows() {
			rows = append(rows, r.path)
		}
	}
	for _, path := range config.LeafPaths() {
		if strings.HasPrefix(path, config.MCPPath+".") && !slices.Contains(rows, path) {
			t.Errorf("no row for %s", path)
		}
	}
}

func TestADeniedToolIsChosenAndSaved(t *testing.T) {
	k := testKit(t, "")
	k.pickers = &fakePickers{}
	for _, path := range []string{mcpDenyTools, mcpConfirmPath} {
		if got := mcpChoices(t, k, path).offered(t); !slices.Contains(got, "mail_archive") {
			t.Errorf("%s offers %q", path, got)
		}
	}
	mcpChoices(t, k, mcpDenyTools).addValue("mail_delete")
	if got, ok := runtimeValue(t, k, mcpDenyTools); !ok || !slices.Equal(anyStrings(got), []string{"mail_delete"}) {
		t.Errorf("saved %v", got)
	}
}

func TestTheToolsToChooseAreRules(t *testing.T) {
	var got []string
	for _, ch := range mcpToolChoices() {
		got = append(got, ch.value)
		if err := config.MCPTool.Check(ch.value); err != nil {
			t.Error(err)
		}
	}
	want := []string{"*"}
	for _, group := range toollist.Groups() {
		want = append(append(want, group.Name+"_*"), group.Tools...)
	}
	if !slices.Equal(got, want) {
		t.Errorf("to choose are %q, want %q", got, want)
	}
}

func TestADeniedFolderIsChosenUnlessNoRuleCanNameIt(t *testing.T) {
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	c, ok := partAt[*listEditor[string]](fieldControl(k, k.store, pageRow(t, mcpPageID, mcpDenyPaths)).widget())
	if !ok {
		t.Fatal("the folders are no list")
	}
	c.end.add.ClickAt(widget.Point{})
	if f.folderFn == nil {
		t.Fatal("no folder is asked for")
	}
	f.folderFn("/home/me/Secret")
	if got := k.store.value(mcpDenyPaths); !slices.Equal(anyStrings(got), []string{"/home/me/Secret"}) {
		t.Errorf("saved %v", got)
	}
	vet := pageRow(t, mcpPageID, mcpDenyPaths).vet
	if problem := vet(t.Context(), k, []any{"~/.ssh/"}); problem.err != nil {
		t.Errorf("a path is refused: %+v", problem)
	}
	problem := vet(t.Context(), k, []any{"~/.ssh*"})
	if problem.err == nil || problem.summary != locale.T().Get("settings-mcp-invalid-entry", i18n.Str("entry", "~/.ssh*")) {
		t.Errorf("a wildcard: %+v", problem)
	}
}

func TestADeniedAppIsChosenFromThoseInstalled(t *testing.T) {
	dockAppsFixture(t)
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	c, ok := partAt[*appIDStrip](fieldControl(k, k.store, pageRow(t, mcpPageID, mcpDenyApps)).widget())
	if !ok {
		t.Fatal("the apps are no strip")
	}
	c.add.ClickAt(widget.Point{})
	if f.content == nil {
		t.Fatal("no app is offered")
	}
	if got := treetest.Labels(f.content); !slices.Contains(got, "Firefox") {
		t.Errorf("offered are %q", got)
	}
}

func TestDeniedAccountsAndFoldersAreThoseOfMail(t *testing.T) {
	k := mailKit(t, accountsapi.Account{ID: "work-mail", Name: "Work Mail", Services: []accountsapi.Service{accountsapi.ServiceMail}})
	k.pickers = &fakePickers{}
	if got := mcpChoices(t, k, mcpDenyAccounts).offered(t); !slices.Contains(got, "Work Mail") {
		t.Errorf("the accounts are %q", got)
	}
	if got := mcpChoices(t, k, mcpDenyFolders).offered(t); !slices.Contains(got, "INBOX") || !slices.Contains(got, "Lists") {
		t.Errorf("the folders are %q", got)
	}
}

func TestMCPPageGolden(t *testing.T) {
	checkPageGoldenAs(t, "mcp", mcpPageID, func(k *kit) {
		for path, value := range map[string]any{
			mcpDenyTools: []any{"secret_*", "mail_delete"}, mcpDenyPaths: []any{"~/.ssh"}, mcpDenyAccounts: []any{"private"},
		} {
			if err := k.store.set(path, value); err != nil {
				t.Fatal(err)
			}
		}
	}, func(*window) {})
}
