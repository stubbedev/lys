package online

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/davlogin"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/dav/davtest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/msgraph/graphtest"
)

// signedIn has one token.
type signedIn struct {
	login

	token string
}

func (s signedIn) Token(context.Context, accountsapi.ID, accountsapi.Service) (accountsapi.Token, error) {
	return accountsapi.Token{Access: s.token}, nil
}

func TestAMicrosoftAccountHasItsFolders(t *testing.T) {
	const name = "Ada at work"
	server := graphtest.Start(t, graphtest.Behaviour{Auth: davtest.Bearer{Token: "good"}})
	loose, friends := server.AddContactFolder(""), server.AddContactFolder("friends")
	loose.Put("a", graphtest.Props{"displayName": "Ada"})
	friends.Put("b", graphtest.Props{"displayName": "Bo"})
	f := Accounts{Login: davlogin.Login{Credentials: signedIn{token: "good"}, Providers: provider.Known, HTTP: server.Client(), Random: rand.Reader}, Graph: server.Root(), Now: time.Now}
	account := accountsapi.Account{ID: "work", Name: name, Provider: provider.Microsoft, Services: []accountsapi.Service{accountsapi.ServiceContacts}}
	mail := account
	mail.Services = []accountsapi.Service{accountsapi.ServiceMail}
	all := f.Of([]accountsapi.Account{account, mail})
	if len(all) != 1 {
		t.Fatalf("accounts of contacts: %+v", all)
	}
	on := all[0].Server
	if on.Groups() {
		t.Error("Microsoft has groups")
	}
	books, err := on.Collections(t.Context())
	if err != nil || len(books) != 2 || books[0].Name != name || books[1].Name != "friends" {
		t.Fatalf("address books: %+v, %v", books, err)
	}
	for i, who := range []string{"FN:Ada", "FN:Bo"} {
		engine, store := itemsynctest.NewEngine(t, on.Remote(books[i].Place))
		itemsynctest.Sync(t, engine)
		got, _ := itemsynctest.Shown(t, store)
		if len(got) != 1 || !strings.Contains(fmt.Sprint(got), who) {
			t.Errorf("%s holds %v", books[i].Name, got)
		}
	}
	if err := on.Rename(t.Context(), books[1].Place, "Pals"); err != nil {
		t.Fatal(err)
	}
	if err := on.Rename(t.Context(), books[0].Place, "Loose"); !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("the contacts in no folder were renamed: %v", err)
	}
	if books, err = on.Collections(t.Context()); err != nil || books[0].Name != name || books[1].Name != "Pals" {
		t.Errorf("renamed: %+v, %v", books, err)
	}
}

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
