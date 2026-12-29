package settings

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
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

// providersFirst is how many of the providers are offered at first.
const providersFirst = 6

func providerKinds() []accountKind {
	out := make([]accountKind, len(provider.Known))
	for i, p := range provider.Known {
		out[i] = accountKind{title: p.Title, of: p, dav: p.DAVPath != ""}
	}
	return out
}

func serverKinds() []accountKind {
	t := locale.T()
	return []accountKind{{title: t.Get("settings-accounts-kind-mail")}, {title: t.Get("settings-accounts-kind-dav"), dav: true}}
}

func (k accountKind) logo() string {
	switch {
	case k.of.Logo != "":
		return k.of.Logo
	case k.dav:
		return symbolic.Server
	default:
		return symbolic.Mail
	}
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
	k := a.p.k
	f := k.onlineAccountForm()
	var chosen func(accountKind)
	list := func(kinds []accountKind) *widget.Box {
		box := widget.NewBox(widget.Column, 0, 0)
		for _, kind := range kinds {
			row := dialogRow(k.chevronRow(kind.title, "", "settings-row-open", func() { chosen(kind) }))
			row.SetMedia(k.icon(kind.logo()), widget.MediaTile)
			box.Append(row, false)
		}
		return box
	}
	known := providerKinds()
	first, rest := list(known[:providersFirst]), list(known[providersFirst:])
	more := dialogRow(k.row(locale.T().Get("settings-accounts-more-providers"), ""))
	more.SetMedia(k.icon(symbolic.Ellipsis), widget.MediaTile)
	k.rowDisclosure(more, false, rest.SetVisible)
	first.Append(more, false)
	first.Append(rest, false)
	f.root.Append(first, false)
	servers := list(serverKinds())
	servers.AddClass("online-account-servers")
	f.root.Append(servers, false)
	done := a.p.ask("choose the provider of an account", f, dialogSpec{title: locale.T().Get("settings-accounts-add"), focus: first.Children()[0]}, nil, a.drop)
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
		title: a.kind.title, description: about, focus: address, apply: t.Get("settings-accounts-next"), applyIcon: symbolic.ArrowRight,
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
	_, domain, _ := strings.Cut(address, "@")
	f.messages.Loading(locale.T().Get("settings-accounts-looking-for", i18n.Str("domain", domain)))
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
			a.account = a.account.Turned(s, len(a.account.Turned(s, true).Lacking()) == 0)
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
		title: a.kind.title, focus: server, apply: locale.T().Get("settings-accounts-next"), applyIcon: symbolic.ArrowRight,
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

// foundRow is a service of an account on its way in, with the servers that were
// not found for it.
type foundRow struct {
	service accountsapi.Service
	row     *settingRow
	asks    []serverField
}

// review shows what was found with a switch for each service, asking for the
// servers of those that are on and have none, then saves the account.
func (a *adding) review() {
	t := locale.T()
	f := a.p.k.onlineAccountForm()
	person := f.text("settings-accounts-person")
	person.SetText(a.account.Identity.Name)
	rows := make([]foundRow, 0, len(accountsapi.Services()))
	show := func() {}
	for _, s := range accountsapi.Services() {
		if !a.serves(s) {
			continue
		}
		on := widget.NewSwitch(a.account.Uses(s))
		on.SetAccessibleName(serviceName(s))
		found := foundRow{service: s, row: dialogRow(a.p.k.row(serviceName(s), a.at(s)).withControl(on))}
		found.row.SetMedia(a.p.k.icon(serviceIcon(s)), widget.MediaTile)
		f.rows.Append(found.row)
		if a.kind.of.Name == "" && !a.kind.dav {
			for _, proto := range s.Protocols() {
				if !a.account.Serves(proto) {
					found.asks = append(found.asks, f.server(proto))
				}
			}
		}
		rows = append(rows, found)
		on.OnChanged = func(on bool) {
			a.account = a.account.Turned(s, on)
			show()
		}
	}
	// asked are the servers to ask for, each once, under the first service that
	// needs it.
	asked := func() []serverField {
		lacking := a.account.Lacking()
		var out []serverField
		for _, r := range rows {
			for _, s := range r.asks {
				if at := slices.Index(lacking, s.protocol); at >= 0 && a.account.Uses(r.service) {
					lacking = slices.Delete(lacking, at, at+1)
					out = append(out, s)
				}
			}
		}
		return out
	}
	show = func() {
		now := asked()
		for _, r := range rows {
			asking := false
			for _, s := range r.asks {
				asks := slices.Contains(now, s)
				s.row.SetVisible(asks)
				asking = asking || asks
			}
			if len(r.asks) == 0 {
				continue
			}
			if asking {
				r.row.SetDescription("")
				r.row.problemLine().Note(notFound([]accountsapi.Service{r.service}), accountsapi.NotFound(a.tried))
			} else {
				r.row.SetDescription(a.at(r.service))
				r.row.problemLine().Clear()
			}
		}
		f.messages.Clear()
	}
	show()
	oauth := a.kind.of.OAuth != nil
	spec := dialogSpec{title: a.account.Identity.Address, description: t.Get("settings-accounts-found"), focus: person, apply: t.Get("settings-accounts-add"), applyIcon: symbolic.Plus}
	if oauth {
		spec.description = t.Get("settings-accounts-found-sign-in", i18n.Str("provider", a.kind.of.Title))
		spec.apply, spec.applyIcon = t.Get("settings-accounts-sign-in-with", i18n.Str("provider", a.kind.of.Title)), symbolic.Open
	}
	f.back = a.identify
	a.p.ask("choose what an account is used for", f, spec, func(done func()) {
		next := a.account
		if len(next.Services) == 0 {
			f.refuse(accountNoService)
			return
		}
		next.Identity.Name = trimmed(person)
		for _, s := range asked() {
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
			return locale.T().Get("settings-accounts-needs-server")
		}
		if host := serverHost(a.account, p); !slices.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}
	return strings.Join(hosts, ", ")
}
