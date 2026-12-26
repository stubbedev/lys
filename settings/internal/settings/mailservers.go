package settings

import (
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/mail/account"
	"github.com/stubbedev/lys/mail/oauth"
	"github.com/stubbedev/lys/mail/security"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	mailServersKey  = "settings-mail-servers"
	mailServersPath = "modules.mail.accounts"
	mailIcon        = symbolic.Mail
)

func mailServersRow() rowSpec {
	return field(mailServersPath, withKey(mailServersKey), func(r *rowSpec) {
		r.fullWidth, r.action = true, true
		r.editor = func(k *kit, _ valuePlace, _ config.FieldMeta) control { return newMailServers(k) }
	})
}

type mailServers struct {
	onBox
	k       *kit
	rows    *widget.ItemGroup
	state   *cardState
	add     *widget.Button
	outcome *inlineState
	cfg     account.Config
	busy    bool
}

type mailRead struct {
	cfg account.Config
	err error
}

func newMailServers(k *kit) *mailServers {
	s := &mailServers{k: k, rows: widget.NewItemGroup(), state: k.cardState(), outcome: k.inlineState()}
	s.root = rootBox{gapBox(widget.Column), owned{s}}
	s.root.AddClass("mail-servers")
	s.add = k.listAddButton("settings-mail-servers-add", func() { s.openForm(nil) })
	s.root.Append(s.rows, false)
	s.root.Append(s.outcome.widget(), false)
	s.root.AppendAligned(s.add, false, widget.AlignStart)
	s.load()
	return s
}

func (s *mailServers) refresh() {}

func withMail[T any](k *kit, use func(mailControl) (T, error)) (T, error) {
	var zero T
	ctl, closeControl, err := k.mailAccounts()
	if err != nil {
		return zero, err
	}
	defer closeControl()
	return use(ctl)
}

func (s *mailServers) load() {
	s.rows.Clear()
	s.rows.Append(s.state.widget())
	s.state.Loading(locale.T().Get("settings-mail-servers-reading"))
	s.add.SetEnabled(false)
	async(s.k, func() mailRead {
		cfg, err := withMail(s.k, func(c mailControl) (account.Config, error) { return c.read() })
		return mailRead{cfg, err}
	}, s.show)
}

func (s *mailServers) show(r mailRead) {
	t := locale.T()
	s.rows.Clear()
	if r.err != nil {
		s.rows.Append(s.state.widget())
		s.state.Error(t.Get("settings-mail-servers-unread"), r.err, s.load)
		return
	}
	s.cfg = r.cfg
	s.add.SetEnabled(true)
	if len(r.cfg.Accounts) == 0 {
		s.rows.Append(s.state.widget())
		s.state.Empty(mailIcon, t.Get("settings-mail-servers-empty"))
		return
	}
	for _, a := range r.cfg.Accounts {
		s.rows.Append(s.accountRow(a))
	}
}

func (s *mailServers) accountRow(a account.Account) *settingRow {
	row := s.k.row(a.Name, a.Identity.Address)
	row.AddClass("mail-server")
	row.SetMedia(s.k.icon(mailIcon), widget.MediaTile)
	if a.OAuth != nil {
		row.withActions(s.k.secondaryButton(locale.T().Get("settings-mail-server-sign-in"), func() { s.signIn(a.ID) }))
	}
	row.withActions(s.k.iconButton(symbolic.Pencil, "settings-mail-servers-edit", func() { s.openForm(&a) }))
	row.withControl(s.k.removeButton("settings-mail-servers-remove", func() { s.askRemove(a) }))
	return row
}

func (s *mailServers) askRemove(a account.Account) {
	err := s.k.confirm("remove a mail account", "settings-mail-server-remove", func() { s.remove(a.ID) }, i18n.Str("name", a.Name))
	if err != nil {
		s.outcome.Error(locale.T().Get("settings-mail-server-remove-failed"), err, nil)
	}
}

func (s *mailServers) remove(id account.ID) {
	if s.busy {
		return
	}
	s.busy = true
	cfg := s.cfg
	async(s.k, func() error {
		_, err := withMail(s.k, func(c mailControl) (struct{}, error) {
			ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
			defer cancel()
			return struct{}{}, c.remove(ctx, cfg, id)
		})
		return err
	}, func(err error) {
		s.busy = false
		if err != nil {
			s.outcome.Error(locale.T().Get("settings-mail-server-remove-failed"), err, nil)
			return
		}
		s.outcome.Clear()
		s.load()
	})
}

func (s *mailServers) signIn(id account.ID) {
	if s.busy {
		return
	}
	s.busy = true
	async(s.k, func() error {
		link, err := withMail(s.k, func(c mailControl) (string, error) {
			ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
			defer cancel()
			return c.signIn(ctx, id)
		})
		if err != nil {
			return err
		}
		return s.k.openURI(link)
	}, func(err error) {
		s.busy = false
		if err != nil {
			s.outcome.Error(locale.T().Get("settings-mail-server-sign-in-failed"), err, nil)
			return
		}
		s.outcome.Clear()
	})
}

type mailServerFields struct {
	host, port *widget.Entry
	security   *widget.DropdownOf[security.Security]
}

type mailServerForm struct {
	onBox
	name, identityName, address, username, password *widget.Entry
	auth                                            *widget.DropdownOf[string]
	imap, smtp                                      mailServerFields
	messages                                        *inlineState
	editing                                         *account.Account
	busy                                            bool
}

func (s *mailServers) newForm(editing *account.Account) *mailServerForm {
	t := locale.T()
	k := s.k
	f := &mailServerForm{editing: editing}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	f.root.AddClass("mail-server-form")
	rows := widget.NewItemGroup()
	text := func(key string) *widget.Entry {
		e := k.entry()
		e.SetAccessibleName(t.Get(key))
		rows.Append(dialogField(k.row(t.Get(key), ""), e))
		return e
	}
	server := func(prefix string) mailServerFields {
		var sf mailServerFields
		sf.host = text(prefix + "-host")
		sf.port = text(prefix + "-port")
		sf.port.SetPlaceholder(t.Get("settings-mail-server-port-default"))
		securities := security.Securities()
		items := make([]widget.DropdownItem[security.Security], len(securities))
		for i, sec := range securities {
			items[i] = widget.DropdownItem[security.Security]{Label: t.Get("settings-mail-server-security-" + string(sec)), Value: sec}
		}
		sf.security = widget.NewDropdownOf(widget.TextFace{Font: k.face, Px: k.textPx()}, items, 0)
		sf.security.SetAccessibleName(t.Get(prefix + "-security"))
		rows.Append(dialogField(k.row(t.Get(prefix+"-security"), ""), sf.security))
		return sf
	}
	f.name = text("settings-mail-server-name")
	f.identityName = text("settings-mail-server-identity-name")
	f.address = text("settings-mail-server-address")
	auths := []widget.DropdownItem[string]{{Label: t.Get("settings-mail-server-password"), Value: ""}}
	for _, p := range oauth.All() {
		auths = append(auths, widget.DropdownItem[string]{Label: p.Title, Value: p.Name})
	}
	f.auth = widget.NewDropdownOf(widget.TextFace{Font: k.face, Px: k.textPx()}, auths, 0)
	f.auth.SetAccessibleName(t.Get("settings-mail-server-auth"))
	rows.Append(dialogField(k.row(t.Get("settings-mail-server-auth"), ""), f.auth))
	f.imap = server("settings-mail-server-imap")
	f.smtp = server("settings-mail-server-smtp")
	f.username = text("settings-mail-server-username")
	f.username.SetPlaceholder(t.Get("settings-mail-server-username-default"))
	f.password = k.passwordEntry("settings-mail-server-password")
	rows.Append(dialogField(k.row(t.Get("settings-mail-server-password"), ""), f.password).withTrailing(k.revealButton(f.password)))
	f.root.Append(rows, false)
	f.messages = k.inlineState()
	f.root.Append(f.messages.widget(), false)
	if editing != nil {
		f.fill(*editing)
	}
	return f
}

func (sf mailServerFields) fill(s account.Server) {
	sf.host.SetText(s.Host)
	if s.Port != 0 {
		sf.port.SetText(strconv.Itoa(int(s.Port)))
	}
	for i, sec := range security.Securities() {
		if sec == s.Security {
			sf.security.SetSelected(i)
		}
	}
}

func (f *mailServerForm) fill(a account.Account) {
	if a.OAuth != nil {
		f.auth.SetSelected(1 + slices.IndexFunc(oauth.All(), func(p oauth.Provider) bool { return p.Name == a.OAuth.Provider.Name }))
	}
	f.name.SetText(a.Name)
	f.identityName.SetText(a.Identity.Name)
	f.address.SetText(a.Identity.Address)
	f.imap.fill(a.IMAP)
	f.smtp.fill(a.SMTP)
	if a.IMAP.Username != a.Identity.Address {
		f.username.SetText(a.IMAP.Username)
	}
	f.password.SetPlaceholder(locale.T().Get("settings-mail-server-password-kept"))
}

func (sf mailServerFields) input() mailServerInput {
	return mailServerInput{host: sf.host.Text(), port: sf.port.Text(), security: sf.security.Value()}
}

func (f *mailServerForm) input() mailAccountInput {
	in := mailAccountInput{
		name: f.name.Text(), identityName: f.identityName.Text(), address: f.address.Text(), username: f.username.Text(),
		provider: f.auth.Value(), imap: f.imap.input(), smtp: f.smtp.input(),
	}
	if in.provider == "" {
		in.password = []byte(f.password.Text())
	}
	return in
}

func (f *mailServerForm) forgetPassword() { f.password.SetText("") }

func (s *mailServers) openForm(editing *account.Account) {
	t := locale.T()
	f := s.newForm(editing)
	title := t.Get("settings-mail-server-add-title")
	if editing != nil {
		title = t.Get("settings-mail-server-edit-title", i18n.Str("name", editing.Name))
	}
	_, err := s.k.openDialog("set up a mail account", dialogSpec{
		title:    title,
		width:    passwordDialogWidth,
		content:  f.widget(),
		focus:    f.name,
		apply:    t.Get("settings-mail-server-save"),
		submit:   func(closeDialog func()) { s.submit(f, closeDialog) },
		onClosed: f.forgetPassword,
	})
	if err != nil {
		s.outcome.Error(t.Get("settings-mail-server-save-failed"), err, nil)
	}
}

func (s *mailServers) submit(f *mailServerForm, done func()) {
	if f.busy {
		return
	}
	in := f.input()
	var (
		cfg     account.Config
		id      account.ID
		problem formProblem
	)
	if f.editing == nil {
		cfg, id, problem = addMailAccount(s.cfg, in)
	} else {
		id = f.editing.ID
		cfg, problem = editMailAccount(s.cfg, id, in)
	}
	if problem != "" {
		clear(in.password)
		f.messages.Error(problem.text(), nil, nil)
		return
	}
	f.busy = true
	async(s.k, func() error {
		defer clear(in.password)
		_, err := withMail(s.k, func(c mailControl) (struct{}, error) {
			ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
			defer cancel()
			return struct{}{}, c.save(ctx, cfg, id, in.password)
		})
		return err
	}, func(err error) {
		f.busy = false
		if err != nil {
			f.messages.Error(locale.T().Get("settings-mail-server-save-failed"), err, nil)
			return
		}
		f.messages.Clear()
		f.forgetPassword()
		s.load()
		done()
	})
}

var mailFolderChips = nameChipsSpec{
	offered: func(k *kit) func() offeredNames {
		return func() offeredNames {
			names, err := withMail(k, func(c mailControl) ([]string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
				defer cancel()
				return c.folders(ctx)
			})
			return offeredNames{names: names, err: err}
		}
	},
	placeholder: "settings-mail-folder-placeholder",
	addKey:      "settings-mail-folder-add",
	problem:     mailFolderProblem,
}

func mailFolderProblem(name string, listed []string) string {
	switch {
	case name == "":
		return "settings-folder-name-empty"
	case slices.Contains(listed, name):
		return "settings-mail-folder-listed"
	}
	return ""
}
