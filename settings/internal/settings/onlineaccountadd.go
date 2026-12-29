package settings

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// accountKind is a kind of account one can add: with a provider, with the
// servers an address leads to, or on a calendar and contacts server.
type accountKind struct {
	title string
	of    provider.Provider
	dav   bool
}

func accountKinds() []accountKind {
	t := locale.T()
	out := make([]accountKind, 0, len(provider.Known)+2)
	for _, p := range provider.Known {
		out = append(out, accountKind{title: p.Title, of: p, dav: p.DAVPath != ""})
	}
	return append(out,
		accountKind{title: t.Get("settings-accounts-kind-mail")},
		accountKind{title: t.Get("settings-accounts-kind-dav"), dav: true})
}

// adding is an account on its way in: what was chosen and typed so far.
type adding struct {
	p        *accountsPanel
	clients  []accountsapi.OAuthClient
	kind     accountKind
	account  accountsapi.Account
	username string
	password []byte
	tried    []accountsapi.Attempt
}

func (p *accountsPanel) beginAdding() {
	var clients []accountsapi.OAuthClient
	p.act(func(ctx context.Context, ctl accountsControl) error {
		var err error
		clients, err = ctl.OAuthClients(ctx)
		return err
	}, func(err error) {
		p.outcome.Result(locale.T().Get("settings-accounts-dialog-failed"), err)
		if err == nil {
			(&adding{p: p, clients: clients}).choose()
		}
	})
}

// drop forgets what was typed.
func (a *adding) drop() {
	clear(a.password)
	a.password = nil
}

// choose asks what kind of account it is.
func (a *adding) choose() {
	f := a.p.k.onlineAccountForm()
	var chosen func(accountKind)
	var first *settingRow
	for _, kind := range accountKinds() {
		row := dialogRow(a.p.k.chevronRow(kind.title, "", "settings-row-open", func() { chosen(kind) }))
		f.rows.Append(row)
		first = cmp.Or(first, row)
	}
	done := a.p.ask("choose the provider of an account", f, dialogSpec{title: locale.T().Get("settings-accounts-add"), focus: first}, nil, a.drop)
	chosen = func(kind accountKind) {
		done()
		a.kind = kind
		a.identify()
	}
}

// identify asks for the address, and for what one signs in with.
func (a *adding) identify() {
	if a.kind.dav {
		a.identifyOnServer()
		return
	}
	t := locale.T()
	f := a.p.k.onlineAccountForm()
	address := f.text("settings-accounts-address")
	address.SetText(a.account.Identity.Address)
	oauth := a.kind.of.OAuth != nil
	var password *widget.Entry
	var client clientFields
	switch {
	case !oauth:
		password = f.secret("settings-accounts-password")
		password.SetText(string(a.password))
		if a.kind.of.Guide != "" {
			f.guide(a.kind.of.Title, a.kind.of.Guide)
		}
	case a.lacksClient():
		client = f.client(a.kind.of.Title, a.kind.of.Guide)
	}
	about := ""
	if client.id != nil {
		about = t.Get("settings-accounts-client-about", i18n.Str("provider", a.kind.of.Title))
	}
	f.back = a.choose
	a.p.ask("ask for the address of an account", f, dialogSpec{
		title: a.kind.title, description: about, focus: address, apply: t.Get("settings-accounts-next"),
	}, func(done func()) {
		if problem := a.call(trimmed(address)); problem != "" {
			f.refuse(problem)
			return
		}
		if oauth {
			next := func() {
				done()
				a.review()
			}
			if client.id == nil {
				next()
				return
			}
			work, problem := client.setting(a.kind.of.Name)
			if problem != "" {
				f.refuse(problem)
				return
			}
			a.p.settle(f, work, func() {
				a.clients = nil
				next()
			})
			return
		}
		a.take(password)
		if a.kind.of.Name == "" {
			a.look(f, done)
			return
		}
		if len(a.password) == 0 {
			f.refuse(accountNoPassword)
			return
		}
		done()
		a.review()
	}, a.drop)
}

func (a *adding) take(password *widget.Entry) {
	clear(a.password)
	a.password = []byte(password.Text())
}

func (a *adding) lacksClient() bool {
	at := slices.IndexFunc(a.clients, func(c accountsapi.OAuthClient) bool { return c.Provider == a.kind.of.Name })
	return at >= 0 && a.clients[at].ID == ""
}

// call has the account be the one of address.
func (a *adding) call(address string) formProblem {
	if _, err := accountsapi.ParseAddress(address); err != nil {
		return accountNoAddress
	}
	id, err := accountsapi.IDFor(address)
	if err != nil {
		return accountNoAddress
	}
	if slices.ContainsFunc(a.p.all, func(o accountsapi.Account) bool { return o.ID == id }) {
		return accountTaken
	}
	a.account = accountsapi.Account{ID: id, Name: address, Provider: a.kind.of.Name, Identity: accountsapi.Identity{Name: a.person(), Address: address}}
	a.username, a.tried = "", nil
	if a.kind.of.Name != "" {
		for _, s := range accountsapi.Services() {
			a.account = a.account.Turned(s, a.kind.of.Offers(s))
		}
	}
	return ""
}

// person is what the user is called, "" when the user database does not say.
func (a *adding) person() string {
	u, err := a.p.k.currentAccount()
	if err != nil {
		return ""
	}
	return u.RealName
}

// look finds the servers of the address. One whose provider signs in in a
// browser is signed in to there unless a password was typed.
func (a *adding) look(f *onlineAccountForm, done func()) {
	address := a.account.Identity.Address
	f.busy = true
	f.messages.Loading(locale.T().Get("settings-accounts-looking-for", i18n.Str("address", address)))
	a.p.find(address, func(found accountsapi.Found, err error) {
		f.busy = false
		if f.gone {
			return
		}
		if err != nil {
			f.messages.Error(locale.T().Get("settings-accounts-not-looked"), err, nil)
			return
		}
		of, known := provider.Known.Lookup(found.Provider)
		signsIn := known && of.OAuth != nil
		if len(a.password) == 0 {
			if !signsIn {
				f.refuse(accountNoPassword)
				return
			}
			f.messages.Clear()
			done()
			a.kind = accountKind{title: of.Title, of: of}
			if a.lacksClient() {
				a.identify()
				return
			}
			a.call(address)
			a.review()
			return
		}
		if !signsIn {
			a.account.Provider = found.Provider
		}
		a.account = a.account.Served(found, accountsapi.Protocols())
		a.tried = found.Tried
		for _, s := range accountsapi.Services() {
			a.account = a.account.Turned(s, s == accountsapi.ServiceMail || len(a.account.Turned(s, true).Lacking()) == len(a.account.Lacking()))
		}
		f.messages.Clear()
		done()
		a.review()
	})
}

// identifyOnServer asks for a server of calendars and contacts.
func (a *adding) identifyOnServer() {
	f := a.p.k.onlineAccountForm()
	server := f.text("settings-accounts-server-dav")
	server.SetPlaceholder(serverExample(accountsapi.CalDAV))
	server.SetText(a.account.CalDAV.URL)
	username := f.text("settings-accounts-username")
	username.SetText(a.username)
	password := f.secret("settings-accounts-password")
	password.SetText(string(a.password))
	address := f.text("settings-accounts-address")
	address.SetText(a.account.Identity.Address)
	if a.kind.of.Guide != "" {
		f.guide(a.kind.of.Title, a.kind.of.Guide)
	}
	f.back = a.choose
	a.p.ask("ask for the server of an account", f, dialogSpec{
		title: a.kind.title, focus: server, apply: locale.T().Get("settings-accounts-next"),
	}, func(done func()) {
		at, err := accountsapi.ParseDAV(trimmed(server), a.kind.of.DAVPath)
		if err != nil {
			f.refuse(accountNoServer)
			return
		}
		a.take(password)
		if len(a.password) == 0 {
			f.refuse(accountNoPassword)
			return
		}
		if problem := a.call(trimmed(address)); problem != "" {
			f.refuse(problem)
			return
		}
		a.username = trimmed(username)
		a.account.CalDAV, a.account.CardDAV = at, at
		for _, s := range []accountsapi.Service{accountsapi.ServiceCalendar, accountsapi.ServiceContacts, accountsapi.ServiceTodos} {
			a.account = a.account.Turned(s, true)
		}
		a.account = a.account.Called(cmp.Or(a.username, a.account.Identity.Address))
		done()
		a.review()
	}, a.drop)
}

// serves reports whether the account can be used for s here: a server of
// calendars has no mail, and a provider only what it has.
func (a *adding) serves(s accountsapi.Service) bool {
	switch {
	case a.kind.dav:
		return s != accountsapi.ServiceMail
	case a.kind.of.Name != "":
		return a.kind.of.Offers(s)
	default:
		return true
	}
}

// review shows what was found with a switch for each service, asking for the
// servers of those that are on and have none, then saves the account.
func (a *adding) review() {
	t := locale.T()
	f := a.p.k.onlineAccountForm()
	person := f.text("settings-accounts-person")
	person.SetText(a.account.Identity.Name)
	var asked []serverField
	show := func() {}
	for _, s := range accountsapi.Services() {
		if !a.serves(s) {
			continue
		}
		on := widget.NewSwitch(a.account.Uses(s))
		on.SetAccessibleName(serviceName(s))
		row := dialogRow(a.p.k.row(serviceName(s), a.at(s)).withControl(on))
		row.SetMedia(a.p.k.icon(serviceIcon(s)), widget.MediaTile)
		f.rows.Append(row)
		on.OnChanged = func(on bool) {
			a.account = a.account.Turned(s, on)
			show()
		}
	}
	if a.kind.of.Name == "" && !a.kind.dav {
		for _, proto := range accountsapi.Protocols() {
			if !a.account.Serves(proto) {
				asked = append(asked, f.server(proto))
			}
		}
	}
	lacking := func(s serverField) bool { return slices.Contains(a.account.Lacking(), s.protocol) }
	show = func() {
		for _, s := range asked {
			s.row.SetVisible(lacking(s))
		}
		if slices.ContainsFunc(asked, lacking) {
			f.messages.Note(t.Get("settings-accounts-not-found", i18n.Str("address", a.account.Identity.Address)), accountsapi.NotFound(a.tried))
		} else {
			f.messages.Clear()
		}
	}
	show()
	oauth := a.kind.of.OAuth != nil
	spec := dialogSpec{title: a.account.Identity.Address, description: t.Get("settings-accounts-found"), focus: person, apply: t.Get("settings-accounts-add-confirm")}
	if oauth {
		spec.description = t.Get("settings-accounts-found-sign-in", i18n.Str("provider", a.kind.of.Title))
		spec.apply = t.Get("settings-accounts-sign-in-now")
	}
	f.back = a.identify
	a.p.ask("choose what an account is used for", f, spec, func(done func()) {
		next := a.account
		if len(next.Services) == 0 {
			f.refuse(accountNoService)
			return
		}
		next.Identity.Name = trimmed(person)
		for _, s := range asked {
			if !lacking(s) {
				continue
			}
			var problem formProblem
			if next, problem = s.on(next, ""); problem != "" {
				f.refuse(problem)
				return
			}
		}
		password := slices.Clone(a.password)
		a.p.settle(f, func(ctx context.Context, ctl accountsControl) error {
			defer clear(password)
			return ctl.Save(ctx, next, password)
		}, func() {
			a.p.opening = next.ID
			a.drop()
			done()
			if oauth {
				a.p.signIn(next)
			}
		})
	}, a.drop)
}

// at is where s was found, "" when it was not.
func (a *adding) at(s accountsapi.Service) string {
	if a.account.Provider != "" {
		if of := providerOf(a.account); of.Offers(s) {
			return of.Title
		}
	}
	var hosts []string
	for _, p := range s.Protocols() {
		if !a.account.Serves(p) {
			return locale.T().Get("settings-accounts-nothing-found")
		}
		if host := serverHost(a.account, p); !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return strings.Join(hosts, ", ")
}
