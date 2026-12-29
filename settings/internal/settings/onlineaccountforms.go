package settings

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	accountNoName     = formProblem("settings-accounts-no-name")
	accountNoAddress  = formProblem("settings-accounts-no-address")
	accountTaken      = formProblem("settings-accounts-taken")
	accountBadPort    = formProblem("settings-accounts-bad-port")
	accountNoPassword = formProblem("settings-accounts-no-password")
	accountNoServer   = formProblem("settings-accounts-no-server")
	accountNoClient   = formProblem("settings-accounts-no-client")
	accountNoService  = formProblem("settings-accounts-no-service")
)

// onlineAccountForm is what the dialogs of the page are made of: fields under each
// other over what went wrong.
type onlineAccountForm struct {
	onBox
	k        *kit
	rows     *widget.ItemGroup
	messages *inlineState
	secrets  []*widget.Entry
	busy     bool
	// back is the step before, nil for a form that is none of several.
	back func()
	// gone is set once the dialog of the form closed.
	gone bool
}

func (k *kit) onlineAccountForm() *onlineAccountForm {
	f := &onlineAccountForm{k: k, rows: widget.NewItemGroup(), messages: k.inlineState()}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	f.root.AddClass("online-account-form")
	f.root.Append(f.rows, false)
	f.root.Append(f.messages.widget(), false)
	return f
}

// text is a field of text, called and described by the message key.
func (f *onlineAccountForm) text(key string) *widget.Entry {
	e, _ := f.textRow(key)
	return e
}

func (f *onlineAccountForm) textRow(key string, args ...i18n.Arg) (*widget.Entry, *settingRow) {
	e := f.k.entry()
	title := locale.T().Get(key, args...)
	e.SetAccessibleName(title)
	row := dialogField(f.k.row(title, description(key)), e)
	f.rows.Append(row)
	return e, row
}

func (f *onlineAccountForm) secret(key string) *widget.Entry {
	e := f.k.passwordEntry(key)
	f.rows.Append(dialogField(f.k.row(locale.T().Get(key), description(key)), e).withTrailing(f.k.revealButton(e)))
	f.secrets = append(f.secrets, e)
	return e
}

// guide links to the page that says how to get what the form asks for.
func (f *onlineAccountForm) guide(title, page string) {
	link := f.k.linkButton(locale.T().Get("settings-accounts-guide", i18n.Str("provider", title)), func() {
		f.messages.Result(locale.T().Get("settings-accounts-guide-failed"), f.k.openURI(page))
	})
	f.root.InsertAt(1, newInsetAction(link).widget(), false)
}

func (f *onlineAccountForm) refuse(problem formProblem) { f.messages.Error(problem.text(), nil, nil) }

func (f *onlineAccountForm) forget() {
	for _, e := range f.secrets {
		e.SetText("")
	}
}

// ask opens the form as a dialog and returns what closes it as answered. submit
// is given that; left runs when the dialog closed without an answer.
func (p *accountsPanel) ask(what string, f *onlineAccountForm, s dialogSpec, submit func(done func()), left func()) (done func()) {
	answered := false
	var closeDialog func()
	done = func() {
		answered = true
		if !f.gone {
			closeDialog()
		}
	}
	s.width, s.content = passwordDialogWidth, f.widget()
	if submit != nil {
		s.submit = func(func()) {
			if !f.busy {
				submit(done)
			}
		}
	}
	if f.back != nil {
		s.back = func() {
			answered = true
			f.back()
		}
	}
	s.onClosed = func() {
		f.gone = true
		f.forget()
		if !answered && left != nil {
			left()
		}
	}
	var err error
	closeDialog, err = p.k.openDialog(what, s)
	p.outcome.Result(locale.T().Get("settings-accounts-dialog-failed"), err)
	return done
}

// settle saves something of the form with work, saying in it why it was not
// saved, and is done otherwise.
func (p *accountsPanel) settle(f *onlineAccountForm, work func(context.Context, accountsControl) error, done func()) {
	f.busy = true
	p.act(work, func(err error) {
		f.busy = false
		if err != nil {
			says := f.messages
			if f.gone {
				says = p.outcome
			}
			says.Error(locale.T().Get("settings-accounts-save-failed"), err, nil)
			return
		}
		f.messages.Clear()
		done()
		p.load()
	})
}

func trimmed(e *widget.Entry) string { return strings.TrimSpace(e.Text()) }

// askClient asks for the client that accounts of a's provider sign in through,
// then signs a in.
func (p *accountsPanel) askClient(a accountsapi.Account) {
	t := locale.T()
	of := providerOf(a)
	f := p.k.onlineAccountForm()
	c := f.client(of.Title, of.Guide)
	p.ask("set the client of a provider", f, dialogSpec{
		title:       t.Get("settings-accounts-sign-in-with", i18n.Str("provider", of.Title)),
		description: t.Get("settings-accounts-client-about", i18n.Str("provider", of.Title)),
		focus:       c.id, apply: t.Get("settings-accounts-sign-in-now"), applyIcon: symbolic.Open,
	}, func(done func()) {
		work, problem := c.setting(of.Name)
		if problem != "" {
			f.refuse(problem)
			return
		}
		p.settle(f, work, func() {
			done()
			p.signIn(a)
		})
	}, nil)
}

type clientFields struct{ id, secret *widget.Entry }

func (f *onlineAccountForm) client(title, guide string) clientFields {
	f.guide(title, guide)
	return clientFields{f.text("settings-accounts-client-id"), f.secret("settings-accounts-client-secret")}
}

func (c clientFields) setting(name string) (func(context.Context, accountsControl) error, formProblem) {
	id, secret := trimmed(c.id), trimmed(c.secret)
	if id == "" {
		return nil, accountNoClient
	}
	return func(ctx context.Context, ctl accountsControl) error { return ctl.SetOAuthClient(ctx, name, id, secret) }, ""
}

// ownPasswords are the services of a that can have a password of their own,
// todos being on the server of the calendars.
func ownPasswords(a accountsapi.Account) []accountsapi.Service {
	var out []accountsapi.Service
	for _, s := range a.Services {
		if own := s.Protocols()[0].Service(); !slices.Contains(out, own) {
			out = append(out, own)
		}
	}
	return out
}

// askPassword asks for the password of an account, or of one of its services.
func (p *accountsPanel) askPassword(a accountsapi.Account) {
	t := locale.T()
	f := p.k.onlineAccountForm()
	if of := providerOf(a); of.Guide != "" {
		f.guide(of.Title, of.Guide)
	}
	password := f.secret("settings-accounts-password")
	uses := []widget.DropdownItem[accountsapi.Service]{{Label: t.Get("settings-accounts-password-all")}}
	for _, s := range ownPasswords(a) {
		uses = append(uses, widget.DropdownItem[accountsapi.Service]{Label: serviceName(s), Value: s})
	}
	use := widget.NewDropdownOf(widget.TextFace{Font: p.k.face, Px: p.k.textPx()}, uses, 0)
	if len(uses) > 2 {
		use.SetAccessibleName(t.Get("settings-accounts-password-for"))
		f.rows.Append(dialogField(p.k.keyRow("settings-accounts-password-for"), use))
	}
	p.ask("change the password of an account", f, dialogSpec{
		title: t.Get("settings-accounts-password-title", i18n.Str("name", cmp.Or(a.Name, a.Identity.Address))),
		focus: password, apply: t.Get("settings-accounts-save"), applyIcon: symbolic.Check,
	}, func(done func()) {
		typed := []byte(password.Text())
		if len(typed) == 0 {
			f.refuse(accountNoPassword)
			return
		}
		p.settle(f, func(ctx context.Context, ctl accountsControl) error {
			defer clear(typed)
			return ctl.SetPassword(ctx, a.ID, use.Value(), typed)
		}, done)
	}, nil)
}

// serverField asks for one server that was not found.
type serverField struct {
	protocol accountsapi.Protocol
	at       *widget.Entry
	row      *settingRow
}

func (f *onlineAccountForm) server(p accountsapi.Protocol) serverField {
	at, row := f.textRow("settings-accounts-server-" + string(p))
	at.SetPlaceholder(serverExample(p))
	return serverField{p, at, row}
}

func serverExample(p accountsapi.Protocol) string {
	switch p {
	case accountsapi.IMAP, accountsapi.SMTP:
		return string(p) + ".example.org"
	default:
		return "cloud.example.org"
	}
}

// on is a with the server that was typed, path being where on it the calendars
// and contacts are.
func (s serverField) on(a accountsapi.Account, path string) (accountsapi.Account, formProblem) {
	var found accountsapi.Found
	var err error
	text := trimmed(s.at)
	switch s.protocol {
	case accountsapi.IMAP:
		found.IMAP, err = accountsapi.ParseServer(s.protocol, text)
	case accountsapi.SMTP:
		found.SMTP, err = accountsapi.ParseServer(s.protocol, text)
	case accountsapi.CalDAV:
		found.CalDAV, err = accountsapi.ParseDAV(text, path)
	case accountsapi.CardDAV:
		found.CardDAV, err = accountsapi.ParseDAV(text, path)
	}
	if err != nil {
		return a, accountNoServer
	}
	for _, username := range []*string{&found.IMAP.Username, &found.SMTP.Username, &found.CalDAV.Username, &found.CardDAV.Username} {
		*username = usernameOf(a)
	}
	return a.Served(found, []accountsapi.Protocol{s.protocol}), ""
}

// askServers asks for the servers that a lacks, saying where they were looked
// for.
func (p *accountsPanel) askServers(a accountsapi.Account, tried []accountsapi.Attempt) {
	t := locale.T()
	f := p.k.onlineAccountForm()
	fields := make([]serverField, 0, len(a.Lacking()))
	for _, proto := range a.Lacking() {
		fields = append(fields, f.server(proto))
	}
	f.messages.Note(notFound(without(a)), accountsapi.NotFound(tried))
	p.ask("ask for a server", f, dialogSpec{
		title: t.Get("settings-accounts-server-title"), focus: fields[0].at, apply: t.Get("settings-accounts-save"), applyIcon: symbolic.Check,
	}, func(done func()) {
		next := a
		for _, s := range fields {
			var problem formProblem
			if next, problem = s.on(next, providerOf(a).DAVPath); problem != "" {
				f.refuse(problem)
				return
			}
		}
		p.settle(f, saving(next), done)
	}, p.load)
}

// without are the services that a is used for and has no server for.
func without(a accountsapi.Account) []accountsapi.Service {
	lacking := a.Lacking()
	return slices.DeleteFunc(slices.Clone(a.Services), func(s accountsapi.Service) bool {
		return !slices.ContainsFunc(s.Protocols(), func(p accountsapi.Protocol) bool { return slices.Contains(lacking, p) })
	})
}

func notFound(of []accountsapi.Service) string {
	return locale.T().Get("settings-accounts-not-found", i18n.Str("services", servicesSaid(of)))
}

// usernameOf is what an account is called on its servers.
func usernameOf(a accountsapi.Account) string {
	return cmp.Or(a.Mail.IMAP.Username, a.CalDAV.Username, a.CardDAV.Username, a.Identity.Address)
}

// mailServerFields are those of a mail server that is known.
type mailServerFields struct {
	host, port *widget.Entry
	security   *widget.DropdownOf[accountsapi.Security]
}

func (f *onlineAccountForm) mailServer(p accountsapi.Protocol, s accountsapi.Server) mailServerFields {
	t := locale.T()
	key := "settings-accounts-server-" + string(p)
	sf := mailServerFields{host: f.text(key), port: f.text(key + "-port")}
	sf.port.SetPlaceholder(t.Get("settings-accounts-port-default"))
	sf.host.SetText(s.Host)
	if s.Port != 0 {
		sf.port.SetText(strconv.Itoa(int(s.Port)))
	}
	securities := accountsapi.Securities()
	items := make([]widget.DropdownItem[accountsapi.Security], len(securities))
	for i, sec := range securities {
		items[i] = widget.DropdownItem[accountsapi.Security]{Label: t.Get("settings-accounts-security-" + string(sec)), Value: sec}
	}
	sf.security = widget.NewDropdownOf(widget.TextFace{Font: f.k.face, Px: f.k.textPx()}, items, max(slices.Index(securities, s.Security), 0))
	sf.security.SetAccessibleName(t.Get(key + "-security"))
	f.rows.Append(dialogField(f.k.row(t.Get(key+"-security"), ""), sf.security))
	return sf
}

// on is s where the fields say.
func (sf mailServerFields) on(s accountsapi.Server) (accountsapi.Server, formProblem) {
	s.Host, s.Port, s.Security = trimmed(sf.host), 0, sf.security.Value()
	if s.Host == "" {
		return s, accountNoServer
	}
	if port := trimmed(sf.port); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return s, accountBadPort
		}
		s.Port = uint16(n)
	}
	return s, ""
}

// detailsForm is what an account is called, and where its servers are.
type detailsForm struct {
	*onlineAccountForm
	name, person, address, username *widget.Entry
	imap, smtp                      mailServerFields
	servers                         []serverField
}

func (p *accountsPanel) newDetailsForm(a accountsapi.Account) detailsForm {
	f := detailsForm{onlineAccountForm: p.k.onlineAccountForm()}
	f.name = f.text("settings-accounts-name")
	f.name.SetText(a.Name)
	f.person = f.text("settings-accounts-person")
	f.person.SetText(a.Identity.Name)
	f.address = f.text("settings-accounts-address")
	f.address.SetText(a.Identity.Address)
	f.username = f.text("settings-accounts-username")
	f.username.SetPlaceholder(locale.T().Get("settings-accounts-username-default"))
	if name := usernameOf(a); name != a.Identity.Address {
		f.username.SetText(name)
	}
	if a.Serves(accountsapi.IMAP) || a.Serves(accountsapi.SMTP) {
		f.imap, f.smtp = f.mailServer(accountsapi.IMAP, a.Mail.IMAP), f.mailServer(accountsapi.SMTP, a.Mail.SMTP)
	}
	for _, d := range []struct {
		p  accountsapi.Protocol
		at string
	}{{accountsapi.CalDAV, a.CalDAV.URL}, {accountsapi.CardDAV, a.CardDAV.URL}} {
		if d.at == "" {
			continue
		}
		s := f.server(d.p)
		s.at.SetText(d.at)
		f.servers = append(f.servers, s)
	}
	return f
}

// on is a with what the form holds: everything it has no field for stays.
func (f detailsForm) on(a accountsapi.Account) (accountsapi.Account, formProblem) {
	name, address := trimmed(f.name), trimmed(f.address)
	switch {
	case name == "":
		return a, accountNoName
	case address == "":
		return a, accountNoAddress
	}
	was, is := usernameOf(a), cmp.Or(trimmed(f.username), address)
	var problem formProblem
	if f.imap.host != nil {
		if a.Mail.IMAP, problem = f.imap.on(a.Mail.IMAP); problem != "" {
			return a, problem
		}
		if a.Mail.SMTP, problem = f.smtp.on(a.Mail.SMTP); problem != "" {
			return a, problem
		}
	}
	for _, s := range f.servers {
		next, problem := s.on(a, providerOf(a).DAVPath)
		if problem != "" {
			return a, problem
		}
		next.CalDAV.Username, next.CardDAV.Username = a.CalDAV.Username, a.CardDAV.Username
		a = next
	}
	for _, name := range []*string{&a.Mail.IMAP.Username, &a.Mail.SMTP.Username, &a.CalDAV.Username, &a.CardDAV.Username} {
		if *name == was {
			*name = is
		}
	}
	a.Name, a.Identity.Name, a.Identity.Address = name, trimmed(f.person), address
	return a, ""
}

func (p *accountsPanel) editDetails(a accountsapi.Account) {
	t := locale.T()
	f := p.newDetailsForm(a)
	p.ask("edit an account", f.onlineAccountForm, dialogSpec{
		title: t.Get("settings-accounts-details-title", i18n.Str("name", cmp.Or(a.Name, a.Identity.Address))),
		focus: f.name, apply: t.Get("settings-accounts-save"), applyIcon: symbolic.Check,
	}, func(done func()) {
		next, problem := f.on(a)
		if problem != "" {
			f.refuse(problem)
			return
		}
		p.settle(f.onlineAccountForm, saving(next), done)
	}, nil)
}
