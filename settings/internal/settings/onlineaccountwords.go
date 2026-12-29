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

// serviceState is how a service of a does, but for why it fails.
func serviceState(a accountsapi.Account, st accountsapi.Status, now time.Time) string {
	t := locale.T()
	switch st.State {
	case accountsapi.StateSyncing:
		return t.Get("settings-accounts-syncing")
	case accountsapi.StateSignIn:
		if providerOf(a).OAuth == nil {
			return t.Get("settings-accounts-waits-password")
		}
		return t.Get("settings-accounts-waits")
	}
	if st.Synced == 0 {
		return t.Get("settings-accounts-never-synced")
	}
	age := notifyview.RelativeTime(now, time.Unix(st.Synced, 0))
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
