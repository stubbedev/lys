package config

import (
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
)

func TestMailAccountResolvedIcon(t *testing.T) {
	custom, empty := "my-icon", ""
	for _, tc := range []struct {
		account MailAccount
		want    string
	}{
		{MailAccount{Provider: MailProviderGmail}, symbolic.LogoGmail},
		{MailAccount{Provider: MailProviderGeneric}, symbolic.Mail},
		{MailAccount{Provider: MailProviderGmail, Icon: &custom}, "my-icon"},
		// An empty override is no override.
		{MailAccount{Provider: MailProviderProton, Icon: &empty}, symbolic.LogoProtonmail},
	} {
		if got := tc.account.ResolvedIcon(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.account, got, tc.want)
		}
	}
}

// TestMailProviderDefaultIcons pins the default icon for
// every provider: the brand glyph lys bundles, the generic one for the
// rest.
func TestMailProviderDefaultIcons(t *testing.T) {
	for p, want := range map[MailProvider]string{
		MailProviderGmail:    symbolic.LogoGmail,
		MailProviderOutlook:  symbolic.LogoMicrosoftoutlook,
		MailProviderIcloud:   symbolic.LogoIcloud,
		MailProviderProton:   symbolic.LogoProtonmail,
		MailProviderFastmail: symbolic.LysFastmail,
		MailProviderYahoo:    symbolic.LogoYahoo,
		MailProviderGeneric:  symbolic.Mail,
	} {
		if got := p.DefaultIcon(); got != want {
			t.Errorf("%v: %q, want %q", p, got, want)
		}
		if !icons.Bundled(want) {
			t.Errorf("%v draws %s, which lys does not bundle", p, want)
		}
	}
}
