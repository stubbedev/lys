package settings

import (
	"context"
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

func mcpListControl(t *testing.T, k *kit, path string) *listEditor[string] {
	t.Helper()
	c, ok := partAt[*listEditor[string]](fieldControl(k, k.store, pageRow(t, mcpPageID, path)).widget())
	if !ok {
		t.Fatalf("%s is not edited as a list", path)
	}
	return c
}

func TestMCPPageListsReadOnlyToolsAndEveryPolicyList(t *testing.T) {
	layout := layout(config.Defaults(), bothParts)
	p, ok := pageByID(layout, mcpPageID)
	if !ok {
		t.Fatal("no mcp page in the navigation")
	}
	var paths []string
	for _, sec := range p.sections {
		for _, r := range sec.flatRows() {
			paths = append(paths, r.path)
		}
	}
	for _, want := range []string{mcpDenyGroups, mcpDenyTools, mcpMailAccounts, mcpMailFolders, mcpFilesPaths, mcpAppsDeny, mcpConfirmPath} {
		if !slices.Contains(paths, want) {
			t.Errorf("mcp page has no row for %s", want)
		}
	}
	k := testKit(t, "")
	labels := treetest.Labels(mcpToolsPreview(k))
	for _, group := range toollist.Groups() {
		if !slices.Contains(labels, group.Name) || !slices.Contains(labels, strings.Join(group.Tools, ", ")) {
			t.Errorf("the read-only tools list has not %s with its tools: %q", group.Name, labels)
		}
	}
}

// TestMCPEditsRoundTripToTheRuntimeConfig edits every policy list through
// the page's controls and checks runtime.yaml holds the values.
func TestMCPEditsRoundTripToTheRuntimeConfig(t *testing.T) {
	k := testKit(t, "")
	for path, value := range map[string]string{
		mcpDenyGroups:   "power.*",
		mcpDenyTools:    "mail_delete",
		mcpMailAccounts: "private",
		mcpMailFolders:  "Spam",
		mcpFilesPaths:   "~/.ssh",
		mcpAppsDeny:     "org.gnome.Terminal",
		mcpConfirmPath:  "file_trash",
	} {
		c := mcpListControl(t, k, path)
		c.addValue(value)
		stored := mcpStoredStrings(k.store.value(path))
		if !slices.Contains(stored, value) {
			t.Errorf("%s stored %v, want %q", path, stored, value)
		}
		got, ok := runtimeValue(t, k, path)
		if !ok {
			t.Errorf("%s is absent from runtime.yaml", path)
			continue
		}
		if !slices.Contains(mcpStoredStrings(got), value) {
			t.Errorf("runtime.yaml %s = %v, want %q", path, got, value)
		}
	}
}

func TestMCPConfirmOffersEveryToolAndAPatternForEveryGroup(t *testing.T) {
	var offered []string
	for _, ch := range mcpConfirmChoices() {
		offered = append(offered, ch.value)
		if err := config.ValidateMCPPattern("confirm", ch.value); err != nil {
			t.Error(err)
		}
	}
	want := []string{"*"}
	for _, group := range toollist.Groups() {
		want = append(append(want, group.Name+"_*"), group.Tools...)
	}
	slices.Sort(offered)
	slices.Sort(want)
	if !slices.Equal(offered, want) {
		t.Errorf("the picker offers %q, want %q", offered, want)
	}
}

func TestMCPPatternValidationRefusesInvalidEntries(t *testing.T) {
	k := testKit(t, "")
	row := pageRow(t, mcpPageID, mcpDenyTools)
	if problem := row.vet(context.Background(), k, []any{"power.*", "mail_delete"}); problem.err != nil {
		t.Fatalf("valid patterns refused: %+v", problem)
	}
	problem := row.vet(context.Background(), k, []any{"mail.*.delete"})
	if problem.err == nil {
		t.Fatal("an invalid tool pattern was accepted")
	}
	if want := locale.T().Get("settings-mcp-invalid-entry", i18n.Str("entry", "mail.*.delete")); problem.summary != want {
		t.Errorf("problem summary = %q, want %q", problem.summary, want)
	}
	pathRow := pageRow(t, mcpPageID, mcpFilesPaths)
	if problem := pathRow.vet(context.Background(), k, []any{"~/.ssh/"}); problem.err != nil {
		t.Errorf("a path was refused: %+v", problem)
	}
	if problem := pathRow.vet(context.Background(), k, []any{"~/.ssh*"}); problem.err == nil {
		t.Error("a wildcard path was accepted")
	}
}

func TestMCPPathAndAppPickersAddEntries(t *testing.T) {
	dockAppsFixture(t)
	k := testKit(t, "")
	f := &fakePickers{}
	k.pickers = f
	paths := mcpListControl(t, k, mcpFilesPaths)
	paths.end.add.ClickAt(widget.Point{})
	if f.folderFn == nil {
		t.Fatal("the path picker did not open the folder dialog")
	}
	f.folderFn("/home/me/Secret")
	if got := mcpStoredStrings(k.store.value(mcpFilesPaths)); !slices.Equal(got, []string{"/home/me/Secret"}) {
		t.Errorf("path picker stored %v", got)
	}

	apps := mcpListControl(t, k, mcpAppsDeny)
	apps.end.add.ClickAt(widget.Point{})
	if f.content == nil {
		t.Fatal("the app picker did not open")
	}
	if got := treetest.Labels(f.content); !slices.Contains(got, "Firefox") {
		t.Errorf("app picker offers %q", got)
	}
}

func TestMCPMailPickersOfferAccountsAndFolders(t *testing.T) {
	k := mailKit(t, accountsapi.Account{ID: "work-mail", Name: "Work Mail", Services: []accountsapi.Service{accountsapi.ServiceMail}})
	f := &fakePickers{}
	k.pickers = f
	accounts := mcpListControl(t, k, mcpMailAccounts)
	accounts.end.add.ClickAt(widget.Point{})
	if f.content == nil {
		t.Fatal("the account picker did not open")
	}
	if labels := treetest.Labels(f.content); !slices.Contains(labels, "Work Mail") {
		t.Errorf("account picker offers %q", labels)
	}
	folders := mcpListControl(t, k, mcpMailFolders)
	f.content = nil
	folders.end.add.ClickAt(widget.Point{})
	if f.content == nil {
		t.Fatal("the folder picker did not open")
	}
	if labels := treetest.Labels(f.content); !slices.Contains(labels, "INBOX") || !slices.Contains(labels, "Lists") {
		t.Errorf("folder picker offers %q", labels)
	}
}
