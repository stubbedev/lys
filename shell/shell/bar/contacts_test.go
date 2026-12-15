package bar

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
)

func contactsConfig(c config.LauncherContactsConfig) func() *config.Config {
	cfg := config.Defaults()
	cfg.Launcher.Search.Contacts = c
	return func() *config.Config { return cfg }
}

// The book reads the configured folder, ~ standing for home, and names
// a sender by any case of their address; without a source there is no
// book and no name.
func TestTheContactBookReadsTheConfiguredFolder(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "contacts", "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	card := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ada Lovelace\r\nEMAIL:ada@example.org\r\nEND:VCARD\r\n"
	if err := os.WriteFile(filepath.Join(home, "contacts", "work", "ada.vcf"), []byte(card), 0o600); err != nil {
		t.Fatal(err)
	}
	books := newContactBooks(contactsConfig(config.LauncherContactsConfig{Folder: "~/contacts"}), home, time.Now, nil)
	name, ok, err := books.NameOf(context.Background(), "ADA@example.org")
	if err != nil || !ok || name != "Ada Lovelace" {
		t.Fatalf("NameOf = %q %v %v, want Ada from the folder", name, ok, err)
	}
	if _, ok, _ := books.NameOf(context.Background(), "eve@example.org"); ok {
		t.Fatal("named an address no card holds")
	}

	none := newContactBooks(contactsConfig(config.LauncherContactsConfig{}), home, time.Now, nil)
	if none.current() != nil {
		t.Fatal("a book without a source")
	}
	if _, ok, err := none.NameOf(context.Background(), "ada@example.org"); ok || err != nil {
		t.Fatalf("named a sender without a book: %v %v", ok, err)
	}
}

// A change of the configuration builds the book again; the same one
// keeps it, and a CardDAV URL that would send the password in the
// clear, or a user name with no session bus to read its password from,
// is left out.
func TestTheContactBookFollowsTheConfiguration(t *testing.T) {
	cfg := config.Defaults()
	cfg.Launcher.Search.Contacts.Folder = t.TempDir()
	books := newContactBooks(func() *config.Config { return cfg }, t.TempDir(), time.Now, nil)
	first := books.current()
	if first == nil || books.current() != first {
		t.Fatal("the same configuration built another book")
	}
	next := *cfg
	next.Launcher.Search.Contacts = config.LauncherContactsConfig{CarddavURL: "http://contacts.example/ada/"}
	cfg = &next
	if books.current() != nil {
		t.Fatal("an address book over plain HTTP to another machine was read")
	}
	next.Launcher.Search.Contacts.CarddavURL = "https://contacts.example/ada/"
	if b := books.current(); b == nil || b == first {
		t.Fatal("a new address book was not built")
	}
	next.Launcher.Search.Contacts.CarddavUsername = "ada"
	if books.current() != nil {
		t.Fatal("an address book signed in to without a Secret Service to read the password from was read")
	}
}
