package online

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

// login has one password and no tokens.
type login string

func (l login) Password(context.Context, accountsapi.ID, accountsapi.Protocol) ([]byte, error) {
	return []byte(l), nil
}

func (login) Token(context.Context, accountsapi.ID, accountsapi.Service) (accountsapi.Token, error) {
	return accountsapi.Token{}, errors.New("no token")
}

func (login) RefreshToken(context.Context, accountsapi.ID, accountsapi.Service, string) (accountsapi.Token, error) {
	return accountsapi.Token{}, errors.New("no token")
}

func account(url string, services ...accountsapi.Service) accountsapi.Account {
	return accountsapi.Account{ID: "work", Services: services, CardDAV: accountsapi.DAV{URL: url, Username: davtest.Username}}
}

func TestAnAccountHasItsAddressBooks(t *testing.T) {
	server := davtest.Start(t, davtest.Behaviour{Auth: davtest.Basic{}})
	server.Add(dav.AddressBooks, "friends").Put("a.vcf", "a")
	server.Add(dav.Calendars, "days")
	f := Accounts{Login: davlogin.Login{Credentials: login(davtest.Password), HTTP: server.Client(), Random: rand.Reader}, NewID: itemsynctest.Counter("id")}
	all := f.Of([]accountsapi.Account{
		account(server.URL("/").String(), accountsapi.ServiceContacts), account(server.URL("/").String(), accountsapi.ServiceCalendar), account("", accountsapi.ServiceContacts),
	})
	if len(all) != 1 || all[0].ID != "work" {
		t.Fatalf("accounts of contacts: %+v", all)
	}
	on := all[0].Server
	books, err := on.Collections(t.Context())
	if err != nil || len(books) != 1 {
		t.Fatalf("address books: %+v, %v", books, err)
	}
	if err := on.Rename(t.Context(), books[0].Place, "Pals"); err != nil {
		t.Fatal(err)
	}
	if books, err = on.Collections(t.Context()); err != nil || books[0].Name != "Pals" {
		t.Errorf("renamed: %+v, %v", books, err)
	}
	engine, store := itemsynctest.NewEngine(t, on.Remote(books[0].Place))
	itemsynctest.Sync(t, engine)
	if got, _ := itemsynctest.Shown(t, store); len(got) != 1 {
		t.Errorf("it holds %v", got)
	}
}
