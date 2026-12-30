package client_test

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/mediatype"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/secretstest"
	"github.com/stubbedev/lys/secrets/transport"
)

func browseRig(t *testing.T) (*client.Client, *secretstest.Server) {
	t.Helper()
	bus := dbustest.Start(t)
	srv := secretstest.Start(t, bus.Conn(t), "login-pw")
	ctx := context.Background()
	c, err := client.OpenEncrypted(ctx, bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if err := c.StoreLogin(ctx, "GitHub token", map[string]string{"xdg:schema": "org.example.Token", "service": "github"}, []byte("ghp_secret")); err != nil {
		t.Fatal(err)
	}
	return c, srv
}

func TestALockedCollectionListsItsItemsAndARevealPromptsOnce(t *testing.T) {
	c, srv := browseRig(t)
	ctx := context.Background()
	srv.Lock()
	colls, err := c.Collections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(colls, func(x client.Collection) bool { return x.Path == client.LoginCollection })
	if i < 0 || !colls[i].Locked {
		t.Fatalf("collections %+v, want a locked login", colls)
	}
	items, err := c.Search(ctx, client.LoginCollection)
	if err != nil || len(items) != 1 {
		t.Fatalf("%v %v", items, err)
	}
	described, err := c.Describe(ctx, items)
	if err != nil || !described[0].Locked {
		t.Fatalf("%+v %v", described, err)
	}
	if srv.Asked() != 0 {
		t.Fatal("listing a locked collection prompted")
	}
	srv.Answer("login-pw")
	secret, err := c.Secret(ctx, items[0])
	if err != nil || string(secret) != "ghp_secret" {
		t.Fatalf("%q %v", secret, err)
	}
	if srv.Asked() != 1 {
		t.Fatalf("the reveal prompted %d times, want once", srv.Asked())
	}
}

func TestDeletingAnItemIsAnnouncedAndChangeLockRekeys(t *testing.T) {
	c, srv := browseRig(t)
	ctx := context.Background()
	changed := make(chan struct{}, 4)
	w, err := c.WatchItems(t.Context(), client.LoginCollection, func() { changed <- struct{}{} }, func(err error) { t.Errorf("the watch failed: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Stop(); err != nil {
			t.Errorf("stop watching the items: %v", err)
		}
	}()
	items, _ := c.Search(ctx, client.LoginCollection)
	if err := c.DeleteItem(ctx, items[0]); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, changed, "the ItemDeleted announcement")
	if left, _ := c.Search(ctx, client.LoginCollection); len(left) != 0 {
		t.Fatalf("%v left", left)
	}
	file := filepath.Join(srv.Dir(), "login.keyring")
	before, err := os.ReadFile(file)
	if err != nil {
		entries, _ := os.ReadDir(srv.Dir())
		t.Fatalf("%v; the directory holds %v", err, entries)
	}
	asked := srv.Asked()
	srv.Answer("new-pw")
	if err := c.ChangeLock(ctx, client.LoginCollection); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(file)
	if srv.Asked() != asked+1 || bytes.Equal(before[:64], after[:64]) {
		t.Fatalf("asked %d more times, header changed %v", srv.Asked()-asked, !bytes.Equal(before[:64], after[:64]))
	}
}

// Only the provider announces a change of items: an ItemCreated from
// anyone else is dropped, with the descriptor it carries closed.
func TestWatchItemsClosesTheDescriptorsOfAnImpostorsAnnouncement(t *testing.T) {
	bus := dbustest.Start(t)
	secretstest.Start(t, bus.Conn(t), "login-pw")
	ctx := context.Background()
	c, err := client.OpenEncrypted(ctx, bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	changed := make(chan struct{}, 4)
	w, err := c.WatchItems(t.Context(), client.LoginCollection, func() { changed <- struct{}{} }, func(err error) { t.Errorf("the watch failed: %v", err) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Stop() })
	pipe := dbustest.NewPipe(t)
	impostor := bus.Conn(t)
	if err := impostor.Emit(client.LoginCollection, secretbus.ItemCreated.Name(), client.LoginCollection+"/9", pipe.Write); err != nil {
		t.Fatal(err)
	}
	if err := dbustest.RoundTrip(impostor); err != nil {
		t.Fatal(err)
	}
	if err := c.StoreLogin(ctx, "Mail", map[string]string{"service": "mail"}, []byte("pw")); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, changed, "the provider's ItemCreated behind the impostor's")
	pipe.RequireEveryCopyClosed(t)
}

func TestAnUnlockedItemIsDescribed(t *testing.T) {
	c, _ := browseRig(t)
	ctx := context.Background()
	items, _ := c.Search(ctx, client.LoginCollection)
	described, err := c.Describe(ctx, items)
	if err != nil || described[0].Label != "GitHub token" || described[0].Attributes["service"] != "github" || described[0].Locked || described[0].Created == 0 {
		t.Fatalf("%+v %v", described, err)
	}
	if err := c.SetLabel(ctx, items[0], "GitHub"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSecret(ctx, items[0], []byte("ghp_new"), mediatype.Text); err != nil {
		t.Fatal(err)
	}
	got, err := c.Secret(ctx, items[0])
	if again, _ := c.Describe(ctx, items); err != nil || string(got) != "ghp_new" || again[0].Label != "GitHub" {
		t.Fatalf("%q %v %+v", got, err, again)
	}
}

func TestWhetherAnItemIsHeldIsSaidWithoutItsSecret(t *testing.T) {
	c, srv := browseRig(t)
	for _, lock := range []func(){func() {}, srv.Lock} {
		lock()
		for service, want := range map[string]bool{"github": true, "gitlab": false} {
			if got, err := c.Holds(t.Context(), map[string]string{"service": service}); err != nil || got != want {
				t.Errorf("a token of %s: got %v, %v", service, got, err)
			}
		}
	}
	if srv.Asked() != 0 {
		t.Error("the user was asked to unlock it")
	}
}

func labels(t *testing.T, c *client.Client) []string {
	t.Helper()
	browsed, err := c.Browse(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, contents := range browsed {
		for _, it := range contents.Items {
			labels = append(labels, string(contents.Collection.Path)+": "+it.Label)
		}
	}
	return labels
}

func TestSecretsWithoutAttributesAreToldApartByTheirLabels(t *testing.T) {
	c, _ := browseRig(t)
	for _, label := range []string{"Router", "Printer", "Router"} {
		if err := c.StoreLogin(t.Context(), label, nil, []byte(label+"-pw")); err != nil {
			t.Fatal(err)
		}
	}
	in := string(client.LoginCollection) + ": "
	if got, want := labels(t, c), []string{in + "GitHub token", in + "Router", in + "Printer"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDeletingALockedItemUnlocksItFirst(t *testing.T) {
	c, srv := browseRig(t)
	items, err := c.Search(t.Context(), client.LoginCollection)
	if err != nil {
		t.Fatal(err)
	}
	srv.Lock()
	if err := c.DeleteItem(t.Context(), items[0]); !errors.Is(err, client.ErrDismissed) || len(labels(t, c)) != 1 {
		t.Errorf("a dismissed prompt: got %v and left %q", err, labels(t, c))
	}
	srv.Answer("login-pw")
	if err := c.DeleteItem(t.Context(), items[0]); err != nil || len(labels(t, c)) != 0 {
		t.Errorf("got %v and left %q", err, labels(t, c))
	}
}

func TestAnItemMatchesItsLabelItsPathAndItsAttributes(t *testing.T) {
	it := client.Item{Path: client.LoginCollection + "/7", Label: "GitHub token", Attributes: map[string]string{"service": "git"}}
	for query, want := range map[string]bool{"": true, " HUB ": true, "login/7": true, "service=GIT": true, "gitlab": false} {
		if got := it.Match(query); got != want {
			t.Errorf("%q: got %v, want %v", query, got, want)
		}
	}
}

func TestACollectionCountsItsItemsAndAnAddedItemKeepsItsTwin(t *testing.T) {
	c, srv := browseRig(t)
	ctx := context.Background()
	attrs := map[string]string{"xdg:schema": "org.example.Token", "service": "github"}
	if err := c.AddItem(ctx, client.LoginCollection, client.NewItem{Label: "GitHub token again", Attributes: attrs, Value: []byte("ghp_other")}); err != nil {
		t.Fatal(err)
	}
	srv.Lock()
	colls, err := c.Collections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(colls, func(x client.Collection) bool { return x.Path == client.LoginCollection })
	if i < 0 || colls[i].Items != 2 {
		t.Fatalf("collections %+v, want the login one holding both twins", colls)
	}
	srv.Answer("login-pw")
	if err := c.AddItem(ctx, client.LoginCollection, client.NewItem{Label: "Mail", Attributes: map[string]string{"service": "mail"}, Value: []byte("pw")}); err != nil {
		t.Fatalf("adding to the locked collection: %v", err)
	}
	if srv.Asked() != 1 {
		t.Fatalf("adding to a locked collection prompted %d times, want once", srv.Asked())
	}
	if err := c.StoreLogin(ctx, "GitHub token", attrs, []byte("ghp_new")); err != nil {
		t.Fatal(err)
	}
	if items, err := c.Search(ctx, client.LoginCollection); err != nil || len(items) != 3 {
		t.Fatalf("StoreLogin left %d items (%v), want it to replace one twin rather than add a fourth", len(items), err)
	}
}

func TestAddingToACollectionThatIsNotThereFailsNamingIt(t *testing.T) {
	c, _ := browseRig(t)
	const missing = "/org/freedesktop/secrets/collection/nowhere"
	if err := c.AddItem(context.Background(), missing, client.NewItem{Label: "x", Attributes: nil, Value: []byte("x")}); err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("adding to a missing collection: %v", err)
	}
}

type fixedKeyProvider struct {
	public []byte
	closed chan struct{}
}

func (p fixedKeyProvider) OpenSession(string, dbus.Variant) (dbus.Variant, dbus.ObjectPath, *dbus.Error) {
	return dbus.MakeVariant(p.public), "/org/freedesktop/secrets/session/1", nil
}

func (p fixedKeyProvider) Close() *dbus.Error {
	p.closed <- struct{}{}
	return nil
}

func TestAnEncryptedSessionRefusesAProviderKeyThatFixesTheSecret(t *testing.T) {
	p := transport.Prime()
	pMinus1 := new(big.Int).Sub(p, big.NewInt(1))
	for name, key := range map[string][]byte{"0": {}, "1": {1}, "p-1": pMinus1.Bytes(), "p": p.Bytes()} {
		t.Run(name, func(t *testing.T) {
			bus := dbustest.Start(t)
			provider := bus.Conn(t)
			fake := fixedKeyProvider{public: key, closed: make(chan struct{}, 1)}
			if err := provider.Export(fake, secretbus.ServicePath, secretbus.ServiceInterface); err != nil {
				t.Fatal(err)
			}
			if err := provider.Export(fake, "/org/freedesktop/secrets/session/1", secretbus.SessionInterface); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.RequestName(secretbus.BusName, dbus.NameFlagDoNotQueue); err != nil {
				t.Fatal(err)
			}
			_, err := client.OpenEncrypted(t.Context(), bus.Conn(t))
			if err == nil || !strings.Contains(err.Error(), "outside 1 < y < p−1") {
				t.Fatalf("err = %v, want the provider's key refused", err)
			}
			waittest.For(t, fake.closed, "the refused session closed")
		})
	}
}

func TestAnEncryptedSessionAcceptsAProviderKeyInRange(t *testing.T) {
	bus := dbustest.Start(t)
	provider := bus.Conn(t)
	fake := fixedKeyProvider{public: []byte{2}, closed: make(chan struct{}, 1)}
	if err := provider.Export(fake, secretbus.ServicePath, secretbus.ServiceInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.RequestName(secretbus.BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	c, err := client.OpenEncrypted(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

type wrongProps struct{}

func (wrongProps) GetAll(string) (map[string]dbus.Variant, *dbus.Error) {
	return map[string]dbus.Variant{
		"Label":      dbus.MakeVariant(uint32(7)),
		"Attributes": dbus.MakeVariant(map[string]string{}),
		"Created":    dbus.MakeVariant(uint64(1)),
		"Modified":   dbus.MakeVariant(uint64(1)),
		"Locked":     dbus.MakeVariant(false),
	}, nil
}

func TestAnItemWhosePropertiesAreOfTheWrongTypeIsNotDescribed(t *testing.T) {
	bus := dbustest.Start(t)
	provider := bus.Conn(t)
	secretstest.Start(t, provider, "login-pw")
	const bad = dbus.ObjectPath("/org/freedesktop/secrets/collection/login/bad")
	if err := provider.Export(wrongProps{}, bad, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	c, err := client.Open(t.Context(), bus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if got, err := c.Describe(t.Context(), []dbus.ObjectPath{bad}); err == nil || !strings.Contains(err.Error(), "Label") {
		t.Errorf("an item whose Label is a uint32 = %+v, %v; want an error naming Label", got, err)
	}
}
