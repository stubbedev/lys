package config

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/mail/mailapi"
)

// MailProvider is part of the mail module's configuration.
//
// Mail provider, used to pick a default brand icon for an account.
type MailProvider string

// MailProvider values.
const (
	// Generic mailbox; uses the plain mail glyph.
	MailProviderGeneric MailProvider = "generic"
	// Gmail.
	MailProviderGmail MailProvider = "gmail"
	// Microsoft Outlook.
	MailProviderOutlook MailProvider = "outlook"
	// Apple iCloud Mail.
	MailProviderIcloud MailProvider = "icloud"
	// Proton Mail.
	MailProviderProton MailProvider = "proton"
	// Fastmail.
	MailProviderFastmail MailProvider = "fastmail"
	// Yahoo Mail.
	MailProviderYahoo MailProvider = "yahoo"
)

func (MailProvider) variants() []string {
	return names(MailProviderGeneric, MailProviderGmail, MailProviderOutlook, MailProviderIcloud, MailProviderProton, MailProviderFastmail, MailProviderYahoo)
}

// MailAccount is part of the mail module's configuration.
//
// One lys-mail account the mail module counts, by the id lys-mail's
// accounts file gives it.
//
// The dropdown shows each account under the name lys-mail has for it, with
// the unread messages of its folders; the bar shows their sum.
//
// ## Example
//
// ```yaml
// modules: {mail: {accounts: [{id: work, folders: [INBOX, Lists], provider: gmail}]}}
// ```
type MailAccount struct {
	// The account's id in lys-mail's accounts file.
	ID string `cfg:"id,required"`
	// Folders whose unread messages are counted.
	Folders []string `cfg:"folders,default"`
	// Provider, selecting the default brand icon.
	Provider MailProvider `cfg:"provider,default"`
	// Optional icon override. Empty uses the provider's default icon.
	Icon *string `cfg:"icon,default"`
}

// DefaultsMailAccount returns the schema defaults.
func DefaultsMailAccount() MailAccount {
	return MailAccount{
		Folders:  []string{mailapi.Inbox},
		Provider: MailProviderGeneric,
	}
}

// MailConfig configures the mail module.
//
// Unread mail count, read from lys-mail.
//
// Counts the unread messages lys-mail holds and follows its signals, so
// the count changes as mail arrives or is read. Hidden while the count is
// zero when `hide-when-zero` is set.
type MailConfig struct {
	// Format string for the label.
	//
	// ## Examples
	//
	// - `"{{ count }}"` - "3"
	Format string `cfg:"format"`
	// The lys-mail accounts counted, each with its folders and icon, in the
	// order the dropdown lists them. Empty counts the INBOX of every account
	// lys-mail serves, under the module icon.
	Accounts []MailAccount `cfg:"accounts"`
	// Hide the module entirely while the count is zero.
	HideWhenZero bool `cfg:"hide-when-zero"`
	// Fire a desktop notification when the unread count
	// rises — i.e. new mail arrives in a counted folder. One notification per
	// newly-arrived message (capped per burst), showing its sender and
	// subject, with its account's icon. Clicking it opens the message in
	// lys-mail; its actions mark it read or archive it.
	Notify bool `cfg:"notify"`
	// Notification summary when new mail arrives.
	NotifySummary string `cfg:"notify-summary"`
	// Notification body when new mail arrives.
	NotifyBody string `cfg:"notify-body"`
	// Mark an unread message read when Quick Look shows it. Off, a message
	// peeked at in Quick Look stays unread, since peeking is not reading it
	// in lys-mail.
	QuickLookMarksRead bool `cfg:"quick-look-marks-read"`
	// Module icon.
	IconName string `cfg:"icon-name"`
	// Display border around button.
	BorderShow bool `cfg:"border-show"`
	// Border color token.
	BorderColor ColorValue `cfg:"border-color"`
	// Display module icon.
	IconShow bool `cfg:"icon-show"`
	// Show the module's state in a tooltip on hover.
	Tooltip bool `cfg:"tooltip"`
	// Icon foreground color. Auto selects based on variant for contrast.
	IconColor ColorValue `cfg:"icon-color"`
	// Icon container background color token.
	IconBgColor ColorValue `cfg:"icon-bg-color"`
	// Display label.
	LabelShow bool `cfg:"label-show"`
	// Label text color token.
	LabelColor ColorValue `cfg:"label-color"`
	// Max label characters before truncation with ellipsis. Set to 0 to disable.
	LabelMaxLength uint32 `cfg:"label-max-length"`
	// Button background color token.
	ButtonBgColor ColorValue `cfg:"button-bg-color"`
	// Action on left click. Defaults to opening the per-account dropdown; set
	// to empty for no action, or a shell command (e.g. your mail client).
	LeftClick ClickAction `cfg:"left-click"`
	// Action on right click.
	RightClick ClickAction `cfg:"right-click"`
	// Action on middle click.
	MiddleClick ClickAction `cfg:"middle-click"`
	// Action on scroll up.
	ScrollUp ClickAction `cfg:"scroll-up"`
	// Action on scroll down.
	ScrollDown ClickAction `cfg:"scroll-down"`
}

// DefaultsMail returns the schema defaults.
func DefaultsMail() MailConfig {
	return MailConfig{
		Format:             "{{ count }}",
		Accounts:           []MailAccount{},
		HideWhenZero:       true,
		Notify:             false,
		NotifySummary:      "{{ sender }}",
		NotifyBody:         "{{ subject }}",
		QuickLookMarksRead: false,
		IconName:           symbolic.Mail,
		BorderShow:         false,
		BorderColor:        TokenBlue.Color(),
		IconShow:           true,
		Tooltip:            true,
		IconColor:          ColorValue{Kind: ColorAuto},
		IconBgColor:        TokenBgSurfaceElevated.Color(),
		LabelShow:          true,
		LabelColor:         ColorValue{Kind: ColorAuto},
		LabelMaxLength:     0,
		ButtonBgColor:      TokenBgSurfaceElevated.Color(),
		LeftClick:          OpenDropdown(DropdownMail),
		RightClick:         ClickAction{},
		MiddleClick:        ClickAction{},
		ScrollUp:           ClickAction{},
		ScrollDown:         ClickAction{},
	}
}

// Clicks returns the five input bindings.
func (c MailConfig) Clicks() ClickConfig {
	return ClickConfig{c.LeftClick, c.RightClick, c.MiddleClick, c.ScrollUp, c.ScrollDown}
}

func (a *MailAccount) setDefaults() { *a = DefaultsMailAccount() }

func (MailAccount) noStructDefault() {}

// DefaultIcon is the provider's bundled brand icon, or the generic
// mail icon.
func (p MailProvider) DefaultIcon() string {
	switch p {
	case MailProviderGmail:
		return symbolic.LogoGmail
	case MailProviderOutlook:
		return symbolic.LogoMicrosoftoutlook
	case MailProviderIcloud:
		return symbolic.LogoIcloud
	case MailProviderProton:
		return symbolic.LogoProtonmail
	case MailProviderFastmail:
		return symbolic.LysFastmail
	case MailProviderYahoo:
		return symbolic.LogoYahoo
	}
	return symbolic.Mail
}

// ResolvedIcon is the account's icon: its own when set and non-empty,
// else the provider's.
func (a MailAccount) ResolvedIcon() string {
	if a.Icon != nil && *a.Icon != "" {
		return *a.Icon
	}
	return a.Provider.DefaultIcon()
}
