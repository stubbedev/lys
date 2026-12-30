package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const searchProviderPath = "agents.search.provider"

func searchKeyOf(t *testing.T, k *kit) *searchKey {
	t.Helper()
	return newSearchKey(k, slotAt[string](k.store, searchProviderPath))
}

func choosesSearch(t *testing.T, k *kit, p config.AgentSearchProvider) {
	t.Helper()
	if err := k.store.set(searchProviderPath, string(p)); err != nil {
		t.Fatal(err)
	}
}

func TestTheKeyOfASearchProviderIsKeptInTheSecretService(t *testing.T) {
	k, conn := keyringKit(t)
	pickers := &fakePickers{}
	k.pickers = pickers
	choosesSearch(t, k, config.AgentSearchBrave)
	c := searchKeyOf(t, k)
	held := func(p config.AgentSearchProvider, want string) {
		t.Helper()
		got, err := client.Password(context.Background(), client.NewKeychain(conn), config.AgentSearchKeyAttributes(p))
		if string(got) != want || (want == "") != errors.Is(err, client.ErrNoPassword) {
			t.Errorf("the key of %s is %q, %v, want %q", p, got, err, want)
		}
	}
	says := func(key string, removes bool) {
		t.Helper()
		if got := treetest.First[*widget.Label](t, c.label).Text(); got != worded(key) || c.remove.Visible() != removes {
			t.Errorf("the button says %q and the key can be removed %v", got, c.remove.Visible())
		}
	}
	says("settings-agents-search-key-add", false)
	for _, key := range []string{"first", "second"} {
		c.ask()
		dialog := pickers.dialogs[len(pickers.dialogs)-1]
		entry := treetest.First[*widget.Entry](t, dialog.Content)
		if entry.Text() != "" || entry.Echo() != widget.EchoPassword {
			t.Error("the field shows a key")
		}
		pickers.respond(responseConfirm)
		if partsIn[*inlineState](dialog.Content)[0].Text() != worded("settings-agents-search-key-empty") {
			t.Error("no key is taken for one")
		}
		entry.SetText(key)
		pickers.respond(responseConfirm)
		dialog.OnClosed()
		if entry.Text() != "" {
			t.Error("the key stays in the field")
		}
		held(config.AgentSearchBrave, key)
		says("settings-agents-search-key-replace", true)
	}
	if pickers.dialogsClosed != 2 {
		t.Errorf("%d dialogs closed", pickers.dialogsClosed)
	}
	choosesSearch(t, k, config.AgentSearchTavily)
	c.refresh()
	says("settings-agents-search-key-add", false)
	choosesSearch(t, k, config.AgentSearchBrave)
	c.refresh()
	says("settings-agents-search-key-replace", true)
	c.askRemove()
	pickers.respond(responseConfirm)
	held(config.AgentSearchBrave, "")
	says("settings-agents-search-key-add", false)
}

func TestAKeyringThatDoesNotAnswerIsSaid(t *testing.T) {
	k := testKit(t, "")
	refused := errors.New("no keyring daemon")
	k.keyring = func(context.Context) (*client.Client, func(), error) { return nil, nil, refused }
	choosesSearch(t, k, config.AgentSearchTavily)
	if c := searchKeyOf(t, k); c.outcome.Text() != locale.T().Get("settings-agents-search-key-unread") || c.remove.Visible() {
		t.Errorf("it says %q", c.outcome.Text())
	}
	choosesSearch(t, k, config.AgentSearchOff)
	if c := searchKeyOf(t, k); c.outcome.kind.shown() {
		t.Error("the keyring is asked for nobody")
	}
}

func TestWhatASearchProviderNeedsIsAsked(t *testing.T) {
	k, _ := keyringKit(t)
	win := laidOutPageOf(k, agentsPageID, windowWidth)
	for _, tc := range []struct {
		by       config.AgentSearchProvider
		url, key bool
	}{
		{config.AgentSearchOff, false, false},
		{config.AgentSearchBrave, false, true},
		{config.AgentSearchTavily, false, true},
		{config.AgentSearchSearXNG, true, false},
	} {
		choosesSearch(t, k, tc.by)
		win.page.showSections()
		var url, key bool
		for _, r := range win.page.rows {
			switch {
			case r.path == "agents.search.url":
				url = r.root.Visible()
			case r.path == searchProviderPath && r.action:
				key = r.root.Visible()
			}
		}
		if url != tc.url || key != tc.key {
			t.Errorf("%s asks for an address %v and a key %v", tc.by, url, key)
		}
	}
	for address, ok := range map[string]bool{"https://search.example.org": true, "http://localhost:8080": true, "http://search.example.org": false, "search": false} {
		if err := k.store.set("agents.search.url", address); (err == nil) != ok {
			t.Errorf("the address %q: %v", address, err)
		}
	}
}
