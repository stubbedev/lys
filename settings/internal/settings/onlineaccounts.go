package settings

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/settingspage"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	onlineAccountsID = "accounts"
	// retellAccounts is how often how long ago the accounts were synced is
	// told anew.
	retellAccounts = time.Minute
)

// errNoAccounts is work asked for before lys-accounts was reached.
var errNoAccounts = errors.New("lys-accounts was not reached")

// accountsControl is what the page asks of lys-accounts.
type accountsControl interface {
	Accounts(ctx context.Context) ([]accountsapi.Account, error)
	Status(ctx context.Context) ([]accountsapi.Status, error)
	Changes(ctx context.Context) (ticks <-chan struct{}, stop func() error, err error)
	Discover(ctx context.Context, address string) (accountsapi.Found, error)
	Save(ctx context.Context, a accountsapi.Account, password []byte) error
	Remove(ctx context.Context, id accountsapi.ID) error
	SetPassword(ctx context.Context, id accountsapi.ID, own accountsapi.Service, password []byte) error
	SignIn(ctx context.Context, id accountsapi.ID) (string, error)
	Sync(ctx context.Context, id accountsapi.ID) error
	OAuthClients(ctx context.Context) ([]accountsapi.OAuthClient, error)
	SetOAuthClient(ctx context.Context, provider, id, secret string) error
	Close() error
}

type accountsConnection struct {
	accountsapi.Client
	conn *dbus.Conn
}

func (c accountsConnection) Close() error { return c.conn.Close() }

func openOnlineAccounts() (accountsControl, error) {
	conn, err := dbusx.DialSession(context.Background(), dbusx.AnswerTimeout)
	if err != nil {
		return nil, fmt.Errorf("connect to the session bus: %w", err)
	}
	return accountsConnection{accountsapi.NewClient(conn), conn}, nil
}

func onlineAccountsPage(*config.Config) pageSpec {
	const section = "settings-section-accounts"
	return pageSpec{
		id: onlineAccountsID, navKey: "settings-nav-accounts", icon: symbolic.Users,
		header: "settings-page-accounts",
		footer: func(k *kit) widget.Widget { return newAccountsPanel(k).widget() },
		panel: []panelSetting{
			{settingspage.AccountsPath, "settings-section-accounts", section},
			{"accounts.add", "settings-accounts-add", section},
			{"accounts.services", "settings-accounts-services", section},
			{"accounts.sync", "settings-accounts-sync", section},
			{"accounts.sign-in", "settings-accounts-sign-in", section},
			{"accounts.password", "settings-accounts-password", section},
			{"accounts.details", "settings-accounts-details", section},
			{"accounts.remove", "settings-accounts-remove", section},
		},
	}
}

// accountsPanel is every account of the user, each a row that opens to what the
// account is used for and to what can be done with it.
type accountsPanel struct {
	onBox
	k        *kit
	ctl      accountsControl
	unfollow func() error
	rows     *widget.ItemGroup
	state    *cardState
	add      *insetRow
	outcome  *inlineState
	cards    []*accountCard
	all      []accountsapi.Account
	shown    bool
	closed   bool
	// opening is the account whose row opens once it is listed.
	opening   accountsapi.ID
	stopClock func() bool
}

func newAccountsPanel(k *kit) *accountsPanel {
	p := &accountsPanel{k: k, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState()}
	p.root = rootBox{sectionStack(), owned{p}}
	p.root.AddClass("online-accounts")
	p.add = newInsetAction(k.listAddButton("settings-accounts-add", func() { p.beginAdding() }))
	p.root.Append(p.outcome.widget(), false)
	p.root.Append(newSection(k, "settings-section-accounts", p.rows), false)
	p.state.Loading(locale.T().Get("settings-accounts-reading"))
	p.layRows()
	p.open()
	return p
}

type accountsOpen struct {
	ctl      accountsControl
	ticks    <-chan struct{}
	unfollow func() error
	err      error
}

func (o accountsOpen) close() error {
	var err error
	if o.unfollow != nil {
		err = o.unfollow()
	}
	if o.ctl != nil {
		err = errors.Join(err, o.ctl.Close())
	}
	return err
}

func (p *accountsPanel) open() {
	asyncAlways(p.k, func() accountsOpen {
		ctl, err := p.k.onlineAccounts()
		if err != nil {
			return accountsOpen{err: err}
		}
		ticks, stop, err := ctl.Changes(context.Background())
		o := accountsOpen{ctl: ctl, ticks: ticks, unfollow: stop, err: err}
		if err != nil {
			o.err = errors.Join(err, o.close())
		}
		return o
	}, func(o accountsOpen) {
		if o.err != nil {
			p.show(accountsRead{err: o.err})
			return
		}
		p.ctl, p.unfollow = o.ctl, o.unfollow
		if p.closed {
			p.close()
			return
		}
		followTicks(p.k, o.ticks, p.load)
		p.load()
		p.retellLater()
	})
}

func (p *accountsPanel) close() {
	p.closed = true
	if p.stopClock != nil {
		p.stopClock()
	}
	ctl, unfollow := p.ctl, p.unfollow
	p.ctl, p.unfollow = nil, nil
	if ctl == nil {
		return
	}
	if err := (accountsOpen{ctl: ctl, unfollow: unfollow}).close(); err != nil {
		log.Printf("settings: stop following the accounts: %v", err)
	}
}

func (p *accountsPanel) retellLater() {
	p.stopClock = p.k.clock.AfterFunc(retellAccounts, func() {
		p.k.invoke(func() {
			if p.closed {
				return
			}
			for _, c := range p.cards {
				c.tell()
			}
			p.retellLater()
		})
	})
}

type accountsRead struct {
	all    []accountsapi.Account
	status []accountsapi.Status
	err    error
}

func (p *accountsPanel) load() {
	if p.closed {
		return
	}
	ctl := p.ctl
	async(p.k, func() accountsRead {
		r, err := callWithin(dbusx.AnswerTimeout, func(ctx context.Context) (accountsRead, error) {
			all, err := ctl.Accounts(ctx)
			if err != nil {
				return accountsRead{}, err
			}
			status, err := ctl.Status(ctx)
			return accountsRead{all: all, status: status}, err
		})
		r.err = err
		return r
	}, p.show)
}

func (p *accountsPanel) show(r accountsRead) {
	t := locale.T()
	if r.err != nil {
		retry := p.load
		if p.ctl == nil {
			retry = p.open
		}
		p.all, p.cards = nil, nil
		p.state.Error(t.Get("settings-accounts-unread"), r.err, retry)
		p.layRows()
		return
	}
	if len(r.all) == 0 {
		p.state.Empty(symbolic.Users, t.Get("settings-accounts-none"))
	} else {
		p.state.Clear()
	}
	former := p.cards
	p.all, p.cards = r.all, make([]*accountCard, len(r.all))
	for i, a := range r.all {
		at := slices.IndexFunc(former, func(c *accountCard) bool { return c.account.ID == a.ID })
		if at >= 0 {
			p.cards[i] = former[at]
		} else {
			p.cards[i] = p.newCard(a)
		}
		p.cards[i].show(a, r.status)
	}
	if !p.shown {
		p.shown = true
		if at := slices.IndexFunc(p.cards, func(c *accountCard) bool { return c.signedOut() }); at >= 0 {
			p.cards[at].fold.setOpen(true)
		}
	}
	if at := slices.IndexFunc(p.cards, func(c *accountCard) bool { return c.account.ID == p.opening }); at >= 0 {
		p.opening = ""
		p.cards[at].fold.setOpen(true)
	}
	if former == nil || !slices.Equal(former, p.cards) {
		p.layRows()
	}
}

func (p *accountsPanel) layRows() {
	p.rows.Clear()
	p.rows.Append(p.state.widget())
	for _, c := range p.cards {
		p.rows.Append(c.root)
	}
	p.rows.Append(p.add.widget())
	p.add.root.SetVisible(!p.state.kind.failed() && !p.state.kind.loading())
}

// act does work with the accounts, then done with what came of it.
func (p *accountsPanel) act(work func(context.Context, accountsControl) error, done func(error)) {
	ctl := p.ctl
	async(p.k, func() error {
		if ctl == nil {
			return errNoAccounts
		}
		return doWithin(dbusx.AnswerTimeout, func(ctx context.Context) error { return work(ctx, ctl) })
	}, done)
}

// do is act for what only has to be said when it fails, as the message key.
func (p *accountsPanel) do(key string, work func(context.Context, accountsControl) error) {
	p.act(work, func(err error) {
		p.outcome.Result(locale.T().Get(key), err)
		p.load()
	})
}

// signIn opens the page an account is signed in on, asking first for the client
// it is done through when there is none.
func (p *accountsPanel) signIn(a accountsapi.Account) {
	ctl := p.ctl
	async(p.k, func() error {
		page, err := callWithin(dbusx.AnswerTimeout, func(ctx context.Context) (string, error) { return ctl.SignIn(ctx, a.ID) })
		if err != nil {
			return err
		}
		return p.k.openURI(page)
	}, func(err error) {
		if errors.Is(err, accountsapi.ErrNoClient) {
			p.outcome.Clear()
			p.askClient(a)
			return
		}
		p.outcome.Result(locale.T().Get("settings-accounts-sign-in-failed"), err)
	})
}

// providerOf is the provider of an account, the zero one for servers of its own.
func providerOf(a accountsapi.Account) provider.Provider {
	p, _ := provider.Known.Lookup(a.Provider)
	return p
}

// accountCard is an account's row, and what shows under it once it opens.
type accountCard struct {
	onBox
	p        *accountsPanel
	account  accountsapi.Account
	status   []accountsapi.Status
	head     *settingRow
	logo     *widget.Icon
	warning  *widget.Icon
	synced   *widget.Label
	refresh  *widget.Button
	fold     *disclosure
	services []*serviceRow
	access   *settingRow
}

// rowSaying is what the problem line of a row says, so that saying it again leaves
// open what the user opened.
type rowSaying struct{ summary, detail string }

// serviceRow is a service of an account with its switch.
type serviceRow struct {
	service accountsapi.Service
	row     *settingRow
	on      *widget.Switch
	// problem is what is wrong with the service, as wide as the row.
	problem *inlineState
	said    rowSaying
	// looking is set while its server is looked for, which no news of the
	// accounts undoes.
	looking bool
}

func (p *accountsPanel) newCard(a accountsapi.Account) *accountCard {
	t := locale.T()
	k := p.k
	c := &accountCard{p: p, account: a}
	c.root = rootBox{widget.NewBox(widget.Column, 0, 0), owned{c}}
	c.head = k.row("", "")
	c.logo, c.warning = k.icon(accountLogo(a)), k.icon(symbolic.Failed, css.Error)
	c.head.SetMedia(c.logo, widget.MediaTile)
	c.head.AddTitleSuffix(c.warning)
	c.synced = k.label("", css.Caption, css.DimLabel)
	c.refresh = k.iconButton(symbolic.RefreshCw, "settings-accounts-sync-now", c.sync)
	c.head.withActions(c.synced, c.refresh)
	parts := widget.NewBox(widget.Column, 0, 0)
	parts.AddClass("online-account-parts")
	part := func(icon string, row *settingRow) *settingRow {
		row.SetMedia(k.icon(icon), widget.MediaTile)
		parts.Append(row, false)
		return row
	}
	for _, s := range accountsapi.Services() {
		w := &serviceRow{service: s, on: widget.NewSwitch(false), problem: k.inlineState()}
		w.problem.root.AddClass("online-account-problem")
		w.row = part(serviceIcon(s), k.row(serviceName(s), "").withControl(w.on))
		w.row.AddBelow(w.problem.widget())
		c.services = append(c.services, w)
	}
	if providerOf(a).OAuth != nil {
		c.access = part(symbolic.KeyRound, k.keyRow("settings-accounts-sign-in").withControl(
			k.iconTextButton(symbolic.Open, t.Get("settings-accounts-sign-in-again"), func() { p.signIn(c.account) })))
	} else {
		c.access = part(symbolic.KeyRound, k.keyRow("settings-accounts-password").withControl(
			k.iconTextButton(symbolic.Pencil, t.Get("settings-accounts-password-change"), func() { p.askPassword(c.account) })))
	}
	const details = "settings-accounts-details"
	part(symbolic.Server, k.chevronRow(t.Get(details), description(details), "settings-row-open", func() { p.editDetails(c.account) }))
	remove := part(symbolic.Delete, k.row(t.Get("settings-accounts-remove"), ""))
	remove.AddClass("online-account-remove")
	remove.opens(c.askRemove)
	c.root.Append(c.head, false)
	c.root.Append(parts, false)
	c.fold = k.rowDisclosure(c.head, false, parts.SetVisible)
	return c
}

func (c *accountCard) of(s accountsapi.Service) accountsapi.Status {
	st, _ := accountsapi.StatusOf(c.status, c.account.ID, s)
	return st
}

func (c *accountCard) having(is func(accountsapi.Status) bool) []accountsapi.Service {
	return slices.DeleteFunc(slices.Clone(c.account.Services), func(s accountsapi.Service) bool { return !is(c.of(s)) })
}

func signedOut(st accountsapi.Status) bool { return st.State == accountsapi.StateSignIn }

func failing(st accountsapi.Status) bool {
	return st.State == accountsapi.StateOffline && st.Error != ""
}

func (c *accountCard) signedOut() bool { return len(c.having(signedOut)) > 0 }

// show has the card be of a, whose services do as status says.
func (c *accountCard) show(a accountsapi.Account, status []accountsapi.Status) {
	c.account, c.status = a, status
	name := cmp.Or(a.Name, a.Identity.Address)
	c.head.SetTitle(name)
	c.logo.SetThemeName(accountLogo(a))
	var says []string
	if a.Identity.Address != name {
		says = append(says, a.Identity.Address)
	}
	c.head.SetDescription(i18n.Detail(append(says, accountPlace(a))...))
	for _, w := range c.services {
		if w.looking {
			continue
		}
		w.on.OnChanged = nil
		w.on.SetOn(a.Uses(w.service))
		w.on.SetEnabled(true)
		w.on.SetAccessibleName(i18n.Detail(name, serviceName(w.service)))
		w.on.OnChanged = func(on bool) { c.turn(w, on) }
	}
	c.tell()
}

// tell says how the account does, as of now: what is wrong where it hits, and
// at the head only that something is.
func (c *accountCard) tell() {
	t, now := locale.T(), c.p.k.clock.Now()
	var wrong []string
	refused := false
	for _, w := range c.services {
		if w.looking {
			continue
		}
		st := c.of(w.service)
		says, view := serviceState(st, now), stateView{}
		switch {
		case !c.account.Uses(w.service):
			says = t.Get("settings-accounts-service-off")
			if !c.reaches(w.service) {
				says = t.Get("settings-accounts-needs-server")
			}
		case signedOut(st) && refused:
			says = t.Get("settings-accounts-waits")
		case signedOut(st):
			refused = true
			says, view = "", c.refusal(st.Error)
			wrong = append(wrong, view.summary)
		case failing(st):
			view = failure(t.Get("settings-accounts-service-failed"), st.Error, nil)
			wrong = append(wrong, i18n.Detail(serviceName(w.service), view.summary))
		}
		w.row.SetDescription(says)
		w.say(view)
	}
	c.access.SetVisible(!refused)
	c.warning.SetVisible(len(wrong) > 0)
	c.warning.SetTooltip(strings.Join(wrong, "\n"))
	c.warning.SetAccessibleName(strings.Join(wrong, "\n"))
	c.tellSynced(now)
}

// tellSynced says when all of the account was last synced, as its service that
// is the furthest behind was.
func (c *accountCard) tellSynced(now time.Time) {
	t := locale.T()
	syncing := len(c.having(func(st accountsapi.Status) bool { return st.State == accountsapi.StateSyncing })) > 0
	says := t.Get("settings-accounts-syncing")
	if !syncing {
		var oldest int64
		for _, s := range c.having(func(st accountsapi.Status) bool { return st.Synced != 0 }) {
			if at := c.of(s).Synced; oldest == 0 || at < oldest {
				oldest = at
			}
		}
		says = syncedAgo(oldest, now)
	}
	used := len(c.account.Services) > 0
	c.synced.SetText(says)
	c.synced.SetVisible(used)
	c.refresh.SetVisible(used)
	c.refresh.SetEnabled(!syncing)
	c.refresh.SetTooltip(i18n.Detail(t.Get("settings-accounts-sync-now"), says))
}

// reaches reports whether the account has where to sync s with.
func (c *accountCard) reaches(s accountsapi.Service) bool {
	return providerOf(c.account).Offers(s) || !slices.ContainsFunc(s.Protocols(), func(p accountsapi.Protocol) bool { return !c.account.Serves(p) })
}

func failure(summary, detail string, act *stateAction) stateView {
	return stateView{kind: stateError, icon: symbolic.Failed, summary: summary, detail: errors.New(detail), act: act}
}

// refusal is that the server lets the account in no more, for reason, with what
// mends it.
func (c *accountCard) refusal(reason string) stateView {
	t := locale.T()
	if p := providerOf(c.account); p.OAuth != nil {
		return failure(t.Get("settings-accounts-signed-out", i18n.Str("provider", p.Title)), reason,
			&stateAction{symbolic.Open, t.Get("settings-accounts-sign-in-now"), func() { c.p.signIn(c.account) }})
	}
	return failure(t.Get("settings-accounts-password-refused"), reason,
		&stateAction{symbolic.Pencil, t.Get("settings-accounts-password-change"), func() { c.p.askPassword(c.account) }})
}

func (w *serviceRow) say(v stateView) {
	says := rowSaying{v.summary, errText(v.detail)}
	if w.said == says {
		return
	}
	w.said = says
	w.problem.show(v)
}

func (c *accountCard) sync() {
	id := c.account.ID
	c.p.do("settings-accounts-sync-failed", func(ctx context.Context, ctl accountsControl) error { return ctl.Sync(ctx, id) })
}

// turn uses the account for a service, or no more. One it has no server for is
// looked for, and asked for when it is not found.
func (c *accountCard) turn(w *serviceRow, on bool) {
	p := c.p
	next := c.account.Turned(w.service, on)
	w.on.SetEnabled(false)
	if !on || providerOf(next).Offers(w.service) || len(next.Lacking()) == 0 {
		p.do("settings-accounts-save-failed", saving(next))
		return
	}
	if providerOf(next).DAVPath != "" {
		next = sharedDAV(next)
		if len(next.Lacking()) == 0 {
			p.do("settings-accounts-save-failed", saving(next))
			return
		}
	}
	w.looking = true
	w.row.SetDescription(locale.T().Get("settings-accounts-looking"))
	p.find(next.Identity.Address, func(found accountsapi.Found, err error) {
		w.looking = false
		if err != nil {
			p.outcome.Error(locale.T().Get("settings-accounts-not-looked"), err, nil)
			p.load()
			return
		}
		lacking := next.Lacking()
		next = next.Served(found, lacking)
		if len(next.Lacking()) == 0 {
			p.do("settings-accounts-save-failed", saving(next))
			return
		}
		p.askServers(next, found.Tried)
	})
}

// sharedDAV is an account with one server for its calendars and its contacts,
// which is where the one is that is known.
func sharedDAV(a accountsapi.Account) accountsapi.Account {
	a.CalDAV, a.CardDAV = cmp.Or(a.CalDAV, a.CardDAV), cmp.Or(a.CardDAV, a.CalDAV)
	return a
}

func saving(a accountsapi.Account) func(context.Context, accountsControl) error {
	return func(ctx context.Context, ctl accountsControl) error { return ctl.Save(ctx, a, nil) }
}

func (p *accountsPanel) find(address string, done func(accountsapi.Found, error)) {
	var found accountsapi.Found
	p.act(func(ctx context.Context, ctl accountsControl) error {
		var err error
		found, err = ctl.Discover(ctx, address)
		return err
	}, func(err error) { done(found, err) })
}

// askRemove says what goes with the account and what stays before it is removed.
func (c *accountCard) askRemove() {
	a := c.account
	key := "settings-accounts-remove-password"
	if providerOf(a).OAuth != nil {
		key = "settings-accounts-remove-signed-in"
	}
	question := confirmSpec(key, func() {
		c.p.do("settings-accounts-remove-failed", func(ctx context.Context, ctl accountsControl) error { return ctl.Remove(ctx, a.ID) })
	}, i18n.Str("name", cmp.Or(a.Name, a.Identity.Address)), i18n.Str("services", servicesSaid(a.Services)), i18n.Str("place", accountPlace(a)))
	question.actions[0].icon = symbolic.Delete
	_, err := c.p.k.openDialog("remove an account", question)
	c.p.outcome.Result(locale.T().Get("settings-accounts-remove-failed"), err)
}
