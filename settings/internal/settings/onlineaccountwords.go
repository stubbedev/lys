package settings

import (
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/settings/internal/locale"
)

func serviceName(s accountsapi.Service) string {
	return locale.T().Get("settings-accounts-service-" + string(s))
}

func servicesSaid(of []accountsapi.Service) string {
	names := make([]string, len(of))
	for i, s := range of {
		names[i] = serviceName(s)
	}
	return strings.Join(names, ", ")
}

func serviceIcon(s accountsapi.Service) string {
	switch s {
	case accountsapi.ServiceMail:
		return symbolic.Mail
	case accountsapi.ServiceCalendar:
		return symbolic.Calendar
	case accountsapi.ServiceContacts:
		return symbolic.Users
	default:
		return symbolic.ListChecks
	}
}

// accountLogo is the icon of an account: that of its provider, or of what it is
// on a server without one.
func accountLogo(a accountsapi.Account) string {
	return accountKind{of: providerOf(a), dav: !a.Uses(accountsapi.ServiceMail) && !a.Serves(accountsapi.IMAP)}.logo()
}

// serviceState is how a service does, but for why it fails.
func serviceState(st accountsapi.Status, now time.Time) string {
	if st.State == accountsapi.StateSyncing {
		return locale.T().Get("settings-accounts-syncing")
	}
	return syncedAgo(st.Synced, now)
}

// syncedAgo is how long before now something was synced at, zero for never.
func syncedAgo(at int64, now time.Time) string {
	t := locale.T()
	if at == 0 {
		return t.Get("settings-accounts-never-synced")
	}
	age := notifyview.RelativeTime(now, time.Unix(at, 0))
	return t.Get("settings-accounts-synced-"+ageUnit(age.Unit), i18n.Int("count", age.Count))
}

func ageUnit(u notifyview.AgeUnit) string {
	switch u {
	case notifyview.AgeJustNow:
		return "now"
	case notifyview.AgeMinutes:
		return "minutes"
	case notifyview.AgeHours:
		return "hours"
	default:
		return "days"
	}
}

// accountPlace is where an account is: its provider, or its server.
func accountPlace(a accountsapi.Account) string {
	if p := providerOf(a); p.Title != "" {
		return p.Title
	}
	for _, p := range accountsapi.Protocols() {
		if a.Serves(p) {
			return serverHost(a, p)
		}
	}
	return ""
}

// serverHost is the host of the account's server for p, "" without one.
func serverHost(a accountsapi.Account, p accountsapi.Protocol) string {
	at := a.CalDAV.URL
	switch p {
	case accountsapi.IMAP:
		return a.Mail.IMAP.Host
	case accountsapi.SMTP:
		return a.Mail.SMTP.Host
	case accountsapi.CardDAV:
		at = a.CardDAV.URL
	}
	u, err := url.Parse(at)
	if err != nil {
		return at
	}
	return u.Host
}
