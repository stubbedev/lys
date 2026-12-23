package groups

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/secrets/vault"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
)

type fakeSecrets struct {
	collections []SecretCollection
	items       []SecretItem
	err         error
	read        string
	readItem    string
	storedLabel string
	storedAttrs map[string]string
	storedValue string
	deleted     string
}

func (f *fakeSecrets) Collections(context.Context) ([]SecretCollection, error) {
	return f.collections, f.err
}
func (f *fakeSecrets) Items(context.Context) ([]SecretItem, error) { return f.items, f.err }
func (f *fakeSecrets) Read(_ context.Context, item string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.readItem = item
	return f.read, nil
}

func (f *fakeSecrets) Store(_ context.Context, label string, attrs map[string]string, value string) error {
	if f.err != nil {
		return f.err
	}
	f.storedLabel, f.storedAttrs, f.storedValue = label, attrs, value
	return nil
}

func (f *fakeSecrets) Delete(_ context.Context, item string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = item
	return nil
}

type fakeVault struct {
	status  vault.Status
	statusE error
	items   []vault.Item
	itemErr error
	value   vault.Value
	fieldE  error
	fieldID string
	field   vault.Field
	pass    string
	locked  int
	synced  int
	err     error
}

func (f *fakeVault) Status(context.Context) (vault.Status, error) { return f.status, f.statusE }
func (f *fakeVault) VaultItems(context.Context) ([]vault.Item, error) {
	return f.items, f.itemErr
}

func (f *fakeVault) Field(_ context.Context, id string, field vault.Field, password string) (vault.Value, error) {
	if f.fieldE != nil {
		return vault.Value{}, f.fieldE
	}
	f.fieldID, f.field, f.pass = id, field, password
	return f.value, nil
}
func (f *fakeVault) Lock(context.Context) error { f.locked++; return f.err }
func (f *fakeVault) Sync(context.Context) error { f.synced++; return f.err }

type recordingConfirmer struct {
	allow bool
	calls int
	act   string
}

func (c *recordingConfirmer) Confirm(_ context.Context, _, action string) (dialogqueueipc.Decision, error) {
	c.calls++
	c.act = action
	if c.allow {
		return dialogqueueipc.AllowOnce, nil
	}
	return dialogqueueipc.Deny, nil
}

func secretsFixture() (*fakeSecrets, *fakeVault) {
	items := make([]SecretItem, 0, 205)
	for i := range 205 {
		items = append(items, SecretItem{
			Path: fmt.Sprintf("/item/%d", i), Collection: "/collection/login", Label: fmt.Sprintf("Secret %d", i),
			Attributes: map[string]string{"application": "test"},
		})
	}
	items = append(items, SecretItem{Path: "/item/other", Collection: "/collection/other", Label: "Other"})
	vaultItems := make([]vault.Item, 0, 205)
	for i := range 205 {
		vaultItems = append(vaultItems, vault.Item{
			ID: fmt.Sprintf("v-%d", i), Type: vault.ItemLogin, Name: fmt.Sprintf("Login %d", i),
			Folder: "Work", Username: "me", Fields: []vault.Field{vault.FieldUsername, vault.FieldPassword},
		})
	}
	return &fakeSecrets{
		collections: []SecretCollection{{Path: "/collection/login", Label: "Login", Items: 205}},
		items:       items,
		read:        "topsecret",
	}, &fakeVault{
		status: vault.Status{State: vault.StateUnlocked, Email: "me@example.org", Items: 205},
		items:  vaultItems,
		value:  vault.Value{Text: "code", Expires: time.Unix(123, 0)},
	}
}

func TestSecretsKeyringToolsAndPaging(t *testing.T) {
	fs, fv := secretsFixture()
	g := NewSecretsGroup(fs, fv)
	conf := &recordingConfirmer{allow: true}
	res, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.collections", "")
	if err != nil {
		t.Fatal(err)
	}
	if cols := res.Data.([]SecretCollection); len(cols) != 1 || cols[0].Label != "Login" {
		t.Fatalf("collections = %+v", cols)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), conf, "secrets.list", `{"query":"secret","limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	list := res.Data.(mcp.Page[SecretItem])
	if len(list.Items) != 200 || list.NextCursor != "200" {
		t.Fatalf("over-cap list = %d cursor=%q", len(list.Items), list.NextCursor)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), conf, "secrets.list", `{"collection":"/collection/other"}`)
	if err != nil {
		t.Fatal(err)
	}
	if list = res.Data.(mcp.Page[SecretItem]); len(list.Items) != 1 || list.Items[0].Path != "/item/other" {
		t.Fatalf("collection filter = %+v", list)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), conf, "secrets.read", `{"item":"/item/0"}`)
	if err != nil {
		t.Fatal(err)
	}
	if data := res.Data.(map[string]any); data["value"] != "topsecret" || fs.readItem != "/item/0" {
		t.Fatalf("read = %#v item=%q", data, fs.readItem)
	}
	if conf.calls != 1 || !strings.Contains(conf.act, "/item/0") || strings.Contains(conf.act, "topsecret") {
		t.Fatalf("confirm calls=%d act=%q", conf.calls, conf.act)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.store", `{"label":"New","attributes":{"k":"v"},"value":"shh"}`); err != nil {
		t.Fatal(err)
	}
	if fs.storedLabel != "New" || fs.storedAttrs["k"] != "v" || fs.storedValue != "shh" {
		t.Fatalf("store = %q %v %q", fs.storedLabel, fs.storedAttrs, fs.storedValue)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.delete", `{"item":"/item/0"}`); err != nil {
		t.Fatal(err)
	}
	if fs.deleted != "/item/0" {
		t.Fatalf("deleted = %q", fs.deleted)
	}
}

func TestSecretsVaultToolsAndConfirmation(t *testing.T) {
	fs, fv := secretsFixture()
	g := NewSecretsGroup(fs, fv)
	conf := &recordingConfirmer{allow: true}
	res, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_status", "")
	if err != nil {
		t.Fatal(err)
	}
	st := res.Data.(VaultStatus)
	if st.State != "unlocked" || st.Email != "me@example.org" || st.Items != 205 {
		t.Fatalf("status = %+v", st)
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_items", `{"query":"Login","limit":1000}`)
	if err != nil {
		t.Fatal(err)
	}
	page := res.Data.(mcp.Page[VaultItem])
	items := page.Items
	if len(items) != 200 || page.NextCursor != "200" || items[0].Type != "login" || len(items[0].Fields) != 2 {
		t.Fatalf("vault items = %d cursor=%q first=%+v", len(items), page.NextCursor, items[0])
	}
	res, err = callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_field", `{"id":"v-0","field":"totp","password":"master"}`)
	if err != nil {
		t.Fatal(err)
	}
	if fv.fieldID != "v-0" || fv.field != vault.FieldTOTP || fv.pass != "master" {
		t.Fatalf("field call = %q %v %q", fv.fieldID, fv.field, fv.pass)
	}
	data := res.Data.(map[string]any)
	if data["value"] != "code" || data["expires"] == nil {
		t.Fatalf("field result = %#v", data)
	}
	if conf.calls != 1 || strings.Contains(conf.act, "master") {
		t.Fatalf("confirm calls=%d act=%q", conf.calls, conf.act)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_lock", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_sync", ""); err != nil {
		t.Fatal(err)
	}
	if fv.locked != 1 || fv.synced != 1 {
		t.Fatalf("lock=%d sync=%d", fv.locked, fv.synced)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_field", `{"id":"v-0","field":"nope"}`); err == nil {
		t.Fatal("unknown field accepted")
	}
	fs.readItem = ""
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.read", `{"item":"/item/0"}`); err != nil || fs.readItem != "/item/0" {
		t.Fatalf("read after fixtures: %v %q", err, fs.readItem)
	}
}

func TestSecretsConfirmationDenyAndServiceErrors(t *testing.T) {
	fs, fv := secretsFixture()
	g := NewSecretsGroup(fs, fv)
	conf := &recordingConfirmer{}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.read", `{"item":"/item/0"}`); err == nil {
		t.Fatal("denied secret read succeeded")
	}
	if fs.readItem != "" || conf.calls != 1 {
		t.Fatalf("service called on denial: item=%q calls=%d", fs.readItem, conf.calls)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), nil, "secrets.read", `{"item":"/item/0"}`); err == nil {
		t.Fatal("secret read without a confirmer succeeded")
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.read", `{}`); err == nil {
		t.Fatal("read without item succeeded")
	}
	conf.allow = true
	sentinel := errors.New("secret service unavailable")
	g = NewSecretsGroup(&fakeSecrets{err: sentinel}, &fakeVault{statusE: sentinel, itemErr: sentinel, fieldE: sentinel, err: sentinel})
	for _, tc := range []struct{ tool, args string }{
		{"secrets.collections", `{}`},
		{"secrets.list", `{}`},
		{"secrets.vault_status", `{}`},
		{"secrets.vault_items", `{}`},
		{"secrets.vault_lock", `{}`},
		{"secrets.vault_sync", `{}`},
	} {
		if _, err := callTool(t, g, mcp.DefaultSettings(), conf, tc.tool, tc.args); !errors.Is(err, sentinel) {
			t.Errorf("%s error = %v, want %v", tc.tool, err, sentinel)
		}
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.store", `{"label":"x","value":"y"}`); !errors.Is(err, sentinel) {
		t.Errorf("store error = %v", err)
	}
	if _, err := callTool(t, g, mcp.DefaultSettings(), conf, "secrets.vault_field", `{"id":"v","field":"password"}`); !errors.Is(err, sentinel) {
		t.Errorf("vault field error = %v", err)
	}
}
