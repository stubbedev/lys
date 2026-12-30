package accountsapi

import "strings"

// Security is how a connection to a mail server is encrypted; there is no
// plain-text one.
type Security string

const (
	TLS      Security = "tls"
	StartTLS Security = "starttls"
)

func Securities() []Security { return []Security{TLS, StartTLS} }

// Values are the securities by name.
func (Security) Values() []string { return names(Securities()) }

func SecurityNames() string { return strings.Join(names(Securities()), " or ") }

var defaultPorts = map[Protocol]map[Security]uint16{
	IMAP: {TLS: 993, StartTLS: 143},
	SMTP: {TLS: 465, StartTLS: 587},
}

// DefaultPort is where a mail server of p listens for s, unless ok is false:
// there is no such server.
func DefaultPort(p Protocol, s Security) (port uint16, ok bool) {
	port, ok = defaultPorts[p][s]
	return port, ok
}
