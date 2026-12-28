package discover

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/accounts/accountsapi"
)

const clientConfig = `<?xml version="1.0"?>
<clientConfig version="1.1">
  <emailProvider id="example.org">
    <domain>example.org</domain>
    <incomingServer type="pop3"><hostname>pop.example.org</hostname><port>995</port><socketType>SSL</socketType></incomingServer>
    <incomingServer type="imap"><hostname>plain.example.org</hostname><port>143</port><socketType>plain</socketType></incomingServer>
    <incomingServer type="imap"><hostname>IMAP.%EMAILDOMAIN%</hostname><port>993</port><socketType>SSL</socketType><username>%EMAILLOCALPART%</username></incomingServer>
    <outgoingServer type="smtp"><hostname>smtp.example.org</hostname><port>587</port><socketType>STARTTLS</socketType><username>%EMAILADDRESS%</username></outgoingServer>
    <calendar type="caldav"><serverURL>https://dav.example.org/cal/</serverURL><username>%REALNAME%</username></calendar>
  </emailProvider>
  <addressBook type="carddav"><serverURL>http://dav.example.org/</serverURL></addressBook>
</clientConfig>`

var ada = mailAddress{whole: "ada@example.org", local: "ada", domain: "example.org"}

func TestTheClientConfigSaysEncryptedServersOnly(t *testing.T) {
	got, err := parseAutoconfig([]byte(clientConfig), ada)
	want := servers{
		imap:   accountsapi.Server{Host: "imap.example.org", Port: 993, Security: accountsapi.TLS, Username: "ada"},
		smtp:   accountsapi.Server{Host: "smtp.example.org", Port: 587, Security: accountsapi.StartTLS, Username: "ada@example.org"},
		caldav: accountsapi.DAV{URL: "https://dav.example.org/cal/", Username: "ada@example.org"},
	}
	if err != nil || got != want {
		t.Fatalf("read %+v, %v, want %+v", got, err, want)
	}
	for name, doc := range map[string]string{
		"nothing":               "",
		"a web page":            "<html><body>Welcome</body></html>",
		"no server":             "<clientConfig/>",
		"plain only":            `<clientConfig><emailProvider><incomingServer type="imap"><hostname>h</hostname><port>143</port><socketType>plain</socketType></incomingServer></emailProvider></clientConfig>`,
		"no port":               `<clientConfig><emailProvider><incomingServer type="imap"><hostname>h</hostname><socketType>SSL</socketType></incomingServer></emailProvider></clientConfig>`,
		"a port too far":        `<clientConfig><emailProvider><incomingServer type="imap"><hostname>h</hostname><port>99999</port><socketType>SSL</socketType></incomingServer></emailProvider></clientConfig>`,
		"a host that is a path": `<clientConfig><emailProvider><incomingServer type="imap"><hostname>h/x</hostname><port>1</port><socketType>SSL</socketType></incomingServer></emailProvider></clientConfig>`,
	} {
		if got, err := parseAutoconfig([]byte(doc), ada); err == nil {
			t.Errorf("%s was read as %+v", name, got)
		}
	}
}

func FuzzAutoconfig(f *testing.F) {
	f.Add([]byte(clientConfig))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := parseAutoconfig(data, ada)
		if err != nil {
			return
		}
		for _, s := range []accountsapi.Server{got.imap, got.smtp} {
			if s == (accountsapi.Server{}) {
				continue
			}
			if _, ok := hostName(s.Host); !ok || s.Port == 0 || s.Username == "" || !slices.Contains(accountsapi.Securities(), s.Security) {
				t.Fatalf("server %+v", s)
			}
		}
	})
}
