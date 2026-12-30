package provider

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
)

func https(t *testing.T, what, address string) {
	t.Helper()
	if u, err := url.Parse(address); err != nil || u.Scheme != "https" || u.Host == "" {
		t.Errorf("%s: %q is not an https address", what, address)
	}
}

func TestTheTableIsWhole(t *testing.T) {
	names, domains := map[string]bool{}, map[string]bool{}
	for _, p := range Known {
		if p.Name == "" || p.Title == "" || names[p.Name] {
			t.Errorf("provider %+v", p)
		}
		names[p.Name] = true
		if got, ok := Known.Lookup(p.Name); !ok || got.Title != p.Title {
			t.Errorf("Lookup(%q) = %+v %v", p.Name, got, ok)
		}
		for _, d := range p.Domains {
			if domains[d] || d != strings.ToLower(d) {
				t.Errorf("%s: domain %q", p.Name, d)
			}
			domains[d] = true
			if got, ok := Known.OfDomain(strings.ToUpper(d)); !ok || got.Name != p.Name {
				t.Errorf("OfDomain(%q) = %q", d, got.Name)
			}
		}
		for _, proto := range []accountsapi.Protocol{accountsapi.IMAP, accountsapi.SMTP} {
			s := p.Server(proto)
			if _, ok := accountsapi.DefaultPort(proto, s.Security); s.Host != "" && (!ok || s.Port == 0) {
				t.Errorf("%s: %s server %+v", p.Name, proto, s)
			}
		}
		for _, proto := range []accountsapi.Protocol{accountsapi.CalDAV, accountsapi.CardDAV} {
			if at := p.DAV(proto); at != "" {
				https(t, p.Name, at)
			}
		}
		if p.Guide != "" {
			https(t, p.Name, p.Guide)
		}
	}
	for _, want := range []string{"google", "microsoft", "icloud", "fastmail", "nextcloud"} {
		if !names[want] {
			t.Errorf("%s is not in the table", want)
		}
	}
	if _, ok := Known.Lookup("nobody"); ok {
		t.Error("an unknown provider was found")
	}
}

func TestEverySignInCanAskForEveryService(t *testing.T) {
	signingIn := Known.SigningIn()
	if signingIn.NameList() != "google, microsoft" {
		t.Fatalf("signing in: %s", signingIn.NameList())
	}
	for _, p := range signingIn {
		https(t, p.Name, p.OAuth.AuthURL)
		https(t, p.Name, p.OAuth.TokenURL)
		if p.OAuth.RedirectHost == "" || p.Guide == "" || !slices.Contains([]Mechanism{XOAuth2, OAuthBearer}, p.OAuth.Mechanism) {
			t.Errorf("%s: %+v", p.Name, p.OAuth)
		}
		for _, s := range accountsapi.Services() {
			g := p.OAuth.Grants[s]
			if len(g.Scopes) == 0 || !p.Offers(s) {
				t.Errorf("%s has no scope for %s", p.Name, s)
			}
			for _, scope := range g.Scopes {
				if !strings.HasPrefix(scope, g.Audience) {
					t.Errorf("%s: scope %s is not of %s", p.Name, scope, g.Audience)
				}
			}
		}
	}
}

func TestAnExchangerIsMatchedByItsWholeDomain(t *testing.T) {
	for host, want := range map[string]string{
		"aspmx.l.google.com.":                      "google",
		"ASPMX2.GOOGLEMAIL.com":                    "google",
		"example-org.mail.protection.outlook.com.": "microsoft",
		"example-org.a-v1.mx.microsoft.":           "microsoft",
		"in1-smtp.messagingengine.com.":            "fastmail",
		"mx.notgoogle.com.":                        "",
		"google.com.example.org.":                  "",
		"":                                         "",
	} {
		if got, _ := Known.OfExchanger(host); got.Name != want {
			t.Errorf("OfExchanger(%q) = %q, want %q", host, got.Name, want)
		}
	}
}

func TestOnlyServersThatKeepWhatTheySendSaySo(t *testing.T) {
	for host, want := range map[string]bool{"smtp.gmail.com": true, "SMTP.gmail.com": true, "smtp.office365.com": false, "smtp.example.org": false, "": false} {
		if got := Known.SavesSent(host); got != want {
			t.Errorf("SavesSent(%q) = %t", host, got)
		}
	}
}

func TestAPasswordProviderOffersWhatItHasServersFor(t *testing.T) {
	fastmail, _ := Known.Lookup("fastmail")
	nextcloud, _ := Known.Lookup("nextcloud")
	for _, s := range accountsapi.Services() {
		if !fastmail.Offers(s) || nextcloud.Offers(s) || (Provider{}).Offers(s) {
			t.Errorf("%s: fastmail %t, nextcloud without its server %t", s, fastmail.Offers(s), nextcloud.Offers(s))
		}
	}
	if Known.SignsIn("fastmail") != nil || Known.SignsIn("") != nil || Known.SignsIn("google") == nil {
		t.Error("who signs in in a browser")
	}
}
