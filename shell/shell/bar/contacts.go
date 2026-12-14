package bar

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/service/contacts"
)

const (
	// carddavStale is how long an address book on the network is read
	// from memory before it is read again.
	carddavStale = 15 * time.Minute
	// carddavTimeout bounds one reading of an address book on the
	// network.
	carddavTimeout = 30 * time.Second
)

// contactBooks is the address book of the configuration in force, built
// again once launcher.search.contacts changes: the launcher searches
// it, and new-mail notifications name senders from it.
type contactBooks struct {
	config func() *config.Config
	home   string
	now    func() time.Time
	client *http.Client

	mu      sync.Mutex
	sources contactSources
	book    *contacts.Book
	read    bool
}

// contactSources are the sources a book reads, its password resolved.
type contactSources struct {
	folder, url, username, password string
}

func newContactBooks(cfg func() *config.Config, home string, now func() time.Time) *contactBooks {
	return &contactBooks{config: cfg, home: home, now: now, client: &http.Client{Timeout: carddavTimeout}}
}

// current is the book of the configuration in force, nil while it names
// no source.
func (b *contactBooks) current() *contacts.Book {
	sources := contactSourcesOf(b.config().Launcher.Search.Contacts)
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.read || sources != b.sources {
		b.sources, b.book, b.read = sources, b.build(sources), true
	}
	return b.book
}

// contactSourcesOf is what cfg names, the password read from the
// environment where it says "$NAME".
func contactSourcesOf(cfg config.LauncherContactsConfig) contactSources {
	s := contactSources{folder: cfg.Folder, url: cfg.CarddavURL, username: cfg.CarddavUsername}
	s.password, _ = config.ResolveSecret(cfg.CarddavPassword)
	return s
}

// build is the book of s, nil for none. An address book refused for
// its URL is left out, and logged.
func (b *contactBooks) build(s contactSources) *contacts.Book {
	var folder *contacts.Folder
	if s.folder != "" {
		dir := xdg.ExpandHome(s.folder, b.home)
		folder = &contacts.Folder{FS: os.DirFS(dir), Dir: dir}
	}
	var others []contacts.Source
	if s.url != "" {
		dav := &contacts.CardDAV{URL: s.url, Username: s.username, Password: s.password, Client: b.client}
		if err := dav.Check(); err != nil {
			log.Printf("contacts: %v", err)
		} else {
			others = append(others, &contacts.Cached{Source: dav, TTL: carddavStale, Now: b.now})
		}
	}
	book := contacts.NewBook(folder, others...)
	if book.Empty() {
		return nil
	}
	return book
}

// NameOf implements mail.Contacts.
func (b *contactBooks) NameOf(ctx context.Context, addr string) (string, bool, error) {
	book := b.current()
	if book == nil {
		return "", false, nil
	}
	return book.NameOf(ctx, addr)
}
